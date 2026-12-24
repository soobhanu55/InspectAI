output "cluster" { value = aws_eks_cluster.this.name }
output "region" { value = var.region }
output "app_repository" { value = aws_ecr_repository.this["app"].repository_url }
output "bridge_repository" { value = aws_ecr_repository.this["bridge"].repository_url }
