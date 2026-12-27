import React, { useState } from 'react';
import type { SchemaNode, SelectOption } from '@filago/core';
import { FilagoIcon } from '../../components/Icon.js';
import { useTranslate } from '../../i18n.js';
import { gridProps, resolveColumns } from '../../utils/grid.js';
import { listProp, numberProp, useField } from '../context.js';
import { OptionsStatus } from './SelectField.js';
import { toSelectedValues, useOptions } from './options.js';

/** Fields that show each option as a checkbox, a radio button, or a button. */

function choiceColumns(node: SchemaNode) {
  return resolveColumns({ default: 1, sm: numberProp(node, 'columns') });
}

function ChoiceLabel({ option }: { option: SelectOption }) {
  return (
    <span>
      <span className="fg-choice-label">{option.label}</span>
      {option.description && (
        <small className="fg-select-option-desc">{option.description}</small>
      )}
    </span>
  );
}

export function CheckboxListField({ node }: { node: SchemaNode }) {
  const t = useTranslate();
  const { path, value, set, blur } = useField(node);
  const [search, setSearch] = useState('');
  const selected = toSelectedValues(value);
  const found = useOptions(node, path, search, search !== '');
  const shown = found.options;
  const enabled = shown.filter((option) => !option.disabled).map((option) => option.value);
  const allSelected = enabled.length > 0 && enabled.every((key) => selected.includes(key));
  const others = selected.filter((key) => !enabled.includes(key));

  return (
    <div className="fg-checkbox-list">
      {Boolean(node.props?.searchable || node.props?.bulk_toggleable) && (
        <div className="fg-checkbox-list-controls">
          {Boolean(node.props?.searchable) && (
            <input
              type="search"
              className="fg-fo-input"
              aria-label={t('search_options', 'Search options')}
              placeholder={t('search_placeholder', 'Search…')}
              value={search}
              onChange={(event) => setSearch(event.target.value)}
              onKeyDown={(event) => {
                // Enter must not submit the form.
                if (event.key === 'Enter') event.preventDefault();
              }}
            />
          )}
          {Boolean(node.props?.bulk_toggleable) && !node.disabled && (
            <button
              type="button"
              className="fg-ac-btn fg-btn-xs"
              disabled={enabled.length === 0}
              onClick={() => {
                set(allSelected ? others : [...others, ...enabled]);
                blur();
              }}
            >
              {allSelected ? t('deselect_all', 'Deselect all') : t('select_all', 'Select all')}
            </button>
          )}
        </div>
      )}
      <div {...gridProps(choiceColumns(node))}>
        {shown.map((option) => (
          <label key={option.value} className="fg-checkbox-item">
            <input
              type="checkbox"
              name={path}
              checked={selected.includes(option.value)}
              disabled={node.disabled || option.disabled}
              onChange={(event) =>
                set(
                  event.target.checked
                    ? [...selected, option.value]
                    : selected.filter((key) => key !== option.value),
                )
              }
              onBlur={blur}
            />
            <ChoiceLabel option={option} />
          </label>
        ))}
      </div>
      <OptionsStatus searching={found.searching} error={found.error} count={shown.length} />
    </div>
  );
}

export function RadioField({ node }: { node: SchemaNode }) {
  const { id, control, value, set, blur } = useField(node);
  const layout = node.props?.inline
    ? { className: 'fg-radio-inline' }
    : gridProps(choiceColumns(node));
  return (
    <div
      {...layout}
      role="radiogroup"
      aria-labelledby={node.label ? `${id}_label` : undefined}
      aria-invalid={control['aria-invalid']}
      aria-describedby={control['aria-describedby']}
      aria-required={node.required}
    >
      {listProp<SelectOption>(node, 'options').map((option) => (
        <label key={option.value} className="fg-checkbox-item">
          <input
            type="radio"
            // The id is unique, so two forms on one page do not share a radio group.
            name={id}
            value={option.value}
            checked={String(value ?? '') === option.value}
            disabled={node.disabled || option.disabled}
            onChange={() => set(option.value)}
            onBlur={blur}
          />
          <ChoiceLabel option={option} />
        </label>
      ))}
    </div>
  );
}

export function ToggleButtonsField({ node }: { node: SchemaNode }) {
  const { value, set, blur } = useField(node);
  const selected = toSelectedValues(value);

  const toggle = (key: string) => {
    if (!node.props?.multiple) set(key);
    else if (selected.includes(key)) set(selected.filter((other) => other !== key));
    else set([...selected, key]);
  };

  return (
    <div className={node.props?.grouped ? 'fg-btn-group' : 'fg-toggle-btn-list'}>
      {listProp<SelectOption>(node, 'options').map((option) => {
        const isSelected = selected.includes(option.value);
        return (
          <button
            key={option.value}
            type="button"
            aria-pressed={isSelected}
            className="fg-ac-btn"
            data-color={isSelected ? (option.color ?? 'primary') : undefined}
            disabled={node.disabled || option.disabled}
            onClick={() => toggle(option.value)}
            onBlur={blur}
          >
            {option.icon && <FilagoIcon name={option.icon} size={15} />}
            <span>{option.label}</span>
          </button>
        );
      })}
    </div>
  );
}
