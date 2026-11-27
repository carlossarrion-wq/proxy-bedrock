output "service_url" {
  description = "URL publica del proxy"
  value       = "https://bedrock-proxy.leancustomer.es"
}

output "alb_dns_name" {
  value = aws_lb.bedrock_proxy.dns_name
}

output "ecs_cluster_name" {
  value = aws_ecs_cluster.bedrock_proxy.name
}

output "ecs_service_name" {
  value = aws_ecs_service.bedrock_proxy.name
}

output "task_definition_arn" {
  description = "Task definition desplegada (para saber a cual volver)"
  value       = aws_ecs_task_definition.bedrock_proxy.arn
}

output "deployed_image" {
  value = "${aws_ecr_repository.bedrock_proxy.repository_url}:${var.ecr_image_tag}"
}

output "ecr_repository_url" {
  value = aws_ecr_repository.bedrock_proxy.repository_url
}

output "ecr_rollback_repository_url" {
  value = aws_ecr_repository.rollback.repository_url
}
