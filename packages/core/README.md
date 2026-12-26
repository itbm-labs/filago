# `@filago/core`

TypeScript Wire Protocol `v1.0` contract types and framework-agnostic runtime clients for [Filago](https://github.com/itbm-labs/filago).

## Includes

- **Wire v1.0 Types (`wire.ts`):** Exact 1:1 mirror of Go package `github.com/itbm-labs/filago/wire` (including `AuthURLConfig`, `PanelConfig` branding/layout/i18n/key-binding extensions, `SearchResult.actions`, `WizardValidateRequest`/`Response`, `TableEmptyState`, `TablePayload.reorderable_columns`, `TableRow.classes`, `ModalConfig.submit_color`/`close_by_escape`, `ActionMountRequest`/`SubmitRequest` `select_all` + `table_query`, `JobProgressEvent.successful_rows`/`failed_rows_url`, and all layout/column/modal extensions).
- **Endpoint Derivation (`endpoints.ts`):** `createFilagoEndpoints(panel, auth)` (deriving `search`, `schemaEvaluate`, `schemaOptions`, `schemaValidateStep`, `tableCell`, `tableReorder`, `relationTable`, `actionMount`, `actionSubmit`, `uploadsStage`, `uploadsPreview`, `uploadsDelete`, `exportDownload`, `importFailed`, `notifications`, `notificationsRead`, `logout`, `profile`, `mfa`) and `csrfHeaders()` for browser `fetch` CSRF handling.
- **SPA Navigation Abstraction (`navigator.ts`):** `FilagoRouter` interface and `createDefaultRouter(custom?)` delegating to Inertia v3's `router`, a global `__filagoInertiaRouter`, or `window.location`.
- **Reactive Schema Client (`schemaClient.ts`):** `SchemaEvaluatorClient` with monotonic `revision` tracking, `AbortController` cancellation, client debouncing, a tracked `prev_state` baseline (`initialState`, `resetState`), `searchOptions`, `validateWizardStep`, `applyStatePatch`, `applyNodePatches` (`clear_options` + `children`), and safe non-JSON HTTP error utilities (`safeParseJson`, `extractErrorMessage`, `formatHttpError`).
- **Action Modal Stack (`actionStack.ts`):** `ActionStackClient` managing lazy `/_action/mount` and `/_action/submit` (including `selectAll` & `tableQuery`), immutable `patchLayer(index, patch)` for live reactivity inside modals, `parent_state_patch` / `parent_node_patches`, and nested `push_modal` frames.
- **Inline Table Cell Client (`tableClient.ts`):** `mutateTableCell` (with `previousCell` rollback, which is `undefined` when the server sends no `previous_cell`) and `reorderTableRows`.
- **Upload Staging (`uploadClient.ts`):** `stageUpload` (with XHR `onProgress` and `AbortSignal` support) and `deleteStagedUpload`.
- **Reverb Subscriptions (`reverb.ts`):** `subscribeFilagoReverb` (resource invalidation, job progress, live notifications) and `subscribeChannelEvents` (for arbitrary widget `live_events`).

## Usage

```ts
import {
  SchemaEvaluatorClient,
  ActionStackClient,
  createDefaultRouter,
  validateWizardStep,
  deleteStagedUpload,
  subscribeChannelEvents,
} from '@filago/core';

const evaluator = new SchemaEvaluatorClient({
  evaluateUrl: '/admin/acme/_schema/evaluate',
});

const router = createDefaultRouter();
```
