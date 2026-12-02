# Dedicated local cluster for Kelos. Every kubectl/kelos call is pinned to CTX,
# so nothing can touch another cluster by accident.
-include config.mk
PROFILE ?= kelos
CTX     ?= $(PROFILE)
NS      ?= default
CPUS    ?= 3
MEMORY  ?= 4096
K8S_VER ?= v1.30.0
CERT_MANAGER_VER ?= v1.21.3
OLD_PROFILE ?= minikube
# Pin Kelos image tag (default: version of the local CLI binary)
KELOS_VER ?= $(shell kelos version 2>/dev/null | grep -oE 'v?[0-9]+\.[0-9]+\.[0-9]+' | head -1)
CONSOLE ?= true
KELOS_INSTALL_FLAGS ?= --disable-heartbeat \
	--set consoleServer.enabled=$(CONSOLE) --set consoleServer.secretName=kelos-console-auth \
	--controller-resource-requests cpu=10m,memory=64Mi \
	--controller-resource-limits cpu=500m,memory=256Mi

REPO_URL ?= https://github.com/YOUR_USER/YOUR_REPO.git
REPO_REF ?= main
GIT_USER_NAME ?= Kelos Agent
GIT_USER_EMAIL ?= you@users.noreply.github.com
AGENT_IMAGE ?= kelos-claude-dotnet:$(KELOS_VER)-1

KUBECTL = kubectl --context $(CTX)
KELOS   = kelos   # no --context flag; targets switch context first

.PHONY: history-secret history-collect history-summary history-backup design-session design-session-stop board-sync-live board-sync-dry workspace agent-image console-secret console-token console-open export usage bedrock-check bedrock-watch bedrock-sso agentconfig up down stop-old cluster cert-manager cli install secrets apply task logs status stop-cluster destroy-cluster destroy
up: stop-old cluster cert-manager cli install secrets agentconfig apply  ## everything, end to end
	@echo "Cluster ready. Run: make task logs"
down: destroy-cluster  ## tear everything down
stop-old:         ## free RAM by stopping the old minikube profile
	-minikube stop -p $(OLD_PROFILE)
cluster:          ## create dedicated minikube profile (Docker driver)
	minikube start -p $(PROFILE) --driver=docker --cpus=$(CPUS) --memory=$(MEMORY) --kubernetes-version=$(K8S_VER)
	$(KUBECTL) get nodes
cert-manager:     ## Kelos prerequisite
	$(KUBECTL) apply -f https://github.com/cert-manager/cert-manager/releases/download/$(CERT_MANAGER_VER)/cert-manager.yaml
	$(KUBECTL) -n cert-manager rollout status deploy/cert-manager-webhook --timeout=180s
cli:              ## install kelos CLI if missing
	@command -v kelos >/dev/null || (brew tap kelos-dev/tap && brew install kelos)
console-secret:   ## generate the Console token (git-ignored) and store it as a Secret
	@test -f secrets/console.token || (umask 077; openssl rand -hex 24 > secrets/console.token)
	@$(KUBECTL) create namespace kelos-system --dry-run=client -o yaml | $(KUBECTL) apply -f - >/dev/null
	@$(KUBECTL) -n kelos-system create secret generic kelos-console-auth --from-file=token=secrets/console.token --dry-run=client -o yaml | $(KUBECTL) apply -f - >/dev/null
	@echo "secret kelos-console-auth ready (token in secrets/console.token)"
console-token:    ## print the Console login token
	@cat secrets/console.token
console-open:     ## open the Console at http://localhost:8080 (Ctrl-C to stop)
	@echo "http://localhost:8080  token: make console-token"
	$(KUBECTL) port-forward -n kelos-system service/kelos-console-server 8080:80
install: console-secret  ## install Kelos controller (+ Console) into the cluster
	kubectl config use-context $(CTX)
	$(KELOS) install $(if $(KELOS_VER),--version $(KELOS_VER)) $(KELOS_INSTALL_FLAGS)
	$(KUBECTL) -n kelos-system get pods
secrets:          ## create secrets from secrets/kelos.env
	CTX=$(CTX) NAMESPACE=$(NS) ./scripts/create-secrets.sh
REFRESH_SECONDS ?= 1200
bedrock-watch:    ## keep bedrock-credentials fresh while SSO session is alive (Ctrl-C to stop)
	@while true; do NONINTERACTIVE=1 CTX=$(CTX) NAMESPACE=$(NS) ./scripts/aws-sso-to-secret.sh || true; sleep $(REFRESH_SECONDS); done
export:           ## save logs+usage of finished Tasks to ./runs (do before the 24h TTL)
	CTX=$(CTX) NAMESPACE=$(NS) ./scripts/export-runs.sh
usage:            ## live token/cost table from TaskRecords (kept 30 days)
	$(KUBECTL) -n $(NS) get taskrecords -o custom-columns=TASK:.spec.taskRef.name,PHASE:.spec.phase,MODEL:.spec.model,IN:.spec.usage.inputTokens,OUT:.spec.usage.outputTokens,COST:.spec.usage.costUSD,DONE:.spec.completionTime
bedrock-check:    ## verify a pod can invoke Bedrock with the Secret
	CTX=$(CTX) NAMESPACE=$(NS) ./scripts/bedrock-check.sh
bedrock-sso:      ## refresh bedrock-credentials from SSO (AWS_PROFILE=...)
	CTX=$(CTX) NAMESPACE=$(NS) ./scripts/aws-sso-to-secret.sh
agentconfig:      ## generate manifests/agentconfig*.yaml from agent-config/<name>/
	$(KELOS) create agentconfig team-config -n $(NS) \
	  --agents-md @agent-config/team/agentsMD.md \
	  $(foreach d,$(wildcard agent-config/team/skills/*),--skill $(notdir $(d))=@$(d)) \
	  $(foreach f,$(wildcard agent-config/team/agents/*.md),--agent $(basename $(notdir $(f)))=@$(f)) \
	  --dry-run > manifests/agentconfig.yaml
	$(KELOS) create agentconfig dotnet-config -n $(NS) \
	  --agents-md @agent-config/dotnet/agentsMD.md --dry-run > manifests/agentconfig-dotnet.yaml
	$(KELOS) create agentconfig aidlc-config -n $(NS) \
	  --agents-md @agent-config/aidlc/agentsMD.md \
	  $(foreach d,$(wildcard agent-config/aidlc/skills/*),--skill $(notdir $(d))=@$(d)) \
	  $(foreach f,$(wildcard agent-config/aidlc/agents/*.md),--agent $(basename $(notdir $f))=@$(f)) \
	  --dry-run > manifests/agentconfig-aidlc.yaml
	@echo "wrote manifests/agentconfig.yaml manifests/agentconfig-dotnet.yaml manifests/agentconfig-aidlc.yaml"
workspace:        ## render manifests/workspace.yaml from the template (set vars in config.mk)
	@case "$(REPO_URL)" in *YOUR_USER*) echo "Set REPO_URL in config.mk (see config.mk.example)" >&2; exit 1;; esac
	@sed -e 's|@REPO_URL@|$(REPO_URL)|' -e 's|@REPO_REF@|$(REPO_REF)|' -e 's|@GIT_USER_NAME@|$(GIT_USER_NAME)|' -e 's|@GIT_USER_EMAIL@|$(GIT_USER_EMAIL)|' manifests/workspace.yaml.tmpl > manifests/workspace.yaml
	@echo "wrote manifests/workspace.yaml for $(REPO_URL)"
agent-image:      ## OPTIONAL: build agent image with .NET + ICU into minikube (see image/Dockerfile)
	minikube -p $(PROFILE) image build -t $(AGENT_IMAGE) image
design-session:   ## start an interactive AI-DLC architecture Session (then make console-open)
	$(KUBECTL) apply -f tasks/design-session.yaml
design-session-stop: ## delete the design Session and its workspace volume
	$(KUBECTL) delete -f tasks/design-session.yaml --ignore-not-found
board-sync-live:  ## board-sync changes labels and board Status (the default in manifests)
	$(KUBECTL) -n $(NS) set env cronjob/board-sync DRY_RUN=0
board-sync-dry:   ## log-only until the next make apply
	$(KUBECTL) -n $(NS) set env cronjob/board-sync DRY_RUN=1
history-secret:   ## generate the run-history database password (git-ignored) and store it as a Secret
	@test -f secrets/taskhistory.password || (umask 077; openssl rand -hex 16 | tr -d '\n' > secrets/taskhistory.password)
	@$(KUBECTL) -n $(NS) create secret generic taskhistory-db --from-file=password=secrets/taskhistory.password --dry-run=client -o yaml | $(KUBECTL) apply -f - >/dev/null
	@echo "secret taskhistory-db ready (password in secrets/taskhistory.password)"
history-collect:  ## copy TaskRecords into the history database now (it also runs every 5 minutes)
	$(KUBECTL) -n $(NS) delete job taskhistory-collect-now --ignore-not-found
	$(KUBECTL) -n $(NS) create job taskhistory-collect-now --from=cronjob/taskhistory-collector
	$(KUBECTL) -n $(NS) wait --for=condition=complete job/taskhistory-collect-now --timeout=180s
	$(KUBECTL) -n $(NS) logs job/taskhistory-collect-now
history-summary:  ## cost and runs per issue from the history database
	$(KUBECTL) -n $(NS) exec statefulset/taskhistory-db -- psql -U taskhistory -d taskhistory -c "SELECT issue_number AS issue, count(*) AS runs, round(sum(cost_usd), 2) AS cost_usd, min(started_at)::date AS first_run, max(completed_at)::date AS last_run FROM task_runs GROUP BY issue_number ORDER BY issue_number"
history-backup:   ## dump the history database to runs/history.sql
	@mkdir -p runs
	$(KUBECTL) -n $(NS) exec statefulset/taskhistory-db -- pg_dump -U taskhistory -d taskhistory > runs/history.sql
	@echo "wrote runs/history.sql"
apply: workspace history-secret  ## apply Workspace etc.
	$(KUBECTL) apply --server-side --force-conflicts -k manifests
task:             ## run the example Task
	$(KUBECTL) delete -f tasks/hello-task.yaml --ignore-not-found
	$(KUBECTL) apply -f tasks/hello-task.yaml
logs:
	kubectl config use-context $(CTX)
	$(KELOS) logs hello -f
status:
	$(KUBECTL) -n $(NS) get workspaces,tasks
stop-cluster:
	minikube stop -p $(PROFILE)
destroy-cluster: ## delete the whole cluster
	minikube delete -p $(PROFILE)
destroy:         ## remove only Kelos resources/secrets
	$(KUBECTL) delete -k manifests --ignore-not-found
	$(KUBECTL) delete -f tasks --ignore-not-found
	$(KUBECTL) -n $(NS) delete secret github-token claude-credentials --ignore-not-found
