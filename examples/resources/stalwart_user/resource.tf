# Terraform 1.11 or later
variable "alice_password" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "stalwart_user" "alice" {
  name        = "alice"
  description = "Alice Example"
  domain_id   = stalwart_domain.example.id

  credentials = [{
    type              = "Password"
    secret_wo         = var.alice_password
    secret_wo_version = 1
  }]
}
