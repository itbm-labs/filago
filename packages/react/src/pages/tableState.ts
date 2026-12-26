import { useEffect, useRef } from 'react';
import {
  csrfHeaders,
  mutateTableCell,
  reorderTableRows,
  type CellValue,
  type Notification,
  type TablePayload,
} from '@filago/core';
import type { TableRendererProps } from '../table/TableRenderer.js';
import { useLatest } from '../utils/hooks.js';
import { makeToast } from './support.js';

const SEARCH_DEBOUNCE_MS = 300;

/** Applies table query parameters. A null value removes the parameter. */
export type TableQueryUpdater = (
  updates: Record<string, string | null>,
  resetPage?: boolean,
) => void;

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

/**
 * Table handlers that change the query. An empty value is sent, not removed, so that it
 * replaces a preference that the server saved in the session.
 */
export function useTableQueryHandlers(table: TablePayload, updateQuery: TableQueryUpdater) {
  const updateQueryRef = useLatest(updateQuery);
  const searchTimer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  useEffect(() => () => clearTimeout(searchTimer.current), []);

  return {
    onSearchChange: (search) => {
      clearTimeout(searchTimer.current);
      searchTimer.current = setTimeout(
        () => updateQueryRef.current({ search }),
        SEARCH_DEBOUNCE_MS,
      );
    },
    onTabChange: (tab) => updateQuery({ tab }),
    onSortChange: (column, direction) => updateQuery({ sort: column, dir: direction }),
    onSortClear: () => updateQuery({ sort: '', dir: null }),
    onFiltersChange: (filters) => updateQuery({ filters: JSON.stringify(filters) }),
    onResetFilters: () => updateQuery({ filters: '{}', search: '' }),
    onRemoveIndicator: (removeKey) =>
      updateQuery({ filters: JSON.stringify(removeFilter(table.query.filters ?? {}, removeKey)) }),
    onGroupByChange: (groupBy) => updateQuery({ group_by: groupBy }),
    onHiddenColumnsChange: (columns) => updateQuery({ hidden_columns: columns.join(',') }, false),
    onPageChange: (page) => updateQuery({ page: String(page) }, false),
    onPerPageChange: (perPage) => updateQuery({ per_page: String(perPage) }),
    onCursorChange: (cursor) => updateQuery({ cursor }, false),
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

/** Inline cell and row order changes that show at once and roll back when they fail. */
export function useTableMutations({
  table,
  cellUrl,
  reorderUrl,
  updateTable,
  notify,
}: {
  table: TablePayload;
  cellUrl: string;
  reorderUrl: string;
  updateTable: (update: (table: TablePayload) => TablePayload) => void;
  notify: (notification: Notification) => void;
}) {
  const onInlineCellChange = async (recordKey: string, column: string, value: unknown) => {
    const previous = table.rows.find((row) => row.key === recordKey)?.cells[column];
    const setCell = (cell: CellValue | undefined) => {
      if (cell) updateTable((prev) => withCell(prev, recordKey, column, () => cell));
    };
    updateTable((prev) =>
      withCell(prev, recordKey, column, (cell) => ({ ...(cell ?? { value: '' }), value })),
    );
    try {
      const outcome = await mutateTableCell({
        url: cellUrl,
        contextToken: table.context_token,
        recordKey,
        column,
        value,
        headers: csrfHeaders(),
      });
      if (!outcome.ok) {
        setCell(outcome.previousCell ?? previous);
        notify(makeToast(outcome.error, 'danger'));
        return;
      }
      setCell(outcome.cell);
      for (const notification of outcome.notifications ?? []) notify(notification);
    } catch (err) {
      setCell(previous);
      notify(makeToast((err as Error).message, 'danger'));
    }
  };

  const onReorderRows = async (orderedKeys: string[]) => {
    const previousRows = table.rows;
    const position = new Map(orderedKeys.map((key, index) => [key, index]));
    updateTable((prev) => ({
      ...prev,
      rows: [...prev.rows].sort(
        (a, b) => (position.get(a.key) ?? 0) - (position.get(b.key) ?? 0),
      ),
    }));
    try {
      await reorderTableRows({
        url: reorderUrl,
        contextToken: table.context_token,
        orderedKeys,
        headers: csrfHeaders(),
      });
    } catch (err) {
      updateTable((prev) => ({ ...prev, rows: previousRows }));
      notify(makeToast((err as Error).message, 'danger'));
    }
  };

  return { onInlineCellChange, onReorderRows };
}
