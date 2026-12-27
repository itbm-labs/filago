import React, { useRef, useState } from 'react';
import type { SchemaNode } from '@filago/core';
import { FilagoIcon } from '../../components/Icon.js';
import { useTranslate } from '../../i18n.js';
import { stringProp, useField } from '../context.js';

interface Row {
  id: number;
  key: string;
  value: string;
}

function toObject(rows: Row[]): Record<string, string> {
  return Object.fromEntries(
    rows.filter((row) => row.key.trim()).map((row) => [row.key.trim(), row.value]),
  );
}

function isSameObject(a: Record<string, string>, b: Record<string, string>): boolean {
  const keys = Object.keys(a);
  return keys.length === Object.keys(b).length && keys.every((key) => a[key] === b[key]);
}

/** Edits an object with text values as a table of keys and values. */
export function KeyValueField({ node }: { node: SchemaNode }) {
  const t = useTranslate();
  const { value, readOnly, set, blur } = useField(node);
  const nextIdRef = useRef(1);
  const newRow = (key = '', rowValue = ''): Row => ({ id: nextIdRef.current++, key, value: rowValue });
  const current: Record<string, string> = Object.fromEntries(
    value && typeof value === 'object' && !Array.isArray(value)
      ? Object.entries(value).map(([key, item]) => [key, String(item ?? '')])
      : [],
  );
  const toRows = () => Object.entries(current).map(([key, item]) => newRow(key, item));

  // The rows keep what an object cannot: rows without a key, and two rows with the same key.
  const [rows, setRows] = useState(toRows);
  const [shownValue, setShownValue] = useState(value);
  if (value !== shownValue) {
    setShownValue(value);
    if (!isSameObject(toObject(rows), current)) setRows(toRows());
  }

  const isLocked = Boolean(node.disabled) || readOnly;
  const canEditKeys = !isLocked && node.props?.editable_keys !== false;
  const canEditValues = !isLocked && node.props?.editable_values !== false;
  const keyLabel = stringProp(node, 'key_label') ?? t('key', 'Key');
  const valueLabel = stringProp(node, 'value_label') ?? t('value', 'Value');
  const removeLabel = stringProp(node, 'delete_action_label') ?? t('remove_row', 'Remove row');

  const change = (next: Row[]) => {
    setRows(next);
    set(toObject(next));
  };
  const cell = (row: Row, name: 'key' | 'value', label: string, canEdit: boolean) => (
    <td>
      <input
        type="text"
        className="fg-fo-input"
        aria-label={label}
        disabled={!canEdit}
        value={row[name]}
        onChange={(event) =>
          change(
            rows.map((other) =>
              other.id === row.id ? { ...other, [name]: event.target.value } : other,
            ),
          )
        }
        onBlur={blur}
      />
    </td>
  );

  return (
    <div className="fg-kv-editor">
      <table className="fg-ta-table fg-kv-table">
        <thead>
          <tr>
            <th>{keyLabel}</th>
            <th>{valueLabel}</th>
            <th className="fg-ta-narrow" />
          </tr>
        </thead>
        <tbody>
          {rows.length === 0 && (
            <tr>
              <td colSpan={3} className="fg-muted">
                {t('no_items', 'No items yet')}
              </td>
            </tr>
          )}
          {rows.map((row) => (
            <tr key={row.id}>
              {cell(row, 'key', keyLabel, canEditKeys)}
              {cell(row, 'value', valueLabel, canEditValues)}
              <td>
                <button
                  type="button"
                  className="fg-ac-btn fg-icon-btn fg-btn-xs"
                  aria-label={removeLabel}
                  title={removeLabel}
                  disabled={!canEditKeys}
                  onClick={() => change(rows.filter((other) => other.id !== row.id))}
                >
                  <FilagoIcon name="heroicon-o-trash" size={14} />
                </button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {canEditKeys && (
        <button
          type="button"
          className="fg-ac-btn fg-btn-xs fg-add-btn"
          onClick={() => setRows([...rows, newRow()])}
        >
          <FilagoIcon name="heroicon-o-plus" size={13} />
          <span>{stringProp(node, 'add_action_label') ?? t('add_row', 'Add row')}</span>
        </button>
      )}
    </div>
  );
}
