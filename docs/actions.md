# Actions, Modals & Import/Export

Filago unifies Page Header Actions, Table Row Actions, Bulk Toolbar Actions, Form/Infolist Affix Actions, and Notification Actions behind a single `action.Action` abstraction.

## Lazy Modal Hydration & Stacked Modals

Table rows only serialize lightweight `wire.ActionDescriptor` objects—never inline modal schemas.

1. Clicking an action triggers `POST /{panel}/_action/mount` with `mount_stack` (e.g., `[{action: "edit", record_key: "ord_104"}, {action: "createOption", component_path: "customer_id"}]`).
2. The server verifies `Action.Authorize`, executes `FillForm`, evaluates `Action.Schema`, signs a scoped `action_token`, and returns `wire.ActionMountResponse`.
3. Submitting the modal calls `POST /{panel}/_action/submit`. The server verifies `action_token`, re-evaluates schema visibility/validation, runs `Before` → `Run` → `After`, and returns an `action.Outcome`:
   - `action.Close()` (optionally `.PatchParentState(k, v)`, `.PatchParentNode(id, patch)`, `.WithReload("table")`, `.WithNotification(...)`)
   - `action.Halt()` — keeps the modal open (matching Filament's `Action::halt()`)
   - `action.PushModal(frame)` — opens another modal layer on top
   - `action.Redirect(url)`, `action.Reload(props...)`, `action.Download(url)`

## Nested Sub-Actions (e.g., Select `createOption`)

Register nested actions on a parent action via `.RegisterSubAction("customer_id", createCustomerAction)`. When the child modal closes with `.PatchParentState("customer_id", id)` and `.PatchParentNode("field_customer_id", wire.NodePatch{OptionsAppend: ...})`, `@filago/core`'s `ActionStackClient` automatically updates the parent modal without a page reload.

## Built-in Actions, ActionGroup & Bulk Chunking

- Built-in factories: `CreateAction`, `EditAction`, `ViewAction`, `DeleteAction`, `RestoreAction`, `ForceDeleteAction`, `ReplicateAction`, `AttachAction`, `DetachAction`, `AssociateAction`, `DissociateAction`, `BulkDeleteAction`.
- Surface registered actions with `.AsRow()` (default), `.AsHeader()`, or `.AsBulk()`. `Resource.Index` injects the appropriate descriptors automatically; no duplicate table definitions are required.
- Group actions into a dropdown menu via `action.ActionGroup(...)`.
- For bulk operations over large selections, configure `.ChunkSelectedRecords(100, fn)` so records process in bounded batches.

## Streaming CSV Import & Export (`action/transfer.go`)

- **`action.ExportCSV`**: Streams paginated chunks from any `data.Repository[T]` directly into an `io.Writer`, emitting `wire.JobProgressEvent` updates via `action.ReverbProgressReporter(channel)`.
- **`action.ImportCSV`**: Streams CSV rows, validates required/custom column rules per row without aborting valid rows, returns detailed `[]action.ImportRowError`, and broadcasts progress.
- Pair with `action.ExportAction(...)` and `action.ImportAction(...)` to mount background CSV modals in any table header.
