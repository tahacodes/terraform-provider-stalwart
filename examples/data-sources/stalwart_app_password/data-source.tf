data "stalwart_app_password" "mail_client" {
  account_id = stalwart_user.alice.id
  id         = stalwart_app_password.mail_client.credential_id
}
