import { useEffect, useMemo, useState } from 'react';
import type { TableColumn, TablePayload } from '@filago/core';
import { moveItem } from '../utils/helpers.js';
import { useStoredState } from '../utils/hooks.js';

/** All columns, with the columns inside layout columns. */
function flatten(columns: TableColumn[]): TableColumn[] {
  return columns.flatMap((column) => [column, ...flatten(column.children ?? [])]);
}

function hiddenKeys(table: TablePayload): string[] {
  const invisible = flatten(table.columns).filter((column) => !column.visible);
  return [...new Set([...(table.hidden_columns ?? []), ...invisible.map(({ key }) => key)])];
}

/** The order and visibility of the columns, with the choices of the user. */
export function useColumns(table: TablePayload, onHiddenChange?: (hidden: string[]) => void) {
  const [hidden, setHidden] = useState(() => hiddenKeys(table));
  const serverHidden = hiddenKeys(table).join('\n');
  useEffect(() => setHidden(serverHidden ? serverHidden.split('\n') : []), [serverHidden]);

  const [savedOrder, setSavedOrder] = useStoredState<string[]>(`fg_col_order_${table.table_id}`, []);
  const columns = useMemo(() => {
    if (!table.reorderable_columns || !Array.isArray(savedOrder)) return table.columns;
    // A column that is not in the saved order stays at the end.
    const position = ({ key }: TableColumn) =>
      savedOrder.includes(key) ? savedOrder.indexOf(key) : savedOrder.length;
    return [...table.columns].sort((a, b) => position(a) - position(b));
  }, [table.columns, table.reorderable_columns, savedOrder]);

  return {
    columns,
    hidden,
    visible: columns.filter(({ key }) => !hidden.includes(key)),
    toggleable: flatten(columns).filter((column) => column.toggleable),
    setVisible: (key: string, visible: boolean) => {
      const others = hidden.filter((other) => other !== key);
      const next = visible ? others : [...others, key];
      setHidden(next);
      onHiddenChange?.(next);
    },
    move: (key: string, direction: -1 | 1) => {
      const keys = columns.map((column) => column.key);
      const index = keys.indexOf(key);
      setSavedOrder(moveItem(keys, index, index + direction));
    },
  };
}
