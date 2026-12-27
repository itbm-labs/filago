import {
  WIRE_VERSION,
  type CellValue,
  type Notification,
  type TableCellMutationError,
  type TableCellMutationRequest,
  type TableCellMutationResponse,
  type TableReorderRequest,
} from './wire.js';
import {
  extractErrorMessage,
  FilagoRequestError,
  safeParseJson,
  sendJson,
  type FetchFn,
} from './schemaClient.js';

export type CellMutationOutcome =
  | { ok: true; cell: CellValue; notifications?: Notification[] }
  /** The error is the text that the server sent for the user, or ''. */
  | { ok: false; status: number; error: string; previousCell?: CellValue };

/**
 * Executes PATCH /{panel}/_table/cell and returns either the authoritative updated cell
 * or the authoritative previous_cell needed to roll back optimistic UI updates. The
 * previous cell is absent when the request failed before the server loaded the record
 * (for example 403 or 500), so callers must keep their own copy to roll back.
 */
export async function mutateTableCell(params: {
  url: string;
  contextToken: string;
  recordKey: string;
  column: string;
  value: unknown;
  fetchImpl?: FetchFn;
  headers?: Record<string, string>;
}): Promise<CellMutationOutcome> {
  const fetchImpl = params.fetchImpl ?? globalThis.fetch.bind(globalThis);
  const body: TableCellMutationRequest = {
    wire_version: WIRE_VERSION,
    context_token: params.contextToken,
    record_key: params.recordKey,
    column: params.column,
    value: params.value,
  };

  const res = await sendJson(fetchImpl, params.url, 'PATCH', body, { headers: params.headers });

  if (res.ok) {
    const okBody = await safeParseJson<TableCellMutationResponse>(res);
    return {
      ok: true,
      cell: okBody.cell ?? { value: params.value, formatted: String(params.value ?? '') },
      notifications: okBody.notifications,
    };
  }

  const errBody = await safeParseJson<TableCellMutationError>(res);
  return {
    ok: false,
    status: res.status,
    error: extractErrorMessage(errBody),
    previousCell: errBody.previous_cell,
  };
}

/**
 * Sends drag-and-drop row ordering to POST /{panel}/_table/reorder.
 */
export async function reorderTableRows(params: {
  url: string;
  contextToken: string;
  orderedKeys: string[];
  fetchImpl?: FetchFn;
  headers?: Record<string, string>;
}): Promise<void> {
  const fetchImpl = params.fetchImpl ?? globalThis.fetch.bind(globalThis);
  const body: TableReorderRequest = {
    wire_version: WIRE_VERSION,
    context_token: params.contextToken,
    ordered_keys: params.orderedKeys,
  };

  const res = await sendJson(fetchImpl, params.url, 'POST', body, { headers: params.headers });
  if (!res.ok) {
    const errBody = await safeParseJson(res);
    throw new FilagoRequestError('Filago table reorder failed', errBody, res.status);
  }
}
