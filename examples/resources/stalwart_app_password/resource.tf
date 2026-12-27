variable "alice_public_key" {
  description = "Alice's ASCII-armored OpenPGP public key"
  type        = string
  nullable    = false
}

resource "stalwart_app_password" "mail_client" {
  account_id       = stalwart_user.alice.id
  description      = "Alice's mail client"
  rotation_version = 1
  pgp_key          = var.alice_public_key
}

output "encrypted_mail_password" {
  value = stalwart_app_password.mail_client.encrypted_secret
}
