import React, { useEffect, useRef, useState } from 'react';
import {
  isSafeLink,
  type CellValue,
  type SelectOption,
  type TableColumn,
  type TableRow,
} from '@filago/core';
import { FilagoIcon } from '../components/Icon.js';
import { CopyButton, SpaLink } from '../components/primitives.js';
import { ColorValue, IconValue, ImageValue, TextValue } from '../components/values.js';
import { useTranslate } from '../i18n.js';
import { useFilagoRegistry } from '../registry.js';

const LAYOUT_KINDS = new Set(['split', 'stack', 'panel']);

export function isLayoutColumn(column: TableColumn): boolean {
  return LAYOUT_KINDS.has(column.kind);
}

export interface TableCellProps {
  column: TableColumn;
  row: TableRow;
  hiddenColumns: string[];
  /** Saves an inline change. Without it, inline cells are read-only. */
  onChange?: (recordKey: string, column: string, value: unknown) => Promise<void> | void;
  onNavigate: (url: string) => void;
}

/** One cell of a table row or card, with the cells inside a layout column. */
export function TableCell(props: TableCellProps) {
  const { column, row, onNavigate } = props;
  const registry = useFilagoRegistry();
  if (column.kind === 'panel') return <PanelCell {...props} />;
  if (isLayoutColumn(column)) return <GroupCell {...props} />;

  const cell: CellValue = row.cells[column.key] ?? { value: '' };
  if (column.kind === 'custom' && typeof column.props?.component === 'string') {
    const Custom = registry.columns[column.props.component];
    if (Custom) return <Custom column={column} cell={cell} recordKey={row.key} />;
  }
  switch (column.kind) {
    case 'select_inline':
    case 'toggle_inline':
    case 'checkbox_inline':
    case 'text_input_inline':
      return <InlineCell {...props} cell={cell} />;
    case 'icon':
      return (
        <IconValue
          icon={cell.icon}
          text={cell.formatted}
          value={cell.value}
          props={column.props}
          color={cell.badge_color}
          label={column.label}
          tooltip={cell.tooltip}
        />
      );
    case 'image': {
      const images = cell.extra?.images as string[] | undefined;
      return (
        <ImageValue
          images={images?.length ? images : cell.formatted ? [cell.formatted] : []}
          remaining={Number(cell.extra?.remaining_count ?? 0)}
          props={column.props}
          label={column.label}
          tooltip={cell.tooltip}
          defaultSize={40}
        />
      );
    }
    case 'color':
      return <ColorValue color={cell.formatted} copyable={column.copyable} tooltip={cell.tooltip} />;
    default:
      return <TextCell column={column} cell={cell} onNavigate={onNavigate} />;
  }
}

function visibleChildren({ column, hiddenColumns }: TableCellProps): TableColumn[] {
  return (column.children ?? []).filter(({ key }) => !hiddenColumns.includes(key));
}

function PanelCell(props: TableCellProps) {
  const t = useTranslate();
  const { column } = props;
  const collapsible = column.props?.collapsible !== false;
  const [expanded, setExpanded] = useState(column.props?.collapsed === false);
  return (
    <div className="fg-col-panel">
      {collapsible && (
        <button
          type="button"
          className="fg-ac-btn fg-btn-xs"
          aria-expanded={expanded}
          onClick={() => setExpanded(!expanded)}
        >
          <FilagoIcon
            name={expanded ? 'heroicon-o-chevron-down' : 'heroicon-o-chevron-right'}
            size={14}
          />
          <span>{column.label || t('details', 'Details')}</span>
        </button>
      )}
      {(expanded || !collapsible) && (
        <div className="fg-col-panel-body">
          {visibleChildren(props).map((child) => (
            <div key={child.key} className="fg-col-panel-row">
              {child.label && <small className="fg-in-label">{child.label}</small>}
              <div>
                <TableCell {...props} column={child} />
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

function GroupCell(props: TableCellProps) {
  const { column } = props;
  const isSplit = column.kind === 'split';
  const gap = typeof column.props?.space === 'number' ? `${column.props.space * 0.25}rem` : '0.5rem';
  return (
    <div className={isSplit ? 'fg-col-split' : 'fg-col-stack'} style={{ gap }}>
      {visibleChildren(props).map((child) => (
        <div
          key={child.key}
          style={{ flex: child.props?.grow === false ? '0 0 auto' : isSplit ? '1 1 0%' : undefined }}
        >
          <TableCell {...props} column={child} />
        </div>
      ))}
    </div>
  );
}

function InlineCell({ column, row, cell, onChange }: TableCellProps & { cell: CellValue }) {
  const t = useTranslate();
  const label = t('cell_label', ':column of :record', { column: column.label, record: row.key });
  const disabled = !onChange;
  const save = (value: unknown) => void onChange?.(row.key, column.key, value);
  const value = String(cell.value ?? '');

  switch (column.kind) {
    case 'select_inline': {
      const options = (column.props?.options as SelectOption[] | undefined) ?? [];
      return (
        <select
          className="fg-fo-input"
          aria-label={label}
          disabled={disabled}
          value={value}
          onChange={(event) => save(event.target.value)}
        >
          {!options.some((option) => option.value === value) && (
            <option value={value}>{cell.formatted || value || '—'}</option>
          )}
          {options.map((option) => (
            <option key={option.value} value={option.value} disabled={option.disabled}>
              {option.label}
            </option>
          ))}
        </select>
      );
    }
    case 'toggle_inline': {
      const checked = Boolean(cell.value);
      return (
        <label className="fg-switch" data-checked={String(checked)}>
          <input
            type="checkbox"
            role="switch"
            aria-label={label}
            disabled={disabled}
            checked={checked}
            onChange={(event) => save(event.target.checked)}
          />
          <span className="fg-switch-track">
            <span className="fg-switch-thumb" />
          </span>
        </label>
      );
    }
    case 'checkbox_inline':
      return (
        <input
          type="checkbox"
          aria-label={label}
          disabled={disabled}
          checked={Boolean(cell.value)}
          onChange={(event) => save(event.target.checked)}
        />
      );
    default:
      return <InlineTextInput label={label} disabled={disabled} value={value} onCommit={save} />;
  }
}

function InlineTextInput({
  label,
  disabled,
  value,
  onCommit,
}: {
  label: string;
  disabled: boolean;
  value: string;
  onCommit: (next: string) => void;
}) {
  const [draft, setDraft] = useState(value);
  const discardRef = useRef(false);
  // The value changes back when the server rejects a change.
  useEffect(() => setDraft(value), [value]);

  return (
    <input
      type="text"
      className="fg-fo-input"
      aria-label={label}
      disabled={disabled}
      value={draft}
      onChange={(event) => setDraft(event.target.value)}
      onBlur={() => {
        if (discardRef.current) setDraft(value);
        else if (draft !== value) onCommit(draft);
        discardRef.current = false;
      }}
      onKeyDown={(event) => {
        // Blur commits the draft, unless Escape discards it.
        if (event.key === 'Enter') {
          event.preventDefault();
          event.currentTarget.blur();
        } else if (event.key === 'Escape') {
          discardRef.current = true;
          event.currentTarget.blur();
        }
      }}
    />
  );
}

function TextCell({
  column,
  cell,
  onNavigate,
}: {
  column: TableColumn;
  cell: CellValue;
  onNavigate: (url: string) => void;
}) {
  const text = cell.formatted;
  const below = cell.description_below ?? cell.description;
  let content = (
    <TextValue
      text={text}
      items={cell.extra?.items}
      props={column.props}
      badgeColor={cell.badge_color}
      icon={cell.icon}
    />
  );
  if (isSafeLink(cell.url)) {
    content =
      cell.open_in_new_tab || column.props?.open_in_new_tab ? (
        <a href={cell.url} className="fg-link" target="_blank" rel="noopener noreferrer">
          {content}
        </a>
      ) : (
        <SpaLink href={cell.url} className="fg-link" onVisit={onNavigate}>
          {content}
        </SpaLink>
      );
  }
  return (
    <div
      className="fg-cell-text"
      title={cell.tooltip}
      style={{ whiteSpace: column.wrap ? 'normal' : 'nowrap' }}
    >
      {cell.description_above && <small className="fg-cell-desc">{cell.description_above}</small>}
      <div className="fg-cell-line" style={{ flexWrap: column.wrap ? 'wrap' : 'nowrap' }}>
        {content}
        {column.copyable && text && <CopyButton text={text} />}
      </div>
      {below && <small className="fg-cell-desc">{below}</small>}
    </div>
  );
}
