---
page_title: "LinkedIn Provider Authentication"
description: |-
  Configure LinkedIn OAuth and the optional browser-backed MCP session.
---

# Authentication

The provider has two independent access paths. Configure only the path required by the resources, data sources, or actions you use.

## Supported LinkedIn API

Create an application in the LinkedIn Developer Portal and request the smallest set of products and member scopes you need:

- **Sign In with LinkedIn using OpenID Connect**: `openid profile`, plus `email` only if required
- **Share on LinkedIn**: `w_member_social` for member post creation, updates, and deletion
- approved organization or Community Management permissions only when managing organization-authored posts

LinkedIn uses 3-legged OAuth for member authorization. The provider accepts the resulting access token through `LINKEDIN_ACCESS_TOKEN`; it does not run an interactive browser callback during Terraform operations and does not persist the token in state.

```powershell
$env:LINKEDIN_ACCESS_TOKEN = "your-member-access-token"
```

The default Marketing API header is `202607`. Override `api_version` or `LINKEDIN_API_VERSION` when LinkedIn releases a newer supported version.

## Browser-backed MCP

The referenced community MCP server uses a persistent logged-in browser rather than LinkedIn's developer API.

```powershell
uvx mcp-server-linkedin@latest --login
uvx mcp-server-linkedin@latest --transport streamable-http --host 127.0.0.1 --port 8080 --path /mcp
$env:LINKEDIN_MCP_ENDPOINT = "http://127.0.0.1:8080/mcp"
```

Keep the endpoint on `127.0.0.1`. If it must cross a host boundary, terminate TLS and require authentication in a reverse proxy, then pass its token with `LINKEDIN_MCP_BEARER_TOKEN`.

The MCP server owns cookies and browser profile data. This provider never places them in Terraform state.

## Token and state safety

- do not put access tokens in committed `.tf` or `.tfvars` files
- treat Terraform logs as sensitive when debug logging is enabled
- use encrypted remote state even though provider configuration itself is not a managed resource
- rotate tokens and browser sessions after suspected exposure

