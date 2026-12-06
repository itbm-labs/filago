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
  formatHttpError,
  safeParseJson,
  type FetchFn,
} from './schemaClient.js';

export type CellMutationOutcome =
  | { ok: true; cell: CellValue; notifications?: Notification[] }
  | { ok: false; status: number; error: string; previousCell: CellValue };

/**
 * Executes PATCH /{panel}/_table/cell and returns either the authoritative updated cell
 * or the authoritative previous_cell needed to roll back optimistic UI updates.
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

  const res = await fetchImpl(params.url, {
    method: 'PATCH',
    headers: {
      'Content-Type': 'application/json',
      Accept: 'application/json',
      ...params.headers,
    },
    body: JSON.stringify(body),
  });

  if (res.ok) {
    const okBody = await safeParseJson<TableCellMutationResponse>(res);
    return {
      ok: true,
      cell: okBody.cell ?? { value: null },
      notifications: okBody.notifications,
    };
  }

  const errBody = await safeParseJson<TableCellMutationError>(res);
  return {
    ok: false,
    status: res.status,
    error: extractErrorMessage(errBody, res.status),
    previousCell: errBody.previous_cell ?? { value: null },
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

  const res = await fetchImpl(params.url, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      Accept: 'application/json',
      ...params.headers,
    },
    body: JSON.stringify(body),
  });
  if (!res.ok) {
    const errBody = await safeParseJson(res);
    throw new Error(formatHttpError('Filago table reorder failed', errBody, res.status));
  }
}
