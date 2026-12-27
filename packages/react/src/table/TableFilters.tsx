import React, { useRef, useState } from 'react';
import type { SelectOption, TablePayload } from '@filago/core';
import { FilagoIcon } from '../components/Icon.js';
import { Badge } from '../components/primitives.js';
import { useTranslate } from '../i18n.js';
import { SchemaRenderer } from '../schema/SchemaRenderer.js';
import { useEscapeKey, useFocusTrap, useOutsideClick } from '../utils/a11y.js';
import { useDraft } from './useDraft.js';

export interface TableFiltersProps {
  table: TablePayload;
  onChange: (filters: Record<string, unknown>) => void;
  onReset?: () => void;
  onSearchOptions?: (
    path: string,
    search: string,
    filters: Record<string, unknown>,
  ) => Promise<SelectOption[]>;
}

const NO_FILTERS: Record<string, unknown> = {};

function FilterForm({
  table,
  onChange,
  onReset,
  onSearchOptions,
  onDone,
}: TableFiltersProps & { onDone?: () => void }) {
  const t = useTranslate();
  const ref = useRef<HTMLDivElement>(null);
  const [draft, setDraft] = useDraft(table.query.filters ?? NO_FILTERS, ref);
  return (
    <div ref={ref} className="fg-filters-body">
      <SchemaRenderer
        nodes={table.filters_schema?.nodes ?? []}
        state={draft}
        onChange={(_path, _value, next) => {
          setDraft(next);
          if (!table.defer_filters) onChange(next);
        }}
        onSearchOptions={
          onSearchOptions && ((path, search) => onSearchOptions(path, search, draft))
        }
      />
      <div className="fg-filters-footer">
        <button
          type="button"
          className="fg-ac-btn fg-btn-xs"
          onClick={() => {
            setDraft({});
            if (onReset) onReset();
            else onChange({});
            onDone?.();
          }}
        >
          {t('reset_filters', 'Reset')}
        </button>
        {table.defer_filters && (
          <button
            type="button"
            className="fg-ac-btn fg-btn-xs"
            data-color="primary"
            onClick={() => {
              onChange(draft);
              onDone?.();
            }}
          >
            {t('apply_filters', 'Apply filters')}
          </button>
        )}
      </div>
    </div>
  );
}

function FiltersLabel({ count }: { count: number }) {
  const t = useTranslate();
  return (
    <>
      <FilagoIcon name="heroicon-o-funnel" size={16} />
      <span>{t('filters', 'Filters')}</span>
      {count > 0 && <Badge>{count}</Badge>}
    </>
  );
}

/** The filters above the table, for the above_content and collapsible layouts. */
export function FiltersAboveTable(props: TableFiltersProps) {
  const t = useTranslate();
  const { table } = props;
  if (table.filters_schema?.layout === 'above_content') {
    return (
      <section className="fg-fo-section" aria-label={t('filters', 'Filters')}>
        <FilterForm {...props} />
      </section>
    );
  }
  return (
    <details className="fg-fo-section">
      <summary className="fg-collapsible-summary">
        <FiltersLabel count={table.active_indicators?.length ?? 0} />
      </summary>
      <div style={{ marginTop: '1rem' }}>
        <FilterForm {...props} />
      </div>
    </details>
  );
}

/** The button that opens the filters, for the dropdown and modal layouts. */
export function FiltersButton(props: TableFiltersProps) {
  const t = useTranslate();
  const { table } = props;
  const [open, setOpen] = useState(false);
  const close = () => setOpen(false);
  const popoverRef = useRef<HTMLDivElement>(null);
  const modalRef = useRef<HTMLDivElement>(null);
  const isModal = table.filters_schema?.layout === 'modal';
  useOutsideClick(popoverRef, close, open && !isModal);
  useFocusTrap(modalRef, open && isModal);
  useEscapeKey(open, close);

  return (
    <div ref={popoverRef} className="fg-dropdown">
      <button
        type="button"
        className="fg-ac-btn"
        aria-expanded={open}
        aria-haspopup={isModal ? 'dialog' : undefined}
        onClick={() => setOpen(!open)}
      >
        <FiltersLabel count={table.active_indicators?.length ?? 0} />
      </button>
      {open && !isModal && (
        <div className="fg-dropdown-panel fg-dropdown-end fg-fo-section fg-filters-popover">
          <FilterForm {...props} onDone={close} />
        </div>
      )}
      {open && isModal && (
        <div
          className="fg-ac-modal-backdrop"
          role="dialog"
          aria-modal="true"
          aria-label={t('filters', 'Filters')}
          onClick={(event) => {
            if (event.target === event.currentTarget) close();
          }}
        >
          <div ref={modalRef} className="fg-ac-modal" data-width="lg">
            <div className="fg-section-heading">
              <h2 style={{ margin: 0, fontSize: '1.125rem' }}>{t('filters', 'Filters')}</h2>
              <button
                type="button"
                className="fg-ac-btn fg-icon-btn"
                aria-label={t('close', 'Close')}
                onClick={close}
              >
                <FilagoIcon name="heroicon-o-x-mark" size={16} />
              </button>
            </div>
            <FilterForm {...props} onDone={close} />
          </div>
        </div>
      )}
    </div>
  );
}
