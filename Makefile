# Image configuration
REGISTRY ?= ghcr.io/kelos-dev
VERSION ?= latest
# Release image tags may be architecture-specific while KELOS_VERSION remains shared.
KELOS_VERSION ?= $(VERSION)
IMAGE_DIRS ?= cmd/kelos-controller cmd/kelos-spawner cmd/kelos-worker-runner cmd/kelos-session-runtime cmd/kelos-console-server cmd/ghproxy cmd/kelos-webhook-server claude-code codex gemini opencode cursor cmd/kelos-slack-server
LOCAL_ARCH ?= $(shell go env GOARCH)

# Version injection – only set ldflags when an explicit version is given so
# that dev builds fall through to runtime/debug info and latest image tags.
VERSION_PKG = github.com/kelos-dev/kelos/internal/version
ifneq ($(KELOS_VERSION),latest)
LDFLAGS ?= -X $(VERSION_PKG).Version=$(KELOS_VERSION)
endif

# ENVTEST_K8S_VERSION refers to the version of kubebuilder assets to be downloaded by envtest binary.
ENVTEST_K8S_VERSION = 1.31.0
E2E_PROCS ?= 1
TEST_FLAGS ?=

# Get the currently used golang install path (in GOPATH/bin, unless GOBIN is set)
ifeq (,$(shell go env GOBIN))
GOBIN=$(shell go env GOPATH)/bin
else
GOBIN=$(shell go env GOBIN)
endif

## Location to install dependencies to
LOCALBIN ?= $(shell pwd)/bin
$(LOCALBIN):
	mkdir -p $(LOCALBIN)

SHELL = /usr/bin/env bash -o pipefail
.SHELLFLAGS = -ec

.PHONY: all
all: build

##@ General

.PHONY: help
help: ## Display this help.
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n"} /^[a-zA-Z_0-9-]+:.*?##/ { printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)

##@ Development

.PHONY: test
test: ## Run unit tests.
	hack/retry-ghcr_test.sh
	go test $(TEST_FLAGS) $$(go list ./... | grep -v /test/) --skip=E2E

.PHONY: test-integration
test-integration: envtest oauth2-proxy ## Run integration tests (envtest).
	KUBEBUILDER_ASSETS="$(shell $(ENVTEST) use $(ENVTEST_K8S_VERSION) --bin-dir $(LOCALBIN) -p path)" OAUTH2_PROXY_BIN="$(OAUTH2_PROXY)" go test $(TEST_FLAGS) ./test/integration/... -v

.PHONY: test-e2e
test-e2e: ginkgo ## Run e2e tests (requires cluster and agent credentials).
	$(GINKGO) -v --timeout 30m --procs=$(E2E_PROCS) ./test/e2e/...

.PHONY: update
update: controller-gen yamlfmt shfmt ## Run all generators and formatters.
	$(CONTROLLER_GEN) object:headerFile="hack/boilerplate.go.txt" paths="./..."
	hack/update-install-manifest.sh $(CONTROLLER_GEN)
	hack/update-codegen.sh
	npm --prefix internal/consoleserver/frontend ci --ignore-scripts
	npm --prefix internal/consoleserver/frontend run build
	go fmt ./...
	go mod tidy
	$(YAMLFMT) .
	find . -name '*.sh' -not -path './bin/*' -not -path '*/node_modules/*' -exec $(SHFMT) -w -i 2 -ci {} +

.PHONY: verify
verify: controller-gen yamlfmt shfmt ## Verify everything is up-to-date and correct.
	@hack/verify.sh $(CONTROLLER_GEN) $(YAMLFMT) $(SHFMT)
	go vet ./...

##@ Build

.PHONY: build
build: ## Build binaries (use WHAT=cmd/kelos to build specific binary).
	@for dir in $$(go list ./$(or $(WHAT),cmd/...)); do \
		bin_name=$$(basename $$dir); \
		CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o bin/$$bin_name $$dir; \
	done

.PHONY: run
run: ## Run a controller from your host.
	go run ./cmd/kelos-controller

IMAGE_PLATFORMS ?= linux/$(LOCAL_ARCH)
IMAGE_ARCHES = $(shell echo "$(IMAGE_PLATFORMS)" | tr ',' '\n' | cut -d'/' -f2 | tr '\n' ' ')
PUSH ?= false

.PHONY: build-agora
build-agora: ## Build the Agora CLI for the agent images.
	@for arch in $(IMAGE_ARCHES); do \
		CGO_ENABLED=0 GOOS=linux GOARCH=$$arch go build -o bin/agora-linux-$$arch github.com/kelos-dev/agora/cmd/agora; \
	done

.PHONY: image
image: build-agora ## Build docker images (use WHAT, IMAGE_PLATFORMS, PUSH=true to customize).
	@for dir in $(filter cmd/%,$(or $(WHAT),$(IMAGE_DIRS))); do \
		name=$$(basename $$dir); \
		for arch in $(IMAGE_ARCHES); do \
			GOOS=linux GOARCH=$$arch $(MAKE) build WHAT=$$dir; \
			mv bin/$$name bin/$${name}-linux-$$arch; \
		done; \
	done
	@for arch in $(IMAGE_ARCHES); do \
		GOOS=linux GOARCH=$$arch $(MAKE) build WHAT=cmd/kelos-capture; \
		mv bin/kelos-capture bin/kelos-capture-linux-$$arch; \
	done
	@for arch in $(IMAGE_ARCHES); do \
		GOOS=linux GOARCH=$$arch $(MAKE) build WHAT=cmd/kelos-codex-auth-refresh; \
		mv bin/kelos-codex-auth-refresh bin/kelos-codex-auth-refresh-linux-$$arch; \
	done
	@for dir in $(or $(WHAT),$(IMAGE_DIRS)); do \
		$(if $(filter true,$(PUSH)),hack/retry-ghcr.sh) docker buildx build --platform $(IMAGE_PLATFORMS) \
			$(if $(filter true,$(PUSH)),--push,--load) \
			-t $(REGISTRY)/$$(basename $$dir):$(VERSION) \
			-f $$dir/Dockerfile .; \
	done

.PHONY: manifest
SOURCE_VERSION ?= $(VERSION)

manifest: ## Create and push multi-arch manifest from per-arch images (use WHAT, IMAGE_PLATFORMS, SOURCE_VERSION).
	@for dir in $(or $(WHAT),$(IMAGE_DIRS)); do \
		name=$$(basename $$dir); \
		hack/retry-ghcr.sh docker buildx imagetools create \
			-t $(REGISTRY)/$$name:$(VERSION) \
			$(foreach arch,$(IMAGE_ARCHES),$(REGISTRY)/$$name:$(SOURCE_VERSION)-$(arch) ); \
	done

RELEASE_PLATFORMS ?= linux/amd64 linux/arm64 darwin/amd64 darwin/arm64

.PHONY: release-binaries
release-binaries: ## Cross-compile CLI binaries for release and generate checksums.
	@for platform in $(RELEASE_PLATFORMS); do \
		os=$${platform%/*}; \
		arch=$${platform#*/}; \
		GOOS=$$os GOARCH=$$arch $(MAKE) build WHAT=cmd/kelos; \
		mv bin/kelos "bin/kelos-$${os}-$${arch}"; \
	done
	@cd bin && sha256sum kelos-* > checksums.txt

.PHONY: clean
clean: ## Clean build artifacts.
	rm -rf bin/
	rm -f cover.out

##@ Tool Dependencies

## Tool Binaries
CONTROLLER_GEN ?= $(LOCALBIN)/controller-gen
ENVTEST ?= $(LOCALBIN)/setup-envtest
GINKGO ?= $(LOCALBIN)/ginkgo
YAMLFMT ?= $(LOCALBIN)/yamlfmt
SHFMT ?= $(LOCALBIN)/shfmt
OAUTH2_PROXY_VERSION = v7.15.5
OAUTH2_PROXY ?= $(LOCALBIN)/oauth2-proxy-$(OAUTH2_PROXY_VERSION)

.PHONY: oauth2-proxy
oauth2-proxy: $(OAUTH2_PROXY)
$(OAUTH2_PROXY): | $(LOCALBIN)
	@command -v gh >/dev/null || { echo 'Install GitHub CLI and authenticate with gh auth login or GH_TOKEN'; exit 1; }; \
		if command -v sha256sum >/dev/null; then proxy_checksum=(sha256sum); \
		elif command -v shasum >/dev/null; then proxy_checksum=(shasum -a 256); \
		else echo 'Install sha256sum or shasum to verify the OAuth2 Proxy download'; exit 1; fi; \
		proxy_tmp=$$(mktemp -d); trap 'rm -rf "$$proxy_tmp"' EXIT; \
		proxy_asset="oauth2-proxy-$(OAUTH2_PROXY_VERSION).$$(go env GOOS)-$$(go env GOARCH).tar.gz"; \
		gh release download $(OAUTH2_PROXY_VERSION) --repo oauth2-proxy/oauth2-proxy \
			--pattern "$$proxy_asset" --pattern "$$proxy_asset-sha256sum.txt" --dir "$$proxy_tmp"; \
		(cd "$$proxy_tmp" && "$${proxy_checksum[@]}" -c "$$proxy_asset-sha256sum.txt"); \
		tar -xzf "$$proxy_tmp/$$proxy_asset" -C "$$proxy_tmp"; \
		install -m 755 "$$proxy_tmp/$${proxy_asset%.tar.gz}/oauth2-proxy" "$(OAUTH2_PROXY)"

.PHONY: controller-gen
controller-gen: $(CONTROLLER_GEN)
$(CONTROLLER_GEN): $(LOCALBIN)
	test -s $(LOCALBIN)/controller-gen || GOBIN=$(LOCALBIN) go install sigs.k8s.io/controller-tools/cmd/controller-gen

.PHONY: envtest
envtest: $(ENVTEST)
$(ENVTEST): $(LOCALBIN)
	test -s $(LOCALBIN)/setup-envtest || GOBIN=$(LOCALBIN) go install sigs.k8s.io/controller-runtime/tools/setup-envtest

.PHONY: ginkgo
ginkgo: $(GINKGO)
$(GINKGO): $(LOCALBIN)
	test -s $(LOCALBIN)/ginkgo || GOBIN=$(LOCALBIN) go install github.com/onsi/ginkgo/v2/ginkgo

.PHONY: yamlfmt
yamlfmt: $(YAMLFMT)
$(YAMLFMT): $(LOCALBIN)
	test -s $(LOCALBIN)/yamlfmt || GOBIN=$(LOCALBIN) go install github.com/google/yamlfmt/cmd/yamlfmt

.PHONY: shfmt
shfmt: $(SHFMT)
$(SHFMT): $(LOCALBIN)
	test -s $(LOCALBIN)/shfmt || GOBIN=$(LOCALBIN) go install mvdan.cc/sh/v3/cmd/shfmt
