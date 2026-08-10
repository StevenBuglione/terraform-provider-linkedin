# Security Policy

Report security issues privately through GitHub's security advisory feature when the repository is published. Do not open a public issue containing access tokens, cookies, browser profiles, Terraform state, private messages, or personal profile data.

The provider does not persist provider configuration as a managed object, but debug logs and external automation may still expose sensitive values. Use environment variables, encrypted state storage, and a loopback-only MCP endpoint.

