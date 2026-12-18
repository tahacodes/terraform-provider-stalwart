# Settings > Spam Filter > Lists > Spam Traps
# Use an address that already accepts mail on your server.
resource "stalwart_memory_lookup_key" "spam_trap" {
  namespace = "spam-traps"
  key       = "trap@example.com"
}

# Trusted Domains and Blocked Domains take domain names.
resource "stalwart_memory_lookup_key" "trusted_domain" {
  namespace = "trusted-domains"
  key       = "example.org"
}

resource "stalwart_memory_lookup_key" "blocked_domain" {
  namespace = "blocked-domains"
  key       = "unwanted.example.net"
}
