resource "stalwart_mta_route_relay" "upstream" {
  name = "upstream"
  host = "smtp.example.net"
  port = 587

  auth = {
    type     = "Basic"
    username = "relay@example.net"
    secret = {
      type          = "EnvironmentVariable"
      variable_name = "RELAY_PASSWORD"
    }
  }
}
