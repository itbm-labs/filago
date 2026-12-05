import React, { useState } from 'react';
import type {
  ActionDescriptor,
  CellValue,
  MountFrame,
  SelectOption,
  TableColumn,
  TablePayload,
} from '@filago/core';
import { useFilagoRegistry } from '../registry.js';

export interface TableRendererProps {
  table: TablePayload;
  onSearchChange?: (search: string) => void;
  onTabChange?: (tabKey: string) => void;
  onSortChange?: (column: string, direction: 'asc' | 'desc') => void;
  onRemoveIndicator?: (removeKey: string) => void;
  onPageChange?: (page: number) => void;
  onPerPageChange?: (perPage: number) => void;
  onCursorChange?: (cursor: string) => void;
  onInlineCellChange?: (recordKey: string, column: string, value: unknown) => Promise<void> | void;
  onActionClick?: (action: ActionDescriptor, frame: MountFrame, bulkKeys?: string[]) => void;
}

export function TableRenderer({
  table,
  onSearchChange,
  onTabChange,
  onSortChange,
  onRemoveIndicator,
  onPageChange,
  onPerPageChange,
  onCursorChange,
  onInlineCellChange,
  onActionClick,
}: TableRendererProps) {
  const registry = useFilagoRegistry();
  const [selectedKeys, setSelectedKeys] = useState<string[]>([]);
  const [searchDraft, setSearchDraft] = useState(table.query.search ?? '');
  const [hiddenColumns, setHiddenColumns] = useState<string[]>([]);

  const visibleColumns = table.columns.filter((c) => c.visible && !hiddenColumns.includes(c.key));
  const allSelected = table.rows.length > 0 && selectedKeys.length === table.rows.length;

  const toggleAll = () => {
    setSelectedKeys(allSelected ? [] : table.rows.map((r) => r.key));
  };

  const toggleRow = (key: string) => {
    setSelectedKeys((prev) =>
      prev.includes(key) ? prev.filter((k) => k !== key) : [...prev, key],
    );
  };

  const renderCell = (col: TableColumn, cell: CellValue | undefined, recordKey: string) => {
    const safeCell: CellValue = cell ?? { value: '' };

    if (col.kind === 'custom' && typeof col.props?.component === 'string') {
      const CustomCol = registry.columns[col.props.component];
      if (CustomCol) {
        return <CustomCol column={col} cell={safeCell} recordKey={recordKey} />;
      }
    }

    if (col.kind === 'select_inline') {
      const options = (col.props?.options as SelectOption[] | undefined) ?? [];
      return (
        <select
          className="fg-fo-input"
          aria-label={`${col.label} for ${recordKey}`}
          value={String(safeCell.value ?? '')}
          onChange={(e) => onInlineCellChange?.(recordKey, col.key, e.target.value)}
        >
          {options.map((opt) => (
            <option key={opt.value} value={opt.value}>
              {opt.label}
            </option>
          ))}
        </select>
      );
    }

    if (col.kind === 'toggle_inline' || col.kind === 'checkbox_inline') {
      return (
        <input
          type="checkbox"
          aria-label={`${col.label} for ${recordKey}`}
          checked={Boolean(safeCell.value)}
          onChange={(e) => onInlineCellChange?.(recordKey, col.key, e.target.checked)}
        />
      );
    }

    if (col.kind === 'text_input_inline') {
      return (
        <input
          type="text"
          className="fg-fo-input"
          aria-label={`${col.label} for ${recordKey}`}
          defaultValue={String(safeCell.value ?? '')}
          onBlur={(e) => onInlineCellChange?.(recordKey, col.key, e.target.value)}
        />
      );
    }

    const text = safeCell.formatted ?? String(safeCell.value ?? '');
    if (safeCell.badge_color || col.props?.badge) {
      return (
        <span className="fg-ta-badge" data-color={safeCell.badge_color ?? 'gray'}>
          {text}
        </span>
      );
    }
    return <span>{text}</span>;
  };

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
      {table.tabs && table.tabs.length > 0 && (
        <div role="tablist" style={{ display: 'flex', gap: '0.5rem', flexWrap: 'wrap' }}>
          {table.tabs.map((tab) => (
            <button
              key={tab.key}
              type="button"
              role="tab"
              aria-selected={tab.active}
              className="fg-ac-btn"
              data-color={tab.active ? 'primary' : undefined}
              onClick={() => onTabChange?.(tab.key)}
            >
              <span>{tab.label}</span>
              {tab.badge && <span className="fg-ta-badge">{tab.badge}</span>}
            </button>
          ))}
        </div>
      )}

      <div className="fg-ta-card">
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', padding: '0.75rem 1rem', gap: '0.75rem', borderBottom: '1px solid var(--fg-border)', flexWrap: 'wrap' }}>
          <div style={{ display: 'flex', gap: '0.5rem', alignItems: 'center' }}>
            <input
              type="search"
              className="fg-fo-input"
              aria-label="Search table"
              placeholder="Search..."
              value={searchDraft}
              onChange={(e) => {
                setSearchDraft(e.target.value);
                onSearchChange?.(e.target.value);
              }}
            />
            {selectedKeys.length > 0 && table.bulk_actions?.map((act) => (
              <button
                key={act.name}
                type="button"
                className="fg-ac-btn"
                data-color={act.color}
                onClick={() => onActionClick?.(act, { action: act.name }, selectedKeys)}
              >
                {act.label} ({selectedKeys.length})
              </button>
            ))}
          </div>

          <div style={{ display: 'flex', gap: '0.5rem' }}>
            {table.columns.some((c) => c.toggleable) && (
              <details>
                <summary className="fg-ac-btn" style={{ listStyle: 'none', cursor: 'pointer' }}>
                  Columns
                </summary>
                <div className="fg-fo-section" style={{ position: 'absolute', zIndex: 20, marginTop: '0.35rem' }}>
                  {table.columns.filter((c) => c.toggleable).map((col) => (
                    <label key={col.key} style={{ display: 'flex', gap: '0.5rem', alignItems: 'center' }}>
                      <input
                        type="checkbox"
                        checked={!hiddenColumns.includes(col.key)}
                        onChange={(e) => {
                          setHiddenColumns((prev) =>
                            e.target.checked
                              ? prev.filter((key) => key !== col.key)
                              : [...prev, col.key],
                          );
                        }}
                      />
                      <span>{col.label}</span>
                    </label>
                  ))}
                </div>
              </details>
            )}
            {table.header_actions?.map((act) => (
              <button
                key={act.name}
                type="button"
                className="fg-ac-btn"
                data-color={act.color}
                onClick={() => onActionClick?.(act, { action: act.name })}
              >
                {act.label}
              </button>
            ))}
          </div>
        </div>

        {table.active_indicators && table.active_indicators.length > 0 && (
          <div style={{ display: 'flex', gap: '0.5rem', padding: '0.5rem 1rem', borderBottom: '1px solid var(--fg-border)', flexWrap: 'wrap' }}>
            {table.active_indicators.map((ind) => (
              <button
                key={ind.remove_key}
                type="button"
                className="fg-ta-badge"
                onClick={() => onRemoveIndicator?.(ind.remove_key)}
              >
                {ind.label} ×
              </button>
            ))}
          </div>
        )}

        <div style={{ overflowX: 'auto' }}>
          <table className="fg-ta-table">
            <thead>
              <tr>
                {table.bulk_actions && table.bulk_actions.length > 0 && (
                  <th style={{ width: '2.5rem' }}>
                    <input
                      type="checkbox"
                      aria-label="Select all rows"
                      checked={allSelected}
                      onChange={toggleAll}
                    />
                  </th>
                )}
                {visibleColumns.map((col) => {
                  const isSorted = table.query.sort?.column === col.key;
                  const nextDir: 'asc' | 'desc' =
                    isSorted && table.query.sort?.direction === 'asc' ? 'desc' : 'asc';
                  return (
                    <th key={col.key}>
                      {col.sortable ? (
                        <button
                          type="button"
                          style={{ background: 'none', border: 0, cursor: 'pointer', fontWeight: 600, color: 'inherit', padding: 0 }}
                          onClick={() => onSortChange?.(col.key, nextDir)}
                        >
                          {col.label}
                          {isSorted ? (table.query.sort?.direction === 'asc' ? ' ↑' : ' ↓') : ''}
                        </button>
                      ) : (
                        col.label
                      )}
                    </th>
                  );
                })}
                <th style={{ textAlign: 'end' }}>Actions</th>
              </tr>
            </thead>
            <tbody>
              {table.rows.length === 0 ? (
                <tr>
                  <td colSpan={visibleColumns.length + 2} style={{ textAlign: 'center', padding: '2rem', opacity: 0.7 }}>
                    No records found.
                  </td>
                </tr>
              ) : (
                (() => {
                  let lastGroup: string | undefined;
                  return table.rows.map((row) => {
                    const showGroup = Boolean(table.query.group_by) && row.group !== lastGroup;
                    lastGroup = row.group;
                    return (
                      <React.Fragment key={row.key}>
                        {showGroup && (
                          <tr>
                            <td
                              colSpan={visibleColumns.length + (table.bulk_actions?.length ? 2 : 1)}
                              style={{ fontWeight: 700, background: 'var(--fg-surface-muted)' }}
                            >
                              {row.group || 'Ungrouped'}
                            </td>
                          </tr>
                        )}
                        <tr>
                          {table.bulk_actions && table.bulk_actions.length > 0 && (
                            <td>
                              <input
                                type="checkbox"
                                aria-label={`Select row ${row.key}`}
                                checked={selectedKeys.includes(row.key)}
                                onChange={() => toggleRow(row.key)}
                              />
                            </td>
                          )}
                          {visibleColumns.map((col) => (
                            <td key={col.key}>{renderCell(col, row.cells[col.key], row.key)}</td>
                          ))}
                          <td style={{ textAlign: 'end', whiteSpace: 'nowrap' }}>
                            <div style={{ display: 'inline-flex', gap: '0.35rem' }}>
                              {row.actions?.map((act) =>
                                act.url && !act.opens_modal ? (
                                  <a key={act.name} href={act.url} className="fg-ac-btn" data-color={act.color}>
                                    {act.label}
                                  </a>
                                ) : (
                                  <button
                                    key={act.name}
                                    type="button"
                                    className="fg-ac-btn"
                                    data-color={act.color}
                                    onClick={() =>
                                      onActionClick?.(act, { action: act.name, record_key: row.key })
                                    }
                                  >
                                    {act.label}
                                  </button>
                                ),
                              )}
                            </div>
                          </td>
                        </tr>
                      </React.Fragment>
                    );
                  });
                })()
              )}
            </tbody>
            {table.summaries && Object.keys(table.summaries).length > 0 && (
              <tfoot>
                <tr>
                  {table.bulk_actions && table.bulk_actions.length > 0 && <td />}
                  {visibleColumns.map((col) => {
                    const items = table.summaries?.[col.key] ?? [];
                    return (
                      <td key={col.key} style={{ fontWeight: 600 }}>
                        {items.map((item) => (
                          <div key={item.key}>
                            <small style={{ opacity: 0.7 }}>{item.label}: </small>
                            {item.formatted}
                          </div>
                        ))}
                      </td>
                    );
                  })}
                  <td />
                </tr>
              </tfoot>
            )}
          </table>
        </div>

        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', padding: '0.75rem 1rem', fontSize: '0.875rem', gap: '0.75rem', flexWrap: 'wrap' }}>
          <span>
            Showing {table.rows.length} of {table.pagination.total ?? table.rows.length} results
          </span>
          <div style={{ display: 'flex', gap: '0.5rem', alignItems: 'center' }}>
            {table.pagination.per_page_options && table.pagination.per_page_options.length > 0 && (
              <label style={{ display: 'flex', gap: '0.35rem', alignItems: 'center' }}>
                <span>Per page</span>
                <select
                  className="fg-fo-input"
                  value={table.pagination.per_page}
                  onChange={(e) => onPerPageChange?.(Number(e.target.value))}
                >
                  {table.pagination.per_page_options.map((n) => (
                    <option key={n} value={n}>
                      {n}
                    </option>
                  ))}
                </select>
              </label>
            )}
            {table.pagination.mode === 'offset' && (
              <>
                <button
                  type="button"
                  className="fg-ac-btn"
                  disabled={(table.pagination.page ?? 1) <= 1}
                  onClick={() => onPageChange?.((table.pagination.page ?? 1) - 1)}
                >
                  Previous
                </button>
                <button
                  type="button"
                  className="fg-ac-btn"
                  disabled={
                    (table.pagination.page ?? 1) * table.pagination.per_page >=
                    (table.pagination.total ?? 0)
                  }
                  onClick={() => onPageChange?.((table.pagination.page ?? 1) + 1)}
                >
                  Next
                </button>
              </>
            )}
            {table.pagination.mode === 'cursor' && (
              <button
                type="button"
                className="fg-ac-btn"
                disabled={!table.pagination.next_cursor}
                onClick={() => onCursorChange?.(table.pagination.next_cursor ?? '')}
              >
                Next
              </button>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
