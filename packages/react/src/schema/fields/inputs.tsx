import React, { useLayoutEffect, useRef, useState } from 'react';
import type { SchemaNode } from '@filago/core';
import { FilagoIcon } from '../../components/Icon.js';
import { Badge } from '../../components/primitives.js';
import { useTranslate } from '../../i18n.js';
import { formatColor, parseColor } from '../../utils/color.js';
import { applyInputMask } from '../../utils/helpers.js';
import { safeExtraAttributes } from '../../utils/sanitize.js';
import { listProp, numberProp, stringProp, useField } from '../context.js';
import { InlineActions, type InlineActionDescriptor } from '../InlineActions.js';
import { FieldFrame, FieldLabelText } from './FieldFrame.js';

/** Fields with one native input. */

/** Puts the prefix and suffix actions of a field around its control. */
export function WithInlineActions({
  node,
  children,
}: {
  node: SchemaNode;
  children: React.ReactNode;
}) {
  const { path } = useField(node);
  const prefix = listProp<InlineActionDescriptor>(node, 'prefix_actions');
  const suffix = listProp<InlineActionDescriptor>(node, 'suffix_actions');
  return (
    <div className="fg-input-row">
      <InlineActions actions={prefix} componentPath={path} />
      <div className="fg-input-row-main">{children}</div>
      <InlineActions actions={suffix} componentPath={path} />
    </div>
  );
}

/** Adds the class names of the app to those of Filago. */
function extraProps(
  node: SchemaNode,
  baseClass: string,
): React.HTMLAttributes<HTMLElement> & { autoComplete?: string } {
  const { attrs, className } = safeExtraAttributes(node.props?.extra_attributes);
  return { ...attrs, className: className ? `${baseClass} ${className}` : baseClass };
}

export function TextInputField({ node }: { node: SchemaNode }) {
  const t = useTranslate();
  const { id, control, value, readOnly, set, blur } = useField(node);
  const [isRevealed, setIsRevealed] = useState(false);
  const type = stringProp(node, 'input_type') ?? 'text';
  const canReveal = type === 'password' && Boolean(node.props?.revealable);
  const mask = stringProp(node, 'mask');
  const datalist = listProp<string>(node, 'datalist');
  const datalistId = datalist.length > 0 ? `${id}_datalist` : undefined;
  const prefix = stringProp(node, 'prefix');
  const prefixIcon = stringProp(node, 'prefix_icon');
  const suffix = stringProp(node, 'suffix');
  const suffixIcon = stringProp(node, 'suffix_icon');
  const hasAffix = Boolean(prefix || prefixIcon || suffix || suffixIcon || canReveal);
  const extra = extraProps(node, hasAffix ? 'fg-input-bare' : 'fg-fo-input');
  const revealLabel = isRevealed
    ? t('hide_password', 'Hide password')
    : t('show_password', 'Show password');

  return (
    <WithInlineActions node={node}>
      <div className={hasAffix ? 'fg-input-group' : undefined}>
        {(prefixIcon || prefix) && (
          <span className="fg-input-affix fg-input-prefix">
            {prefixIcon && <FilagoIcon name={prefixIcon} size={16} />}
            {prefix && <span>{prefix}</span>}
          </span>
        )}
        <input
          {...extra}
          {...control}
          type={isRevealed ? 'text' : type}
          list={datalistId}
          readOnly={readOnly}
          autoFocus={Boolean(node.props?.auto_focus)}
          autoComplete={stringProp(node, 'autocomplete') ?? extra.autoComplete}
          min={numberProp(node, 'min')}
          max={numberProp(node, 'max')}
          step={numberProp(node, 'step')}
          minLength={numberProp(node, 'min_length')}
          maxLength={numberProp(node, 'max_length')}
          placeholder={node.placeholder}
          value={String(value ?? '')}
          onChange={({ target }) =>
            set(
              mask
                ? applyInputMask(target.value, mask, numberProp(node, 'money_decimals') ?? 2)
                : target.value,
            )
          }
          onBlur={blur}
        />
        {canReveal && (
          <button
            type="button"
            className="fg-input-affix fg-input-affix-btn"
            aria-label={revealLabel}
            title={revealLabel}
            onClick={() => setIsRevealed(!isRevealed)}
          >
            <FilagoIcon name={isRevealed ? 'heroicon-o-eye-slash' : 'heroicon-o-eye'} size={16} />
          </button>
        )}
        {(suffixIcon || suffix) && (
          <span className="fg-input-affix fg-input-suffix">
            {suffix && <span>{suffix}</span>}
            {suffixIcon && <FilagoIcon name={suffixIcon} size={16} />}
          </span>
        )}
      </div>
      {datalistId && (
        <datalist id={datalistId}>
          {datalist.map((option) => (
            <option key={option} value={option} />
          ))}
        </datalist>
      )}
    </WithInlineActions>
  );
}

export function TextareaField({ node }: { node: SchemaNode }) {
  const { control, value, readOnly, set, blur } = useField(node);
  const text = String(value ?? '');
  const isAutosize = Boolean(node.props?.autosize);
  const ref = useRef<HTMLTextAreaElement>(null);
  useLayoutEffect(() => {
    if (!isAutosize || !ref.current) return;
    ref.current.style.height = 'auto';
    ref.current.style.height = `${ref.current.scrollHeight}px`;
  }, [isAutosize, text]);

  return (
    <textarea
      {...extraProps(node, 'fg-fo-input')}
      {...control}
      ref={ref}
      rows={numberProp(node, 'rows') ?? 4}
      readOnly={readOnly}
      autoFocus={Boolean(node.props?.auto_focus)}
      minLength={numberProp(node, 'min_length')}
      maxLength={numberProp(node, 'max_length')}
      placeholder={node.placeholder}
      style={isAutosize ? { resize: 'none', overflow: 'hidden' } : undefined}
      value={text}
      onChange={(event) => set(event.target.value)}
      onBlur={blur}
    />
  );
}

/** A checkbox, or a switch for the kind "toggle". The label is next to the control. */
export function BooleanField({ node }: { node: SchemaNode }) {
  const { control, value, set, blur } = useField(node);
  const checked = value === true || value === 'true' || value === 1 || value === '1';
  const isToggle = node.kind === 'toggle';
  const input = (
    <input
      {...control}
      type="checkbox"
      role={isToggle ? 'switch' : undefined}
      checked={checked}
      onChange={(event) => set(event.target.checked)}
      onBlur={blur}
    />
  );
  return (
    <FieldFrame node={node} header={false}>
      <label className={isToggle ? 'fg-switch-label' : 'fg-checkbox-item'}>
        {isToggle ? (
          <span className="fg-switch" data-checked={String(checked)}>
            {input}
            <span className="fg-switch-track">
              <span className="fg-switch-thumb" />
            </span>
          </span>
        ) : (
          input
        )}
        <span className="fg-fo-label">
          <FieldLabelText node={node} />
        </span>
      </label>
    </FieldFrame>
  );
}

export function SliderField({ node }: { node: SchemaNode }) {
  const { control, value, set, blur } = useField(node);
  const min = numberProp(node, 'min') ?? 0;
  const max = numberProp(node, 'max') ?? 100;
  const current = value === undefined || value === null || value === '' ? min : Number(value);
  return (
    <div className="fg-slider">
      <div className="fg-input-row">
        <input
          {...control}
          required={undefined}
          type="range"
          min={min}
          max={max}
          step={numberProp(node, 'step') ?? 1}
          value={current}
          onChange={(event) => set(Number(event.target.value))}
          onBlur={blur}
        />
        <Badge>{current}</Badge>
      </div>
      <div className="fg-slider-scale" aria-hidden="true">
        <span>{min}</span>
        {Boolean(node.props?.pips) && <span>{(min + max) / 2}</span>}
        <span>{max}</span>
      </div>
    </div>
  );
}

export function ColorPickerField({ node }: { node: SchemaNode }) {
  const t = useTranslate();
  const { control, value, readOnly, set, blur } = useField(node);
  const text = String(value ?? '');
  return (
    <div className="fg-input-row">
      <input
        type="color"
        aria-label={t('select_color', 'Select a color')}
        disabled={node.disabled || readOnly}
        value={parseColor(text) ?? '#000000'}
        onChange={(event) => set(formatColor(event.target.value, stringProp(node, 'format')))}
        onBlur={blur}
        className="fg-color-input"
      />
      <input
        {...control}
        type="text"
        className="fg-fo-input"
        readOnly={readOnly}
        placeholder={node.placeholder}
        value={text}
        onChange={(event) => set(event.target.value)}
        onBlur={blur}
      />
    </div>
  );
}

/** Shows a field kind that has no component, so that its value can still change. */
export function UnknownField({ node }: { node: SchemaNode }) {
  const { control, value, readOnly, set, blur } = useField(node);
  const isObject = typeof value === 'object' && value !== null;
  return (
    <input
      {...control}
      type="text"
      className="fg-fo-input"
      // Text input would replace an object with a string.
      readOnly={readOnly || isObject}
      placeholder={node.placeholder ?? stringProp(node, 'component') ?? stringProp(node, 'view')}
      value={isObject ? JSON.stringify(value) : String(value ?? '')}
      onChange={(event) => set(event.target.value)}
      onBlur={blur}
    />
  );
}
