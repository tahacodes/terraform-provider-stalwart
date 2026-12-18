resource "stalwart_group" "admins" {
  name        = "admins"
  description = "Platform administrators"
  domain_id   = stalwart_domain.example.id
}
