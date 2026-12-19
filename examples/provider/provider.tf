terraform {
  required_version = ">= 1.9"

  required_providers {
    stalwart = {
      source  = "tahacodes/stalwart"
      version = "1.0.0"
    }
  }
}

provider "stalwart" {}
