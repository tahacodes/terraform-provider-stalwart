terraform {
  required_version = ">= 1.9"

  required_providers {
    stalwart = {
      source  = "tahacodes/stalwart"
      version = "0.2.5"
    }
  }
}

provider "stalwart" {}
