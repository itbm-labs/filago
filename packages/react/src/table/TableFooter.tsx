import React from 'react';
import type { PaginationState } from '@filago/core';
import { useTranslate } from '../i18n.js';

function pageItems(current: number, totalPages: number): Array<number | 'ellipsis'> {
  if (totalPages <= 7) return Array.from({ length: totalPages }, (_, index) => index + 1);
  const start = Math.max(2, current - 1);
  const end = Math.min(totalPages - 1, current + 1);
  const items: Array<number | 'ellipsis'> = [1];
  if (start > 2) items.push('ellipsis');
  for (let page = start; page <= end; page++) items.push(page);
  if (end < totalPages - 1) items.push('ellipsis');
  items.push(totalPages);
  return items;
}

/** The number of records, the page size, and the page links of a table. */
export function TableFooter({
  pagination,
  rowCount,
  onPageChange,
  onPerPageChange,
  onCursorChange,
}: {
  pagination: PaginationState;
  rowCount: number;
  onPageChange?: (page: number) => void;
  onPerPageChange?: (perPage: number) => void;
  onCursorChange?: (cursor: string) => void;
}) {
  const t = useTranslate();
  const { mode, total, per_page, per_page_options = [], next_cursor } = pagination;
  return (
    <div className="fg-ta-footer">
      <span>
        {total === undefined
          ? t('showing_records', 'Showing :count records', { count: rowCount })
          : t('showing_of', 'Showing :count of :total records', { count: rowCount, total })}
      </span>
      <div className="fg-ta-toolbar-group">
        {onPerPageChange && per_page_options.length > 0 && (
          <label className="fg-toolbar-inline-label">
            <span>{t('per_page', 'Per page')}</span>
            <select
              className="fg-fo-input"
              style={{ width: 'auto' }}
              value={per_page}
              onChange={(event) => onPerPageChange(Number(event.target.value))}
            >
              {per_page_options.map((size) => (
                <option key={size} value={size}>
                  {size}
                </option>
              ))}
            </select>
          </label>
        )}
        {mode === 'offset' && onPageChange && (
          <PageLinks pagination={pagination} onPageChange={onPageChange} />
        )}
        {mode === 'cursor' && onCursorChange && (
          <button
            type="button"
            className="fg-ac-btn"
            disabled={!next_cursor}
            onClick={() => onCursorChange(next_cursor ?? '')}
          >
            {t('next', 'Next')}
          </button>
        )}
      </div>
    </div>
  );
}

function PageLinks({
  pagination: { page: current = 1, per_page, total = 0 },
  onPageChange,
}: {
  pagination: PaginationState;
  onPageChange: (page: number) => void;
}) {
  const t = useTranslate();
  const totalPages = Math.max(1, Math.ceil(total / Math.max(1, per_page)));
  return (
    <nav className="fg-pagination" aria-label={t('pagination', 'Pagination')}>
      <button
        type="button"
        className="fg-ac-btn"
        disabled={current <= 1}
        onClick={() => onPageChange(current - 1)}
      >
        {t('previous', 'Previous')}
      </button>
      {totalPages > 1 &&
        pageItems(current, totalPages).map((item, index) =>
          item === 'ellipsis' ? (
            <span key={`e-${index}`} className="fg-pagination-ellipsis" aria-hidden="true">
              …
            </span>
          ) : (
            <button
              key={item}
              type="button"
              className="fg-ac-btn fg-pagination-page"
              data-color={item === current ? 'primary' : undefined}
              aria-current={item === current ? 'page' : undefined}
              onClick={() => {
                if (item !== current) onPageChange(item);
              }}
            >
              {item}
            </button>
          ),
        )}
      <button
        type="button"
        className="fg-ac-btn"
        disabled={current >= totalPages}
        onClick={() => onPageChange(current + 1)}
      >
        {t('next', 'Next')}
      </button>
    </nav>
  );
}
