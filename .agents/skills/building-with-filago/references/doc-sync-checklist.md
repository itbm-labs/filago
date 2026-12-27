# Filago Documentation & Contract Sync Checklist

Run through this checklist before completing any PR or commit in the Filago repository:

1. **Wire Protocol 1:1 Check**
   - [ ] Did `wire/v1.go` change? If yes, `packages/core/src/wire.ts` and `docs/wire-protocol.md` are updated identically.
   - [ ] Did `wire.Version` change? If yes, update `WIRE_VERSION` in `packages/core/src/wire.ts` and badges in `README.md`.
2. **Package Guides Check**
   - [ ] `contracts.go` / `panel.go` / `routes.go` / `package.go` / auth and tenant files → `docs/getting-started.md`, `docs/architecture.md`, `docs/multi-tenancy-plugins.md`, `README.md`.
   - [ ] `resource*.go` / `relation_manager.go` / `page.go` → `docs/resources.md`, `docs/capabilities.md`.
   - [ ] `schema/` → `docs/schemas.md`, `docs/capabilities.md`.
   - [ ] `table/` → `docs/tables.md`, `docs/capabilities.md`.
   - [ ] `action/` → `docs/actions.md`, `docs/capabilities.md`.
   - [ ] `widget/` / `notify/` → `docs/widgets-notifications.md`, `docs/capabilities.md`.
   - [ ] `commands/` / `filagotest/` → `docs/cli-and-testing.md`, `README.md`.
   - [ ] `packages/core/` or `packages/react/` → respective package `README.md`, `docs/getting-started.md`, `docs/multi-tenancy-plugins.md`.
3. **Skill & Changelog Check**
   - [ ] `.agents/skills/building-with-filago/SKILL.md` and `references/api-cheatsheet.md` reflect any new or renamed public APIs or CLI commands.
   - [ ] `docs/README.md` indexes all files under `docs/`.
   - [ ] `CHANGELOG.md` records user-visible changes.
4. **Verification Gate**
   - [ ] `gofmt -l .` returns empty.
   - [ ] `go vet ./...` passes.
   - [ ] `go test -race -count=1 ./...` passes.
   - [ ] `npm run build && npm run typecheck && npm test` passes.
