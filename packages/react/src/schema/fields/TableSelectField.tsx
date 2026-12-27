import React, { useRef, useState } from 'react';
import type { SchemaNode } from '@filago/core';
import { FilagoIcon } from '../../components/Icon.js';
import { useTranslate } from '../../i18n.js';
import { useEscapeKey, useFocusTrap } from '../../utils/a11y.js';
import { stringProp, useField } from '../context.js';
import { OptionsStatus } from './SelectField.js';
import { SelectedChip } from './SelectedChip.js';
import { toSelectedValues, useOptions } from './options.js';

/** Selects records from a table, in the form or in a modal. */
export function TableSelectField({ node }: { node: SchemaNode }) {
  const isModal = node.kind === 'modal_table_select';
  const [open, setOpen] = useState(false);
  const [search, setSearch] = useState('');
  const field = useField(node);
  const isActive = isModal ? open : search !== '' || Boolean(node.props?.async_options);
  const found = useOptions(node, field.path, search, isActive);
  const isMultiple = Boolean(node.props?.multiple);
  const selected = toSelectedValues(field.value);

  const close = () => {
    setOpen(false);
    field.blur();
  };
  const toggle = (key: string) => {
    if (isMultiple) {
      field.set(
        selected.includes(key) ? selected.filter((other) => other !== key) : [...selected, key],
      );
      return;
    }
    field.set(key);
    if (isModal) close();
    else field.blur();
  };

  const table = (
    <OptionTable
      node={node}
      search={search}
      onSearch={setSearch}
      found={found}
      selected={selected}
      isMultiple={isMultiple}
      onToggle={toggle}
    />
  );
  if (!isModal) return table;

  return (
    <ModalPicker
      node={node}
      open={open}
      onOpen={() => {
        setSearch('');
        setOpen(true);
      }}
      onClose={close}
      chips={selected.map((key) => (
        <SelectedChip
          key={key}
          option={found.optionOf(key)}
          onRemove={
            node.disabled
              ? undefined
              : () => field.set(isMultiple ? selected.filter((other) => other !== key) : '')
          }
        />
      ))}
    >
      {table}
    </ModalPicker>
  );
}

function OptionTable({
  node,
  search,
  onSearch,
  found: { options, searching, error },
  selected,
  isMultiple,
  onToggle,
}: {
  node: SchemaNode;
  search: string;
  onSearch: (search: string) => void;
  found: ReturnType<typeof useOptions>;
  selected: string[];
  isMultiple: boolean;
  onToggle: (key: string) => void;
}) {
  const t = useTranslate();
  const { id } = useField(node);
  return (
    <div className="fg-table-select">
      <div className="fg-search-inline">
        <FilagoIcon name="heroicon-o-magnifying-glass" size={15} />
        <input
          type="search"
          className="fg-fo-input"
          placeholder={t('search_placeholder', 'Search…')}
          aria-label={t('search_options', 'Search options')}
          value={search}
          onChange={(event) => onSearch(event.target.value)}
          onKeyDown={(event) => {
            // Enter must not submit the form.
            if (event.key === 'Enter') event.preventDefault();
          }}
        />
      </div>
      <OptionsStatus searching={searching} error={error} count={options.length} />
      {options.length > 0 && (
        <div className="fg-ta-card" style={{ maxHeight: '16rem', overflow: 'auto' }}>
          <table className="fg-ta-table">
            <thead>
              <tr>
                <th className="fg-ta-narrow" />
                <th>{t('name', 'Name')}</th>
                <th>{t('details', 'Details')}</th>
              </tr>
            </thead>
            <tbody>
              {options.map((option) => {
                const isDisabled = node.disabled || option.disabled;
                return (
                  <tr
                    key={option.value}
                    data-clickable={isDisabled ? undefined : 'true'}
                    onClick={(event) => {
                      const isInput = (event.target as HTMLElement).tagName === 'INPUT';
                      if (!isDisabled && !isInput) onToggle(option.value);
                    }}
                  >
                    <td>
                      <input
                        type={isMultiple ? 'checkbox' : 'radio'}
                        name={`${id}_option`}
                        checked={selected.includes(option.value)}
                        disabled={isDisabled}
                        aria-label={option.label}
                        onChange={() => onToggle(option.value)}
                      />
                    </td>
                    <td>
                      <span className="fg-cell-line">
                        {option.icon && <FilagoIcon name={option.icon} size={14} />}
                        <span>{option.label}</span>
                      </span>
                    </td>
                    <td className="fg-muted">{option.description ?? option.value}</td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}

function ModalPicker({
  node,
  open,
  onOpen,
  onClose,
  chips,
  children,
}: {
  node: SchemaNode;
  open: boolean;
  onOpen: () => void;
  onClose: () => void;
  chips: React.ReactNode[];
  children: React.ReactNode;
}) {
  const t = useTranslate();
  const { control } = useField(node);
  const dialogRef = useRef<HTMLDivElement>(null);
  useFocusTrap(dialogRef, open);
  useEscapeKey(open, onClose);
  const title = node.label ?? t('select_record', 'Select a record');

  return (
    <div className="fg-ta-toolbar-group">
      {chips.length > 0 ? (
        chips
      ) : (
        <span className="fg-muted">{node.placeholder ?? t('nothing_selected', 'Nothing selected')}</span>
      )}
      <button
        type="button"
        className="fg-ac-btn fg-btn-xs"
        id={control.id}
        disabled={control.disabled}
        aria-describedby={control['aria-describedby']}
        onClick={onOpen}
      >
        <FilagoIcon name="heroicon-o-magnifying-glass" size={14} />
        <span>{stringProp(node, 'select_action_label') ?? t('select', 'Select')}</span>
      </button>

      {open && (
        <div
          className="fg-ac-modal-backdrop"
          role="dialog"
          aria-modal="true"
          aria-label={title}
          onClick={(event) => {
            if (event.target === event.currentTarget) onClose();
          }}
        >
          <div ref={dialogRef} className="fg-ac-modal" data-width="lg">
            <div className="fg-section-heading">
              <h3 className="fg-modal-heading">{title}</h3>
              <button
                type="button"
                className="fg-ac-btn fg-icon-btn"
                aria-label={t('close', 'Close')}
                onClick={onClose}
              >
                <FilagoIcon name="heroicon-o-x-mark" size={16} />
              </button>
            </div>
            {children}
            <div className="fg-modal-footer">
              <button type="button" className="fg-ac-btn" data-color="primary" onClick={onClose}>
                {t('done', 'Done')}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
