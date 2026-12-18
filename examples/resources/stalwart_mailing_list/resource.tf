resource "stalwart_mailing_list" "announce" {
  name       = "announce"
  domain_id  = stalwart_domain.example.id
  recipients = ["alice@example.com"]
}
