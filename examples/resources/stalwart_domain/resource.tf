resource "stalwart_domain" "example" {
  name        = "example.com"
  description = "Primary mail domain"
  enable      = true

  dkim_management = {
    type = "Automatic"
  }

  certificate_management = {
    type = "Manual"
  }
}
