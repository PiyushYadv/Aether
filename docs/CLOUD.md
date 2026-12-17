# Running Aether's apps on AWS EKS (S6, optional)

Everything in Aether runs free on a laptop with Kind. This step adds Terraform for the same
setup on AWS: **it costs money while it exists**, so it is never applied without the owner's
explicit decision. As of 2026-12-17 it has **not been applied**: no AWS resources exist.

What has been checked without an AWS account: `terraform fmt`, `terraform validate`, `tflint`
(with the AWS rules), and `terraform test`, which plans the whole setup against a mocked AWS
provider (no credentials, no API calls). A real `terraform plan` needs AWS credentials and has
not been run.

## What Terraform creates

[`infrastructure/terraform/aws/`](../infrastructure/terraform/aws/)

| Resource | Why |
|---|---|
| VPC `10.20.0.0/16` in two availability zones: 2 public + 2 private subnets | Nodes stay private; EKS needs subnets in two zones |
| One NAT gateway (and its public IP) | Lets private nodes pull images from ghcr.io and Argo CD reach GitHub. One, not one per zone, to halve the cost |
| EKS control plane, Kubernetes 1.37 | Standard support until December 2027 (after that EKS charges 6×) |
| API endpoint: public, but only from `api_allowed_cidrs` (your IP); private inside the VPC | kubectl and Aether on your laptop can reach it; nobody else can |
| Managed node group: 2 × t3.medium, 20 GiB encrypted gp3 disks, in private subnets | Room for Argo CD, Prometheus and apps (a t3.medium fits 17 pods) |
| KMS key | Encrypts Kubernetes Secrets in etcd with a key you own |
| CloudWatch log group: audit log only, kept 7 days | Who did what in the cluster, without paying for the noisy API logs |
| EKS add-ons: vpc-cni, kube-proxy, coredns, pod identity agent | Pod networking and DNS, kept up to date by EKS |
| Access entry for whoever applies | That identity is cluster admin; Aether still gets its own read-only ServiceAccount |
| AWS budget with email alerts (50 % and 100 % actual, 100 % forecast) | Early warning. It does **not** stop anything |

Community modules (`terraform-aws-modules/vpc` 6.9, `eks` 21.30) do the wiring; versions are
pinned in `versions.tf` and `.terraform.lock.hcl`.

## Cost estimate (us-east-1, on-demand, 730 hours a month)

Prices looked up on 2026-12-17 (sources below); check the
[AWS Pricing Calculator](https://calculator.aws/) before applying, since prices change.

| Item | Price | Per month |
|---|---|---|
| EKS control plane (standard support) | $0.10 / hour | $73.00 |
| 2 × t3.medium nodes | $0.0416 / hour each | $60.74 |
| NAT gateway | $0.045 / hour + $0.045 / GB processed | $32.85 + data |
| Public IPv4 address of the NAT gateway | $0.005 / hour | $3.65 |
| 2 × 20 GiB gp3 disks | $0.08 / GB-month | $3.20 |
| KMS key | about $1 / month + requests | ~$1.00 |
| CloudWatch audit logs | $0.50 / GB ingested | not measured; small for a demo |
| AWS budget | first two budgets free | $0 |
| **Total** | **about $0.24 / hour** | **about $175 + data transfer** |

Not covered by the AWS free tier. A 3-hour demo costs roughly $0.75 plus data. Creating and
destroying the cluster takes ~15 minutes each, which is billed too.

Ways to spend less: `node_count = 1` (saves ~$30/month, but a t3.medium holds only 17 pods),
and destroy it when you're not demoing. Don't create `LoadBalancer` Services: each adds a load
balancer (~$16+/month) and blocks `terraform destroy` until deleted. Use `kubectl port-forward`.

Sources: [EKS pricing](https://aws.amazon.com/eks/pricing/),
[EKS version calendar](https://docs.aws.amazon.com/eks/latest/userguide/kubernetes-versions.html),
[VPC pricing (NAT gateway, public IPv4)](https://aws.amazon.com/vpc/pricing/),
[EC2 on-demand pricing](https://aws.amazon.com/ec2/pricing/on-demand/),
[EBS gp3](https://aws.amazon.com/ebs/general-purpose/),
[CloudWatch pricing](https://aws.amazon.com/cloudwatch/pricing/),
[KMS concepts (key fee)](https://docs.aws.amazon.com/kms/latest/developerguide/concepts.html).

## Checks that need no AWS account

```bash
make tf-check   # fmt, validate, tflint, and terraform test (mocked plan), all in Docker
```

## Applying it (costs money; only if you decide to)

Needs an AWS account, credentials for an IAM identity allowed to create these resources, and
the `aws` CLI for kubeconfig.

```bash
cp infrastructure/terraform/aws/terraform.tfvars.example infrastructure/terraform/aws/terraform.tfvars
# edit it: your IP as x.x.x.x/32 and an email for budget alerts
scripts/terraform.sh init
scripts/terraform.sh plan -out=aether.tfplan   # read what it will create
scripts/terraform.sh apply aether.tfplan       # ~15 minutes; billing starts here
aws eks update-kubeconfig --region us-east-1 --name aether --alias aether-eks
KUBE_CONTEXT=aether-eks ./scripts/cluster-up.sh     # Argo CD + Aether's read-only identity
KUBE_CONTEXT=aether-eks ./scripts/monitoring-up.sh  # optional: Prometheus and Grafana
```

Then set `K8S_API_URL` in `.env` to the `cluster_endpoint` output and restart the API. The
same GitOps repo and Argo CD setup as on Kind deploy the apps; nothing in Aether changes.

## Tearing it down

```bash
scripts/terraform.sh destroy   # ~10–15 minutes
```

Afterwards, check the AWS console (EC2, VPC, EKS, Load Balancers) in the region for anything
left, and keep the budget alert email in mind for the rest of the month. If destroy gets stuck
on the VPC, a load balancer created from inside Kubernetes is usually the cause: delete that
Service and run destroy again.

The state file `terraform.tfstate` stays on your machine (git-ignored); it is how Terraform
knows what to destroy, so don't delete it while resources exist.
