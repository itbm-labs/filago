import React, { useState } from 'react';
import {
  getStatePath,
  setStatePath,
  type MountFrame,
  type SchemaNode,
  type SelectOption,
} from '@filago/core';
import { useFilagoRegistry } from '../registry.js';

export interface SchemaRendererProps {
  nodes: SchemaNode[];
  state: Record<string, unknown>;
  errors?: Record<string, string[]>;
  announcements?: string[];
  onChange?: (path: string, value: unknown, nextState: Record<string, unknown>, node: SchemaNode) => void;
  onBlur?: (path: string, node: SchemaNode) => void;
  onTriggerAction?: (frame: MountFrame) => void;
  onUpload?: (file: File) => Promise<string>;
}

export function SchemaRenderer({
  nodes,
  state,
  errors = {},
  announcements = [],
  onChange,
  onBlur,
  onTriggerAction,
  onUpload,
}: SchemaRendererProps) {
  return (
    <div className="fg-schema" style={{ display: 'flex', flexDirection: 'column', gap: '1.25rem' }}>
      {announcements.length > 0 && (
        <div role="status" aria-live="polite" className="fg-sr-only">
          {announcements.join(' ')}
        </div>
      )}
      {nodes.map((node) => (
        <SchemaNodeView
          key={node.id}
          node={node}
          state={state}
          errors={errors}
          onChange={onChange}
          onBlur={onBlur}
          onTriggerAction={onTriggerAction}
          onUpload={onUpload}
        />
      ))}
    </div>
  );
}

interface NodeViewProps {
  node: SchemaNode;
  state: Record<string, unknown>;
  errors: Record<string, string[]>;
  onChange?: SchemaRendererProps['onChange'];
  onBlur?: SchemaRendererProps['onBlur'];
  onTriggerAction?: SchemaRendererProps['onTriggerAction'];
  onUpload?: SchemaRendererProps['onUpload'];
}

function SchemaNodeView({
  node,
  state,
  errors,
  onChange,
  onBlur,
  onTriggerAction,
  onUpload,
}: NodeViewProps) {
  const registry = useFilagoRegistry();
  const [collapsed, setCollapsed] = useState(Boolean(node.props?.collapsed));
  const [activeTab, setActiveTab] = useState(0);
  const [wizardStep, setWizardStep] = useState(0);

  if (!node.visible) return null;

  const gridCols = node.columns?.md ?? node.columns?.default ?? 1;
  const gridStyle: React.CSSProperties = {
    display: 'grid',
    gridTemplateColumns: `repeat(${Math.max(1, gridCols)}, minmax(0, 1fr))`,
    gap: '1rem',
  };

  const emitChange = (path: string, value: unknown) => {
    const next = setStatePath(state, path, value);
    onChange?.(path, value, next, node);
  };

  // Custom registered field override from createFilagoApp({ fields })
  const customCompName = typeof node.props?.component === 'string' ? node.props.component : node.kind;
  const CustomField = registry.fields[customCompName];
  if (CustomField && node.path) {
    return (
      <CustomField
        node={node}
        value={getStatePath(state, node.path)}
        onChange={(v) => emitChange(node.path!, v)}
        onBlur={() => onBlur?.(node.path!, node)}
        errors={errors[node.path]}
      />
    );
  }

  if (node.kind === 'repeater' || node.kind === 'builder') {
    return (
      <RepeaterField
        node={node}
        state={state}
        errors={errors}
        onChange={onChange}
        onBlur={onBlur}
        onTriggerAction={onTriggerAction}
        onUpload={onUpload}
      />
    );
  }

  if (node.kind === 'repeater_item') {
    return (
      <div className="fg-fo-section" style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
        {node.children?.map((child) => (
          <SchemaNodeView
            key={child.id}
            node={child}
            state={state}
            errors={errors}
            onChange={onChange}
            onBlur={onBlur}
            onTriggerAction={onTriggerAction}
            onUpload={onUpload}
          />
        ))}
      </div>
    );
  }

  // Layouts & Primes
  switch (node.kind) {
    case 'section':
      return (
        <section className="fg-fo-section" aria-label={node.label}>
          {node.label && (
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: collapsed ? 0 : '1rem' }}>
              <div>
                <h2 style={{ margin: 0, fontSize: '1rem', fontWeight: 600 }}>{node.label}</h2>
                {typeof node.props?.description === 'string' && (
                  <p style={{ margin: '0.2rem 0 0', fontSize: '0.8125rem', opacity: 0.75 }}>
                    {node.props.description}
                  </p>
                )}
              </div>
              {node.collapsible && (
                <button type="button" className="fg-ac-btn" onClick={() => setCollapsed((c) => !c)}>
                  {collapsed ? 'Expand' : 'Collapse'}
                </button>
              )}
            </div>
          )}
          {!collapsed && (
            <div style={gridStyle}>
              {node.children?.map((child) => (
                <SchemaNodeView
                  key={child.id}
                  node={child}
                  state={state}
                  errors={errors}
                  onChange={onChange}
                  onBlur={onBlur}
                  onTriggerAction={onTriggerAction}
                  onUpload={onUpload}
                />
              ))}
            </div>
          )}
        </section>
      );

    case 'grid':
    case 'group':
    case 'split':
    case 'flex':
      return (
        <div style={node.kind === 'flex' ? { display: 'flex', gap: '1rem', flexWrap: 'wrap' } : gridStyle}>
          {node.children?.map((child) => (
            <SchemaNodeView
              key={child.id}
              node={child}
              state={state}
              errors={errors}
              onChange={onChange}
              onBlur={onBlur}
              onTriggerAction={onTriggerAction}
              onUpload={onUpload}
            />
          ))}
        </div>
      );

    case 'fieldset':
      return (
        <fieldset className="fg-fo-section">
          {node.label && <legend style={{ fontWeight: 600, paddingInline: '0.5rem' }}>{node.label}</legend>}
          <div style={gridStyle}>
            {node.children?.map((child) => (
              <SchemaNodeView
                key={child.id}
                node={child}
                state={state}
                errors={errors}
                onChange={onChange}
                onBlur={onBlur}
                onTriggerAction={onTriggerAction}
                onUpload={onUpload}
              />
            ))}
          </div>
        </fieldset>
      );

    case 'tabs': {
      const tabs = node.children ?? [];
      const current = tabs[activeTab];
      return (
        <div className="fg-fo-section">
          <div role="tablist" style={{ display: 'flex', gap: '0.5rem', marginBottom: '1rem' }}>
            {tabs.map((tab, idx) => (
              <button
                key={tab.id}
                type="button"
                role="tab"
                aria-selected={idx === activeTab}
                className="fg-ac-btn"
                data-color={idx === activeTab ? 'primary' : undefined}
                onClick={() => setActiveTab(idx)}
              >
                {tab.label}
              </button>
            ))}
          </div>
          {current && (
            <div role="tabpanel" style={gridStyle}>
              {current.children?.map((child) => (
                <SchemaNodeView
                  key={child.id}
                  node={child}
                  state={state}
                  errors={errors}
                  onChange={onChange}
                  onBlur={onBlur}
                  onTriggerAction={onTriggerAction}
                  onUpload={onUpload}
                />
              ))}
            </div>
          )}
        </div>
      );
    }

    case 'wizard': {
      const steps = node.children ?? [];
      const current = steps[wizardStep];
      return (
        <div className="fg-fo-section">
          <ol style={{ display: 'flex', gap: '1rem', listStyle: 'none', padding: 0, margin: '0 0 1rem' }}>
            {steps.map((s, idx) => (
              <li key={s.id} style={{ fontWeight: idx === wizardStep ? 700 : 400 }}>
                {idx + 1}. {s.label}
              </li>
            ))}
          </ol>
          {current && (
            <div style={gridStyle}>
              {current.children?.map((child) => (
                <SchemaNodeView
                  key={child.id}
                  node={child}
                  state={state}
                  errors={errors}
                  onChange={onChange}
                  onBlur={onBlur}
                  onTriggerAction={onTriggerAction}
                  onUpload={onUpload}
                />
              ))}
            </div>
          )}
          <div style={{ display: 'flex', justifyContent: 'space-between', marginTop: '1rem' }}>
            <button
              type="button"
              className="fg-ac-btn"
              disabled={wizardStep === 0}
              onClick={() => setWizardStep((s) => Math.max(0, s - 1))}
            >
              Previous
            </button>
            <button
              type="button"
              className="fg-ac-btn"
              data-color="primary"
              disabled={wizardStep >= steps.length - 1}
              onClick={() => setWizardStep((s) => Math.min(steps.length - 1, s + 1))}
            >
              Next
            </button>
          </div>
        </div>
      );
    }

    case 'callout':
    case 'empty_state':
      return (
        <div className="fg-fo-section" data-kind={node.kind}>
          <strong>{node.label}</strong>
          {typeof node.props?.description === 'string' && <p style={{ margin: '0.25rem 0 0' }}>{node.props.description}</p>}
        </div>
      );

    case 'text_prime':
      return <p style={{ margin: 0 }}>{node.label}</p>;

    case 'image_prime':
      return (
        <img
          src={String(node.props?.src ?? '')}
          alt={String(node.props?.alt ?? node.label ?? '')}
          style={{ maxWidth: '100%', borderRadius: '0.5rem' }}
        />
      );

    case 'icon_prime':
      return <span aria-label={node.label}>{String(node.props?.icon ?? node.label ?? '')}</span>;

    case 'unordered_list': {
      const items = (node.props?.items as string[] | undefined) ?? [];
      return (
        <ul style={{ margin: 0, paddingInlineStart: '1.25rem' }}>
          {items.map((item, idx) => (
            <li key={`${item}-${idx}`}>{item}</li>
          ))}
        </ul>
      );
    }

    case 'actions': {
      const actions = (node.props?.actions as Array<{ name: string; label?: string; a11y_label?: string; icon?: string }> | undefined) ?? [];
      return (
        <div style={{ display: 'flex', gap: '0.5rem', flexWrap: 'wrap' }}>
          {actions.map((act) => (
            <button
              key={act.name}
              type="button"
              className="fg-ac-btn"
              aria-label={act.a11y_label ?? act.label ?? act.name}
              onClick={() => onTriggerAction?.({ action: act.name })}
            >
              {act.label ?? act.name}
            </button>
          ))}
        </div>
      );
    }

    // Infolist Entries
    case 'text_entry':
    case 'icon_entry':
    case 'image_entry':
    case 'color_entry':
    case 'code_entry':
    case 'key_value_entry':
    case 'custom_entry': {
      const formatted = String(node.props?.formatted ?? '');
      const isBadge = Boolean(node.props?.badge);
      return (
        <div className="fg-in-entry" data-kind={node.kind}>
          {node.label && <span className="fg-in-label">{node.label}</span>}
          {node.kind === 'image_entry' ? (
            formatted ? <img src={formatted} alt={node.label ?? ''} style={{ maxWidth: '12rem', borderRadius: '0.5rem' }} /> : <span>—</span>
          ) : node.kind === 'color_entry' ? (
            <span style={{ display: 'inline-flex', alignItems: 'center', gap: '0.35rem' }}>
              <span style={{ width: '1rem', height: '1rem', borderRadius: '0.25rem', background: formatted }} />
              {formatted}
            </span>
          ) : node.kind === 'code_entry' ? (
            <pre style={{ margin: 0, padding: '0.75rem', borderRadius: '0.5rem', background: 'var(--fg-surface-muted)' }}>
              <code>{formatted}</code>
            </pre>
          ) : isBadge ? (
            <span className="fg-ta-badge" data-color={String(node.props?.color ?? 'gray')}>
              {formatted}
            </span>
          ) : (
            <span>{formatted}</span>
          )}
        </div>
      );
    }

    case 'repeatable_entry': {
      const path = node.path ?? '';
      const raw = getStatePath(state, path);
      const records: Array<[string, unknown]> = Array.isArray(raw)
        ? raw.map((item, idx) => [String(idx), item] as [string, unknown])
        : raw !== null && typeof raw === 'object'
          ? Object.entries(raw as Record<string, unknown>)
          : [];
      return (
        <div className="fg-in-entry" data-kind={node.kind}>
          {node.label && <span className="fg-in-label">{node.label}</span>}
          {records.length === 0 && <span style={{ opacity: 0.7 }}>No items.</span>}
          {records.map(([key]) => (
            <div key={key} className="fg-fo-section" style={{ display: 'grid', gap: '0.75rem', marginBottom: '0.5rem' }}>
              {(node.children ?? []).map((child) => (
                <SchemaNodeView
                  key={`${child.id}_${key}`}
                  node={prefixTemplateNode(child, path, key)}
                  state={state}
                  errors={errors}
                />
              ))}
            </div>
          ))}
        </div>
      );
    }

    // Form Fields
    default: {
      const path = node.path ?? node.id;
      const value = getStatePath(state, path);
      const fieldErrors = errors[path] ?? [];
      const options = (node.props?.options as SelectOption[] | undefined) ?? [];
      const suffixActions = (node.props?.suffix_actions as Array<{ name: string; a11y_label?: string; label?: string }> | undefined) ?? [];
      const inputType = typeof node.props?.input_type === 'string' ? node.props.input_type : 'text';

      if (node.kind === 'hidden') {
        return <input type="hidden" name={path} value={String(value ?? '')} />;
      }

      if (node.kind === 'file_upload') {
        const tokens = Array.isArray(value) ? value.map(String) : value ? [String(value)] : [];
        return (
          <div className="fg-fo-field" data-kind={node.kind}>
            {node.label && <label className="fg-fo-label">{node.label}</label>}
            <input
              type="file"
              multiple={Boolean(node.props?.multiple)}
              className="fg-fo-input"
              disabled={node.disabled}
              onChange={async (e) => {
                if (!onUpload) return;
                const files = Array.from(e.target.files ?? []);
                if (files.length === 0) return;
                const uploaded: string[] = [];
                for (const file of files) {
                  uploaded.push(await onUpload(file));
                }
                emitChange(path, node.props?.multiple ? [...tokens, ...uploaded] : uploaded[0]);
              }}
            />
            {tokens.length > 0 && (
              <small style={{ opacity: 0.75 }}>{tokens.length} file(s) staged</small>
            )}
            {node.helper_text && <small style={{ opacity: 0.75 }}>{node.helper_text}</small>}
            {fieldErrors.map((err, i) => (
              <span key={i} className="fg-fo-error" role="alert">{err}</span>
            ))}
          </div>
        );
      }

      if (node.kind === 'checkbox_list') {
        const selected = Array.isArray(value) ? value.map(String) : value ? [String(value)] : [];
        return (
          <div className="fg-fo-field" data-kind={node.kind}>
            {node.label && <label className="fg-fo-label">{node.label}</label>}
            {options.map((opt) => (
              <label key={opt.value} style={{ display: 'flex', gap: '0.5rem', alignItems: 'center' }}>
                <input
                  type="checkbox"
                  checked={selected.includes(opt.value)}
                  disabled={node.disabled || opt.disabled}
                  onChange={(e) => {
                    const next = e.target.checked
                      ? [...selected, opt.value]
                      : selected.filter((v) => v !== opt.value);
                    emitChange(path, next);
                  }}
                />
                <span>{opt.label}</span>
              </label>
            ))}
            {fieldErrors.map((err, i) => (
              <span key={i} className="fg-fo-error" role="alert">{err}</span>
            ))}
          </div>
        );
      }

      if (node.kind === 'radio') {
        return (
          <div className="fg-fo-field" data-kind={node.kind}>
            {node.label && <label className="fg-fo-label">{node.label}</label>}
            {options.map((opt) => (
              <label key={opt.value} style={{ display: 'flex', gap: '0.5rem', alignItems: 'center' }}>
                <input
                  type="radio"
                  name={path}
                  value={opt.value}
                  checked={String(value ?? '') === opt.value}
                  disabled={node.disabled || opt.disabled}
                  onChange={() => emitChange(path, opt.value)}
                />
                <span>{opt.label}</span>
              </label>
            ))}
            {fieldErrors.map((err, i) => (
              <span key={i} className="fg-fo-error" role="alert">{err}</span>
            ))}
          </div>
        );
      }

      if (node.kind === 'toggle_buttons') {
        return (
          <div className="fg-fo-field" data-kind={node.kind}>
            {node.label && <label className="fg-fo-label">{node.label}</label>}
            <div role="group" style={{ display: 'flex', gap: '0.5rem', flexWrap: 'wrap' }}>
              {options.map((opt) => (
                <button
                  key={opt.value}
                  type="button"
                  className="fg-ac-btn"
                  data-color={String(value ?? '') === opt.value ? 'primary' : undefined}
                  disabled={node.disabled || opt.disabled}
                  onClick={() => emitChange(path, opt.value)}
                >
                  {opt.label}
                </button>
              ))}
            </div>
            {fieldErrors.map((err, i) => (
              <span key={i} className="fg-fo-error" role="alert">{err}</span>
            ))}
          </div>
        );
      }

      if (node.kind === 'tags_input') {
        const text = Array.isArray(value) ? value.join(', ') : String(value ?? '');
        return (
          <div className="fg-fo-field" data-kind={node.kind}>
            {node.label && <label className="fg-fo-label">{node.label}</label>}
            <input
              className="fg-fo-input"
              name={path}
              value={text}
              disabled={node.disabled}
              placeholder={node.placeholder ?? 'tag1, tag2'}
              onChange={(e) =>
                emitChange(
                  path,
                  e.target.value
                    .split(',')
                    .map((v) => v.trim())
                    .filter(Boolean),
                )
              }
            />
            {fieldErrors.map((err, i) => (
              <span key={i} className="fg-fo-error" role="alert">{err}</span>
            ))}
          </div>
        );
      }

      if (node.kind === 'key_value') {
        const text = JSON.stringify(value ?? {}, null, 2);
        return (
          <div className="fg-fo-field" data-kind={node.kind}>
            {node.label && <label className="fg-fo-label">{node.label}</label>}
            <textarea
              className="fg-fo-input"
              name={path}
              rows={4}
              disabled={node.disabled}
              defaultValue={text}
              onBlur={(e) => {
                try {
                  emitChange(path, JSON.parse(e.target.value));
                } catch {
                  // Keep the previous map until the user fixes the JSON.
                }
              }}
            />
            {fieldErrors.map((err, i) => (
              <span key={i} className="fg-fo-error" role="alert">{err}</span>
            ))}
          </div>
        );
      }

      return (
        <div className="fg-fo-field" data-kind={node.kind}>
          {node.label && (
            <label htmlFor={node.id} className="fg-fo-label">
              {node.label}
              {node.required && <span aria-hidden="true"> *</span>}
            </label>
          )}

          <div style={{ display: 'flex', gap: '0.5rem', alignItems: 'center' }}>
            {node.kind === 'textarea' || node.kind === 'markdown_editor' || node.kind === 'rich_editor' || node.kind === 'code_editor' ? (
              <textarea
                id={node.id}
                name={path}
                className="fg-fo-input"
                rows={Number(node.props?.rows ?? 4)}
                disabled={node.disabled}
                required={node.required}
                placeholder={node.placeholder}
                aria-describedby={node.a11y?.described_by}
                value={String(value ?? '')}
                onChange={(e) => emitChange(path, e.target.value)}
                onBlur={() => onBlur?.(path, node)}
              />
            ) : node.kind === 'select' ? (
              <select
                id={node.id}
                name={path}
                className="fg-fo-input"
                disabled={node.disabled}
                required={node.required}
                aria-describedby={node.a11y?.described_by}
                value={String(value ?? '')}
                onChange={(e) => emitChange(path, e.target.value)}
                onBlur={() => onBlur?.(path, node)}
              >
                <option value="">{node.placeholder ?? 'Select an option'}</option>
                {options.map((opt) => (
                  <option key={opt.value} value={opt.value} disabled={opt.disabled}>
                    {opt.label}
                  </option>
                ))}
              </select>
            ) : node.kind === 'toggle' || node.kind === 'checkbox' ? (
              <input
                id={node.id}
                name={path}
                type="checkbox"
                role={node.kind === 'toggle' ? 'switch' : undefined}
                disabled={node.disabled}
                checked={value === true || value === 1 || value === '1' || value === 'true'}
                onChange={(e) => emitChange(path, e.target.checked)}
                onBlur={() => onBlur?.(path, node)}
              />
            ) : (
              <input
                id={node.id}
                name={path}
                type={node.kind === 'date_picker' ? 'date' : node.kind === 'datetime_picker' ? 'datetime-local' : node.kind === 'time_picker' ? 'time' : node.kind === 'color_picker' ? 'color' : node.kind === 'slider' ? 'range' : inputType}
                className="fg-fo-input"
                disabled={node.disabled}
                required={node.required}
                placeholder={node.placeholder}
                aria-describedby={node.a11y?.described_by}
                value={String(value ?? '')}
                onChange={(e) => emitChange(path, e.target.value)}
                onBlur={() => onBlur?.(path, node)}
              />
            )}

            {suffixActions.map((act) => (
              <button
                key={act.name}
                type="button"
                className="fg-ac-btn"
                aria-label={act.a11y_label ?? act.label ?? act.name}
                onClick={() =>
                  onTriggerAction?.({
                    action: act.name,
                    component_path: path,
                  })
                }
              >
                {act.label ?? '+'}
              </button>
            ))}
          </div>

          {node.helper_text && (
            <small id={`${node.id}_hint`} style={{ opacity: 0.75, fontSize: '0.75rem' }}>
              {node.helper_text}
            </small>
          )}
          {fieldErrors.map((err, i) => (
            <span key={i} className="fg-fo-error" role="alert">
              {err}
            </span>
          ))}
        </div>
      );
    }
  }
}

interface RepeaterFieldProps {
  node: SchemaNode;
  state: Record<string, unknown>;
  errors: Record<string, string[]>;
  onChange?: SchemaRendererProps['onChange'];
  onBlur?: SchemaRendererProps['onBlur'];
  onTriggerAction?: SchemaRendererProps['onTriggerAction'];
  onUpload?: SchemaRendererProps['onUpload'];
}

function makeItemKey(): string {
  const c = (globalThis as { crypto?: { randomUUID?: () => string } }).crypto;
  if (c?.randomUUID) return c.randomUUID();
  return `item_${Date.now()}_${Math.random().toString(36).slice(2, 10)}`;
}

function prefixTemplateNode(node: SchemaNode, prefix: string, key: string): SchemaNode {
  const path = node.path ? `${prefix}.${key}.${node.path}` : undefined;
  return {
    ...node,
    id: `${node.id}_${key}`,
    path,
    children: node.children?.map((child) => prefixTemplateNode(child, prefix, key)),
  };
}

function RepeaterField({ node, state, errors, onChange, onBlur, onTriggerAction, onUpload }: RepeaterFieldProps) {
  const path = node.path ?? '';
  const rawItems = getStatePath(state, path);
  const items: Record<string, unknown> =
    rawItems !== null && typeof rawItems === 'object' && !Array.isArray(rawItems)
      ? (rawItems as Record<string, unknown>)
      : {};
  const template = (node.props?.template as SchemaNode[] | undefined) ?? [];
  const wrappers = (node.children ?? []).filter((child) => child.kind === 'repeater_item');
  const keys = Object.keys(items);

  const emit = (nextItems: Record<string, unknown>) => {
    const nextState = setStatePath(state, path, nextItems);
    onChange?.(path, nextItems, nextState, node);
  };

  const addItem = () => {
    const key = makeItemKey();
    emit({ ...items, [key]: {} });
  };

  const removeItem = (key: string) => {
    const next = { ...items };
    delete next[key];
    emit(next);
  };

  const moveItem = (key: string, direction: -1 | 1) => {
    const index = keys.indexOf(key);
    const target = index + direction;
    if (index < 0 || target < 0 || target >= keys.length) return;
    const nextKeys = [...keys];
    nextKeys[index] = keys[target];
    nextKeys[target] = key;
    const next: Record<string, unknown> = {};
    for (const k of nextKeys) next[k] = items[k] ?? {};
    emit(next);
  };

  return (
    <div className="fg-fo-field" data-kind={node.kind}>
      {node.label && (
        <label className="fg-fo-label">
          {node.label}
          {node.required && <span aria-hidden="true"> *</span>}
        </label>
      )}
      <div style={{ display: 'flex', flexDirection: 'column', gap: '0.75rem' }}>
        {keys.map((key) => {
          const wrapper = wrappers.find((child) => child.props?.item_key === key);
          const children = wrapper?.children ?? template.map((child) => prefixTemplateNode(child, path, key));
          return (
            <div key={key} className="fg-fo-section" style={{ position: 'relative' }}>
              <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '0.35rem', marginBottom: '0.5rem' }}>
                <button type="button" className="fg-ac-btn" aria-label="Move item up" onClick={() => moveItem(key, -1)}>
                  ↑
                </button>
                <button type="button" className="fg-ac-btn" aria-label="Move item down" onClick={() => moveItem(key, 1)}>
                  ↓
                </button>
                <button type="button" className="fg-ac-btn" aria-label="Remove item" onClick={() => removeItem(key)}>
                  Remove
                </button>
              </div>
              {children.map((child) => (
                <SchemaNodeView
                  key={child.id}
                  node={child}
                  state={state}
                  errors={errors}
                  onChange={onChange}
                  onBlur={onBlur}
                  onTriggerAction={onTriggerAction}
                  onUpload={onUpload}
                />
              ))}
            </div>
          );
        })}
      </div>
      <button type="button" className="fg-ac-btn" onClick={addItem} style={{ alignSelf: 'flex-start' }}>
        {node.kind === 'builder' ? 'Add block' : 'Add item'}
      </button>
      {node.helper_text && (
        <small id={`${node.id}_hint`} style={{ opacity: 0.75, fontSize: '0.75rem' }}>
          {node.helper_text}
        </small>
      )}
      {(errors[path] ?? []).map((err, i) => (
        <span key={i} className="fg-fo-error" role="alert">
          {err}
        </span>
      ))}
    </div>
  );
}
