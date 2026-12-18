resource "stalwart_http" "this" {
  use_permissive_cors = true
  enable_hsts         = true
  client_ip_source    = "peer"
  redirect_root       = "/account"

  response_headers = {
    "X-Frame-Options" = "SAMEORIGIN"
  }
}
