terraform {
  required_providers {
    stalwart = {
      source  = "tahacodes/stalwart"
      version = "~> 0.2.4" # For Stalwart v0.16.17
    }
  }
}

provider "stalwart" {
  endpoint = "https://mail.example.com"
  username = "admin"
  password = var.stalwart_admin_password
}
