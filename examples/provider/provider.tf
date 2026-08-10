terraform {
  required_version = ">= 1.14.0"

  required_providers {
    linkedin = {
      source  = "StevenBuglione/linkedin"
      version = "~> 0.1"
    }
  }
}

provider "linkedin" {
  # Prefer environment variables:
  # LINKEDIN_ACCESS_TOKEN
  # LINKEDIN_MCP_ENDPOINT=http://127.0.0.1:8080/mcp
  api_version = "202607"
}

