import React, { useEffect, useRef, useState } from 'react';
import type { SchemaNode, SelectOption } from '@filago/core';
import { FilagoIcon } from '../../components/Icon.js';
import { useTranslate } from '../../i18n.js';
import { scrollIntoView, useOutsideClick } from '../../utils/a11y.js';
import { semanticColorText } from '../../utils/helpers.js';
import { sanitizeHtml } from '../../utils/sanitize.js';
import { listProp, useField } from '../context.js';
import { SelectedChip } from './SelectedChip.js';
import { toSelectedValues, useOptions } from './options.js';

/** A native select for plain options, or else a menu with search, icons, and chips. */
export function SelectField({ node }: { node: SchemaNode }) {
  const props = node.props ?? {};
  const isPlain = !listProp<SelectOption>(node, 'options').some(
    (option) => option.icon || option.color || option.description,
  );
  const needsMenu =
    props.multiple ||
    props.searchable ||
    props.async_options ||
    props.allow_html ||
    props.native === false;
  return isPlain && !needsMenu ? <NativeSelect node={node} /> : <SelectMenu node={node} />;
}

function NativeSelect({ node }: { node: SchemaNode }) {
  const t = useTranslate();
  const { control, value, set, blur } = useField(node);
  return (
    <select
      {...control}
      className="fg-fo-input"
      value={String(value ?? '')}
      onChange={(event) => set(event.target.value)}
      onBlur={blur}
    >
      <option value="" disabled={node.props?.selectable_placeholder === false}>
        {node.placeholder ?? t('select_option', 'Select an option')}
      </option>
      {listProp<SelectOption>(node, 'options').map((option) => (
        <option key={option.value} value={option.value} disabled={option.disabled}>
          {option.label}
        </option>
      ))}
    </select>
  );
}

function SelectMenu({ node }: { node: SchemaNode }) {
  const t = useTranslate();
  const { id, path, control, value, set, blur } = useField(node);
  const isMultiple = Boolean(node.props?.multiple);
  const isSearchable = Boolean(node.props?.searchable || node.props?.async_options);
  const canClear = !node.disabled && node.props?.selectable_placeholder !== false;

  const [open, setOpen] = useState(false);
  const [search, setSearch] = useState('');
  const [active, setActive] = useState(-1);
  const containerRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const { options, optionOf, searching, error } = useOptions(node, path, search, open);
  const selected = toSelectedValues(value);
  const activeId = open && options[active] ? `${id}_opt_${active}` : undefined;

  useEffect(() => {
    if (activeId) document.getElementById(activeId)?.scrollIntoView?.({ block: 'nearest' });
  }, [activeId]);

  const openMenu = () => {
    setOpen(true);
    setSearch('');
    setActive(options.findIndex((option) => selected.includes(option.value)));
  };
  const closeMenu = () => {
    setOpen(false);
    blur();
  };
  useOutsideClick(containerRef, closeMenu, open);

  const toggle = (option: SelectOption) => {
    if (option.disabled) return;
    if (isMultiple) {
      set(
        selected.includes(option.value)
          ? selected.filter((other) => other !== option.value)
          : [...selected, option.value],
      );
      return;
    }
    set(option.value);
    closeMenu();
    triggerRef.current?.focus();
  };

  /** Moves the active option in steps of delta, starts again at the ends, and skips disabled ones. */
  const moveActive = (from: number, delta: 1 | -1) => {
    for (let step = 0; step < options.length; step++) {
      const next = (from + delta * step + options.length * 2) % options.length;
      if (!options[next].disabled) {
        setActive(next);
        return;
      }
    }
  };

  const onKeyDown = (event: React.KeyboardEvent) => {
    if (node.disabled) return;
    if (!open) {
      if (event.key !== 'ArrowDown' && event.key !== 'ArrowUp') return;
      event.preventDefault();
      openMenu();
      return;
    }
    switch (event.key) {
      case 'Escape':
        closeMenu();
        triggerRef.current?.focus();
        break;
      case 'ArrowDown':
        moveActive(active + 1, 1);
        break;
      case 'ArrowUp':
        moveActive(active < 0 ? options.length - 1 : active - 1, -1);
        break;
      case 'Enter':
        // Enter must not submit the form while the menu is open.
        if (options[active]) toggle(options[active]);
        break;
      case 'Tab':
        closeMenu();
        return;
      default:
        return;
    }
    event.preventDefault();
    event.stopPropagation();
  };

  const comboboxProps = {
    role: 'combobox',
    'aria-expanded': open,
    'aria-haspopup': 'listbox',
    'aria-controls': open ? `${id}_listbox` : undefined,
    'aria-activedescendant': activeId,
  } as const;
  const placeholder = node.placeholder ?? t('select_option', 'Select an option');

  return (
    <div ref={containerRef} className="fg-select" onKeyDown={onKeyDown}>
      <div className="fg-fo-input fg-select-trigger" data-disabled={String(Boolean(node.disabled))}>
        <div className="fg-select-values">
          {isMultiple &&
            selected.map((key) => (
              <SelectedChip
                key={key}
                option={optionOf(key)}
                onRemove={
                  node.disabled ? undefined : () => set(selected.filter((other) => other !== key))
                }
              />
            ))}
          <button
            ref={triggerRef}
            type="button"
            className="fg-select-trigger-btn"
            id={control.id}
            disabled={control.disabled}
            aria-invalid={control['aria-invalid']}
            aria-describedby={control['aria-describedby']}
            aria-required={node.required}
            aria-labelledby={node.label ? `${id}_label ${id}` : undefined}
            aria-label={node.label ? undefined : placeholder}
            {...comboboxProps}
            onClick={() => (open ? closeMenu() : openMenu())}
          >
            {selected.length === 0 ? (
              <span className="fg-select-placeholder">{placeholder}</span>
            ) : (
              !isMultiple && <OptionLabel node={node} option={optionOf(selected[0])} />
            )}
          </button>
        </div>
        {canClear && selected.length > 0 && (
          <button
            type="button"
            className="fg-chip-remove"
            aria-label={t('clear_selection', 'Clear selection')}
            onClick={() => {
              set(isMultiple ? [] : '');
              blur();
            }}
          >
            <FilagoIcon name="heroicon-o-x-mark" size={14} />
          </button>
        )}
        <FilagoIcon name="heroicon-o-chevron-down" size={15} />
      </div>

      {open && (
        <div ref={scrollIntoView} className="fg-select-popover fg-fo-section">
          {isSearchable && (
            <div className="fg-search-inline">
              <FilagoIcon name="heroicon-o-magnifying-glass" size={15} />
              <input
                type="search"
                className="fg-fo-input"
                placeholder={t('search_placeholder', 'Search…')}
                aria-label={t('search_options', 'Search options')}
                {...comboboxProps}
                autoFocus
                value={search}
                onChange={(event) => {
                  setSearch(event.target.value);
                  setActive(0);
                }}
              />
            </div>
          )}
          <OptionsStatus searching={searching} error={error} count={options.length} />
          <ul
            id={`${id}_listbox`}
            role="listbox"
            aria-label={node.label ?? placeholder}
            aria-multiselectable={isMultiple}
            className="fg-select-list"
          >
            {options.map((option, index) => {
              const isSelected = selected.includes(option.value);
              return (
                <li
                  key={option.value}
                  id={`${id}_opt_${index}`}
                  role="option"
                  aria-selected={isSelected}
                  aria-disabled={option.disabled}
                  className="fg-select-option"
                  data-active={String(index === active)}
                  // Keeps the focus where it is, so that the keyboard still works.
                  onMouseDown={(event) => event.preventDefault()}
                  onMouseEnter={() => setActive(index)}
                  onClick={() => toggle(option)}
                >
                  <OptionLabel node={node} option={option} withDescription />
                  {isSelected && <FilagoIcon name="heroicon-o-check" size={15} />}
                </li>
              );
            })}
          </ul>
        </div>
      )}
    </div>
  );
}

function OptionLabel({
  node,
  option: { label, description, icon, color },
  withDescription = false,
}: {
  node: SchemaNode;
  option: SelectOption;
  withDescription?: boolean;
}) {
  return (
    <span className="fg-select-option-main">
      {icon && (
        <span style={{ color: semanticColorText(color), display: 'inline-flex' }}>
          <FilagoIcon name={icon} size={15} />
        </span>
      )}
      {color && !icon && (
        <span className="fg-color-dot" style={{ backgroundColor: semanticColorText(color) }} />
      )}
      <span className="fg-select-option-text">
        {node.props?.allow_html ? (
          <span dangerouslySetInnerHTML={{ __html: sanitizeHtml(label) }} />
        ) : (
          <span>{label}</span>
        )}
        {withDescription && description && (
          <small className="fg-select-option-desc">{description}</small>
        )}
      </span>
    </span>
  );
}

/** Tells the user that a search runs, failed, or found nothing. */
export function OptionsStatus({
  searching,
  error,
  count,
}: {
  searching: boolean;
  error: string;
  count: number;
}) {
  const t = useTranslate();
  let message = '';
  if (searching) message = t('searching', 'Searching…');
  else if (error) message = error;
  else if (count === 0) message = t('no_options', 'No options found');
  return (
    <p role="status" className={error && !searching ? 'fg-fo-error' : 'fg-muted'} hidden={!message}>
      {message}
    </p>
  );
}
