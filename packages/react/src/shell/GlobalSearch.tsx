import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  FilagoRequestError,
  safeParseJson,
  type ActionDescriptor,
  type SearchResult,
} from '@filago/core';
import { FilagoIcon } from '../components/Icon.js';
import { Badge } from '../components/primitives.js';
import { useLatest } from '../utils/hooks.js';
import { useEscapeKey, useFocusTrap } from '../utils/a11y.js';
import { errorText, useTranslate } from '../i18n.js';

export interface GlobalSearchProps {
  open: boolean;
  searchUrl?: string;
  onSearch?: (query: string) => Promise<SearchResult[]>;
  onSelect: (result: SearchResult) => void;
  /** Runs an action of a result that has no URL. */
  onActionSelect?: (result: SearchResult, action: ActionDescriptor) => void;
  onClose: () => void;
}

interface SearchGroup {
  resource: string;
  label: string;
  items: Array<{ result: SearchResult; flatIndex: number }>;
}

function formatResourceHeading(slug: string): string {
  return slug
    .split(/[-_/]+/)
    .filter(Boolean)
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join(' ');
}

const SEARCH_DEBOUNCE_MS = 150;

async function fetchResults(
  searchUrl: string | undefined,
  query: string,
  signal: AbortSignal,
): Promise<SearchResult[]> {
  if (!searchUrl) return [];
  const separator = searchUrl.includes('?') ? '&' : '?';
  const res = await fetch(`${searchUrl}${separator}q=${encodeURIComponent(query)}`, {
    headers: { Accept: 'application/json' },
    signal,
  });
  const body: unknown = await safeParseJson(res);
  if (!res.ok) throw new FilagoRequestError('Search', body as object, res.status);
  return Array.isArray(body) ? (body as SearchResult[]) : [];
}

export function GlobalSearch({
  open,
  searchUrl,
  onSearch,
  onSelect,
  onActionSelect,
  onClose,
}: GlobalSearchProps) {
  const t = useTranslate();
  const [query, setQuery] = useState('');
  const [results, setResults] = useState<SearchResult[]>([]);
  const [activeIndex, setActiveIndex] = useState(0);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const dialogRef = useRef<HTMLDivElement | null>(null);
  const tRef = useLatest(t);

  useFocusTrap(dialogRef, open);
  useEscapeKey(open, onClose);

  useEffect(() => {
    const trimmed = query.trim();
    setError('');
    setLoading(open && trimmed !== '');
    if (!open) return;
    if (!trimmed) {
      setResults([]);
      return;
    }

    const controller = new AbortController();
    const { signal } = controller;
    const run = async () => {
      try {
        const found = onSearch
          ? await onSearch(trimmed)
          : await fetchResults(searchUrl, trimmed, signal);
        if (signal.aborted) return;
        setResults(found);
        setActiveIndex(0);
      } catch (err) {
        if (signal.aborted) return;
        setResults([]);
        setError(errorText(tRef.current, err));
      }
      setLoading(false);
    };
    const timer = setTimeout(() => void run(), SEARCH_DEBOUNCE_MS);
    return () => {
      clearTimeout(timer);
      controller.abort();
    };
  }, [open, query, searchUrl, onSearch, tRef]);

  const { groups, flatOrdered } = useMemo(() => {
    const byResource = new Map<string, SearchResult[]>();
    for (const item of results) {
      const key = item.resource;
      const bucket = byResource.get(key);
      if (bucket) bucket.push(item);
      else byResource.set(key, [item]);
    }
    const builtGroups: SearchGroup[] = [];
    const ordered: SearchResult[] = [];
    for (const [resource, list] of byResource.entries()) {
      const items = list.map((result) => {
        const flatIndex = ordered.length;
        ordered.push(result);
        return { result, flatIndex };
      });
      const label = list[0].resource_label || formatResourceHeading(resource);
      builtGroups.push({ resource, label, items });
    }
    return { groups: builtGroups, flatOrdered: ordered };
  }, [results]);

  useEffect(() => {
    document.getElementById(`fg-search-opt-${activeIndex}`)?.scrollIntoView?.({ block: 'nearest' });
  }, [activeIndex]);

  if (!open) return null;

  return (
    <div
      className="fg-ac-modal-backdrop"
      role="dialog"
      aria-modal="true"
      aria-label={t('global_search', 'Global search')}
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div ref={dialogRef} className="fg-ac-modal fg-search-modal" data-width="lg">
        <div className="fg-search-input-wrap">
          <FilagoIcon name="heroicon-o-magnifying-glass" size={18} className="fg-search-icon" />
          <input
            type="search"
            role="combobox"
            aria-expanded={flatOrdered.length > 0}
            aria-controls="fg-global-search-results"
            aria-activedescendant={
              flatOrdered[activeIndex] ? `fg-search-opt-${activeIndex}` : undefined
            }
            aria-label={t('search', 'Search')}
            className="fg-fo-input fg-search-input"
            autoFocus
            placeholder={t('search_placeholder', 'Search…')}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'ArrowDown') {
                e.preventDefault();
                setActiveIndex((i) =>
                  flatOrdered.length === 0 ? 0 : (i + 1) % flatOrdered.length,
                );
              } else if (e.key === 'ArrowUp') {
                e.preventDefault();
                setActiveIndex((i) =>
                  flatOrdered.length === 0
                    ? 0
                    : (i - 1 + flatOrdered.length) % flatOrdered.length,
                );
              } else if (e.key === 'Enter' && flatOrdered[activeIndex]) {
                e.preventDefault();
                onSelect(flatOrdered[activeIndex]);
              }
            }}
          />
          <button
            type="button"
            className="fg-ac-btn fg-icon-btn"
            aria-label={t('close', 'Close')}
            onClick={onClose}
          >
            <FilagoIcon name="heroicon-o-x-mark" size={16} />
          </button>
        </div>

        {loading && (
          <p className="fg-search-status" role="status">
            {t('searching', 'Searching…')}
          </p>
        )}

        {error && (
          <p className="fg-search-status" role="alert">
            {error}
          </p>
        )}

        {!loading && !error && query.trim() && flatOrdered.length === 0 && (
          <p className="fg-search-status">
            {t('no_results', 'No matching records found.')}
          </p>
        )}

        <div id="fg-global-search-results" role="listbox" className="fg-search-groups">
          {groups.map((grp) => (
            <div
              key={grp.resource}
              className="fg-search-group"
              role="group"
              aria-label={grp.label}
            >
              <div className="fg-search-group-heading">
                <FilagoIcon name="heroicon-o-folder" size={14} />
                <span>{grp.label}</span>
              </div>
              <ul className="fg-search-list">
                {grp.items.map(({ result, flatIndex }) => {
                  const isActive = flatIndex === activeIndex;
                  const details = result.details ? Object.entries(result.details) : [];
                  const actions = (result.actions ?? []).filter((act) => act.url || onActionSelect);
                  return (
                    <li
                      key={`${result.resource}-${result.url}-${flatIndex}`}
                      id={`fg-search-opt-${flatIndex}`}
                      role="option"
                      aria-selected={isActive}
                    >
                      <div
                        className="fg-search-item"
                        data-active={String(isActive)}
                        onMouseEnter={() => setActiveIndex(flatIndex)}
                      >
                        <button
                          type="button"
                          className="fg-search-item-trigger"
                          onClick={() => onSelect(result)}
                        >
                          <div className="fg-search-item-main">
                            <FilagoIcon name="heroicon-o-document" size={16} />
                            <span className="fg-search-item-title">{result.title}</span>
                          </div>
                          {details.length > 0 && (
                            <div className="fg-search-item-details">
                              {details.map(([k, v]) => (
                                <Badge key={k} color="gray">
                                  {k}: {v}
                                </Badge>
                              ))}
                            </div>
                          )}
                        </button>
                        {actions.length > 0 && (
                          <div className="fg-search-item-actions">
                            {actions.map((act) => (
                              <button
                                key={act.name}
                                type="button"
                                className="fg-ac-btn fg-btn-xs"
                                data-color={act.color}
                                disabled={act.disabled}
                                onClick={(e) => {
                                  e.stopPropagation();
                                  if (act.url) onSelect({ ...result, url: act.url });
                                  else onActionSelect?.(result, act);
                                }}
                              >
                                {act.icon && <FilagoIcon name={act.icon} size={13} />}
                                <span>{act.label}</span>
                              </button>
                            ))}
                          </div>
                        )}
                      </div>
                    </li>
                  );
                })}
              </ul>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
