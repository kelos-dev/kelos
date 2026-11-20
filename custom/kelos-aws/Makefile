# Kelos on AWS (EKS + Karpenter + IRSA for Bedrock). Reuses ../kelos-local for the Kelos install and generic manifests.
# Personal values (git identity etc.) come from ../kelos-local/config.mk (git-ignored). AWS credentials: your normal CLI profile.
-include ../kelos-local/config.mk
LOCAL        := ../kelos-local
TF           ?= terraform
TFD          := $(TF) -chdir=terraform
CLUSTER_NAME ?= kelos
AWS_REGION   ?= us-east-1
CTX          ?= $(CLUSTER_NAME)
NS           ?= default
CPU_LIMIT    ?= 32
MAX_CONCURRENCY ?= 3
IMAGE_TAG    ?= v0.64.0-1
KELOS_BASE   ?= v0.64.0
GIT_USER_NAME  ?= Kelos Agent
GIT_USER_EMAIL ?= you@users.noreply.github.com
KUBECTL = kubectl --context $(CTX)
out = $$($(TFD) output -raw $(1))

.DEFAULT_GOAL := help
.PHONY: help tf-init tf-plan tf-apply tf-destroy kubeconfig cert-manager karpenter-resources image-push install secrets render apply aws-check up status
help:  ## list targets
	@grep -hE '^[a-zA-Z_-]+:.*##' $(MAKEFILE_LIST) | sed 's/:.*##/\t/' | sort

tf-init:          ## terraform init
	$(TFD) init
tf-plan:          ## terraform plan (review cost and changes first)
	$(TFD) plan -out=tfplan
tf-apply:         ## create VPC, EKS, Karpenter, IAM role, ECR (costs money)
	$(TFD) apply tfplan
tf-destroy:       ## destroy everything Terraform created
	$(TFD) destroy

kubeconfig:       ## add the EKS cluster to ~/.kube/config as context $(CLUSTER_NAME)
	aws eks update-kubeconfig --name $(CLUSTER_NAME) --region $(AWS_REGION) --alias $(CTX)
cert-manager:     ## Kelos prerequisite
	$(MAKE) -C $(LOCAL) cert-manager CTX=$(CTX)
karpenter-resources: ## NodePool + EC2NodeClass for agent capacity
	@sed -e 's|@NODE_ROLE@|$(call out,karpenter_node_role_name)|' -e 's|@CLUSTER_NAME@|$(CLUSTER_NAME)|' -e 's|@CPU_LIMIT@|$(CPU_LIMIT)|' karpenter/nodepool.yaml.tmpl > karpenter/nodepool.yaml
	$(KUBECTL) apply -f karpenter/nodepool.yaml
image-push:       ## build the .NET agent image for arm64 and push to ECR
	./scripts/image-push.sh "$(call out,ecr_repository_url)" $(IMAGE_TAG) $(KELOS_BASE) $(AWS_REGION) $(LOCAL)/image
install:          ## install Kelos (+Console) on EKS
	$(MAKE) -C $(LOCAL) install CTX=$(CTX)
secrets:          ## GitHub token Secret only (Bedrock uses IRSA, no AWS keys)
	$(MAKE) -C $(LOCAL) secrets CTX=$(CTX)

render:           ## render overlay files from Terraform outputs
	$(MAKE) -C $(LOCAL) workspace agentconfig
	./scripts/render.sh "$(call out,agent_service_account)" "$(call out,agent_role_arn)" "$(AWS_REGION)" "$(call out,ecr_repository_url):$(IMAGE_TAG)" "$(MAX_CONCURRENCY)" "$(GIT_USER_NAME)" "$(GIT_USER_EMAIL)"
apply: render     ## apply Workspace, AgentConfigs, TaskSpawner (AWS overlay)
	$(KUBECTL) apply --server-side --force-conflicts -k overlays/aws
aws-check:        ## prove a pod with the agent ServiceAccount can invoke Bedrock
	CTX=$(CTX) NAMESPACE=$(NS) AWS_REGION=$(AWS_REGION) SERVICE_ACCOUNT="$(call out,agent_service_account)" ./scripts/aws-check.sh
status:           ## Tasks, spawners, nodes
	$(KUBECTL) -n $(NS) get workspaces,taskspawners,tasks
	$(KUBECTL) get nodes
up: kubeconfig cert-manager karpenter-resources install secrets image-push apply aws-check ## after `make tf-plan tf-apply`: everything else
