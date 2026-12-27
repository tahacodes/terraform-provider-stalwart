resource "stalwart_app_password" "mail_client" {
  account_id       = stalwart_user.alice.id
  description      = "Alice's mail client"
  rotation_version = 1
}
