terraform {
  required_version = ">= 1.14.0"

  required_providers {
    linkedin = {
      source  = "StevenBuglione/linkedin"
      version = "0.1.0"
    }
  }
}

variable "api_base_url" {
  type    = string
  default = "http://127.0.0.1:1"
}

variable "commentary" {
  type    = string
  default = "Schema validation only; this configuration is never applied to LinkedIn."
}

provider "linkedin" {
  access_token = "validation-only-token"
  api_base_url = var.api_base_url
  api_version  = "202607"
  mcp_endpoint = "http://127.0.0.1:1/mcp"
}

resource "linkedin_post" "smoke" {
  author     = "urn:li:person:validation"
  commentary = var.commentary
}

action "linkedin_send_message" "smoke" {
  config {
    username = "validation"
    message  = "Schema validation only; this action is never invoked."
  }
}

action "linkedin_connect_with_person" "smoke" {
  config {
    username = "validation"
  }
}
