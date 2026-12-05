# Contributing to Filago

Thank you for contributing to Filago! Because Filago is a foundational open-source library for Official Laravel Go, we care deeply about clean idiomatic Go, strict race safety, wire protocol stability, and up-to-date documentation.

## Development Environment

- **Go 1.27+** (`go.mod` specifies `go 1.27`, compatible with `GOTOOLCHAIN=auto`)
- **Node.js 22+** and **npm** for `@filago/core` and `@filago/react`

## Verification Checklist

Before opening a pull request, ensure every check passes locally:

```bash
gofmt -w .
go vet ./...
go test -race -count=1 ./...

npm ci
npm run build
npm run typecheck
npm test
```

## Architectural Rules

1. **Zero Request-Time AST Mutation:** Never mutate `*Panel`, `*schema.Blueprint`, `*table.Blueprint`, or `*action.Action` structs inside HTTP handlers. Per-request state belongs strictly in `*schema.EvalContext` or local handler variables.
2. **Wire Protocol 1:1 Parity:** Any change to [`wire/v1.go`](wire/v1.go) MUST be mirrored in [`packages/core/src/wire.ts`](packages/core/src/wire.ts) and documented in [`docs/wire-protocol.md`](docs/wire-protocol.md).
3. **Security Invariants:**
   - Never pass raw client-provided column or filter identifiers to SQL builders.
   - Verify HMAC `context_token` / `action_token` scope bindings on every sub-protocol endpoint.
   - Re-evaluate visibility, disabled state, dehydration eligibility, and validation on final submit.
4. **Keep Documentation Synchronized:** Follow the documentation sync matrix in [`AGENTS.md`](AGENTS.md) so `docs/`, `README.md`, `CHANGELOG.md`, and `.agents/skills/building-with-filago/` never drift from the implementation.

## Commit Style

We follow [Conventional Commits](https://www.conventionalcommits.org/):

- `feat(scope): ...` — new capability
- `fix(scope): ...` — bug fix
- `docs: ...` — documentation or agent skill updates
- `test(scope): ...` — additional test coverage
- `refactor(scope): ...` — internal restructure without behavior change
- `chore: ...` — build, CI, or dependency maintenance
