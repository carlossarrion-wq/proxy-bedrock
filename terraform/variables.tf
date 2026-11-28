# Los valores por defecto reflejan el entorno desplegado (no hay secretos aqui:
# los secretos se leen de Secrets Manager por ARN en tiempo de ejecucion de ECS).

variable "project_name" {
  type    = string
  default = "bedrock-proxy"
}

variable "env_short" {
  type    = string
  default = "dev"
}

variable "aws_region" {
  type    = string
  default = "eu-west-1"
}

# ---------------- Red ----------------

variable "vpc_id" {
  type    = string
  default = "vpc-0a4db1b2120242bde"
}

variable "public_subnet_ids" {
  description = "Subnets del ALB"
  type        = list(string)
  default     = ["subnet-05946ee429978245f", "subnet-0288d36d89132c167", "subnet-0d83adca5a7a2b80d"]
}

variable "private_subnet_ids" {
  description = "Subnets de las tareas ECS (hoy son las mismas subnets con IP publica)"
  type        = list(string)
  default     = ["subnet-05946ee429978245f", "subnet-0288d36d89132c167", "subnet-0d83adca5a7a2b80d"]
}

variable "app_port" {
  type    = number
  default = 8080
}

# ---------------- ALB / TLS ----------------

variable "alb_certificate_arn" {
  description = "Certificado ACM del listener HTTPS"
  type        = string
  default     = "arn:aws:acm:eu-west-1:701055077130:certificate/80bd0859-75a3-4347-933b-41a702cbcfdf"
}

variable "alb_ssl_policy" {
  description = "Politica TLS actual. ELBSecurityPolicy-2016-08 permite TLS 1.0/1.1: valorar subirla."
  type        = string
  default     = "ELBSecurityPolicy-2016-08"
}

# ---------------- ECS ----------------

variable "ecs_task_cpu" {
  type    = string
  default = "512"
}

variable "ecs_task_memory" {
  type    = string
  default = "1024"
}

variable "ecs_desired_count" {
  type    = number
  default = 3
}

variable "ecr_repository_name" {
  type    = string
  default = "bedrock-proxy"
}

variable "ecr_image_tag" {
  description = "Tag de la imagen a desplegar. Usar el SHA de git, nunca 'latest'."
  type        = string
  default     = "67f4852"
}

variable "deployment_timeout" {
  description = "Tiempo maximo que terraform espera a que el servicio se estabilice"
  type        = string
  default     = "15m"
}

# ---------------- Secretos (solo nombres; los valores no pasan por Terraform) ----------------

variable "secret_name_db" {
  type    = string
  default = "identity-mgmt-dev-db-admin"
}

variable "secret_name_jwt" {
  type    = string
  default = "identity-mgmt-dev-key-access"
}

variable "secret_name_bedrock_credentials" {
  type    = string
  default = "bedrock-proxy-pro-api-access"
}

# ---------------- Configuracion de la aplicacion ----------------

variable "app_env" {
  description = "Variables de entorno no sensibles del contenedor"
  type        = map(string)
  default = {
    AWS_BEDROCK_ANTHROPIC_DEFAULT_VERSION = "bedrock-2023-05-31"
    AWS_BEDROCK_ANTHROPIC_DEFAULT_MODEL   = "eu.anthropic.claude-sonnet-4-5-20250929-v1:0"
    AWS_BEDROCK_MAX_TOKENS                = "8192"
    AWS_BEDROCK_DEBUG                     = "false"
    AWS_BEDROCK_FORCE_PROMPT_CACHING      = "true"
    AWS_BEDROCK_REGION                    = "eu-west-1"
    DB_MIN_CONNS                          = "5"
    DB_MAX_CONNS                          = "25"
    DB_SSLMODE                            = "require"
    JWT_ISSUER                            = "bedrock-proxy"
    JWT_AUDIENCE                          = "bedrock-api"
    LAMBDA_API_URL                        = "https://flzqvv3jt4.execute-api.eu-west-1.amazonaws.com/dev/regenerate-token"
    LOG_LEVEL                             = "info"
    METRICS_BATCH_SIZE                    = "50"
    METRICS_FLUSH_INTERVAL                = "5"
    PORT                                  = "8080"
    TOOL_CALL_MODE                        = "native"
    MODEL_OVERRIDE                        = "eu.anthropic.claude-sonnet-4-6"
    MODEL_OVERRIDE_APPLIES_TO             = "sonnet"
    XML_BUFFER_MAX_SIZE                   = "250"
  }
}

variable "log_retention_days" {
  type    = number
  default = 7
}

# ---------------- Autoscaling (hoy NO existe en produccion) ----------------

variable "enable_autoscaling" {
  description = "Crea el autoscaling del servicio. Desactivado: no existe hoy en produccion."
  type        = bool
  default     = false
}

variable "ecs_min_capacity" {
  type    = number
  default = 3
}

variable "ecs_max_capacity" {
  type    = number
  default = 10
}

variable "cpu_target_value" {
  type    = number
  default = 70
}

variable "memory_target_value" {
  type    = number
  default = 80
}

variable "tags" {
  type = map(string)
  default = {
    Project     = "bedrock-proxy"
    Environment = "development"
    Owner       = "jose.fernandez@viewnext.com"
    ManagedBy   = "terraform"
  }
}
