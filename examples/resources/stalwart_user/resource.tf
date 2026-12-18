resource "stalwart_user" "alice" {
  name        = "alice"
  description = "Alice Example"
  domain_id   = stalwart_domain.example.id
}
