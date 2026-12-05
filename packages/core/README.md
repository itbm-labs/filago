# `@filago/core`

TypeScript Wire Protocol `v1.0` contract types and framework-agnostic runtime clients for [Filago](https://github.com/itbm-labs/filago).

## Includes

- **Wire v1.0 Types (`wire.ts`):** Exact 1:1 mirror of Go package `github.com/itbm-labs/filago/wire`.
- **Reactive Schema Client (`SchemaEvaluatorClient`):** Monotonic `revision` tracking, `AbortController` cancellation, client debouncing, and `applyStatePatch` / `applyNodePatches`.
- **Action Modal Stack (`ActionStackClient`):** Lazy `/_action/mount` and `/_action/submit` state machine with `parent_state_patch` and `parent_node_patches` propagation.
- **Inline Table Cell Client (`mutateTableCell`, `reorderTableRows`):** Optimistic mutation with authoritative `previous_cell` rollback metadata.
- **Upload Staging (`stageUpload`) & Reverb Subscriptions (`subscribeFilagoReverb`).**

## Usage

```ts
import { SchemaEvaluatorClient, ActionStackClient, mutateTableCell } from '@filago/core';

const evaluator = new SchemaEvaluatorClient({
  evaluateUrl: '/admin/acme/_schema/evaluate',
});
```
