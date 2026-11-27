# Adopcion de los recursos que YA existen en AWS (bloques `import`, terraform >= 1.5).
# Se pueden borrar una vez aplicados con exito; no tienen efecto si el recurso ya esta en el estado.

locals {
  alb_arn = "arn:aws:elasticloadbalancing:eu-west-1:701055077130:loadbalancer/app/bedrock-proxy-dev-alb/0a500518f6a64d74"
  tg_arn  = "arn:aws:elasticloadbalancing:eu-west-1:701055077130:targetgroup/bedrock-proxy-dev-tg/26652214f87194d7"
}

import {
  to = aws_ecr_repository.bedrock_proxy
  id = "bedrock-proxy"
}
import {
  to = aws_ecr_lifecycle_policy.bedrock_proxy
  id = "bedrock-proxy"
}
import {
  to = aws_ecr_repository.rollback
  id = "bedrock-proxy-rollback"
}
import {
  to = aws_security_group.alb
  id = "sg-0500646b3bb268ead"
}
import {
  to = aws_security_group.ecs_tasks
  id = "sg-0019ccc4ddfd71da5"
}
import {
  to = aws_lb.bedrock_proxy
  id = "arn:aws:elasticloadbalancing:eu-west-1:701055077130:loadbalancer/app/bedrock-proxy-dev-alb/0a500518f6a64d74"
}
import {
  to = aws_lb_target_group.bedrock_proxy
  id = "arn:aws:elasticloadbalancing:eu-west-1:701055077130:targetgroup/bedrock-proxy-dev-tg/26652214f87194d7"
}
import {
  to = aws_lb_listener.http
  id = "arn:aws:elasticloadbalancing:eu-west-1:701055077130:listener/app/bedrock-proxy-dev-alb/0a500518f6a64d74/2ae4eb4d57b2ca50"
}
import {
  to = aws_lb_listener.https
  id = "arn:aws:elasticloadbalancing:eu-west-1:701055077130:listener/app/bedrock-proxy-dev-alb/0a500518f6a64d74/6aef240e69673759"
}
import {
  to = aws_cloudwatch_log_group.bedrock_proxy
  id = "/ecs/bedrock-proxy/dev"
}
import {
  to = aws_iam_role.ecs_task_execution
  id = "bedrock-proxy-dev-ecs-execution-role"
}
import {
  to = aws_iam_role_policy_attachment.ecs_task_execution
  id = "bedrock-proxy-dev-ecs-execution-role/arn:aws:iam::aws:policy/service-role/AmazonECSTaskExecutionRolePolicy"
}
import {
  to = aws_iam_role_policy.ecs_task_execution_secrets
  id = "bedrock-proxy-dev-ecs-execution-role:bedrock-proxy-dev-ecs-secrets-policy"
}
import {
  to = aws_iam_role.ecs_task
  id = "bedrock-proxy-dev-ecs-task-role"
}
import {
  to = aws_iam_role_policy.ecs_task_bedrock
  id = "bedrock-proxy-dev-ecs-task-role:bedrock-proxy-dev-ecs-bedrock-policy"
}
import {
  to = aws_ecs_cluster.bedrock_proxy
  id = "bedrock-proxy-dev-cluster"
}
import {
  to = aws_ecs_cluster_capacity_providers.bedrock_proxy
  id = "bedrock-proxy-dev-cluster"
}
import {
  to = aws_ecs_task_definition.bedrock_proxy
  id = "arn:aws:ecs:eu-west-1:701055077130:task-definition/bedrock-proxy:19"
}
import {
  to = aws_ecs_service.bedrock_proxy
  id = "bedrock-proxy-dev-cluster/bedrock-proxy-dev-service"
}
import {
  to = aws_cloudwatch_metric_alarm.ecs_cpu_high
  id = "bedrock-proxy-dev-cpu-high"
}
import {
  to = aws_cloudwatch_metric_alarm.ecs_memory_high
  id = "bedrock-proxy-dev-memory-high"
}
import {
  to = aws_cloudwatch_metric_alarm.alb_target_response_time
  id = "bedrock-proxy-dev-response-time-high"
}
import {
  to = aws_cloudwatch_metric_alarm.alb_unhealthy_hosts
  id = "bedrock-proxy-dev-unhealthy-hosts"
}
