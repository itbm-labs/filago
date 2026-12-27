import { useEffect, useRef, useState } from 'react';
import type { SchemaNode, SelectOption } from '@filago/core';
import { errorText, useTranslate } from '../../i18n.js';
import { useLatest } from '../../utils/hooks.js';
import { listProp, useSchema } from '../context.js';

const SEARCH_DELAY_MS = 220;

/** Returns a single or multiple select value as a list of strings. */
export function toSelectedValues(value: unknown): string[] {
  if (Array.isArray(value)) return value.map(String);
  return value === undefined || value === null || value === '' ? [] : [String(value)];
}

export function filterOptions(options: SelectOption[], search: string): SelectOption[] {
  const query = search.trim().toLowerCase();
  if (!query) return options;
  return options.filter(({ label, value, description }) =>
    [label, value, description].some((text) => text?.toLowerCase().includes(query)),
  );
}

/**
 * The options of a field that match search. The server searches them when the field has
 * async options and is active, for example because its menu is open.
 */
export function useOptions(node: SchemaNode, path: string, search: string, active: boolean) {
  const t = useTranslate();
  const { onSearchOptions } = useSchema();
  const own = listProp<SelectOption>(node, 'options');
  const isAsync = Boolean(node.props?.async_options && onSearchOptions);
  const [found, setFound] = useState<SelectOption[] | null>(null);
  const [searching, setSearching] = useState(false);
  const [error, setError] = useState('');

  const searchRef = useLatest(onSearchOptions);
  const translateRef = useLatest(t);
  useEffect(() => {
    if (!isAsync || !active) {
      // The options can depend on other fields, so an old result is not shown again.
      setFound(null);
      return;
    }
    let isCurrent = true;
    setSearching(true);
    const timer = setTimeout(async () => {
      try {
        const options = (await searchRef.current?.(path, search)) ?? [];
        if (isCurrent) setFound(options);
        if (isCurrent) setError('');
      } catch (err) {
        if (isCurrent) setError(errorText(translateRef.current, err));
      }
      if (isCurrent) setSearching(false);
    }, SEARCH_DELAY_MS);
    return () => {
      isCurrent = false;
      clearTimeout(timer);
      setSearching(false);
    };
  }, [isAsync, active, path, search, searchRef, translateRef]);

  // A selected option keeps its label when a later search does not find it.
  const knownRef = useRef(new Map<string, SelectOption>());
  for (const option of [...own, ...(found ?? [])]) knownRef.current.set(option.value, option);

  return {
    options: isAsync ? (found ?? own) : filterOptions(own, search),
    optionOf: (value: string): SelectOption =>
      knownRef.current.get(value) ?? { value, label: value },
    searching,
    error,
  };
}
