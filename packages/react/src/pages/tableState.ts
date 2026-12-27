import { useEffect, useRef } from 'react';
import {
  csrfHeaders,
  mutateTableCell,
  FilagoRequestError,
  reorderTableRows,
  searchSchemaOptions,
  type CellValue,
  type TablePayload,
} from '@filago/core';
import type { TableRendererProps } from '../table/TableRenderer.js';
import { useLatest } from '../utils/hooks.js';
import { errorText } from '../i18n.js';
import { makeToast, type PanelPage } from './support.js';

const TYPING_DELAY_MS = 300;

/** Applies table query parameters. A null value removes the parameter. */
export type TableQueryUpdater = (updates: Record<string, string | null>) => void;

/** Removes a filter, or one part of it for a key such as "created.from". */
export function removeFilter(
  filters: Record<string, unknown>,
  removeKey: string,
): Record<string, unknown> {
  const next = { ...filters };
  const dot = removeKey.indexOf('.');
  const parent = removeKey.slice(0, Math.max(0, dot));
  const group = next[parent];
  if (dot < 0 || removeKey in next || !group || typeof group !== 'object') {
    delete next[removeKey];
    return next;
  }
  const rest = { ...(group as Record<string, unknown>) };
  delete rest[removeKey.slice(dot + 1)];
  if (Object.keys(rest).length > 0) next[parent] = rest;
  else delete next[parent];
  return next;
}

const FIRST_PAGE = { page: null, cursor: null };

/**
 * Table handlers that change the query. An empty value is sent, not removed, so that it
 * replaces a preference that the server saved in the session.
 */
export function useTableQueryHandlers(table: TablePayload, updateQuery: TableQueryUpdater) {
  const sendRef = useLatest(updateQuery);
  // A new request replaces the previous one, so it also has the changes that the table does
  // not show yet.
  const pendingRef = useRef<Record<string, string | null>>({});
  const timerRef = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  useEffect(() => () => clearTimeout(timerRef.current), []);
  useEffect(() => {
    if (timerRef.current === undefined) pendingRef.current = {};
  }, [table.query]);

  const change = (updates: Record<string, string | null>, delay = 0) => {
    pendingRef.current = { ...pendingRef.current, ...updates };
    clearTimeout(timerRef.current);
    timerRef.current = undefined;
    if (delay === 0) {
      sendRef.current(pendingRef.current);
      return;
    }
    timerRef.current = setTimeout(() => {
      timerRef.current = undefined;
      sendRef.current(pendingRef.current);
    }, delay);
  };

  return {
    onSearchChange: (search) => change({ ...FIRST_PAGE, search }, TYPING_DELAY_MS),
    onTabChange: (tab) => change({ ...FIRST_PAGE, tab }),
    onSortChange: (column, direction) => change({ ...FIRST_PAGE, sort: column, dir: direction }),
    onSortClear: () => change({ ...FIRST_PAGE, sort: '', dir: null }),
    onFiltersChange: (filters) =>
      change({ ...FIRST_PAGE, filters: JSON.stringify(filters) }, TYPING_DELAY_MS),
    onResetFilters: () => change({ ...FIRST_PAGE, filters: '{}', search: '' }),
    onRemoveIndicator: (removeKey) =>
      change({
        ...FIRST_PAGE,
        filters: JSON.stringify(removeFilter(table.query.filters ?? {}, removeKey)),
      }),
    onGroupByChange: (groupBy) => change({ ...FIRST_PAGE, group_by: groupBy }),
    onHiddenColumnsChange: (columns) => change({ hidden_columns: columns.join(',') }),
    onPageChange: (page) => change({ page: String(page) }),
    onPerPageChange: (perPage) => change({ ...FIRST_PAGE, per_page: String(perPage) }),
    onCursorChange: (cursor) => change({ cursor }),
  } satisfies Partial<TableRendererProps>;
}

function withCell(
  table: TablePayload,
  recordKey: string,
  column: string,
  cell: (previous: CellValue | undefined) => CellValue,
): TablePayload {
  return {
    ...table,
    rows: table.rows.map((row) =>
      row.key === recordKey
        ? { ...row, cells: { ...row.cells, [column]: cell(row.cells[column]) } }
        : row,
    ),
  };
}

/** Puts the rows in the order of keys. A row that is not in keys stays at the end. */
function withRowOrder(table: TablePayload, keys: string[]): TablePayload {
  const position = new Map(keys.map((key, index) => [key, index]));
  const positionOf = (key: string) => position.get(key) ?? keys.length;
  return {
    ...table,
    rows: [...table.rows].sort((a, b) => positionOf(a.key) - positionOf(b.key)),
  };
}

/**
 * Table handlers that call the server directly. Inline cell and row order changes show at
 * once, and roll back when they fail.
 */
export function useTableRequests(
  { t, endpoints, notify }: PanelPage,
  table: TablePayload,
  updateTable: (update: (table: TablePayload) => TablePayload) => void,
) {
  const onInlineCellChange = async (recordKey: string, column: string, value: unknown) => {
    const previous = table.rows.find((row) => row.key === recordKey)?.cells[column];
    const setCell = (cell: CellValue | undefined) => {
      if (cell) updateTable((prev) => withCell(prev, recordKey, column, () => cell));
    };
    updateTable((prev) =>
      withCell(prev, recordKey, column, (cell) => ({ ...(cell ?? { formatted: String(value ?? '') }), value })),
    );
    try {
      const outcome = await mutateTableCell({
        url: endpoints.tableCell,
        contextToken: table.context_token,
        recordKey,
        column,
        value,
        headers: csrfHeaders(),
      });
      if (!outcome.ok) {
        setCell(outcome.previousCell ?? previous);
        notify(
          makeToast(errorText(t, new FilagoRequestError('', outcome, outcome.status)), 'danger'),
        );
        return;
      }
      setCell(outcome.cell);
      for (const notification of outcome.notifications ?? []) notify(notification);
    } catch (err) {
      setCell(previous);
      notify(makeToast(errorText(t, err), 'danger'));
    }
  };

  const onReorderRows = async (orderedKeys: string[]) => {
    const previousKeys = table.rows.map((row) => row.key);
    updateTable((prev) => withRowOrder(prev, orderedKeys));
    try {
      await reorderTableRows({
        url: endpoints.tableReorder,
        contextToken: table.context_token,
        orderedKeys,
        headers: csrfHeaders(),
      });
    } catch (err) {
      updateTable((prev) => withRowOrder(prev, previousKeys));
      notify(makeToast(errorText(t, err), 'danger'));
    }
  };

  const onSearchFilterOptions = (
    path: string,
    search: string,
    filters: Record<string, unknown>,
  ) =>
    searchSchemaOptions({
      optionsUrl: endpoints.schemaOptions,
      contextToken: table.context_token,
      path,
      search,
      state: filters,
      headers: csrfHeaders(),
    });

  return { onInlineCellChange, onReorderRows, onSearchFilterOptions };
}
