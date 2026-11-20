# kelos-aws: Kelos on EKS (Karpenter + IRSA for Bedrock)

Infrastructure as code for running Kelos on AWS. It reuses the Kelos install and the generic manifests from
[`../kelos-local`](../kelos-local) and adds what changes on AWS.

> **Status: validated offline only. Nothing here has been applied to a real AWS account.**
> What was checked: `terraform validate` (Terraform 1.9, aws 5.100, helm 2.17, kubernetes 2.38; eks module 20.37.2,
> vpc module 5.21.0), `kubectl kustomize` of the overlay, and a server-side dry-run of the rendered overlay against the Kelos CRDs.
> What was NOT checked: `terraform plan/apply`, the Karpenter chart and NodePool on a live cluster, IRSA to Bedrock,
> ECR push, the `us.` inference profile policy, and costs. Expect to fix things on first apply.

## What it creates
| Piece | Where |
|---|---|
| VPC (3 AZ, private + public subnets, one NAT gateway), optional private `bedrock-runtime` VPC endpoint | `terraform/vpc.tf` |
| EKS cluster + small arm64 managed node group (Kelos controller, Karpenter, cert-manager) | `terraform/eks.tf` |
| Karpenter (IAM, interruption queue, Helm release) | `terraform/karpenter.tf` |
| IAM role for agent pods via IRSA, Bedrock invoke policy | `terraform/iam-bedrock.tf` |
| ECR repository for the .NET agent image | `terraform/ecr.tf` |
| Optional monthly budget alert | `terraform/budget.tf` |
| Karpenter NodePool/EC2NodeClass for agent capacity (Graviton, on-demand, CPU cap) | `karpenter/nodepool.yaml.tmpl` |
| Kustomize overlay: IRSA ServiceAccount, Bedrock env without AWS keys, ECR image, pod resources, concurrency | `overlays/aws/` |

## How Bedrock access works here
Agent pods run as a ServiceAccount annotated with an IAM role (IRSA). The AWS SDK inside Claude Code gets and renews
credentials on its own, so there is no Secret with AWS keys and no expiry to manage (unlike the local SSO flow).
The node `httpPutResponseHopLimit` is 1, so pods cannot reach the node's instance role.

The policy allows `bedrock:InvokeModel*` on inference profiles in this account and on `anthropic.*` foundation models in all
regions, because `us.`/`global.` profiles route across regions. Tighten it once it works.

## Prerequisites
- AWS CLI logged in to the account you will use (and permission to create VPC, EKS, IAM, ECR).
- Terraform >= 1.6 (or run it in a container and set `TF=...`), `kubectl`, `docker` with `buildx`, `helm` not required.
- Bedrock model access enabled for Claude in the chosen region.
- `../kelos-local/config.mk` (repo URL, git identity) and `../kelos-local/secrets/kelos.env` (`GITHUB_TOKEN`).
- Confirm you are allowed to create these resources in the account. It costs money (see below).

## Deploy
```bash
cd custom/kelos-aws
cp terraform/terraform.tfvars.example terraform/terraform.tfvars   # set region, endpoint CIDRs, budget
make tf-init tf-plan          # READ the plan
make tf-apply
make up                       # kubeconfig, cert-manager, Karpenter NodePool, Kelos install, secrets, image push, apply, aws-check
```
`make aws-check` runs a pod with the agent ServiceAccount and calls Bedrock: run it before triggering anything.
Then comment `/kelos go` on an issue in the target repo, as in the local guide. `make help` lists all targets.

## Rough cost (check current AWS pricing; these are estimates, not measurements)
Always on: EKS control plane about $73 a month, two small system nodes, one NAT gateway (about $32 a month plus data),
plus the VPC endpoint if enabled. Per Task: Karpenter nodes exist only while agents run, capped by `CPU_LIMIT`.
Bedrock usage is billed separately. Set `monthly_budget_usd` and `budget_email` for an alert.

## Teardown
Delete agent capacity first so Karpenter can remove its EC2 instances, then destroy:
```bash
kubectl --context kelos delete nodepool agents
make tf-destroy
```

## Known gaps (not built yet)
- **Terraform state is local.** Use an S3 backend with locking before sharing or relying on this.
- **GitHub token is a plain Kubernetes Secret** created by `make secrets`. Use External Secrets with Secrets Manager instead.
- **Console** is reachable only by `port-forward` (shared static token). Ingress with TLS and OIDC is not set up.
- **Polling, not webhooks.** The spawner polls GitHub; no public endpoint or ingress exists.
- **Public API endpoint.** Restrict `endpoint_public_access_cidrs` to your IP.
- **Arm64 only.** The NodePool and image build target Graviton; x86 would need a multi-arch image.
- **Unverified defaults:** `kubernetes_version = "1.34"` and `karpenter_chart_version = "1.3.3"`. Check them against current EKS and Karpenter releases.
- **No log or usage storage.** `make export` from `kelos-local` still works but writes locally; there is no CloudWatch/S3 export.
