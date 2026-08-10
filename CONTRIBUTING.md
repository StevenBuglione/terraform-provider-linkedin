# Contributing

## Local checks

Run the complete verification lane before opening a pull request:

```bash
make verify
```

Tests must not call a real LinkedIn account. Use `httptest.Server` fixtures for the supported API and MCP transports. Real-account acceptance tests, if added, must be opt-in and must never run for untrusted pull requests.

Keep these boundaries intact:

- resources must represent objects with a defensible lifecycle
- one-shot side effects belong in provider-defined actions
- MCP data sources may call only read-only tools
- tokens, cookies, browser profiles, plans, and state files must never be committed
- documentation must identify whether a feature uses the supported API or browser automation

