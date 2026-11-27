terraform {
  required_version = ">= 1.6"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 5.0"
    }
  }

  # Estado local (ignorado por git). Recomendado migrar a un backend S3 con
  # `use_lockfile = true` cuando exista el bucket de estado.
}

provider "aws" {
  region = var.aws_region
  # El perfil se elige con AWS_PROFILE; no se fija aqui.
}
