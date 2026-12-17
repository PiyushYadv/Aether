variable "region" {
  description = "AWS region. The cost estimate in docs/CLOUD.md uses us-east-1 prices."
  type        = string
  default     = "us-east-1"
}

variable "name" {
  description = "Name of the cluster and prefix of every resource."
  type        = string
  default     = "aether"

  validation {
    condition     = can(regex("^[a-z][a-z0-9-]{1,30}$", var.name))
    error_message = "Use lowercase letters, digits and dashes (2–31 characters)."
  }
}

variable "kubernetes_version" {
  description = "EKS Kubernetes version. 1.37 is in standard support until December 2027; after that EKS charges 6x for the control plane."
  type        = string
  default     = "1.37"
}

variable "api_allowed_cidrs" {
  description = "Who may reach the Kubernetes API: your public IP as x.x.x.x/32. Required, so the API is never open to the whole internet."
  type        = list(string)

  validation {
    condition     = length(var.api_allowed_cidrs) > 0 && alltrue([for c in var.api_allowed_cidrs : can(cidrhost(c, 0)) && c != "0.0.0.0/0"])
    error_message = "Give at least one CIDR such as 203.0.113.7/32; 0.0.0.0/0 is not allowed."
  }
}

variable "node_instance_type" {
  description = "EC2 type of the worker nodes."
  type        = string
  default     = "t3.medium" # 2 vCPU, 4 GiB
}

variable "node_count" {
  description = "Number of worker nodes. 2 leaves room for Argo CD, Prometheus and the apps (a t3.medium fits 17 pods)."
  type        = number
  default     = 2

  validation {
    condition     = var.node_count >= 1 && var.node_count <= 3
    error_message = "Between 1 and 3 nodes."
  }
}

variable "budget_usd" {
  description = "Monthly AWS budget in USD. AWS emails budget_email at 50% and 100% of it (actual), and at 100% forecast."
  type        = number
  default     = 30
}

variable "budget_email" {
  description = "Where AWS sends budget alerts."
  type        = string

  validation {
    condition     = can(regex("^[^@\\s]+@[^@\\s]+\\.[^@\\s]+$", var.budget_email))
    error_message = "Give an email address."
  }
}
