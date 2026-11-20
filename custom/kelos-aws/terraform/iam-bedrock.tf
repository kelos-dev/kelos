data "aws_caller_identity" "current" {}

# Role the Kelos agent pods assume through their ServiceAccount (IRSA).
locals {
  oidc_host = replace(module.eks.cluster_oidc_issuer_url, "https://", "")
}

resource "aws_iam_policy" "bedrock_invoke" {
  name        = "${var.cluster_name}-bedrock-invoke"
  description = "Invoke Anthropic models on Bedrock for Kelos agents"
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Sid    = "InvokeAnthropic"
        Effect = "Allow"
        Action = ["bedrock:InvokeModel", "bedrock:InvokeModelWithResponseStream"]
        Resource = [
          # us./global. inference profiles route across regions: allow the profile in this account
          "arn:aws:bedrock:*:${data.aws_caller_identity.current.account_id}:inference-profile/*",
          # ...and the underlying foundation models in every region the profile can route to
          "arn:aws:bedrock:*::foundation-model/anthropic.*",
        ]
      },
      {
        Sid      = "ListProfiles"
        Effect   = "Allow"
        Action   = ["bedrock:ListInferenceProfiles", "bedrock:GetInferenceProfile"]
        Resource = "*"
      },
    ]
  })
}

resource "aws_iam_role" "agent" {
  name = "${var.cluster_name}-agent-bedrock"
  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Principal = { Federated = module.eks.oidc_provider_arn }
      Action    = "sts:AssumeRoleWithWebIdentity"
      Condition = {
        StringEquals = {
          "${local.oidc_host}:aud" = "sts.amazonaws.com"
          "${local.oidc_host}:sub" = "system:serviceaccount:${var.agent_namespace}:${var.agent_service_account}"
        }
      }
    }]
  })
}

resource "aws_iam_role_policy_attachment" "agent_bedrock" {
  role       = aws_iam_role.agent.name
  policy_arn = aws_iam_policy.bedrock_invoke.arn
}
