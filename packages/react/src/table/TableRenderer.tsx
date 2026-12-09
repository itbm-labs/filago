import React, { useEffect, useMemo, useRef, useState } from 'react';
import type {
  ActionDescriptor,
  CellValue,
  MountFrame,
  SelectOption,
  TableColumn,
  TablePayload,
  TableRow,
} from '@filago/core';
import { useFilagoRegistry, useFilagoRouter } from '../registry.js';
import { FilagoIcon } from '../components/Icon.js';
import { useDetailsOutsideClose, useFocusTrap, useOutsideClick } from '../utils/a11y.js';
import {
  copyTextToClipboard,
  parsePollIntervalMs,
  renderSafeMarkdown,
  resolveResponsiveCount,
  semanticColorText,
  translateUI,
} from '../utils/helpers.js';
import { sanitizeHtml } from '../utils/sanitize.js';
import { SchemaRenderer } from '../schema/SchemaRenderer.js';

export interface TableActionClickOptions {
  selectAll?: boolean;
}

export interface TableRendererProps {
  table: TablePayload;
  translations?: Record<string, string>;
  onSearchChange?: (search: string) => void;
  onTabChange?: (tabKey: string) => void;
  onSortChange?: (column: string, direction: 'asc' | 'desc') => void;
  onSortClear?: () => void;
  onRemoveIndicator?: (removeKey: string) => void;
  onPageChange?: (page: number) => void;
  onPerPageChange?: (perPage: number) => void;
  onCursorChange?: (cursor: string) => void;
  onInlineCellChange?: (recordKey: string, column: string, value: unknown) => Promise<void> | void;
  onActionClick?: (
    action: ActionDescriptor,
    frame: MountFrame,
    bulkKeys?: string[],
    options?: TableActionClickOptions,
  ) => void;
  onFiltersChange?: (filters: Record<string, unknown>) => void;
  onResetFilters?: () => void;
  onGroupByChange?: (groupBy: string) => void;
  onReorderRows?: (orderedKeys: string[]) => Promise<void> | void;
  onHiddenColumnsChange?: (hiddenColumns: string[]) => void;
  onRowNavigate?: (url: string) => void;
  onPoll?: () => void;
}

function deriveHiddenColumns(table: TablePayload): string[] {
  const hidden = new Set<string>(table.hidden_columns ?? []);
  const walk = (cols: TableColumn[]) => {
    for (const c of cols) {
      if (!c.visible) hidden.add(c.key);
      if (c.children?.length) walk(c.children);
    }
  };
  walk(table.columns ?? []);
  return Array.from(hidden);
}

function buildPaginationPages(current: number, totalPages: number): Array<number | 'ellipsis'> {
  if (totalPages <= 7) {
    return Array.from({ length: totalPages }, (_, i) => i + 1);
  }
  const pages: Array<number | 'ellipsis'> = [1];
  const start = Math.max(2, current - 1);
  const end = Math.min(totalPages - 1, current + 1);
  if (start > 2) pages.push('ellipsis');
  for (let p = start; p <= end; p++) pages.push(p);
  if (end < totalPages - 1) pages.push('ellipsis');
  pages.push(totalPages);
  return pages;
}

function collectToggleableColumns(cols: TableColumn[]): TableColumn[] {
  const out: TableColumn[] = [];
  for (const c of cols) {
    if (c.toggleable) out.push(c);
    if (c.children?.length) out.push(...collectToggleableColumns(c.children));
  }
  return out;
}

function CellCopyButton({ text }: { text: string }) {
  const [copied, setCopied] = useState(false);
  return (
    <button
      type="button"
      className="fg-ac-btn fg-icon-btn fg-btn-xs"
      aria-label={copied ? 'Copied' : 'Copy value'}
      title={copied ? 'Copied!' : 'Copy'}
      onClick={(e) => {
        e.stopPropagation();
        void copyTextToClipboard(text).then((ok) => {
          if (ok) {
            setCopied(true);
            setTimeout(() => setCopied(false), 1400);
          }
        });
      }}
    >
      <FilagoIcon
        name={copied ? 'heroicon-o-clipboard-document-check' : 'heroicon-o-clipboard'}
        size={13}
      />
    </button>
  );
}

function InlineTextCell({
  label,
  recordKey,
  value,
  onCommit,
}: {
  label: string;
  recordKey: string;
  value: string;
  onCommit: (next: string) => void;
}) {
  const [draft, setDraft] = useState(value);

  // Sync controlled draft whenever authoritative cell value changes (including rollback!)
  useEffect(() => {
    setDraft(value);
  }, [value]);

  return (
    <input
      type="text"
      className="fg-fo-input"
      aria-label={`${label} for ${recordKey}`}
      value={draft}
      onClick={(e) => e.stopPropagation()}
      onChange={(e) => setDraft(e.target.value)}
      onBlur={() => {
        if (draft !== value) onCommit(draft);
      }}
      onKeyDown={(e) => {
        if (e.key === 'Enter') {
          e.preventDefault();
          if (draft !== value) onCommit(draft);
          e.currentTarget.blur();
        } else if (e.key === 'Escape') {
          setDraft(value);
          e.currentTarget.blur();
        }
      }}
    />
  );
}

function ActionButtonOrGroup({
  action,
  recordKey,
  bulkKeys,
  bulkCountLabel,
  selectAll,
  onActionClick,
  onNavigate,
}: {
  action: ActionDescriptor;
  recordKey?: string;
  bulkKeys?: string[];
  bulkCountLabel?: string;
  selectAll?: boolean;
  onActionClick?: TableRendererProps['onActionClick'];
  onNavigate: (url: string) => void;
}) {
  const trigger = (act: ActionDescriptor) => {
    if (act.disabled) return;
    if (act.url && !act.opens_modal) {
      onNavigate(act.url);
      return;
    }
    onActionClick?.(
      act,
      { action: act.name, ...(recordKey ? { record_key: recordKey } : {}) },
      bulkKeys,
      selectAll ? { selectAll: true } : undefined,
    );
  };

  const detailsRef = useRef<HTMLDetailsElement>(null);

  useEffect(() => {
    if (!action.group || action.group.length === 0) return;
    const onDocClick = (e: MouseEvent) => {
      const el = detailsRef.current;
      if (el && el.open && !el.contains(e.target as Node)) {
        el.open = false;
      }
    };
    const onKeyDown = (e: KeyboardEvent) => {
      const el = detailsRef.current;
      if (e.key === 'Escape' && el && el.open) {
        el.open = false;
      }
    };
    document.addEventListener('click', onDocClick);
    document.addEventListener('keydown', onKeyDown);
    return () => {
      document.removeEventListener('click', onDocClick);
      document.removeEventListener('keydown', onKeyDown);
    };
  }, [action.group]);

  const closeMenu = () => {
    if (detailsRef.current) detailsRef.current.open = false;
  };

  if (action.group && action.group.length > 0) {
    return (
      <details ref={detailsRef} className="fg-dropdown" onClick={(e) => e.stopPropagation()}>
        <summary
          className="fg-ac-btn fg-btn-xs"
          data-color={action.color}
          aria-label={action.a11y_label ?? action.label}
        >
          <FilagoIcon name={action.icon || 'heroicon-m-ellipsis-vertical'} size={15} />
          {action.label && <span>{action.label}</span>}
          {action.badge && (
            <span className="fg-ta-badge" data-color={action.badge_color ?? 'primary'}>
              {action.badge}
            </span>
          )}
        </summary>
        <div className="fg-dropdown-panel fg-dropdown-end fg-fo-section">
          {action.group.map((sub) =>
            sub.url && !sub.opens_modal && !sub.disabled ? (
              <a
                key={sub.name}
                href={sub.url}
                className="fg-dropdown-item"
                data-color={sub.color}
                onClick={(e) => {
                  e.preventDefault();
                  e.stopPropagation();
                  closeMenu();
                  onNavigate(sub.url!);
                }}
              >
                {sub.icon && <FilagoIcon name={sub.icon} size={15} />}
                <span>{sub.label}</span>
                {sub.badge && (
                  <span className="fg-ta-badge" data-color={sub.badge_color ?? 'primary'}>
                    {sub.badge}
                  </span>
                )}
              </a>
            ) : (
              <button
                key={sub.name}
                type="button"
                className="fg-dropdown-item"
                data-color={sub.color}
                disabled={sub.disabled}
                onClick={(e) => {
                  e.stopPropagation();
                  closeMenu();
                  trigger(sub);
                }}
              >
                {sub.icon && <FilagoIcon name={sub.icon} size={15} />}
                <span>{sub.label}</span>
                {sub.badge && (
                  <span className="fg-ta-badge" data-color={sub.badge_color ?? 'primary'}>
                    {sub.badge}
                  </span>
                )}
              </button>
            ),
          )}
        </div>
      </details>
    );
  }

  if (action.url && !action.opens_modal && !action.disabled) {
    return (
      <a
        href={action.url}
        className="fg-ac-btn"
        data-color={action.color}
        aria-label={action.a11y_label}
        onClick={(e) => {
          e.stopPropagation();
          if (!e.metaKey && !e.ctrlKey && !e.shiftKey && e.button === 0) {
            e.preventDefault();
            onNavigate(action.url!);
          }
        }}
      >
        {action.icon && <FilagoIcon name={action.icon} size={15} />}
        <span>{bulkCountLabel ? `${action.label} (${bulkCountLabel})` : action.label}</span>
        {action.badge && (
          <span className="fg-ta-badge" data-color={action.badge_color ?? 'primary'}>
            {action.badge}
          </span>
        )}
      </a>
    );
  }

  return (
    <button
      type="button"
      className="fg-ac-btn"
      data-color={action.color}
      disabled={action.disabled}
      aria-label={action.a11y_label}
      onClick={(e) => {
        e.stopPropagation();
        trigger(action);
      }}
    >
      {action.icon && <FilagoIcon name={action.icon} size={15} />}
      <span>{bulkCountLabel ? `${action.label} (${bulkCountLabel})` : action.label}</span>
      {action.badge && (
        <span className="fg-ta-badge" data-color={action.badge_color ?? 'primary'}>
          {action.badge}
        </span>
      )}
    </button>
  );
}

export function TableRenderer({
  table,
  translations,
  onSearchChange,
  onTabChange,
  onSortChange,
  onSortClear,
  onRemoveIndicator,
  onPageChange,
  onPerPageChange,
  onCursorChange,
  onInlineCellChange,
  onActionClick,
  onFiltersChange,
  onResetFilters,
  onGroupByChange,
  onReorderRows,
  onHiddenColumnsChange,
  onRowNavigate,
  onPoll,
}: TableRendererProps) {
  const registry = useFilagoRegistry();
  const router = useFilagoRouter();

  const safeColumns = table.columns ?? [];
  const safeRows = table.rows ?? [];

  const [selectedKeys, setSelectedKeys] = useState<string[]>([]);
  const [selectAllAcross, setSelectAllAcross] = useState(false);
  const [searchDraft, setSearchDraft] = useState(table.query.search ?? '');
  const [hiddenColumns, setHiddenColumns] = useState<string[]>(() => deriveHiddenColumns(table));
  const [columnOrder, setColumnOrder] = useState<string[]>(() => {
    const defaults = safeColumns.map((c) => c.key);
    if (typeof window === 'undefined' || !table.reorderable_columns) return defaults;
    try {
      const saved = window.localStorage.getItem(`fg_col_order_${table.table_id}`);
      if (saved) {
        const parsed = JSON.parse(saved) as unknown;
        if (Array.isArray(parsed)) {
          const valid = parsed.filter((k): k is string => typeof k === 'string' && defaults.includes(k));
          const missing = defaults.filter((k) => !valid.includes(k));
          return [...valid, ...missing];
        }
      }
    } catch {
      // Ignore storage errors
    }
    return defaults;
  });
  const [filterDraft, setFilterDraft] = useState<Record<string, unknown>>(
    () => table.query.filters ?? {},
  );
  const [filterOpen, setFilterOpen] = useState(false);
  const [orderedRows, setOrderedRows] = useState<TableRow[]>(safeRows);
  const [dragKey, setDragKey] = useState<string | null>(null);
  const [collapsedGroups, setCollapsedGroups] = useState<Record<string, boolean>>({});
  const [expandedPanels, setExpandedPanels] = useState<Record<string, boolean>>({});

  const columnsMenuRef = useRef<HTMLDetailsElement | null>(null);
  const filterPopoverRef = useRef<HTMLDivElement | null>(null);
  const filterModalRef = useRef<HTMLDivElement | null>(null);

  useDetailsOutsideClose(columnsMenuRef);

  const filterLayout = table.filters_schema?.layout ?? 'dropdown';
  useOutsideClick(
    filterPopoverRef,
    () => setFilterOpen(false),
    filterOpen && filterLayout === 'dropdown',
  );
  useFocusTrap(filterModalRef, filterOpen && filterLayout === 'modal');

  useEffect(() => {
    if (!filterOpen || typeof window === 'undefined') return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        setFilterOpen(false);
      }
    };
    window.addEventListener('keydown', onKeyDown, true);
    return () => window.removeEventListener('keydown', onKeyDown, true);
  }, [filterOpen]);

  useEffect(() => {
    setOrderedRows(table.rows ?? []);
  }, [table.rows]);

  useEffect(() => {
    setSearchDraft(table.query.search ?? '');
  }, [table.query.search]);

  useEffect(() => {
    setFilterDraft(table.query.filters ?? {});
  }, [table.query.filters]);

  const hiddenKeySig = useMemo(
    () => (table.hidden_columns ?? []).join('|'),
    [table.hidden_columns],
  );
  useEffect(() => {
    setHiddenColumns(deriveHiddenColumns(table));
  }, [hiddenKeySig, table.table_id]);

  const columnKeySig = useMemo(() => safeColumns.map((c) => c.key).join('|'), [safeColumns]);
  useEffect(() => {
    const keys = safeColumns.map((c) => c.key);
    setColumnOrder((prev) => {
      const valid = prev.filter((k) => keys.includes(k));
      const missing = keys.filter((k) => !valid.includes(k));
      return [...valid, ...missing];
    });
  }, [columnKeySig]);

  // Table polling support
  useEffect(() => {
    const ms = parsePollIntervalMs(table.poll_interval);
    if (!ms || !onPoll) return;
    const timer = setInterval(() => {
      onPoll();
    }, ms);
    return () => clearInterval(timer);
  }, [table.poll_interval, onPoll]);

  const navigateUrl = (url: string) => {
    if (onRowNavigate) onRowNavigate(url);
    else router.visit(url);
  };

  const orderedColumns = useMemo(() => {
    if (!table.reorderable_columns) return safeColumns;
    const byKey = new Map(safeColumns.map((c) => [c.key, c]));
    const ordered: TableColumn[] = [];
    for (const k of columnOrder) {
      const col = byKey.get(k);
      if (col) {
        ordered.push(col);
        byKey.delete(k);
      }
    }
    for (const col of byKey.values()) ordered.push(col);
    return ordered;
  }, [safeColumns, columnOrder, table.reorderable_columns]);

  const toggleableColumns = useMemo(() => collectToggleableColumns(orderedColumns), [orderedColumns]);
  const visibleColumns = orderedColumns.filter((c) => !hiddenColumns.includes(c.key));
  const hasBulk = Boolean(table.bulk_actions && table.bulk_actions.length > 0);
  const isReorderable = Boolean(table.reorderable?.enabled);
  const totalRecords = table.pagination.total ?? orderedRows.length;
  const allPageSelected =
    orderedRows.length > 0 && orderedRows.every((r) => selectedKeys.includes(r.key));

  const toggleAll = () => {
    if (allPageSelected) {
      setSelectedKeys([]);
      setSelectAllAcross(false);
    } else {
      setSelectedKeys(orderedRows.map((r) => r.key));
      setSelectAllAcross(false);
    }
  };

  const toggleRow = (key: string) => {
    setSelectAllAcross(false);
    setSelectedKeys((prev) =>
      prev.includes(key) ? prev.filter((k) => k !== key) : [...prev, key],
    );
  };

  const handleBulkActionClick = (
    action: ActionDescriptor,
    frame: MountFrame,
    bulkKeys?: string[],
    opts?: TableActionClickOptions,
  ) => {
    onActionClick?.(action, frame, bulkKeys, opts);
    if (table.deselect_after_bulk) {
      setSelectedKeys([]);
      setSelectAllAcross(false);
    }
  };

  const commitReorder = (nextRows: TableRow[]) => {
    setOrderedRows(nextRows);
    void onReorderRows?.(nextRows.map((r) => r.key));
  };

  const moveRow = (index: number, direction: -1 | 1) => {
    const target = index + direction;
    if (target < 0 || target >= orderedRows.length) return;
    const next = [...orderedRows];
    const [moved] = next.splice(index, 1);
    next.splice(target, 0, moved);
    commitReorder(next);
  };

  const handleRowDrop = (targetKey: string) => {
    if (!dragKey || dragKey === targetKey) return;
    const fromIdx = orderedRows.findIndex((r) => r.key === dragKey);
    const toIdx = orderedRows.findIndex((r) => r.key === targetKey);
    setDragKey(null);
    if (fromIdx < 0 || toIdx < 0) return;
    const next = [...orderedRows];
    const [moved] = next.splice(fromIdx, 1);
    next.splice(toIdx, 0, moved);
    commitReorder(next);
  };

  const handleColumnToggle = (colKey: string, checked: boolean) => {
    const next = checked
      ? hiddenColumns.filter((k) => k !== colKey)
      : hiddenColumns.includes(colKey)
        ? hiddenColumns
        : [...hiddenColumns, colKey];
    setHiddenColumns(next);
    onHiddenColumnsChange?.(next);
  };

  const moveColumn = (colKey: string, direction: -1 | 1) => {
    const current = orderedColumns.map((c) => c.key);
    const idx = current.indexOf(colKey);
    const target = idx + direction;
    if (idx < 0 || target < 0 || target >= current.length) return;
    const next = [...current];
    const [moved] = next.splice(idx, 1);
    next.splice(target, 0, moved);
    setColumnOrder(next);
    try {
      if (typeof window !== 'undefined') {
        window.localStorage.setItem(`fg_col_order_${table.table_id}`, JSON.stringify(next));
      }
    } catch {
      // Ignore storage errors
    }
  };

  const renderCell = (col: TableColumn, row: TableRow): React.ReactNode => {
    const recordKey = row.key;

    // Layout columns: split, stack, panel
    if (col.kind === 'split' || col.kind === 'stack' || col.kind === 'panel') {
      const childCols = (col.children ?? []).filter((c) => !hiddenColumns.includes(c.key));
      if (col.kind === 'panel') {
        const panelKey = `${recordKey}::${col.key}`;
        const defaultCollapsed = col.props?.collapsed !== false;
        const isExpanded =
          expandedPanels[panelKey] !== undefined ? expandedPanels[panelKey] : !defaultCollapsed;
        return (
          <div className="fg-col-panel" onClick={(e) => e.stopPropagation()}>
            {col.props?.collapsible !== false && (
              <button
                type="button"
                className="fg-ac-btn fg-btn-xs"
                aria-expanded={isExpanded}
                onClick={() =>
                  setExpandedPanels((prev) => ({ ...prev, [panelKey]: !isExpanded }))
                }
              >
                <FilagoIcon
                  name={isExpanded ? 'heroicon-o-chevron-down' : 'heroicon-o-chevron-right'}
                  size={14}
                />
                <span>{col.label || 'Details'}</span>
              </button>
            )}
            {isExpanded && (
              <div className="fg-col-panel-body">
                {childCols.map((child) => (
                  <div key={child.key} className="fg-col-panel-row">
                    {child.label && <small className="fg-in-label">{child.label}</small>}
                    <div>{renderCell(child, row)}</div>
                  </div>
                ))}
              </div>
            )}
          </div>
        );
      }

      const space = typeof col.props?.space === 'number' ? `${col.props.space * 0.25}rem` : '0.5rem';
      return (
        <div
          className={col.kind === 'split' ? 'fg-col-split' : 'fg-col-stack'}
          style={{ gap: space }}
        >
          {childCols.map((child) => (
            <div
              key={child.key}
              style={{
                flex: child.props?.grow === false ? '0 0 auto' : col.kind === 'split' ? '1 1 0%' : undefined,
              }}
            >
              {renderCell(child, row)}
            </div>
          ))}
        </div>
      );
    }

    const safeCell: CellValue = row.cells[col.key] ?? { value: '' };

    if (col.kind === 'custom' && typeof col.props?.component === 'string') {
      const CustomCol = registry.columns[col.props.component];
      if (CustomCol) {
        return <CustomCol column={col} cell={safeCell} recordKey={recordKey} />;
      }
    }

    // Inline editable columns
    if (col.kind === 'select_inline') {
      const options = (col.props?.options as SelectOption[] | undefined) ?? [];
      return (
        <select
          className="fg-fo-input"
          aria-label={`${col.label} for ${recordKey}`}
          value={String(safeCell.value ?? '')}
          onClick={(e) => e.stopPropagation()}
          onChange={(e) => void onInlineCellChange?.(recordKey, col.key, e.target.value)}
        >
          {options.map((opt) => (
            <option key={opt.value} value={opt.value} disabled={opt.disabled}>
              {opt.label}
            </option>
          ))}
        </select>
      );
    }

    if (col.kind === 'toggle_inline') {
      const checked = Boolean(safeCell.value);
      return (
        <label
          className="fg-switch"
          data-checked={String(checked)}
          onClick={(e) => e.stopPropagation()}
        >
          <input
            type="checkbox"
            role="switch"
            aria-checked={checked}
            aria-label={`${col.label} for ${recordKey}`}
            checked={checked}
            onChange={(e) => void onInlineCellChange?.(recordKey, col.key, e.target.checked)}
          />
          <span className="fg-switch-track">
            <span className="fg-switch-thumb" />
          </span>
        </label>
      );
    }

    if (col.kind === 'checkbox_inline') {
      return (
        <input
          type="checkbox"
          aria-label={`${col.label} for ${recordKey}`}
          checked={Boolean(safeCell.value)}
          onClick={(e) => e.stopPropagation()}
          onChange={(e) => void onInlineCellChange?.(recordKey, col.key, e.target.checked)}
        />
      );
    }

    if (col.kind === 'text_input_inline') {
      return (
        <InlineTextCell
          label={col.label}
          recordKey={recordKey}
          value={String(safeCell.value ?? '')}
          onCommit={(val) => void onInlineCellChange?.(recordKey, col.key, val)}
        />
      );
    }

    // Icon column
    if (col.kind === 'icon') {
      const iconName =
        safeCell.icon ||
        (col.props?.boolean
          ? safeCell.value
            ? 'heroicon-o-check-circle'
            : 'heroicon-o-x-circle'
          : safeCell.formatted || String(safeCell.value ?? ''));
      return (
        <span
          title={safeCell.tooltip}
          style={{ color: semanticColorText(safeCell.badge_color), display: 'inline-flex' }}
        >
          <FilagoIcon name={iconName} size={20} aria-label={safeCell.formatted || col.label} />
        </span>
      );
    }

    // Image column
    if (col.kind === 'image') {
      const circular = Boolean(col.props?.circular);
      const square = Boolean(col.props?.square);
      const stacked = Boolean(col.props?.stacked);
      const sizePx = typeof col.props?.size === 'number' ? col.props.size : stacked ? 34 : 40;
      const ring = typeof col.props?.ring === 'number' ? col.props.ring : stacked ? 2 : 0;
      const fallback =
        typeof col.props?.default_image_url === 'string' ? col.props.default_image_url : '';
      const extraImages = Array.isArray(safeCell.extra?.images)
        ? (safeCell.extra?.images as string[])
        : null;
      const remaining =
        typeof safeCell.extra?.remaining_count === 'number' ? safeCell.extra.remaining_count : 0;
      const list =
        extraImages && extraImages.length > 0
          ? extraImages
          : safeCell.formatted
            ? [safeCell.formatted]
            : safeCell.value
              ? [String(safeCell.value)]
              : fallback
                ? [fallback]
                : [];
      if (list.length === 0) return <span style={{ opacity: 0.55 }}>—</span>;
      return (
        <div className={stacked ? 'fg-image-stack' : 'fg-image-row'} title={safeCell.tooltip}>
          {list.map((src, i) => (
            <img
              key={`${src}-${i}`}
              src={src}
              alt={col.label}
              style={{
                width:
                  typeof col.props?.width === 'string'
                    ? col.props.width
                    : `${sizePx}px`,
                height:
                  typeof col.props?.height === 'string'
                    ? col.props.height
                    : square || circular || stacked
                      ? `${sizePx}px`
                      : 'auto',
                objectFit: 'cover',
                borderRadius: circular ? '9999px' : '0.375rem',
                boxShadow: ring > 0 ? `0 0 0 ${ring}px var(--fg-surface)` : undefined,
              }}
            />
          ))}
          {remaining > 0 && (
            <span className="fg-ta-badge" data-color="gray">
              +{remaining}
            </span>
          )}
        </div>
      );
    }

    // Color column
    if (col.kind === 'color') {
      const hex = safeCell.formatted ?? String(safeCell.value ?? '');
      return (
        <span style={{ display: 'inline-flex', alignItems: 'center', gap: '0.4rem' }} title={safeCell.tooltip}>
          <span className="fg-color-swatch" style={{ backgroundColor: hex || 'transparent' }} />
          <span>{hex || '—'}</span>
          {col.copyable && hex && <CellCopyButton text={hex} />}
        </span>
      );
    }

    // Text column (default)
    const text = safeCell.formatted ?? String(safeCell.value ?? '');
    const items = Array.isArray(safeCell.extra?.items) ? (safeCell.extra?.items as string[]) : null;
    const weight = typeof col.props?.weight === 'string' ? col.props.weight : undefined;
    const fontWeight =
      weight === 'bold' ? 700 : weight === 'semibold' ? 600 : weight === 'medium' ? 500 : undefined;

    let main: React.ReactNode;
    if (items && items.length > 0 && col.props?.bulleted) {
      main = (
        <ul style={{ margin: 0, paddingInlineStart: '1.1rem' }}>
          {items.map((it, i) => (
            <li key={i}>{it}</li>
          ))}
        </ul>
      );
    } else if (items && items.length > 0 && col.props?.list_with_line_breaks) {
      main = (
        <div style={{ display: 'flex', flexDirection: 'column', gap: '0.1rem' }}>
          {items.map((it, i) => (
            <span key={i}>{it}</span>
          ))}
        </div>
      );
    } else if (col.props?.markdown && text) {
      main = (
        <div
          className="fg-markdown-inline"
          dangerouslySetInnerHTML={{ __html: renderSafeMarkdown(text) }}
        />
      );
    } else if (col.props?.html && text) {
      main = <div dangerouslySetInnerHTML={{ __html: sanitizeHtml(text) }} />;
    } else if (safeCell.badge_color || col.props?.badge) {
      main = (
        <span className="fg-ta-badge" data-color={safeCell.badge_color ?? 'gray'}>
          {safeCell.icon && <FilagoIcon name={safeCell.icon} size={13} />}
          <span>{text}</span>
        </span>
      );
    } else {
      main = (
        <span style={{ display: 'inline-flex', alignItems: 'center', gap: '0.35rem', fontWeight }}>
          {safeCell.icon && <FilagoIcon name={safeCell.icon} size={15} />}
          <span>{text}</span>
        </span>
      );
    }

    if (safeCell.url) {
      const openNew = Boolean(safeCell.open_in_new_tab || col.props?.open_in_new_tab);
      main = (
        <a
          href={safeCell.url}
          className="fg-link"
          target={openNew ? '_blank' : undefined}
          rel={openNew ? 'noopener noreferrer' : undefined}
          onClick={(e) => {
            e.stopPropagation();
            if (!openNew && !e.metaKey && !e.ctrlKey && e.button === 0) {
              e.preventDefault();
              navigateUrl(safeCell.url!);
            }
          }}
        >
          {main}
        </a>
      );
    }

    const descBelow = safeCell.description_below ?? safeCell.description;

    return (
      <div
        className="fg-cell-text"
        title={safeCell.tooltip}
        style={{
          whiteSpace: col.wrap ? 'normal' : 'nowrap',
        }}
      >
        {safeCell.description_above && (
          <small className="fg-cell-desc">{safeCell.description_above}</small>
        )}
        <div
          style={{
            display: 'inline-flex',
            alignItems: 'center',
            gap: '0.35rem',
            flexWrap: col.wrap ? 'wrap' : 'nowrap',
          }}
        >
          {main}
          {col.copyable && text && <CellCopyButton text={text} />}
        </div>
        {descBelow && <small className="fg-cell-desc">{descBelow}</small>}
      </div>
    );
  };

  const handleRowClick = (row: TableRow, e: React.MouseEvent<HTMLElement>) => {
    const target = e.target as HTMLElement | null;
    if (target?.closest('a,button,input,select,textarea,label,summary,details')) {
      return;
    }
    if (row.url) {
      navigateUrl(row.url);
    } else if (row.record_action) {
      onActionClick?.(
        { name: row.record_action, label: row.record_action, opens_modal: true },
        { action: row.record_action, record_key: row.key },
      );
    }
  };

  const filterSchema = table.filters_schema;
  const hasFilters = Boolean(filterSchema && filterSchema.nodes.length > 0);
  const activeFilterCount = table.active_indicators?.length ?? 0;

  const renderFiltersBody = (closeAfter?: () => void) => {
    if (!filterSchema) return null;
    return (
      <div className="fg-filters-body">
        <SchemaRenderer
          nodes={filterSchema.nodes}
          state={filterDraft}
          onChange={(_path, _val, next) => {
            setFilterDraft(next);
            if (!table.defer_filters) {
              onFiltersChange?.(next);
            }
          }}
        />
        <div className="fg-filters-footer">
          <button
            type="button"
            className="fg-ac-btn fg-btn-xs"
            onClick={() => {
              setFilterDraft({});
              if (onResetFilters) onResetFilters();
              else onFiltersChange?.({});
              closeAfter?.();
            }}
          >
            Reset
          </button>
          {table.defer_filters && (
            <button
              type="button"
              className="fg-ac-btn fg-btn-xs"
              data-color="primary"
              onClick={() => {
                onFiltersChange?.(filterDraft);
                closeAfter?.();
              }}
            >
              Apply filters
            </button>
          )}
        </div>
      </div>
    );
  };

  const activeGroupConfig = table.groups?.find((g) => g.key === table.query.group_by);

  const renderEmptyState = () => {
    const es = table.empty_state;
    return (
      <div className="fg-empty-state" style={{ padding: '2.5rem 1.5rem' }}>
        <FilagoIcon name={es?.icon || 'heroicon-o-table-cells'} size={32} />
        <strong style={{ marginTop: '0.5rem', display: 'block', fontSize: '1rem' }}>
          {es?.heading || 'No records found.'}
        </strong>
        {es?.description && (
          <p style={{ margin: '0.35rem 0 0', opacity: 0.75, fontSize: '0.875rem' }}>
            {es.description}
          </p>
        )}
        {es?.actions && es.actions.length > 0 && (
          <div style={{ display: 'flex', gap: '0.5rem', marginTop: '1rem', justifyContent: 'center', flexWrap: 'wrap' }}>
            {es.actions.map((act) => (
              <ActionButtonOrGroup
                key={act.name}
                action={act}
                onActionClick={onActionClick}
                onNavigate={navigateUrl}
              />
            ))}
          </div>
        )}
      </div>
    );
  };

  const colSpanTotal =
    visibleColumns.length + (hasBulk ? 1 : 0) + (isReorderable ? 1 : 0) + 1;

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
      {table.tabs && table.tabs.length > 0 && (
        <div role="tablist" className="fg-tablist">
          {table.tabs.map((tab) => (
            <button
              key={tab.key}
              type="button"
              role="tab"
              aria-selected={tab.active}
              className="fg-ac-btn"
              data-color={tab.active ? (tab.color ?? 'primary') : undefined}
              onClick={() => onTabChange?.(tab.key)}
            >
              {tab.icon && <FilagoIcon name={tab.icon} size={15} />}
              <span>{tab.label}</span>
              {tab.badge && (
                <span className="fg-ta-badge" data-color={tab.color ?? 'gray'}>
                  {tab.badge}
                </span>
              )}
            </button>
          ))}
        </div>
      )}

      {hasFilters && filterLayout === 'above_content' && (
        <div className="fg-fo-section" aria-label="Table filters">
          {renderFiltersBody()}
        </div>
      )}

      {hasFilters && filterLayout === 'collapsible' && (
        <details className="fg-fo-section">
          <summary className="fg-collapsible-summary">
            <FilagoIcon name="heroicon-o-funnel" size={16} />
            <span>Filters</span>
            {activeFilterCount > 0 && (
              <span className="fg-ta-badge" data-color="primary">
                {activeFilterCount}
              </span>
            )}
          </summary>
          <div style={{ marginTop: '1rem' }}>{renderFiltersBody()}</div>
        </details>
      )}

      <div className="fg-ta-card">
        <div className="fg-ta-toolbar">
          <div className="fg-ta-toolbar-group">
            <div className="fg-search-inline">
              <FilagoIcon name="heroicon-o-magnifying-glass" size={15} />
              <input
                type="search"
                className="fg-fo-input"
                aria-label={translateUI(translations, 'table.search_label', 'Search table')}
                placeholder={translateUI(
                  translations,
                  'table.search',
                  translateUI(translations, 'search', 'Search...'),
                )}
                value={searchDraft}
                onChange={(e) => {
                  setSearchDraft(e.target.value);
                  onSearchChange?.(e.target.value);
                }}
              />
            </div>

            {table.groups && table.groups.length > 0 && onGroupByChange && (
              <label className="fg-toolbar-inline-label">
                <span>Group</span>
                <select
                  className="fg-fo-input"
                  aria-label="Group records by"
                  value={table.query.group_by ?? ''}
                  onChange={(e) => onGroupByChange(e.target.value)}
                >
                  <option value="">None</option>
                  {table.groups.map((g) => (
                    <option key={g.key} value={g.key}>
                      {g.label}
                    </option>
                  ))}
                </select>
              </label>
            )}

            {(selectedKeys.length > 0 || selectAllAcross) &&
              table.bulk_actions?.map((act) => (
                <ActionButtonOrGroup
                  key={act.name}
                  action={act}
                  bulkKeys={selectedKeys}
                  bulkCountLabel={selectAllAcross ? String(totalRecords) : String(selectedKeys.length)}
                  selectAll={selectAllAcross}
                  onActionClick={handleBulkActionClick}
                  onNavigate={navigateUrl}
                />
              ))}
          </div>

          <div className="fg-ta-toolbar-group">
            {hasFilters && (filterLayout === 'dropdown' || filterLayout === 'modal') && (
              <div ref={filterPopoverRef} style={{ position: 'relative' }}>
                <button
                  type="button"
                  className="fg-ac-btn"
                  aria-expanded={filterOpen}
                  aria-label="Toggle table filters"
                  onClick={() => setFilterOpen((o) => !o)}
                >
                  <FilagoIcon name="heroicon-o-funnel" size={16} />
                  <span>{translateUI(translations, 'filters', 'Filters')}</span>
                  {activeFilterCount > 0 && (
                    <span className="fg-ta-badge" data-color="primary">
                      {activeFilterCount}
                    </span>
                  )}
                </button>
                {filterOpen && filterLayout === 'dropdown' && (
                  <div className="fg-dropdown-panel fg-dropdown-end fg-fo-section fg-filters-popover">
                    {renderFiltersBody(() => setFilterOpen(false))}
                  </div>
                )}
              </div>
            )}

            {(toggleableColumns.length > 0 || table.reorderable_columns) && (
              <details ref={columnsMenuRef} className="fg-dropdown">
                <summary className="fg-ac-btn" style={{ listStyle: 'none' }}>
                  <FilagoIcon name="heroicon-o-table-cells" size={15} />
                  <span>{translateUI(translations, 'columns', 'Columns')}</span>
                </summary>
                <div className="fg-dropdown-panel fg-dropdown-end fg-fo-section">
                  {(table.reorderable_columns ? orderedColumns : toggleableColumns).map((col, colIdx, list) => (
                    <div
                      key={col.key}
                      style={{
                        display: 'flex',
                        alignItems: 'center',
                        justifyContent: 'space-between',
                        gap: '0.5rem',
                        padding: '0.25rem 0.35rem',
                      }}
                    >
                      {col.toggleable ? (
                        <label className="fg-checkbox-item">
                          <input
                            type="checkbox"
                            checked={!hiddenColumns.includes(col.key)}
                            onChange={(e) => handleColumnToggle(col.key, e.target.checked)}
                          />
                          <span>{col.label}</span>
                        </label>
                      ) : (
                        <span style={{ fontSize: '0.875rem' }}>{col.label}</span>
                      )}
                      {table.reorderable_columns && (
                        <span style={{ display: 'inline-flex', gap: '0.15rem' }}>
                          <button
                            type="button"
                            className="fg-ac-btn fg-icon-btn fg-btn-xs"
                            aria-label={`Move ${col.label} left`}
                            disabled={colIdx === 0}
                            onClick={() => moveColumn(col.key, -1)}
                          >
                            <FilagoIcon name="heroicon-o-chevron-up" size={12} />
                          </button>
                          <button
                            type="button"
                            className="fg-ac-btn fg-icon-btn fg-btn-xs"
                            aria-label={`Move ${col.label} right`}
                            disabled={colIdx === list.length - 1}
                            onClick={() => moveColumn(col.key, 1)}
                          >
                            <FilagoIcon name="heroicon-o-chevron-down" size={12} />
                          </button>
                        </span>
                      )}
                    </div>
                  ))}
                </div>
              </details>
            )}

            {table.header_actions?.map((act) => (
              <ActionButtonOrGroup
                key={act.name}
                action={act}
                onActionClick={onActionClick}
                onNavigate={navigateUrl}
              />
            ))}
          </div>
        </div>

        {/* Bulk "Select all N records across all pages" banner */}
        {hasBulk &&
          table.select_all_across_pages &&
          allPageSelected &&
          totalRecords > orderedRows.length && (
            <div className="fg-ta-select-banner" role="status">
              {selectAllAcross ? (
                <>
                  <span>All {totalRecords} matching records are selected.</span>
                  <button
                    type="button"
                    className="fg-ac-btn fg-btn-xs"
                    onClick={() => {
                      setSelectedKeys([]);
                      setSelectAllAcross(false);
                    }}
                  >
                    Clear selection
                  </button>
                </>
              ) : (
                <>
                  <span>
                    All {orderedRows.length} records on this page are selected.
                  </span>
                  <button
                    type="button"
                    className="fg-ac-btn fg-btn-xs"
                    data-color="primary"
                    onClick={() => setSelectAllAcross(true)}
                  >
                    Select all {totalRecords} records
                  </button>
                </>
              )}
            </div>
          )}

        {table.active_indicators && table.active_indicators.length > 0 && (
          <div className="fg-ta-indicators">
            {table.active_indicators.map((ind) => (
              <button
                key={ind.remove_key}
                type="button"
                className="fg-ta-badge fg-indicator-btn"
                data-color="primary"
                onClick={() => onRemoveIndicator?.(ind.remove_key)}
              >
                <span>{ind.label}</span>
                <FilagoIcon name="heroicon-o-x-mark" size={12} />
              </button>
            ))}
          </div>
        )}

        {/* CardGrid mode OR standard Data Table */}
        {table.card_grid ? (
          orderedRows.length === 0 ? (
            renderEmptyState()
          ) : (
            <div
              className="fg-card-grid"
              style={{
                gridTemplateColumns: `repeat(${resolveResponsiveCount(table.card_grid, 3)}, minmax(0, 1fr))`,
              }}
            >
              {orderedRows.map((row, rIdx) => (
                <article
                  key={row.key}
                  className={
                    row.classes
                      ? `fg-fo-section fg-ta-card-item ${row.classes}`
                      : 'fg-fo-section fg-ta-card-item'
                  }
                  data-clickable={String(Boolean(row.url || row.record_action))}
                  data-trashed={row.trashed ? 'true' : undefined}
                  draggable={isReorderable}
                  onDragStart={() => setDragKey(row.key)}
                  onDragOver={(e) => {
                    if (isReorderable) e.preventDefault();
                  }}
                  onDrop={() => handleRowDrop(row.key)}
                  onClick={(e) => handleRowClick(row, e)}
                >
                  <div className="fg-card-item-header">
                    <div style={{ display: 'inline-flex', alignItems: 'center', gap: '0.5rem' }}>
                      {hasBulk && (
                        <input
                          type="checkbox"
                          aria-label={`Select row ${row.key}`}
                          checked={selectAllAcross || selectedKeys.includes(row.key)}
                          onChange={() => toggleRow(row.key)}
                        />
                      )}
                      {row.trashed && (
                        <span className="fg-ta-badge" data-color="danger">
                          Trashed
                        </span>
                      )}
                    </div>
                    {isReorderable && (
                      <div style={{ display: 'inline-flex', gap: '0.25rem' }}>
                        <button type="button" className="fg-ac-btn fg-btn-xs" aria-label="Move row up" disabled={rIdx === 0} onClick={() => moveRow(rIdx, -1)}>
                          <FilagoIcon name="heroicon-o-chevron-up" size={12} />
                        </button>
                        <button type="button" className="fg-ac-btn fg-btn-xs" aria-label="Move row down" disabled={rIdx === orderedRows.length - 1} onClick={() => moveRow(rIdx, 1)}>
                          <FilagoIcon name="heroicon-o-chevron-down" size={12} />
                        </button>
                      </div>
                    )}
                  </div>

                  <div className="fg-card-item-body">
                    {visibleColumns.map((col) => (
                      <div key={col.key} className="fg-card-item-field">
                        {col.kind !== 'split' && col.kind !== 'stack' && col.kind !== 'panel' && (
                          <span className="fg-in-label">{col.label}</span>
                        )}
                        <div>{renderCell(col, row)}</div>
                      </div>
                    ))}
                  </div>

                  {row.actions && row.actions.length > 0 && (
                    <div className="fg-card-item-actions">
                      {row.actions.map((act) => (
                        <ActionButtonOrGroup
                          key={act.name}
                          action={act}
                          recordKey={row.key}
                          onActionClick={onActionClick}
                          onNavigate={navigateUrl}
                        />
                      ))}
                    </div>
                  )}
                </article>
              ))}
            </div>
          )
        ) : (
          <div style={{ overflowX: 'auto' }}>
            <table className="fg-ta-table" data-striped={String(Boolean(table.striped))}>
              <thead>
                <tr>
                  {isReorderable && <th style={{ width: '2.75rem' }} aria-label="Reorder" />}
                  {hasBulk && (
                    <th style={{ width: '2.5rem' }}>
                      <input
                        type="checkbox"
                        aria-label="Select all rows"
                        checked={allPageSelected}
                        onChange={toggleAll}
                      />
                    </th>
                  )}
                  {visibleColumns.map((col) => {
                    const isSorted = table.query.sort?.column === col.key;
                    const sortDir = isSorted ? table.query.sort?.direction : undefined;
                    const ariaSort: 'ascending' | 'descending' | 'none' | undefined = col.sortable
                      ? isSorted
                        ? sortDir === 'asc'
                          ? 'ascending'
                          : 'descending'
                        : 'none'
                      : undefined;
                    return (
                      <th
                        key={col.key}
                        aria-sort={ariaSort}
                        style={{ textAlign: col.align }}
                      >
                        {col.sortable ? (
                          <button
                            type="button"
                            className="fg-ta-sort-btn"
                            onClick={() => {
                              if (!isSorted) {
                                onSortChange?.(col.key, 'asc');
                              } else if (sortDir === 'asc') {
                                onSortChange?.(col.key, 'desc');
                              } else if (onSortClear) {
                                onSortClear();
                              } else {
                                onSortChange?.(col.key, 'asc');
                              }
                            }}
                          >
                            <span>{col.label}</span>
                            {isSorted ? (
                              <FilagoIcon
                                name={
                                  sortDir === 'asc'
                                    ? 'heroicon-o-chevron-up'
                                    : 'heroicon-o-chevron-down'
                                }
                                size={13}
                              />
                            ) : (
                              <FilagoIcon
                                name="heroicon-o-arrows-up-down"
                                size={12}
                                style={{ opacity: 0.45 }}
                              />
                            )}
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
                {orderedRows.length === 0 ? (
                  <tr>
                    <td colSpan={colSpanTotal} style={{ padding: 0 }}>
                      {renderEmptyState()}
                    </td>
                  </tr>
                ) : (
                  (() => {
                    let lastGroup: string | undefined;
                    return orderedRows.map((row, rIdx) => {
                      const groupName = row.group || 'Ungrouped';
                      const hasGrouping = Boolean(table.query.group_by);
                      const showGroup = hasGrouping && row.group !== lastGroup;
                      lastGroup = row.group;
                      const isGroupCollapsed = Boolean(
                        hasGrouping && activeGroupConfig?.collapsible && collapsedGroups[groupName],
                      );
                      return (
                        <React.Fragment key={row.key}>
                          {showGroup && (
                            <tr className="fg-ta-group-row">
                              <td colSpan={colSpanTotal}>
                                <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '0.5rem' }}>
                                  <div>
                                    <strong>{groupName}</strong>
                                    {activeGroupConfig?.description && (
                                      <small style={{ marginInlineStart: '0.5rem', opacity: 0.75 }}>
                                        {activeGroupConfig.description}
                                      </small>
                                    )}
                                  </div>
                                  {activeGroupConfig?.collapsible && (
                                    <button
                                      type="button"
                                      className="fg-ac-btn fg-btn-xs"
                                      aria-expanded={!isGroupCollapsed}
                                      onClick={() =>
                                        setCollapsedGroups((prev) => ({
                                          ...prev,
                                          [groupName]: !prev[groupName],
                                        }))
                                      }
                                    >
                                      <FilagoIcon
                                        name={
                                          isGroupCollapsed
                                            ? 'heroicon-o-chevron-right'
                                            : 'heroicon-o-chevron-down'
                                        }
                                        size={14}
                                      />
                                      <span>{isGroupCollapsed ? 'Expand' : 'Collapse'}</span>
                                    </button>
                                  )}
                                </div>
                              </td>
                            </tr>
                          )}
                          {!isGroupCollapsed && (
                            <tr
                              className={row.classes}
                              data-clickable={String(Boolean(row.url || row.record_action))}
                              data-trashed={row.trashed ? 'true' : undefined}
                              draggable={isReorderable}
                              onDragStart={() => setDragKey(row.key)}
                              onDragOver={(e) => {
                                if (isReorderable) e.preventDefault();
                              }}
                              onDrop={() => handleRowDrop(row.key)}
                              onClick={(e) => handleRowClick(row, e)}
                            >
                              {isReorderable && (
                                <td style={{ whiteSpace: 'nowrap', width: '2.75rem' }} onClick={(e) => e.stopPropagation()}>
                                  <div style={{ display: 'inline-flex', alignItems: 'center', gap: '0.15rem' }}>
                                    <span className="fg-drag-handle" aria-hidden="true" title="Drag to reorder">
                                      <FilagoIcon name="heroicon-o-arrows-up-down" size={14} />
                                    </span>
                                    <div style={{ display: 'inline-flex', flexDirection: 'column', gap: '1px' }}>
                                      <button
                                        type="button"
                                        className="fg-ac-btn fg-btn-xs"
                                        style={{ padding: '0 0.25rem', lineHeight: 1.1 }}
                                        aria-label={`Move row ${row.key} up`}
                                        disabled={rIdx === 0}
                                        onClick={() => moveRow(rIdx, -1)}
                                      >
                                        <FilagoIcon name="heroicon-o-chevron-up" size={11} />
                                      </button>
                                      <button
                                        type="button"
                                        className="fg-ac-btn fg-btn-xs"
                                        style={{ padding: '0 0.25rem', lineHeight: 1.1 }}
                                        aria-label={`Move row ${row.key} down`}
                                        disabled={rIdx === orderedRows.length - 1}
                                        onClick={() => moveRow(rIdx, 1)}
                                      >
                                        <FilagoIcon name="heroicon-o-chevron-down" size={11} />
                                      </button>
                                    </div>
                                  </div>
                                </td>
                              )}
                              {hasBulk && (
                                <td onClick={(e) => e.stopPropagation()}>
                                  <input
                                    type="checkbox"
                                    aria-label={`Select row ${row.key}`}
                                    checked={selectAllAcross || selectedKeys.includes(row.key)}
                                    onChange={() => toggleRow(row.key)}
                                  />
                                </td>
                              )}
                              {visibleColumns.map((col, cIdx) => (
                                <td
                                  key={col.key}
                                  style={{
                                    textAlign: col.align,
                                    whiteSpace: col.wrap ? 'normal' : 'nowrap',
                                  }}
                                >
                                  <div style={{ display: 'flex', alignItems: 'center', gap: '0.45rem', justifyContent: col.align === 'end' ? 'flex-end' : col.align === 'center' ? 'center' : 'flex-start' }}>
                                    {renderCell(col, row)}
                                    {cIdx === 0 && row.trashed && (
                                      <span className="fg-ta-badge" data-color="danger">
                                        Trashed
                                      </span>
                                    )}
                                  </div>
                                </td>
                              ))}
                              <td style={{ textAlign: 'end', whiteSpace: 'nowrap' }} onClick={(e) => e.stopPropagation()}>
                                <div style={{ display: 'inline-flex', gap: '0.35rem', alignItems: 'center' }}>
                                  {row.actions?.map((act) => (
                                    <ActionButtonOrGroup
                                      key={act.name}
                                      action={act}
                                      recordKey={row.key}
                                      onActionClick={onActionClick}
                                      onNavigate={navigateUrl}
                                    />
                                  ))}
                                </div>
                              </td>
                            </tr>
                          )}
                        </React.Fragment>
                      );
                    });
                  })()
                )}
              </tbody>
              {table.summaries && Object.keys(table.summaries).length > 0 && (
                <tfoot>
                  <tr>
                    {isReorderable && <td />}
                    {hasBulk && <td />}
                    {visibleColumns.map((col) => {
                      const items = table.summaries?.[col.key] ?? [];
                      return (
                        <td key={col.key} style={{ fontWeight: 600, textAlign: col.align }}>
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
        )}

        <div className="fg-ta-footer">
          <span>
            Showing {orderedRows.length} of {totalRecords} results
          </span>
          <div style={{ display: 'flex', gap: '0.5rem', alignItems: 'center', flexWrap: 'wrap' }}>
            {table.pagination.per_page_options && table.pagination.per_page_options.length > 0 && (
              <label style={{ display: 'flex', gap: '0.35rem', alignItems: 'center' }}>
                <span>Per page</span>
                <select
                  className="fg-fo-input"
                  style={{ width: 'auto' }}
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
            {table.pagination.mode === 'offset' && (() => {
              const currentPage = table.pagination.page ?? 1;
              const perPage = Math.max(1, table.pagination.per_page || 10);
              const totalPages = Math.max(1, Math.ceil((table.pagination.total ?? 0) / perPage));
              const pageItems = buildPaginationPages(currentPage, totalPages);
              return (
                <nav className="fg-pagination" aria-label="Table pagination">
                  <button
                    type="button"
                    className="fg-ac-btn"
                    disabled={currentPage <= 1}
                    onClick={() => onPageChange?.(currentPage - 1)}
                  >
                    {translateUI(translations, 'previous', 'Previous')}
                  </button>
                  {totalPages > 1 &&
                    pageItems.map((item, idx) =>
                      item === 'ellipsis' ? (
                        <span key={`e-${idx}`} className="fg-pagination-ellipsis" aria-hidden="true">
                          …
                        </span>
                      ) : (
                        <button
                          key={item}
                          type="button"
                          className="fg-ac-btn fg-pagination-page"
                          data-color={item === currentPage ? 'primary' : undefined}
                          aria-current={item === currentPage ? 'page' : undefined}
                          onClick={() => {
                            if (item !== currentPage) onPageChange?.(item);
                          }}
                        >
                          {item}
                        </button>
                      ),
                    )}
                  <button
                    type="button"
                    className="fg-ac-btn"
                    disabled={currentPage >= totalPages}
                    onClick={() => onPageChange?.(currentPage + 1)}
                  >
                    {translateUI(translations, 'next', 'Next')}
                  </button>
                </nav>
              );
            })()}
            {table.pagination.mode === 'cursor' && (
              <button
                type="button"
                className="fg-ac-btn"
                disabled={!table.pagination.next_cursor}
                onClick={() => onCursorChange?.(table.pagination.next_cursor ?? '')}
              >
                {translateUI(translations, 'next', 'Next')}
              </button>
            )}
          </div>
        </div>
      </div>

      {/* Modal filter layout */}
      {hasFilters && filterLayout === 'modal' && filterOpen && (
        <div
          className="fg-ac-modal-backdrop"
          role="dialog"
          aria-modal="true"
          aria-label="Table filters"
          onClick={(e) => {
            if (e.target === e.currentTarget) setFilterOpen(false);
          }}
        >
          <div ref={filterModalRef} className="fg-ac-modal" data-width="lg">
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '1rem' }}>
              <h2 style={{ margin: 0, fontSize: '1.125rem' }}>
                {translateUI(translations, 'filters', 'Filters')}
              </h2>
              <button
                type="button"
                className="fg-ac-btn fg-icon-btn"
                aria-label="Close filters"
                onClick={() => setFilterOpen(false)}
              >
                <FilagoIcon name="heroicon-o-x-mark" size={16} />
              </button>
            </div>
            {renderFiltersBody(() => setFilterOpen(false))}
          </div>
        </div>
      )}
    </div>
  );
}
