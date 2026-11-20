variable "region" {
  type    = string
  default = "us-east-1"
}
variable "cluster_name" {
  type    = string
  default = "kelos"
}
variable "kubernetes_version" {
  description = "EKS version. Check current standard-support versions (older ones incur extended-support fees)."
  type        = string
  default     = "1.34"
}
variable "vpc_cidr" {
  type    = string
  default = "10.42.0.0/16"
}
variable "endpoint_public_access_cidrs" {
  description = "Who may reach the public Kubernetes API endpoint. Restrict this to your IP (x.x.x.x/32)."
  type        = list(string)
  default     = ["0.0.0.0/0"]
}
variable "system_node_instance_types" {
  description = "Small always-on managed node group for Kelos controller, Karpenter, cert-manager (arm64)."
  type        = list(string)
  default     = ["t4g.large"]
}
variable "karpenter_chart_version" {
  description = "Karpenter Helm chart version (v1 API). Verify against the Karpenter release notes."
  type        = string
  default     = "1.3.3"
}
variable "agent_namespace" {
  type    = string
  default = "default"
}
variable "agent_service_account" {
  type    = string
  default = "bedrock-agent"
}
variable "enable_bedrock_vpc_endpoint" {
  description = "Private bedrock-runtime endpoint: keeps Bedrock traffic off the NAT gateway."
  type        = bool
  default     = true
}
variable "monthly_budget_usd" {
  description = "Budget alert threshold; 0 disables."
  type        = number
  default     = 0
}
variable "budget_email" {
  type    = string
  default = ""
}
variable "tags" {
  type    = map(string)
  default = { project = "kelos" }
}
