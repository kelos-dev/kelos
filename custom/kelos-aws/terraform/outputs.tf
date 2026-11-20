output "cluster_name" { value = module.eks.cluster_name }
output "region" { value = var.region }
output "ecr_repository_url" { value = aws_ecr_repository.agent.repository_url }
output "agent_role_arn" { value = aws_iam_role.agent.arn }
output "karpenter_node_role_name" { value = module.karpenter.node_iam_role_name }
output "agent_service_account" { value = var.agent_service_account }
output "kubeconfig_command" {
  value = "aws eks update-kubeconfig --name ${module.eks.cluster_name} --region ${var.region} --alias ${module.eks.cluster_name}"
}
