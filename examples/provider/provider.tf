# For Stalwart 1.x. Use provider ~> 0.2.5 with Stalwart 0.16.x.
terraform {
  required_providers {
    stalwart = {
      source  = "tahacodes/stalwart"
      version = "~> 1.0"
    }
  }
}

provider "stalwart" {
  endpoint = "https://mail.example.com"
  username = "admin"
  password = var.stalwart_admin_password
}
