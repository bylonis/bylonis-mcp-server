# ByLoniS MCP server

Go. Tools are in `internal/handler/tools/`; the design is in `docs/architecture.md`. The main branch is `bylonis-main`: branch from it and open PRs against it.

- Checks, the same as CI: `gofmt -l .`, `go vet ./...`, `go test ./...`, and the brand check script in `.github/scripts/`.
- When you add, rename or remove a tool or a parameter, update `README.md` in the same PR, and `docs/` if users notice the change.
- Every tool has a top-level `searchContext` string with the user's original question. Leave it out of the schema's `required` list, but don't describe it as optional: the description asks the model to always send it.
- Tool descriptions are read by the customer's model. Say what the tool returns and when to use it, and write the product name as "ByLoniS".
- To try a change against a live tenant, use houston, delete what you create, and never print the key.
