resource "aws_ecs_cluster" "bedrock_proxy" {
  name = "${local.name_prefix}-cluster"

  setting {
    name  = "containerInsights"
    value = "enabled"
  }

  tags = merge(local.tags, { Name = "${local.name_prefix}-cluster" })

  lifecycle {
    prevent_destroy = true
  }
}

resource "aws_ecs_cluster_capacity_providers" "bedrock_proxy" {
  cluster_name       = aws_ecs_cluster.bedrock_proxy.name
  capacity_providers = ["FARGATE", "FARGATE_SPOT"]

  default_capacity_provider_strategy {
    capacity_provider = "FARGATE"
    weight            = 1
    base              = 1
  }
}

locals {
  container_env = [for k in sort(keys(var.app_env)) : { name = k, value = var.app_env[k] }]

  container_secrets = [
    { name = "DB_HOST", valueFrom = "${data.aws_secretsmanager_secret.db.arn}:host::" },
    { name = "DB_PORT", valueFrom = "${data.aws_secretsmanager_secret.db.arn}:port::" },
    { name = "DB_NAME", valueFrom = "${data.aws_secretsmanager_secret.db.arn}:dbname::" },
    { name = "DB_USER", valueFrom = "${data.aws_secretsmanager_secret.db.arn}:username::" },
    { name = "DB_PASSWORD", valueFrom = "${data.aws_secretsmanager_secret.db.arn}:password::" },
    { name = "JWT_SECRET_KEY", valueFrom = "${data.aws_secretsmanager_secret.jwt.arn}:jwt_secret_key::" },
    { name = "AWS_BEDROCK_ACCESS_KEY", valueFrom = "${data.aws_secretsmanager_secret.bedrock.arn}:access_key_id::" },
    { name = "AWS_BEDROCK_SECRET_KEY", valueFrom = "${data.aws_secretsmanager_secret.bedrock.arn}:secret_access_key::" },
  ]
}

resource "aws_ecs_task_definition" "bedrock_proxy" {
  family                   = var.project_name
  network_mode             = "awsvpc"
  requires_compatibilities = ["FARGATE"]
  cpu                      = var.ecs_task_cpu
  memory                   = var.ecs_task_memory
  execution_role_arn       = aws_iam_role.ecs_task_execution.arn
  task_role_arn            = aws_iam_role.ecs_task.arn

  # No desregistrar revisiones antiguas: permite volver a una task definition previa (rollback).
  skip_destroy = true

  container_definitions = jsonencode([{
    name      = var.project_name
    image     = "${aws_ecr_repository.bedrock_proxy.repository_url}:${var.ecr_image_tag}"
    essential = true

    portMappings = [{
      containerPort = var.app_port
      hostPort      = var.app_port
      protocol      = "tcp"
    }]

    environment = local.container_env
    secrets     = local.container_secrets

    logConfiguration = {
      logDriver = "awslogs"
      options = {
        "awslogs-group"         = aws_cloudwatch_log_group.bedrock_proxy.name
        "awslogs-region"        = var.aws_region
        "awslogs-stream-prefix" = "ecs"
      }
    }

    healthCheck = {
      command     = ["CMD-SHELL", "wget --no-verbose --tries=1 --spider http://localhost:${var.app_port}/health || exit 1"]
      interval    = 30
      timeout     = 5
      retries     = 3
      startPeriod = 60
    }
  }])
}

resource "aws_ecs_service" "bedrock_proxy" {
  name            = "${local.name_prefix}-service"
  cluster         = aws_ecs_cluster.bedrock_proxy.id
  task_definition = aws_ecs_task_definition.bedrock_proxy.arn
  desired_count   = var.ecs_desired_count
  launch_type     = "FARGATE"

  availability_zone_rebalancing      = "ENABLED"
  health_check_grace_period_seconds  = 60
  deployment_minimum_healthy_percent = 100
  deployment_maximum_percent         = 200

  # Si la nueva version no se estabiliza, ECS vuelve sola a la task definition anterior.
  deployment_circuit_breaker {
    enable   = true
    rollback = true
  }

  network_configuration {
    subnets          = var.private_subnet_ids
    security_groups  = [aws_security_group.ecs_tasks.id]
    assign_public_ip = true
  }

  load_balancer {
    target_group_arn = aws_lb_target_group.bedrock_proxy.arn
    container_name   = var.project_name
    container_port   = var.app_port
  }

  # `terraform apply` no termina hasta que el despliegue esta estable (o falla y revierte).
  wait_for_steady_state = true

  timeouts {
    update = var.deployment_timeout
  }

  depends_on = [aws_lb_listener.http, aws_lb_listener.https]

  lifecycle {
    prevent_destroy = true
  }
}
