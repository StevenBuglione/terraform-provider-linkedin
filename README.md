# Terraform Provider for LinkedIn

An experimental Terraform provider for the parts of LinkedIn that can be automated responsibly:

- manage text posts through LinkedIn's supported Posts API
- read the authenticated member identity through OpenID Connect
- read profiles, companies, jobs, searches, feeds, and conversations through a separately running [LinkedIn MCP server](https://github.com/stickerdaniel/linkedin-mcp-server)
- reconcile an explicitly managed subset of your own profile through the signed-in browser forms exposed by the [profile-management fork](https://github.com/StevenBuglione/linkedin-mcp-server)
- invoke explicit Terraform actions for connection requests and messages

> [!IMPORTANT]
> This is an independent community project. It is not affiliated with, authorized by, endorsed by, or sponsored by LinkedIn Corporation or Microsoft. LinkedIn is a registered trademark of LinkedIn Corporation and is used descriptively.

## Honest capability boundary

LinkedIn does **not** provide a supported public API for editing a member's profile, work history, skills, or education. Profile management uses a logged-in browser and the same edit forms a member uses. It is explicitly described as browser-backed reconciliation rather than official API CRUD:

| Surface | Provider feature | Access path |
|---|---|---|
| Member identity | `data.linkedin_me` | Supported `/v2/userinfo` API |
| Text posts | `linkedin_post` | Supported `/rest/posts` API |
| Own/visible profile | `data.linkedin_profile` | Browser-backed MCP |
| Own profile configuration | `linkedin_profile_configuration` | Browser-backed MCP edit forms |
| Other read-only MCP tools | `data.linkedin_mcp_data` | Browser-backed MCP, allowlisted |
| Send message | `linkedin_send_message` action | Browser-backed MCP |
| Connect with a person | `linkedin_connect_with_person` action | Browser-backed MCP |

Browser automation is brittle and may be subject to LinkedIn's terms, account controls, rate limits, and UI changes. Review those constraints before enabling the MCP path. Keep its HTTP endpoint on loopback unless you put authenticated TLS infrastructure in front of it.

## Requirements

- Go 1.26.5 or newer to build the provider
- Terraform 1.14 or newer for provider-defined actions
- A LinkedIn developer application and member access token for `linkedin_me` and `linkedin_post`
- `uv` and the LinkedIn MCP server only for browser-backed features

## Official API authentication

1. Create an application in the [LinkedIn Developer Portal](https://www.linkedin.com/developers/apps).
2. Add **Sign In with LinkedIn using OpenID Connect** for `openid`, `profile`, and optionally `email`.
3. Add **Share on LinkedIn** for `w_member_social` if it is available to the application.
4. Complete LinkedIn's 3-legged OAuth flow or use the developer portal token generator.
5. Export the token instead of putting it in Terraform configuration:

```powershell
$env:LINKEDIN_ACCESS_TOKEN = "your-member-access-token"
```

LinkedIn access tokens are normally short-lived. Programmatic refresh tokens are limited to approved partners, so this provider deliberately does not store OAuth client secrets or tokens in Terraform state.

## MCP authentication and startup

The MCP server keeps its own persistent browser profile. Login once in a visible browser, then start its Streamable HTTP transport on loopback:

```powershell
uvx --from git+https://github.com/StevenBuglione/linkedin-mcp-server mcp-server-linkedin --login
uvx --from git+https://github.com/StevenBuglione/linkedin-mcp-server mcp-server-linkedin --transport streamable-http --host 127.0.0.1 --port 8080 --path /mcp
$env:LINKEDIN_MCP_ENDPOINT = "http://127.0.0.1:8080/mcp"
```

The Terraform provider is an MCP client; it does not copy browser cookies into Terraform configuration or state.

## Example

```hcl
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
  # Prefer LINKEDIN_ACCESS_TOKEN and LINKEDIN_MCP_ENDPOINT.
  api_version = "202607"
}

data "linkedin_me" "current" {}

data "linkedin_profile" "current" {
  sections = ["experience", "skills", "education"]
}

resource "linkedin_profile_configuration" "current" {
  profile_json = jsonencode({
    schema_version = 1
    headline       = "Software Engineer | Developer Infrastructure"
    about          = "I build developer infrastructure and platform systems."
    notify_network = false
  })
}

resource "linkedin_post" "announcement" {
  commentary = "Shipping a Terraform provider for LinkedIn."
  visibility = "PUBLIC"
}
```

For a message, use an action so Terraform does not pretend the side effect has a reversible lifecycle:

```hcl
action "linkedin_send_message" "hello" {
  config {
    username = "example-person"
    message  = "Hello from an explicitly invoked Terraform action."
  }
}
```

Preview and invoke it explicitly:

```powershell
terraform plan -invoke=action.linkedin_send_message.hello
terraform apply -invoke=action.linkedin_send_message.hello
```

## MCP read escape hatch

`linkedin_mcp_data` can call only tools classified as read-only by the upstream server. Write tools are blocked during data-source evaluation.

```hcl
data "linkedin_mcp_data" "remote_jobs" {
  tool = "search_jobs"
  arguments_json = jsonencode({
    keywords = "terraform provider engineer"
    location = "Remote"
  })
}
```

Current allowlist:

- `get_person_profile`, `get_my_profile`, `get_sidebar_profiles`
- `get_inbox`, `get_conversation`, `search_conversations`
- `get_company_profile`, `get_company_posts`, `search_companies`, `get_company_employees`
- `search_jobs`, `get_saved_jobs`, `get_job_details`
- `search_people`, `get_feed`, `search_posts`

## Post read-permission limitation

LinkedIn permits post creation with `w_member_social`, but its documented `r_member_social` read permission is restricted. The provider attempts remote refresh so approved applications get drift detection. If LinkedIn returns HTTP 403, it preserves the last known state and emits a warning. Update and delete still use the post URN returned at creation.

## Development

```powershell
go test ./... -race
go vet ./...
go run golang.org/x/vuln/cmd/govulncheck@v1.6.0 ./...
go generate ./...
go build ./...
```

The release layout follows the same pattern as [`terraform-provider-comfyui`](https://github.com/StevenBuglione/terraform-provider-comfyui): Plugin Framework protocol 6, generated Registry docs, GoReleaser archives, SHA-256 checksums, detached GPG signatures, and a tag-triggered GitHub Actions release.

## Publishing

Before the first Registry release:

1. Create a public repository named `terraform-provider-linkedin`.
2. Add the ASCII-armored private signing key as `GPG_PRIVATE_KEY` and its passphrase as `PASSPHRASE` in GitHub Actions secrets.
3. Register the public key and repository in the Terraform Registry.
4. Push a semantic version tag such as `v0.1.0`.
5. Verify that the GitHub release contains platform archives, `SHA256SUMS`, its detached signature, and the Registry manifest.

See [Authentication](docs/guides/authentication.md), [Known Boundaries](docs/guides/known-boundaries.md), and [Publishing](docs/guides/publishing.md) for more detail.

## License

MIT. See [LICENSE](LICENSE).
