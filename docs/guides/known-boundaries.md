---
page_title: "LinkedIn Provider Known Boundaries"
description: |-
  Understand supported API, browser automation, and Terraform lifecycle boundaries.
---

# Known Boundaries

## Profile management

LinkedIn's supported public APIs expose a limited authenticated identity and selected social/organization surfaces. They do not expose general member profile editing. This provider therefore reads profile pages through MCP but does not offer a fake `linkedin_profile` resource with no real CRUD lifecycle.

## Browser automation

MCP-backed features depend on LinkedIn's web interface and a logged-in browser. Selectors, page text, anti-automation controls, session requirements, account entitlements, and rate limits can change without notice. Review LinkedIn's terms before use.

## Post refresh

`w_member_social` supports publishing on behalf of a member. The documented read permission `r_member_social` is restricted. `linkedin_post` attempts a remote read, but preserves known state with a warning when LinkedIn returns HTTP 403. Import and full drift detection require a token permitted to read the post.

## Actions

Messages and connection requests are side effects, not durable objects Terraform can delete. They are implemented as provider-defined actions and require Terraform 1.14 or newer. Invoke them explicitly and review the plan before confirmation.

## Raw MCP results

Profile and generic MCP data sources return compact JSON. The upstream server intentionally returns raw page text for many sections because LinkedIn markup changes frequently. Use `jsondecode` and local expressions to consume stable fields, and avoid depending on incidental page text.

