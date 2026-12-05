import React, { useEffect, useState } from 'react';
import type { SearchResult } from '@filago/core';

export interface GlobalSearchProps {
  open: boolean;
  searchUrl?: string;
  onSearch?: (query: string) => Promise<SearchResult[]>;
  onSelect: (result: SearchResult) => void;
  onClose: () => void;
}

export function GlobalSearch({
  open,
  searchUrl,
  onSearch,
  onSelect,
  onClose,
}: GlobalSearchProps) {
  const [query, setQuery] = useState('');
  const [results, setResults] = useState<SearchResult[]>([]);
  const [activeIndex, setActiveIndex] = useState(0);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    if (!open) return;
    if (!query.trim()) {
      setResults([]);
      return;
    }

    let cancelled = false;
    setLoading(true);

    const run = async () => {
      try {
        let items: SearchResult[] = [];
        if (onSearch) {
          items = await onSearch(query);
        } else if (searchUrl) {
          const res = await fetch(`${searchUrl}?q=${encodeURIComponent(query)}`, {
            headers: { Accept: 'application/json' },
          });
          if (res.ok) {
            items = (await res.json()) as SearchResult[];
          }
        }
        if (!cancelled) {
          setResults(items);
          setActiveIndex(0);
        }
      } finally {
        if (!cancelled) setLoading(false);
      }
    };

    const timer = setTimeout(run, 150);
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [open, query, searchUrl, onSearch]);

  if (!open) return null;

  return (
    <div
      className="fg-ac-modal-backdrop"
      role="dialog"
      aria-modal="true"
      aria-label="Global search"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div className="fg-ac-modal">
        <input
          type="search"
          role="combobox"
          aria-expanded={results.length > 0}
          aria-controls="fg-global-search-results"
          aria-label="Search across panel resources"
          className="fg-fo-input"
          autoFocus
          placeholder="Search resources..."
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Escape') {
              onClose();
            } else if (e.key === 'ArrowDown') {
              e.preventDefault();
              setActiveIndex((i) => Math.min(i + 1, Math.max(0, results.length - 1)));
            } else if (e.key === 'ArrowUp') {
              e.preventDefault();
              setActiveIndex((i) => Math.max(i - 1, 0));
            } else if (e.key === 'Enter' && results[activeIndex]) {
              e.preventDefault();
              onSelect(results[activeIndex]);
            }
          }}
        />

        {loading && <p style={{ fontSize: '0.875rem', opacity: 0.7 }}>Searching...</p>}

        <ul id="fg-global-search-results" role="listbox" style={{ listStyle: 'none', padding: 0, marginTop: '0.75rem' }}>
          {results.map((r, idx) => (
            <li key={`${r.resource}-${r.url}-${idx}`} role="option" aria-selected={idx === activeIndex}>
              <button
                type="button"
                className="fg-ac-btn"
                style={{ width: '100%', justifyContent: 'space-between', marginBottom: '0.35rem' }}
                onClick={() => onSelect(r)}
              >
                <span>{r.title}</span>
                <small style={{ opacity: 0.7 }}>{r.resource}</small>
              </button>
            </li>
          ))}
        </ul>
      </div>
    </div>
  );
}
