# A small EKS setup for Aether: one VPC across two availability zones, an EKS control plane
# and one managed node group in private subnets. Argo CD, Aether's read-only identity and
# Prometheus are installed afterwards with the same scripts as for Kind (see docs/CLOUD.md).

data "aws_availability_zones" "available" {
  state = "available"
}

locals {
  azs = slice(data.aws_availability_zones.available.names, 0, 2)
}

# Network: public subnets hold the NAT gateway (and later load balancers); nodes live in
# private subnets and reach the internet (image pulls from ghcr.io, GitHub for Argo CD)
# through one NAT gateway. One instead of one per zone: cheaper, but a zone outage cuts
# the nodes' internet access, which is acceptable for a demo.
module "vpc" {
  source  = "terraform-aws-modules/vpc/aws"
  version = "~> 6.9"

  name = var.name
  cidr = "10.20.0.0/16"
  azs  = local.azs

  public_subnets  = ["10.20.0.0/24", "10.20.1.0/24"]
  private_subnets = ["10.20.10.0/24", "10.20.11.0/24"]

  enable_nat_gateway = true
  single_nat_gateway = true

  # Tags that tell EKS where it may create load balancers.
  public_subnet_tags  = { "kubernetes.io/role/elb" = 1 }
  private_subnet_tags = { "kubernetes.io/role/internal-elb" = 1 }
}

module "eks" {
  source  = "terraform-aws-modules/eks/aws"
  version = "~> 21.30"

  name               = var.name
  kubernetes_version = var.kubernetes_version

  vpc_id     = module.vpc.vpc_id
  subnet_ids = module.vpc.private_subnets

  # The API is public (so kubectl and Aether on your laptop reach it) but only from the
  # addresses in api_allowed_cidrs. Nodes talk to it privately inside the VPC.
  endpoint_public_access       = true
  endpoint_public_access_cidrs = var.api_allowed_cidrs
  endpoint_private_access      = true

  # Kubernetes Secrets are encrypted with a KMS key the module creates (about $1 a month).
  # Control-plane logs: only the audit log (who did what), kept 7 days, to keep CloudWatch cheap.
  enabled_log_types                      = ["audit"]
  cloudwatch_log_group_retention_in_days = 7
  kms_key_deletion_window_in_days        = 7

  # Whoever runs terraform apply becomes cluster admin (an EKS access entry, not aws-auth).
  enable_cluster_creator_admin_permissions = true

  # Networking, DNS and kube-proxy, managed by EKS. vpc-cni must exist before the nodes start.
  addons = {
    vpc-cni                = { before_compute = true }
    kube-proxy             = {}
    coredns                = {}
    eks-pod-identity-agent = { before_compute = true }
  }

  eks_managed_node_groups = {
    default = {
      instance_types = [var.node_instance_type]
      ami_type       = "AL2023_x86_64_STANDARD"
      min_size       = 1
      max_size       = 3
      desired_size   = var.node_count

      # The module's launch template ignores disk_size, so set the root disk here.
      block_device_mappings = {
        root = {
          device_name = "/dev/xvda"
          ebs = {
            volume_size           = 20 # GiB
            volume_type           = "gp3"
            encrypted             = true
            delete_on_termination = true
          }
        }
      }
    }
  }
}
