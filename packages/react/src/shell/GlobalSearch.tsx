import React, { useEffect, useMemo, useRef, useState } from 'react';
import type { ActionDescriptor, SearchResult } from '@filago/core';
import { FilagoIcon } from '../components/Icon.js';
import { useFocusTrap } from '../utils/a11y.js';
import { translateUI } from '../utils/helpers.js';

export interface GlobalSearchProps {
  open: boolean;
  searchUrl?: string;
  translations?: Record<string, string>;
  onSearch?: (query: string) => Promise<SearchResult[]>;
  onSelect: (result: SearchResult) => void;
  onActionSelect?: (result: SearchResult, action: ActionDescriptor) => void;
  onClose: () => void;
}

interface SearchGroup {
  resource: string;
  items: Array<{ result: SearchResult; flatIndex: number }>;
}

function formatResourceHeading(slug: string): string {
  return slug
    .split(/[-_/]+/)
    .filter(Boolean)
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join(' ');
}

export function GlobalSearch({
  open,
  searchUrl,
  translations,
  onSearch,
  onSelect,
  onActionSelect,
  onClose,
}: GlobalSearchProps) {
  const [query, setQuery] = useState('');
  const [results, setResults] = useState<SearchResult[]>([]);
  const [activeIndex, setActiveIndex] = useState(0);
  const [loading, setLoading] = useState(false);
  const dialogRef = useRef<HTMLDivElement | null>(null);

  useFocusTrap(dialogRef, open);

  useEffect(() => {
    if (!open || typeof window === 'undefined') return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        onClose();
      }
    };
    window.addEventListener('keydown', onKeyDown, true);
    return () => window.removeEventListener('keydown', onKeyDown, true);
  }, [open, onClose]);

  useEffect(() => {
    if (!open) {
      setLoading(false);
      return;
    }
    const trimmed = query.trim();
    if (!trimmed) {
      setResults([]);
      setActiveIndex(0);
      setLoading(false);
      return;
    }

    let cancelled = false;
    const controller = new AbortController();
    setLoading(true);

    const run = async () => {
      try {
        let items: SearchResult[] = [];
        if (onSearch) {
          items = await onSearch(trimmed);
        } else if (searchUrl) {
          const sep = searchUrl.includes('?') ? '&' : '?';
          const res = await fetch(`${searchUrl}${sep}q=${encodeURIComponent(trimmed)}`, {
            headers: { Accept: 'application/json' },
            signal: controller.signal,
          });
          if (res.ok) {
            const parsed: unknown = await res.json();
            if (Array.isArray(parsed)) {
              items = parsed as SearchResult[];
            }
          }
        }
        if (!cancelled) {
          setResults(items);
          setActiveIndex(0);
        }
      } catch (err) {
        if ((err as Error)?.name === 'AbortError') return;
        if (!cancelled) {
          setResults([]);
        }
      } finally {
        if (!cancelled) setLoading(false);
      }
    };

    const timer = setTimeout(() => {
      void run();
    }, 150);

    return () => {
      cancelled = true;
      clearTimeout(timer);
      controller.abort();
    };
  }, [open, query, searchUrl, onSearch]);

  const { groups, flatOrdered } = useMemo(() => {
    const byResource = new Map<string, SearchResult[]>();
    for (const item of results) {
      const key = item.resource || 'Results';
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
      builtGroups.push({ resource, items });
    }
    return { groups: builtGroups, flatOrdered: ordered };
  }, [results]);

  if (!open) return null;

  return (
    <div
      className="fg-ac-modal-backdrop"
      role="dialog"
      aria-modal="true"
      aria-label={translateUI(translations, 'global_search', 'Global search')}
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
            aria-label={translateUI(translations, 'search_placeholder', 'Search across panel resources')}
            className="fg-fo-input fg-search-input"
            autoFocus
            placeholder={translateUI(translations, 'search_placeholder', 'Search resources...')}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Escape') {
                e.preventDefault();
                e.stopPropagation();
                onClose();
              } else if (e.key === 'ArrowDown') {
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
            aria-label={translateUI(translations, 'close', 'Close global search')}
            onClick={onClose}
          >
            <FilagoIcon name="heroicon-o-x-mark" size={16} />
          </button>
        </div>

        {loading && (
          <p className="fg-search-status" role="status">
            {translateUI(translations, 'searching', 'Searching…')}
          </p>
        )}

        {!loading && query.trim().length > 0 && flatOrdered.length === 0 && (
          <p className="fg-search-status">
            {translateUI(translations, 'no_results', 'No matching records found.')}
          </p>
        )}

        <div id="fg-global-search-results" role="listbox" className="fg-search-groups">
          {groups.map((grp) => (
            <div key={grp.resource} className="fg-search-group" role="group" aria-label={formatResourceHeading(grp.resource)}>
              <div className="fg-search-group-heading">
                <FilagoIcon name="heroicon-o-folder" size={14} />
                <span>{formatResourceHeading(grp.resource)}</span>
              </div>
              <ul className="fg-search-list">
                {grp.items.map(({ result, flatIndex }) => {
                  const isActive = flatIndex === activeIndex;
                  const details = result.details ? Object.entries(result.details) : [];
                  const actions = result.actions ?? [];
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
                                <span key={k} className="fg-ta-badge" data-color="gray">
                                  {k}: {v}
                                </span>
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
                                  if (onActionSelect) {
                                    onActionSelect(result, act);
                                  } else if (act.url) {
                                    onSelect({ ...result, url: act.url });
                                  }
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
