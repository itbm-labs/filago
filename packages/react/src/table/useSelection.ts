import { useEffect, useRef, useState } from 'react';
import type { TablePayload } from '@filago/core';

/**
 * The rows that the user selected for a bulk action. The selection stays when the user goes
 * to another page. It is cleared when the tab, search, or filters change, because "select
 * all" would then mean other records.
 */
export function useSelection(table: TablePayload) {
  const [keys, setKeys] = useState<string[]>([]);
  const [allMatching, setAllMatching] = useState(false);
  const clear = () => {
    setKeys([]);
    setAllMatching(false);
  };

  const { tab, search, filters } = table.query;
  const query = JSON.stringify([tab, search, filters]);
  const queryRef = useRef(query);
  useEffect(() => {
    if (queryRef.current !== query) clear();
    queryRef.current = query;
  }, [query]);

  // A row that disappears from the same page was deleted, or no longer matches the query.
  const pageKeys = table.rows.map((row) => row.key);
  const page = JSON.stringify([query, table.pagination.page, table.pagination.per_page]);
  const shownRef = useRef({ page, pageKeys });
  useEffect(() => {
    const before = shownRef.current;
    shownRef.current = { page, pageKeys };
    if (before.page !== page) return;
    const gone = before.pageKeys.filter((key) => !pageKeys.includes(key));
    if (gone.length > 0) setKeys((prev) => prev.filter((key) => !gone.includes(key)));
  }, [table.rows, page]);

  const pageSelected = pageKeys.length > 0 && pageKeys.every((key) => keys.includes(key));
  return {
    keys,
    allMatching,
    pageSelected,
    isSelected: (key: string) => allMatching || keys.includes(key),
    clear,
    selectAllMatching: () => setAllMatching(true),
    togglePage: () => {
      const others = keys.filter((key) => !pageKeys.includes(key));
      setKeys(pageSelected ? others : [...others, ...pageKeys]);
      setAllMatching(false);
    },
    toggle: (key: string) => {
      setKeys(keys.includes(key) ? keys.filter((other) => other !== key) : [...keys, key]);
      setAllMatching(false);
    },
  };
}
