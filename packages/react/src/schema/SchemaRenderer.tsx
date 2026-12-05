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
}

export function SchemaRenderer({
  nodes,
  state,
  errors = {},
  announcements = [],
  onChange,
  onBlur,
  onTriggerAction,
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
}

function SchemaNodeView({
  node,
  state,
  errors,
  onChange,
  onBlur,
  onTriggerAction,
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
          {node.kind === 'code_entry' ? (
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
                type="checkbox"
                role={node.kind === 'toggle' ? 'switch' : undefined}
                disabled={node.disabled}
                checked={Boolean(value)}
                onChange={(e) => emitChange(path, e.target.checked)}
                onBlur={() => onBlur?.(path, node)}
              />
            ) : (
              <input
                id={node.id}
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
