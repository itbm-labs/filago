# Actions, Modals & Import/Export

Filago unifies Page Header Actions, Table Row Actions, Bulk Toolbar Actions, Form/Infolist Affix Actions, and Notification Actions behind a single `action.Action` abstraction.

## Lazy Modal Hydration & Stacked Modals

Table rows only serialize lightweight `wire.ActionDescriptor` objects—never inline modal schemas.

1. Clicking an action triggers `POST /{panel}/_action/mount` with `mount_stack` (e.g., `[{action: "edit", record_key: "ord_104"}, {action: "createOption", component_path: "customer_id"}]`).
2. The server verifies `Visible`, `Authorize`, and `Disabled`, executes `FillForm`, evaluates `Action.Schema`, signs a scoped `action_token`, and returns `wire.ActionMountResponse`.
   When the action has neither a URL nor a modal, `@filago/react` submits it immediately after the mount.
3. Submitting the modal calls `POST /{panel}/_action/submit` (`action.Submit` or `action.SubmitWithOptions`). The server verifies `action_token`, re-evaluates schema visibility/validation (discarding untrusted state keys when `Action.Schema == nil`), moves staged `FileUpload` files to their permanent location ONLY after authorization and validation succeed (and deletes them again when the action fails), resolves all matching keys across pages (`SubmitOptions.ResolveBulkKeys` when `SelectAll` is true) and filters client-submitted bulk keys against authorization & tenant boundaries (`SubmitOptions.ValidateBulkKeys`), runs `Before` → `Run` (or `RunBulkChunk`) → `After`, and returns an `action.Outcome`:
   - `action.Close()` (optionally `.PatchParentState(k, v)`, `.PatchParentNode(id, patch)`, `.WithReload("table")`, `.WithNotification(...)`)
   - `action.Halt()` — keeps the modal open (matching Filament's `Action::halt()`)
   - `action.PushModal(frame)` — opens another modal layer on top
   - `action.Redirect(url)`, `action.Reload(props...)`, `action.Download(url)`

An error from an action is a server error: the user sees a general message and the error goes to the error log. To show a message to the user, return `web.Errorf(422, "…")` or another 4xx status.

### Modal & Button Customization

Fluent modifiers on `*action.Action`:
- Button metadata: `.WithLabel`, `.WithLabelFn`, `.WithIcon`, `.WithColor`, `.WithURL`, `.WithKeyBindings("mod+s")`, `.WithVisible`, `.WithAuthorize`, `.WithDisabled`, `.WithBadge`, `.WithBadgeColor`.
- Key bindings: `mod`, `cmd`, and `command` accept Cmd or Ctrl. A binding that is only a character, such as `n`, does nothing while the user types in a field. Header action bindings work on every page.
- Modal presentation: `.WithModal(cfg)`, `.SlideOver()`, `.WithModalIcon(icon, color)`, `.WithModalSubmitColor(color)`, `.WithCloseByEscape(enabled)`, `.WithStickyModalHeader()`, `.WithStickyModalFooter()`, `.WithExtraModalFooterActions(...)`, `.RequiresConfirmation(heading, description)`, and `.RequiresPasswordConfirmation()` (injects a required `current_password` field verified against `filago.PasswordVerifier`, failing closed if no verifier is configured).

A modal cannot be submitted while one of its files uploads. A read-only modal (`.AsReadOnly()`) shows its form with disabled fields and has no submit button. Use `.WithModalHeadingFn(fn)` for a heading that depends on the record.

## Nested Sub-Actions (e.g., Select `createOption` / `editOption`)

- Register nested actions inside a parent action via `.RegisterSubAction("customer_id", createCustomerAction)`, or on standard Resource Create/Edit pages by implementing `filago.FormSubActionsResource` (`FormSubActions() map[string]*action.Action`).
- When the child modal closes with `.PatchParentState("customer_id", id)` and `.PatchParentNode("field_customer_id", wire.NodePatch{OptionsAppend: ...})`, `@filago/core`'s `ActionStackClient` automatically updates the parent modal—or returns the patches for the host form page to apply in place.

## Built-in Actions, ActionGroup & Bulk Chunking

- Built-in factories: `CreateAction`, `EditAction`, `ViewAction`, `DeleteAction`, `RestoreAction`, `ForceDeleteAction`, `ReplicateAction`, `AttachAction`, `DetachAction`, `AssociateAction`, `DissociateAction`, `BulkDeleteAction`, `BulkRestoreAction`, `BulkForceDeleteAction`, `DetachBulkAction`, and `DissociateBulkAction`.
- Surface registered actions with `.AsRow()` (default), `.AsHeader()`, or `.AsBulk()`. Filago adds the descriptors automatically. The action needs a permission in `WithVisible` or `WithAuthorize` when not every user can run it.
- Actions appear in this order: View and Edit, then your own actions in the order of `Actions()`, then Replicate, Restore, Delete, and Force delete. An action of yours with the name of a built-in action (for example `edit`) replaces that action.
- Group actions into a dropdown menu via `action.ActionGroup(name, label, icon, ec, actions...)`.
- For bulk operations over large selections (or `SelectAllAcrossPages`), configure `.ChunkSelectedRecords(100, fn)` so records process in bounded batches. "Select all" has no limit on the number of records.
- The built-in bulk actions load and authorise all records before they change the first one. When one record fails, no record changes, if the panel uses `DatabaseTransactions()`.
- A bulk action without records returns 422.

## Streaming & Queued CSV / XLSX Import & Export (`action/transfer.go`, `action/xlsx.go`, `action/jobs.go`)

- **Streaming helpers:**
  - `action.ExportCSV`: streams offset-paginated chunks (also for cursor-paginated tables) from any `data.Repository[T]` directly into an `io.Writer`, emitting `wire.JobProgressEvent` updates via `action.ReverbProgressReporter(channel)`.
  - `action.ExportXLSX` & `action.WriteXLSX`: pure-Go OOXML `.xlsx` workbook generator with zero external dependencies, supporting styled header rows, valid worksheet XML, and progress reporting.
  - `action.Export`: unified dispatcher accepting `action.ExportFormatCSV` (`"csv"`) or `action.ExportFormatXLSX` (`"xlsx"`).
  - A cell that starts with `=`, `+`, `-`, or `@` gets a leading apostrophe in CSV files, so that a spreadsheet does not run it as a formula. Numbers do not change.
  - `action.ImportCSV` and `action.ImportCSVWithMapping`: stream CSV rows (with optional header-to-column mapping via `action.ExtractColumnMap(formData)`), skip a UTF-8 byte order mark, validate per-column rules without aborting valid rows, stop with an error when the source cannot be read, populate `SuccessfulRows` and `FailedRowsURL`, and return `action.ImportResult` (`Event`, `Errors`).
  - A row error that your code returns appears in the report only when it is a 4xx error from `web.Errorf`. For another error, the report says "This row could not be saved." and the error goes to the error log.
  - `action.SampleCSV(columns)` generates a downloadable template CSV with headers and optional `ImportColumn.Example` row; `action.WriteFailedRowsCSV(w, errs)` writes a downloadable CSV report of failed rows.
- **Modal Action factories:**
  - `action.ExportAction`, `action.ExportActionWithColumns` (presents a `CheckboxList` for column selection), and `action.ExportActionWithFormat` (presents both a format selector for CSV/XLSX and column selection).
  - `action.ImportAction` and `action.ImportActionWithMapping` (presents a CSV `FileUpload`, optional sample CSV link, and column-mapping inputs).
- **Queue Jobs & DB Tracking (`filago_exports` / `filago_imports`):**
  - `filago.Package(...)` automatically registers `action.Jobs()` (`action.ExportJob` and `action.ImportJob`) on `go.laravel.com/queue`.
  - Register named handlers with `action.RegisterExportJobHandler(name, fn)` and `action.RegisterImportJobHandler(name, fn)`, then dispatch via `action.DispatchExportJob(ctx, job)` / `action.DispatchImportJob(ctx, job)` (falls back to inline execution when no queue is active).
  - Tracking helpers: `CreateExportRecord`, `UpdateExportRecord`, `FindExport`, `ListExports`, `CreateImportRecord`, `UpdateImportRecord`, `FindImport`, `ListImports`.
  - Authenticated users download completed exports via `GET /{panel}/_exports/download?id=...` and failed import rows via `GET /{panel}/_imports/failed?id=...`, strictly scoped to `(UserID, TenantID)`.
  - Set `PanelURL` on an `ExportJob` or `ImportJob` to `filago.CurrentPanelURL(ctx)`. The links in the progress events then point to the correct panel and tenant. `action.FailedRowsPath(id)` returns the path of the report.
  - `@filago/react` shows the progress events as toast notifications, with a download link when the job is complete.
