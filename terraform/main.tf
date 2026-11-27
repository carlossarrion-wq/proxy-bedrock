locals {
  name_prefix = "${var.project_name}-${var.env_short}"
  tags        = var.tags
}

data "aws_caller_identity" "current" {}

# Solo metadatos del secreto (ARN). Nunca se leen los valores (no hay aws_secretsmanager_secret_version).
data "aws_secretsmanager_secret" "db" {
  name = var.secret_name_db
}

data "aws_secretsmanager_secret" "jwt" {
  name = var.secret_name_jwt
}

data "aws_secretsmanager_secret" "bedrock" {
  name = var.secret_name_bedrock_credentials
}

# ============================================
# ECR
# ============================================

resource "aws_ecr_repository" "bedrock_proxy" {
  name                 = var.ecr_repository_name
  image_tag_mutability = "MUTABLE"

  image_scanning_configuration {
    scan_on_push = true
  }

  encryption_configuration {
    encryption_type = "AES256"
  }

  tags = merge(local.tags, { Name = "${var.project_name}-ecr" })

  lifecycle {
    prevent_destroy = true
  }
}

resource "aws_ecr_lifecycle_policy" "bedrock_proxy" {
  repository = aws_ecr_repository.bedrock_proxy.name

  policy = jsonencode({
    rules = [{
      rulePriority = 1
      description  = "Keep last 10 images"
      selection = {
        tagStatus   = "any"
        countType   = "imageCountMoreThan"
        countNumber = 10
      }
      action = { type = "expire" }
    }]
  })
}

# Repo inmutable para guardar las imagenes de rollback (sin lifecycle: no se borran solas).
resource "aws_ecr_repository" "rollback" {
  name                 = "${var.ecr_repository_name}-rollback"
  image_tag_mutability = "IMMUTABLE"

  image_scanning_configuration {
    scan_on_push = true
  }

  lifecycle {
    prevent_destroy = true
  }
}

resource "aws_cloudwatch_log_group" "bedrock_proxy" {
  name              = "/ecs/${var.project_name}/${var.env_short}"
  retention_in_days = var.log_retention_days

  tags = merge(local.tags, { Name = "${local.name_prefix}-logs" })
}
