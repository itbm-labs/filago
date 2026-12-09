import React, { useRef, useState } from 'react';
import {
  getStatePath,
  setStatePath,
  type MountFrame,
  type SchemaNode,
  type SelectOption,
} from '@filago/core';
import { useFilagoRegistry } from '../registry.js';
import { FilagoIcon } from '../components/Icon.js';
import { useOutsideClick } from '../utils/a11y.js';
import {
  applyInputMask,
  copyTextToClipboard,
  renderSafeMarkdown,
  resolveColumnSpanStyle,
  resolveResponsiveCount,
  semanticColorText,
} from '../utils/helpers.js';
import { safeExtraAttributes, sanitizeHtml } from '../utils/sanitize.js';
import {
  QueryBuilderInput,
  type QueryBuilderRuleConfig,
} from '../table/QueryBuilderInput.js';
import {
  CheckboxListField,
  CodeEditorField,
  DateCalendarField,
  FileUploadField,
  KeyValueField,
  MarkdownEditorField,
  RichEditorField,
  RichSelectField,
  TableSelectField,
  TagsInputField,
  type InlineActionDescriptor,
  type UploadHandler,
} from './FieldWidgets.js';

export interface SchemaRendererProps {
  nodes: SchemaNode[];
  state: Record<string, unknown>;
  errors?: Record<string, string[]>;
  announcements?: string[];
  onChange?: (
    path: string,
    value: unknown,
    nextState: Record<string, unknown>,
    node: SchemaNode,
  ) => void;
  onBlur?: (path: string, node: SchemaNode) => void;
  onTriggerAction?: (frame: MountFrame) => void;
  onUpload?: UploadHandler;
  onSearchOptions?: (path: string, search: string) => Promise<SelectOption[]>;
  onValidateWizardStep?: (
    wizardId: string,
    stepIndex: number,
    state: Record<string, unknown>,
  ) => Promise<{ valid: boolean; errors?: Record<string, string[]> }>;
  onDeleteUpload?: (token: string) => Promise<void> | void;
  uploadPreviewBaseUrl?: string;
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
  onSearchOptions,
  onValidateWizardStep,
  onDeleteUpload,
  uploadPreviewBaseUrl,
}: SchemaRendererProps) {
  const safeNodes = nodes ?? [];
  return (
    <div
      className="fg-schema"
      style={{
        display: 'grid',
        gridTemplateColumns: 'repeat(12, minmax(0, 1fr))',
        gap: '1.25rem',
      }}
    >
      {announcements.length > 0 && (
        <div role="status" aria-live="polite" className="fg-sr-only">
          {announcements.join(' ')}
        </div>
      )}
      {safeNodes.map((node) => (
        <SchemaNodeView
          key={node.id}
          node={node}
          state={state}
          errors={errors}
          parentColumns={12}
          defaultFullSpan
          onChange={onChange}
          onBlur={onBlur}
          onTriggerAction={onTriggerAction}
          onUpload={onUpload}
          onSearchOptions={onSearchOptions}
          onValidateWizardStep={onValidateWizardStep}
          onDeleteUpload={onDeleteUpload}
          uploadPreviewBaseUrl={uploadPreviewBaseUrl}
        />
      ))}
    </div>
  );
}

interface NodeViewProps {
  node: SchemaNode;
  state: Record<string, unknown>;
  errors: Record<string, string[]>;
  parentColumns?: number;
  defaultFullSpan?: boolean;
  onChange?: SchemaRendererProps['onChange'];
  onBlur?: SchemaRendererProps['onBlur'];
  onTriggerAction?: SchemaRendererProps['onTriggerAction'];
  onUpload?: UploadHandler;
  onSearchOptions?: SchemaRendererProps['onSearchOptions'];
  onValidateWizardStep?: SchemaRendererProps['onValidateWizardStep'];
  onDeleteUpload?: SchemaRendererProps['onDeleteUpload'];
  uploadPreviewBaseUrl?: string;
}

function spanStyleFor(
  node: SchemaNode,
  parentColumns?: number,
  defaultFullSpan = false,
): React.CSSProperties {
  if (node.column_span) {
    return resolveColumnSpanStyle(node.column_span, parentColumns);
  }
  if (defaultFullSpan) {
    return { gridColumn: '1 / -1' };
  }
  return {};
}

function renderInlineActions(
  actions: InlineActionDescriptor[] | undefined,
  componentPath: string | undefined,
  onTriggerAction?: (frame: MountFrame) => void,
) {
  if (!actions || actions.length === 0) return null;
  return actions.map((act) => (
    <button
      key={act.name}
      type="button"
      className="fg-ac-btn fg-btn-xs"
      data-color={act.color}
      aria-label={act.a11y_label ?? act.label ?? act.name}
      onClick={() =>
        onTriggerAction?.({
          action: act.name,
          component_path: componentPath,
        })
      }
    >
      {act.icon && <FilagoIcon name={act.icon} size={14} />}
      {act.label ? <span>{act.label}</span> : !act.icon ? <span>+</span> : null}
    </button>
  ));
}

function CopyButton({ text }: { text: string }) {
  const [copied, setCopied] = useState(false);
  return (
    <button
      type="button"
      className="fg-ac-btn fg-icon-btn fg-btn-xs"
      aria-label={copied ? 'Copied' : 'Copy to clipboard'}
      title={copied ? 'Copied!' : 'Copy'}
      onClick={() => {
        void copyTextToClipboard(text).then((ok) => {
          if (ok) {
            setCopied(true);
            setTimeout(() => setCopied(false), 1500);
          }
        });
      }}
    >
      <FilagoIcon
        name={copied ? 'heroicon-o-clipboard-document-check' : 'heroicon-o-clipboard'}
        size={14}
      />
    </button>
  );
}

function FieldHeader({
  node,
  path,
  onTriggerAction,
}: {
  node: SchemaNode;
  path?: string;
  onTriggerAction?: (frame: MountFrame) => void;
}) {
  const hint = typeof node.props?.hint === 'string' ? node.props.hint : undefined;
  const hintIcon = typeof node.props?.hint_icon === 'string' ? node.props.hint_icon : undefined;
  const hintColor = typeof node.props?.hint_color === 'string' ? node.props.hint_color : undefined;
  const hintActions =
    (node.props?.hint_actions as InlineActionDescriptor[] | undefined) ?? [];

  if (!node.label && !hint && hintActions.length === 0) return null;

  return (
    <div className="fg-fo-field-header">
      {node.label && (
        <label htmlFor={node.id} className="fg-fo-label">
          {node.label}
          {node.required && (
            <span aria-hidden="true" style={{ color: 'var(--fg-danger-600)' }}>
              {' '}
              *
            </span>
          )}
        </label>
      )}
      {(hint || hintIcon || hintActions.length > 0) && (
        <div className="fg-fo-hint" style={{ color: semanticColorText(hintColor) }}>
          {hintIcon && <FilagoIcon name={hintIcon} size={14} />}
          {hint && <span>{hint}</span>}
          {renderInlineActions(hintActions, path, onTriggerAction)}
        </div>
      )}
    </div>
  );
}

function SchemaNodeView(props: NodeViewProps) {
  const {
    node,
    state,
    errors,
    parentColumns,
    defaultFullSpan = false,
    onChange,
    onBlur,
    onTriggerAction,
    onUpload,
    onSearchOptions,
    onValidateWizardStep,
    onDeleteUpload,
    uploadPreviewBaseUrl,
  } = props;

  const registry = useFilagoRegistry();
  const [collapsed, setCollapsed] = useState(Boolean(node.props?.collapsed));
  const [revealPassword, setRevealPassword] = useState(false);

  const initialTab =
    typeof node.props?.active_tab === 'number' && node.props.active_tab >= 0
      ? node.props.active_tab
      : 0;
  const [activeTab, setActiveTab] = useState(initialTab);

  const stepsCount = node.kind === 'wizard' ? (node.children ?? []).length : 0;
  const rawStartStep =
    typeof node.props?.start_on_step === 'number' ? node.props.start_on_step : 0;
  const initialStep =
    stepsCount > 0
      ? Math.max(0, Math.min(stepsCount - 1, rawStartStep >= stepsCount ? rawStartStep - 1 : rawStartStep))
      : 0;
  const [wizardStep, setWizardStep] = useState(initialStep);
  const [wizardValidating, setWizardValidating] = useState(false);
  const [wizardStepErrors, setWizardStepErrors] = useState<Record<string, string[]>>({});

  if (!node.visible) return null;

  const wrapStyle = spanStyleFor(node, parentColumns, defaultFullSpan);
  const gridCols = resolveResponsiveCount(node.columns, 1);
  const gridStyle: React.CSSProperties = {
    display: 'grid',
    gridTemplateColumns: `repeat(${Math.max(1, gridCols)}, minmax(0, 1fr))`,
    gap: '1rem',
  };

  const emitChange = (path: string, value: unknown) => {
    const next = setStatePath(state, path, value);
    onChange?.(path, value, next, node);
  };

  const childShared = {
    state,
    errors,
    parentColumns: Math.max(1, gridCols),
    onChange,
    onBlur,
    onTriggerAction,
    onUpload,
    onSearchOptions,
    onValidateWizardStep,
    onDeleteUpload,
    uploadPreviewBaseUrl,
  };

  // Custom registered entry / field override from createFilagoApp({ fields, entries })
  const customCompName =
    typeof node.props?.component === 'string'
      ? node.props.component
      : typeof node.props?.view === 'string'
        ? node.props.view
        : node.kind;
  const isEntryKind = node.kind.endsWith('_entry');
  const CustomComp = isEntryKind
    ? (registry.entries[customCompName] ?? registry.fields[customCompName])
    : registry.fields[customCompName];

  if (
    CustomComp &&
    (node.path ||
      node.kind === 'custom_entry' ||
      node.kind === 'custom_field' ||
      node.kind === 'custom')
  ) {
    const resolvedVal = node.path ? getStatePath(state, node.path) : node.props?.value;
    return (
      <div style={wrapStyle}>
        <CustomComp
          node={node}
          value={resolvedVal}
          onChange={(v) => {
            if (node.path) emitChange(node.path, v);
          }}
          onBlur={() => {
            if (node.path) onBlur?.(node.path, node);
          }}
          errors={node.path ? errors[node.path] : undefined}
        />
      </div>
    );
  }

  if (node.kind === 'repeater') {
    return (
      <div style={wrapStyle}>
        <RepeaterField {...props} />
      </div>
    );
  }

  if (node.kind === 'builder') {
    return (
      <div style={wrapStyle}>
        <BuilderFieldView {...props} />
      </div>
    );
  }

  if (node.kind === 'repeater_item' || node.kind === 'builder_item' || node.kind === 'repeatable_entry_item') {
    return (
      <div
        className="fg-fo-section"
        style={{ ...wrapStyle, display: 'grid', gridTemplateColumns: `repeat(${Math.max(1, gridCols)}, minmax(0, 1fr))`, gap: '1rem' }}
      >
        {node.children?.map((child) => (
          <SchemaNodeView key={child.id} {...childShared} node={child} />
        ))}
      </div>
    );
  }

  // Sub-form container (e.g. table.FormFilter / DateRangeFilter)
  if (node.kind === 'form') {
    const prefix = node.path ?? '';
    return (
      <div className="fg-fo-field" data-kind="form" style={wrapStyle}>
        {node.label && <span className="fg-fo-label">{node.label}</span>}
        <div style={gridStyle}>
          {(node.children ?? []).map((child) => {
            const scoped = prefix ? prefixFormChild(child, prefix) : child;
            return <SchemaNodeView key={scoped.id} {...childShared} node={scoped} />;
          })}
        </div>
      </div>
    );
  }

  // Layouts & Primes
  switch (node.kind) {
    case 'section': {
      const isAside = Boolean(node.props?.aside);
      const isCompact = Boolean(node.props?.compact);
      const icon = typeof node.props?.icon === 'string' ? node.props.icon : undefined;
      const description =
        typeof node.props?.description === 'string' ? node.props.description : undefined;
      const headerActions =
        (node.props?.header_actions as InlineActionDescriptor[] | undefined) ?? [];
      const footerActions =
        (node.props?.footer_actions as InlineActionDescriptor[] | undefined) ?? [];

      const headerBlock = (node.label || description || icon || headerActions.length > 0 || node.collapsible) ? (
        <div
          className="fg-section-header"
          style={{ marginBottom: !isAside && !collapsed ? '1rem' : 0 }}
        >
          <div style={{ display: 'flex', alignItems: 'flex-start', gap: '0.6rem', minWidth: 0 }}>
            {icon && (
              <span style={{ color: 'var(--fg-primary-600)', marginTop: '0.1rem' }}>
                <FilagoIcon name={icon} size={20} />
              </span>
            )}
            <div style={{ minWidth: 0 }}>
              {node.label && <h2 className="fg-section-title">{node.label}</h2>}
              {description && <p className="fg-section-desc">{description}</p>}
            </div>
          </div>
          <div style={{ display: 'flex', gap: '0.4rem', alignItems: 'center', flexShrink: 0 }}>
            {renderInlineActions(headerActions, node.id, onTriggerAction)}
            {node.collapsible && (
              <button
                type="button"
                className="fg-ac-btn fg-btn-xs"
                aria-expanded={!collapsed}
                onClick={() => setCollapsed((c) => !c)}
              >
                <FilagoIcon
                  name={collapsed ? 'heroicon-o-chevron-down' : 'heroicon-o-chevron-up'}
                  size={14}
                />
                <span>{collapsed ? 'Expand' : 'Collapse'}</span>
              </button>
            )}
          </div>
        </div>
      ) : null;

      const bodyBlock = !collapsed ? (
        <div className="fg-section-body">
          <div style={gridStyle}>
            {node.children?.map((child) => (
              <SchemaNodeView key={child.id} {...childShared} node={child} />
            ))}
          </div>
          {footerActions.length > 0 && (
            <div className="fg-section-footer">
              {renderInlineActions(footerActions, node.id, onTriggerAction)}
            </div>
          )}
        </div>
      ) : null;

      if (isAside) {
        return (
          <section
            className="fg-section-aside"
            data-compact={String(isCompact)}
            style={wrapStyle}
            aria-label={node.label}
          >
            <div className="fg-section-aside-meta">{headerBlock}</div>
            <div className="fg-fo-section" data-compact={String(isCompact)}>
              {bodyBlock}
            </div>
          </section>
        );
      }

      return (
        <section
          className="fg-fo-section"
          data-compact={String(isCompact)}
          style={wrapStyle}
          aria-label={node.label}
        >
          {headerBlock}
          {bodyBlock}
        </section>
      );
    }

    case 'grid':
    case 'group':
    case 'split':
    case 'flex':
      return (
        <div
          className={`fg-layout-${node.kind}`}
          style={{
            ...wrapStyle,
            ...(node.kind === 'flex'
              ? { display: 'flex', gap: '1rem', flexWrap: 'wrap', alignItems: 'flex-start' }
              : node.kind === 'split'
                ? { display: 'grid', gridTemplateColumns: `repeat(${Math.max(2, node.children?.length ?? 2)}, minmax(0, 1fr))`, gap: '1rem' }
                : gridStyle),
          }}
        >
          {node.children?.map((child) => (
            <SchemaNodeView
              key={child.id}
              {...childShared}
              parentColumns={node.kind === 'split' ? Math.max(2, node.children?.length ?? 2) : Math.max(1, gridCols)}
              node={child}
            />
          ))}
        </div>
      );

    case 'fused_group':
      return (
        <div className="fg-fo-field" data-kind="fused_group" style={wrapStyle}>
          {node.label && <span className="fg-fo-label">{node.label}</span>}
          <div
            className="fg-fused-group"
            style={{
              display: 'grid',
              gridTemplateColumns: `repeat(${Math.max(1, resolveResponsiveCount(node.columns, node.children?.length ?? 2))}, minmax(0, 1fr))`,
            }}
          >
            {node.children?.map((child) => (
              <div key={child.id} className="fg-fused-group-item">
                <SchemaNodeView
                  {...childShared}
                  parentColumns={Math.max(1, resolveResponsiveCount(node.columns, node.children?.length ?? 2))}
                  node={child}
                />
              </div>
            ))}
          </div>
          {node.helper_text && (
            <small style={{ opacity: 0.75, fontSize: '0.75rem' }}>{node.helper_text}</small>
          )}
        </div>
      );

    case 'fieldset':
      return (
        <fieldset className="fg-fo-section" style={wrapStyle}>
          {node.label && <legend style={{ fontWeight: 600, paddingInline: '0.5rem' }}>{node.label}</legend>}
          <div style={gridStyle}>
            {node.children?.map((child) => (
              <SchemaNodeView key={child.id} {...childShared} node={child} />
            ))}
          </div>
        </fieldset>
      );

    case 'tabs': {
      const tabs = (node.children ?? []).filter((t) => t.visible !== false);
      const safeIndex = Math.min(activeTab, Math.max(0, tabs.length - 1));
      const current = tabs[safeIndex];
      const contained = node.props?.contained !== false;
      const tabGridCols = resolveResponsiveCount(current?.columns, gridCols);
      const tabGridStyle: React.CSSProperties = {
        display: 'grid',
        gridTemplateColumns: `repeat(${Math.max(1, tabGridCols)}, minmax(0, 1fr))`,
        gap: '1rem',
      };

      return (
        <div className={contained ? 'fg-fo-section' : 'fg-tabs-uncontained'} style={wrapStyle}>
          <div
            role="tablist"
            aria-label={node.label ?? 'Tabs'}
            className="fg-tablist"
            onKeyDown={(e) => {
              if (tabs.length <= 1) return;
              let nextIdx = -1;
              if (e.key === 'ArrowRight') nextIdx = (safeIndex + 1) % tabs.length;
              else if (e.key === 'ArrowLeft') nextIdx = (safeIndex - 1 + tabs.length) % tabs.length;
              else if (e.key === 'Home') nextIdx = 0;
              else if (e.key === 'End') nextIdx = tabs.length - 1;
              if (nextIdx >= 0) {
                e.preventDefault();
                setActiveTab(nextIdx);
                if (typeof document !== 'undefined') {
                  document.getElementById(`${node.id}_tab_${nextIdx}`)?.focus();
                }
              }
            }}
          >
            {tabs.map((tab, idx) => {
              const icon = typeof tab.props?.icon === 'string' ? tab.props.icon : undefined;
              const badge = typeof tab.props?.badge === 'string' ? tab.props.badge : undefined;
              const badgeColor =
                typeof tab.props?.badge_color === 'string' ? tab.props.badge_color : 'primary';
              const isSelected = idx === safeIndex;
              return (
                <button
                  key={tab.id}
                  id={`${node.id}_tab_${idx}`}
                  type="button"
                  role="tab"
                  tabIndex={isSelected ? 0 : -1}
                  aria-selected={isSelected}
                  aria-controls={`${node.id}_panel_${idx}`}
                  className="fg-tab-btn"
                  data-active={String(isSelected)}
                  onClick={() => setActiveTab(idx)}
                >
                  {icon && <FilagoIcon name={icon} size={15} />}
                  <span>{tab.label}</span>
                  {badge && (
                    <span className="fg-ta-badge" data-color={badgeColor}>
                      {badge}
                    </span>
                  )}
                </button>
              );
            })}
          </div>
          {current && (
            <div
              id={`${node.id}_panel_${safeIndex}`}
              role="tabpanel"
              aria-labelledby={`${node.id}_tab_${safeIndex}`}
              style={tabGridStyle}
            >
              {current.children?.map((child) => (
                <SchemaNodeView
                  key={child.id}
                  {...childShared}
                  parentColumns={Math.max(1, tabGridCols)}
                  node={child}
                />
              ))}
            </div>
          )}
        </div>
      );
    }

    case 'wizard': {
      const steps = (node.children ?? []).filter((s) => s.visible !== false);
      const safeStep = Math.min(wizardStep, Math.max(0, steps.length - 1));
      const current = steps[safeStep];
      const skippable = Boolean(node.props?.skippable);
      const submitAction = node.props?.submit_action as InlineActionDescriptor | undefined;
      const mergedErrors = { ...errors, ...wizardStepErrors };
      const stepCols = resolveResponsiveCount(current?.columns, gridCols);
      const stepGridStyle: React.CSSProperties = {
        display: 'grid',
        gridTemplateColumns: `repeat(${Math.max(1, stepCols)}, minmax(0, 1fr))`,
        gap: '1rem',
      };

      const goToStep = async (targetIdx: number) => {
        if (targetIdx < 0 || targetIdx >= steps.length) return;
        if (targetIdx <= safeStep) {
          setWizardStepErrors({});
          setWizardStep(targetIdx);
          return;
        }
        if (!skippable && targetIdx > safeStep + 1) return;
        if (onValidateWizardStep) {
          setWizardValidating(true);
          try {
            const res = await onValidateWizardStep(node.id, safeStep, state);
            if (!res.valid) {
              setWizardStepErrors(res.errors ?? {});
              return;
            }
            setWizardStepErrors({});
          } catch (err) {
            setWizardStepErrors({ _general: [(err as Error).message || 'Step validation failed.'] });
            return;
          } finally {
            setWizardValidating(false);
          }
        }
        setWizardStep(targetIdx);
      };

      return (
        <div className="fg-fo-section fg-wizard" style={wrapStyle}>
          <ol className="fg-wizard-steps">
            {steps.map((s, idx) => {
              const icon = typeof s.props?.icon === 'string' ? s.props.icon : undefined;
              const isCurrent = idx === safeStep;
              const isDone = idx < safeStep;
              const canJump = skippable || idx <= safeStep;
              return (
                <li
                  key={s.id}
                  className="fg-wizard-step-item"
                  data-state={isCurrent ? 'current' : isDone ? 'complete' : 'upcoming'}
                >
                  <button
                    type="button"
                    className="fg-wizard-step-btn"
                    aria-current={isCurrent ? 'step' : undefined}
                    disabled={!canJump || wizardValidating}
                    onClick={() => void goToStep(idx)}
                  >
                    <span className="fg-wizard-step-index">
                      {isDone ? (
                        <FilagoIcon name="heroicon-o-check" size={14} />
                      ) : icon ? (
                        <FilagoIcon name={icon} size={14} />
                      ) : (
                        idx + 1
                      )}
                    </span>
                    <span>{s.label}</span>
                  </button>
                </li>
              );
            })}
          </ol>

          {current && (
            <div style={stepGridStyle}>
              {current.children?.map((child) => (
                <SchemaNodeView
                  key={child.id}
                  {...childShared}
                  errors={mergedErrors}
                  parentColumns={Math.max(1, stepCols)}
                  node={child}
                />
              ))}
            </div>
          )}

          <div className="fg-wizard-footer">
            <button
              type="button"
              className="fg-ac-btn"
              disabled={safeStep === 0 || wizardValidating}
              onClick={() => void goToStep(safeStep - 1)}
            >
              Previous
            </button>

            {safeStep < steps.length - 1 ? (
              <button
                type="button"
                className="fg-ac-btn"
                data-color="primary"
                disabled={wizardValidating}
                onClick={() => void goToStep(safeStep + 1)}
              >
                {wizardValidating ? 'Validating…' : 'Next'}
              </button>
            ) : submitAction ? (
              <button
                type="button"
                className="fg-ac-btn"
                data-color={submitAction.color ?? 'primary'}
                onClick={() => onTriggerAction?.({ action: submitAction.name })}
              >
                {submitAction.icon && <FilagoIcon name={submitAction.icon} size={15} />}
                <span>{submitAction.label ?? submitAction.name}</span>
              </button>
            ) : null}
          </div>
        </div>
      );
    }

    case 'callout':
    case 'empty_state': {
      const color = typeof node.props?.color === 'string' ? node.props.color : 'info';
      const icon = typeof node.props?.icon === 'string' ? node.props.icon : undefined;
      const description =
        typeof node.props?.description === 'string' ? node.props.description : undefined;
      const actions = (node.props?.actions as InlineActionDescriptor[] | undefined) ?? [];

      return (
        <div
          className={node.kind === 'callout' ? 'fg-fo-section fg-callout' : 'fg-fo-section fg-empty-state'}
          data-kind={node.kind}
          data-color={color}
          style={wrapStyle}
        >
          {icon && (
            <span style={{ color: semanticColorText(color), display: 'inline-flex' }}>
              <FilagoIcon name={icon} size={node.kind === 'empty_state' ? 28 : 20} />
            </span>
          )}
          <div style={{ flex: 1 }}>
            {node.label && <strong>{node.label}</strong>}
            {description && <p style={{ margin: '0.25rem 0 0', fontSize: '0.875rem', opacity: 0.85 }}>{description}</p>}
            {actions.length > 0 && (
              <div style={{ display: 'flex', gap: '0.5rem', marginTop: '0.75rem', flexWrap: 'wrap', justifyContent: node.kind === 'empty_state' ? 'center' : 'flex-start' }}>
                {renderInlineActions(actions, node.id, onTriggerAction)}
              </div>
            )}
          </div>
        </div>
      );
    }

    case 'text_prime': {
      const color = typeof node.props?.color === 'string' ? node.props.color : undefined;
      return (
        <p style={{ ...wrapStyle, margin: 0, color: semanticColorText(color) }}>
          {node.label}
        </p>
      );
    }

    case 'image_prime':
      return (
        <div style={wrapStyle}>
          <img
            src={String(node.props?.src ?? '')}
            alt={String(node.props?.alt ?? node.label ?? '')}
            style={{ maxWidth: '100%', borderRadius: '0.5rem' }}
          />
        </div>
      );

    case 'icon_prime': {
      const iconName = String(node.props?.icon ?? node.label ?? '');
      const color = typeof node.props?.color === 'string' ? node.props.color : undefined;
      return (
        <span style={{ ...wrapStyle, color: semanticColorText(color), display: 'inline-flex', alignItems: 'center' }}>
          <FilagoIcon name={iconName} aria-label={node.label || undefined} />
        </span>
      );
    }

    case 'unordered_list': {
      const items = (node.props?.items as string[] | undefined) ?? [];
      return (
        <ul style={{ ...wrapStyle, margin: 0, paddingInlineStart: '1.25rem' }}>
          {items.map((item, idx) => (
            <li key={`${item}-${idx}`}>{item}</li>
          ))}
        </ul>
      );
    }

    case 'actions': {
      const actions = (node.props?.actions as InlineActionDescriptor[] | undefined) ?? [];
      return (
        <div style={{ ...wrapStyle, display: 'flex', gap: '0.5rem', flexWrap: 'wrap' }}>
          {renderInlineActions(actions, node.id, onTriggerAction)}
        </div>
      );
    }

    // -------------------------------------------------------------------------
    // Infolist Entries
    // -------------------------------------------------------------------------
    case 'text_entry':
    case 'icon_entry':
    case 'image_entry':
    case 'color_entry':
    case 'code_entry':
    case 'key_value_entry':
    case 'custom_entry': {
      const formatted = String(node.props?.formatted ?? '');
      const rawVal = node.props?.value !== undefined ? node.props.value : node.path ? getStatePath(state, node.path) : undefined;
      const isBadge = Boolean(node.props?.badge);
      const copyable = Boolean(node.props?.copyable);
      const color = typeof node.props?.color === 'string' ? node.props.color : undefined;
      const icon = typeof node.props?.icon === 'string' ? node.props.icon : undefined;
      const url = typeof node.props?.url === 'string' ? node.props.url : undefined;
      const openInNewTab = Boolean(node.props?.open_in_new_tab);
      const tooltip = typeof node.props?.tooltip === 'string' ? node.props.tooltip : undefined;
      const hint = typeof node.props?.hint === 'string' ? node.props.hint : undefined;
      const hintActions = (node.props?.hint_actions as InlineActionDescriptor[] | undefined) ?? [];
      const suffixActions = (node.props?.suffix_actions as InlineActionDescriptor[] | undefined) ?? [];
      const weight = typeof node.props?.weight === 'string' ? node.props.weight : undefined;
      const fontWeight =
        weight === 'bold' ? 700 : weight === 'semibold' ? 600 : weight === 'medium' ? 500 : undefined;

      const renderEntryValue = () => {
        if (node.kind === 'icon_entry') {
          const resolvedIcon =
            icon ||
            (node.props?.boolean
              ? rawVal
                ? 'heroicon-o-check-circle'
                : 'heroicon-o-x-circle'
              : formatted);
          return (
            <span style={{ color: semanticColorText(color), display: 'inline-flex', alignItems: 'center' }} title={tooltip}>
              <FilagoIcon name={resolvedIcon} size={20} aria-label={node.label} />
            </span>
          );
        }

        if (node.kind === 'image_entry') {
          const circular = Boolean(node.props?.circular);
          const stacked = Boolean(node.props?.stacked);
          const sizePx = typeof node.props?.size === 'number' ? node.props.size : undefined;
          const ring = typeof node.props?.ring === 'number' ? node.props.ring : stacked ? 2 : 0;
          const limitImages = typeof node.props?.limit_images === 'number' ? node.props.limit_images : 0;
          const fallback = typeof node.props?.default_image_url === 'string' ? node.props.default_image_url : '';

          const rawList = Array.isArray(rawVal)
            ? rawVal.map(String).filter(Boolean)
            : formatted
              ? [formatted]
              : fallback
                ? [fallback]
                : [];
          if (rawList.length === 0) return <span style={{ opacity: 0.6 }}>—</span>;

          const visibleImgs = limitImages > 0 ? rawList.slice(0, limitImages) : rawList;
          const extraCount = limitImages > 0 ? Math.max(0, rawList.length - limitImages) : 0;

          return (
            <div className={stacked ? 'fg-image-stack' : 'fg-image-row'}>
              {visibleImgs.map((src, i) => (
                <img
                  key={`${src}-${i}`}
                  src={src}
                  alt={node.label ?? ''}
                  title={tooltip}
                  style={{
                    width: sizePx ? `${sizePx}px` : stacked ? '2.5rem' : undefined,
                    height: sizePx ? `${sizePx}px` : stacked ? '2.5rem' : undefined,
                    maxWidth: sizePx ? undefined : '12rem',
                    objectFit: 'cover',
                    borderRadius: circular ? '9999px' : '0.5rem',
                    boxShadow: ring > 0 ? `0 0 0 ${ring}px var(--fg-surface)` : undefined,
                  }}
                />
              ))}
              {extraCount > 0 && (
                <span className="fg-ta-badge" data-color="gray">
                  +{extraCount}
                </span>
              )}
            </div>
          );
        }

        if (node.kind === 'color_entry') {
          return (
            <span style={{ display: 'inline-flex', alignItems: 'center', gap: '0.45rem' }} title={tooltip}>
              <span
                className="fg-color-swatch"
                style={{ backgroundColor: formatted || 'transparent' }}
              />
              <code>{formatted || '—'}</code>
              {copyable && formatted && <CopyButton text={formatted} />}
            </span>
          );
        }

        if (node.kind === 'code_entry') {
          const lang = typeof node.props?.language === 'string' ? node.props.language : undefined;
          return (
            <div className="fg-code-entry">
              <div className="fg-code-entry-bar">
                {lang && (
                  <span className="fg-ta-badge" data-color="gray">
                    {lang}
                  </span>
                )}
                <CopyButton text={formatted} />
              </div>
              <pre className="fg-code-block">
                <code>{formatted}</code>
              </pre>
            </div>
          );
        }

        if (node.kind === 'key_value_entry') {
          const keyLabel = typeof node.props?.key_label === 'string' ? node.props.key_label : 'Key';
          const valueLabel = typeof node.props?.value_label === 'string' ? node.props.value_label : 'Value';
          const entries =
            rawVal && typeof rawVal === 'object' && !Array.isArray(rawVal)
              ? Object.entries(rawVal as Record<string, unknown>)
              : [];
          if (entries.length === 0) return <span style={{ opacity: 0.6 }}>—</span>;
          return (
            <table className="fg-ta-table fg-kv-table">
              <thead>
                <tr>
                  <th>{keyLabel}</th>
                  <th>{valueLabel}</th>
                </tr>
              </thead>
              <tbody>
                {entries.map(([k, v]) => (
                  <tr key={k}>
                    <td style={{ fontWeight: 500 }}>{k}</td>
                    <td>{String(v ?? '')}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          );
        }

        // text_entry & fallback custom_entry
        const listItems = node.props?.items as string[] | undefined;
        let content: React.ReactNode;

        if (listItems && listItems.length > 0 && node.props?.bulleted) {
          content = (
            <ul style={{ margin: 0, paddingInlineStart: '1.15rem' }}>
              {listItems.map((it, i) => (
                <li key={i}>{it}</li>
              ))}
            </ul>
          );
        } else if (listItems && listItems.length > 0 && node.props?.list_with_line_breaks) {
          content = (
            <div style={{ display: 'flex', flexDirection: 'column', gap: '0.15rem' }}>
              {listItems.map((it, i) => (
                <span key={i}>{it}</span>
              ))}
            </div>
          );
        } else if (node.props?.markdown && formatted) {
          content = (
            <div
              className="fg-markdown-inline"
              dangerouslySetInnerHTML={{ __html: renderSafeMarkdown(formatted) }}
            />
          );
        } else if (node.props?.html && formatted) {
          content = <div dangerouslySetInnerHTML={{ __html: sanitizeHtml(formatted) }} />;
        } else if (isBadge) {
          content = (
            <span className="fg-ta-badge" data-color={color ?? 'gray'} title={tooltip}>
              {icon && <FilagoIcon name={icon} size={13} />}
              <span>{formatted || '—'}</span>
            </span>
          );
        } else {
          content = (
            <span
              title={tooltip}
              style={{
                display: 'inline-flex',
                alignItems: 'center',
                gap: '0.35rem',
                color: semanticColorText(color),
                fontWeight,
              }}
            >
              {icon && <FilagoIcon name={icon} size={16} />}
              <span>{formatted || '—'}</span>
            </span>
          );
        }

        if (url) {
          content = (
            <a
              href={url}
              target={openInNewTab ? '_blank' : undefined}
              rel={openInNewTab ? 'noopener noreferrer' : undefined}
              className="fg-link"
            >
              {content}
            </a>
          );
        }

        return (
          <div style={{ display: 'inline-flex', alignItems: 'center', gap: '0.4rem', flexWrap: 'wrap' }}>
            {content}
            {copyable && formatted && <CopyButton text={formatted} />}
            {renderInlineActions(suffixActions, node.path ?? node.id, onTriggerAction)}
          </div>
        );
      };

      return (
        <div className="fg-in-entry" data-kind={node.kind} style={wrapStyle}>
          {(node.label || hint || hintActions.length > 0) && (
            <div className="fg-fo-field-header">
              {node.label && <span className="fg-in-label">{node.label}</span>}
              {(hint || hintActions.length > 0) && (
                <div className="fg-fo-hint">
                  {hint && <span>{hint}</span>}
                  {renderInlineActions(hintActions, node.path ?? node.id, onTriggerAction)}
                </div>
              )}
            </div>
          )}
          {renderEntryValue()}
          {node.helper_text && (
            <small style={{ opacity: 0.75, fontSize: '0.75rem' }}>{node.helper_text}</small>
          )}
        </div>
      );
    }

    case 'repeatable_entry': {
      const path = node.path ?? '';
      const serverItems = (node.children ?? []).filter(
        (c) => c.kind === 'repeatable_entry_item',
      );
      if (serverItems.length > 0) {
        return (
          <div className="fg-in-entry" data-kind={node.kind} style={wrapStyle}>
            {node.label && <span className="fg-in-label">{node.label}</span>}
            <div style={{ display: 'flex', flexDirection: 'column', gap: '0.75rem' }}>
              {serverItems.map((item) => (
                <SchemaNodeView key={item.id} {...childShared} node={item} />
              ))}
            </div>
          </div>
        );
      }

      const raw = getStatePath(state, path);
      const records: Array<[string, unknown]> = Array.isArray(raw)
        ? raw.map((item, idx) => [String(idx), item] as [string, unknown])
        : raw !== null && typeof raw === 'object'
          ? Object.entries(raw as Record<string, unknown>)
          : [];
      return (
        <div className="fg-in-entry" data-kind={node.kind} style={wrapStyle}>
          {node.label && <span className="fg-in-label">{node.label}</span>}
          {records.length === 0 && <span style={{ opacity: 0.7 }}>No items.</span>}
          {records.map(([key]) => (
            <div
              key={key}
              className="fg-fo-section"
              style={{ display: 'grid', gap: '0.75rem', marginBottom: '0.5rem' }}
            >
              {(node.children ?? []).map((child) => (
                <SchemaNodeView
                  key={`${child.id}_${key}`}
                  {...childShared}
                  node={prefixTemplateNode(child, path, key)}
                />
              ))}
            </div>
          ))}
        </div>
      );
    }

    // -------------------------------------------------------------------------
    // Form Fields
    // -------------------------------------------------------------------------
    default: {
      const path = node.path ?? node.id;
      const value = getStatePath(state, path);
      const fieldErrors = errors[path] ?? [];
      const options = (node.props?.options as SelectOption[] | undefined) ?? [];
      const prefixActions =
        (node.props?.prefix_actions as InlineActionDescriptor[] | undefined) ?? [];
      const suffixActions =
        (node.props?.suffix_actions as InlineActionDescriptor[] | undefined) ?? [];
      const prefixText = typeof node.props?.prefix === 'string' ? node.props.prefix : undefined;
      const suffixText = typeof node.props?.suffix === 'string' ? node.props.suffix : undefined;
      const prefixIcon =
        typeof node.props?.prefix_icon === 'string' ? node.props.prefix_icon : undefined;
      const suffixIcon =
        typeof node.props?.suffix_icon === 'string' ? node.props.suffix_icon : undefined;
      const inputType =
        typeof node.props?.input_type === 'string' ? node.props.input_type : 'text';
      const readOnly = Boolean(node.props?.read_only);

      if (node.kind === 'hidden') {
        return <input type="hidden" name={path} value={String(value ?? '')} />;
      }

      const renderFooter = () => (
        <>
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
        </>
      );

      if (node.kind === 'query_builder') {
        const rules = (node.props?.rules as QueryBuilderRuleConfig[] | undefined) ?? [];
        return (
          <div className="fg-fo-field" data-kind={node.kind} style={wrapStyle}>
            <FieldHeader node={node} path={path} onTriggerAction={onTriggerAction} />
            <QueryBuilderInput
              rules={rules}
              value={value}
              disabled={node.disabled}
              label={node.label}
              onChange={(next) => emitChange(path, next)}
            />
            {renderFooter()}
          </div>
        );
      }

      if (node.kind === 'file_upload') {
        return (
          <div className="fg-fo-field" data-kind={node.kind} style={wrapStyle}>
            <FieldHeader node={node} path={path} onTriggerAction={onTriggerAction} />
            <FileUploadField
              node={node}
              value={value}
              onChange={(next) => emitChange(path, next)}
              onUpload={onUpload}
              onDeleteUpload={onDeleteUpload}
              uploadPreviewBaseUrl={uploadPreviewBaseUrl}
            />
            {renderFooter()}
          </div>
        );
      }

      if (node.kind === 'rich_editor') {
        return (
          <div className="fg-fo-field" data-kind={node.kind} style={wrapStyle}>
            <FieldHeader node={node} path={path} onTriggerAction={onTriggerAction} />
            <RichEditorField
              node={node}
              path={path}
              value={String(value ?? '')}
              onChange={(next) => emitChange(path, next)}
              onBlur={() => onBlur?.(path, node)}
            />
            {renderFooter()}
          </div>
        );
      }

      if (node.kind === 'markdown_editor') {
        return (
          <div className="fg-fo-field" data-kind={node.kind} style={wrapStyle}>
            <FieldHeader node={node} path={path} onTriggerAction={onTriggerAction} />
            <MarkdownEditorField
              node={node}
              path={path}
              value={String(value ?? '')}
              onChange={(next) => emitChange(path, next)}
              onBlur={() => onBlur?.(path, node)}
            />
            {renderFooter()}
          </div>
        );
      }

      if (node.kind === 'code_editor') {
        return (
          <div className="fg-fo-field" data-kind={node.kind} style={wrapStyle}>
            <FieldHeader node={node} path={path} onTriggerAction={onTriggerAction} />
            <CodeEditorField
              node={node}
              path={path}
              value={String(value ?? '')}
              onChange={(next) => emitChange(path, next)}
              onBlur={() => onBlur?.(path, node)}
            />
            {renderFooter()}
          </div>
        );
      }

      if (node.kind === 'checkbox_list') {
        return (
          <div className="fg-fo-field" data-kind={node.kind} style={wrapStyle}>
            <FieldHeader node={node} path={path} onTriggerAction={onTriggerAction} />
            <CheckboxListField
              node={node}
              value={value}
              options={options}
              onChange={(next) => emitChange(path, next)}
              onBlur={() => onBlur?.(path, node)}
            />
            {renderFooter()}
          </div>
        );
      }

      if (node.kind === 'radio') {
        const inline = Boolean(node.props?.inline);
        const columns = Number(node.props?.columns ?? 1);
        return (
          <div className="fg-fo-field" data-kind={node.kind} style={wrapStyle}>
            <FieldHeader node={node} path={path} onTriggerAction={onTriggerAction} />
            <div
              role="radiogroup"
              aria-label={node.label}
              style={
                inline
                  ? { display: 'flex', gap: '1rem', flexWrap: 'wrap' }
                  : { display: 'grid', gridTemplateColumns: `repeat(${Math.max(1, columns)}, minmax(0, 1fr))`, gap: '0.5rem' }
              }
            >
              {options.map((opt) => (
                <label key={opt.value} className="fg-checkbox-item">
                  <input
                    type="radio"
                    name={path}
                    value={opt.value}
                    checked={String(value ?? '') === opt.value}
                    disabled={node.disabled || opt.disabled}
                    onChange={() => emitChange(path, opt.value)}
                    onBlur={() => onBlur?.(path, node)}
                  />
                  <span>
                    <span style={{ display: 'block', fontWeight: 500 }}>{opt.label}</span>
                    {opt.description && (
                      <small style={{ display: 'block', opacity: 0.72, fontSize: '0.75rem' }}>
                        {opt.description}
                      </small>
                    )}
                  </span>
                </label>
              ))}
            </div>
            {renderFooter()}
          </div>
        );
      }

      if (node.kind === 'toggle_buttons') {
        const isMultiple = Boolean(node.props?.multiple);
        const isGrouped = Boolean(node.props?.grouped);
        const selectedArr = isMultiple
          ? Array.isArray(value)
            ? value.map(String)
            : value
              ? [String(value)]
              : []
          : [String(value ?? '')];

        return (
          <div className="fg-fo-field" data-kind={node.kind} style={wrapStyle}>
            <FieldHeader node={node} path={path} onTriggerAction={onTriggerAction} />
            <div
              role="group"
              aria-label={node.label}
              className={isGrouped ? 'fg-btn-group' : 'fg-toggle-btn-list'}
            >
              {options.map((opt) => {
                const isSelected = selectedArr.includes(opt.value);
                return (
                  <button
                    key={opt.value}
                    type="button"
                    aria-pressed={isSelected}
                    className="fg-ac-btn"
                    data-color={isSelected ? (opt.color ?? 'primary') : undefined}
                    disabled={node.disabled || opt.disabled}
                    onClick={() => {
                      if (isMultiple) {
                        const next = isSelected
                          ? selectedArr.filter((v) => v !== opt.value)
                          : [...selectedArr, opt.value];
                        emitChange(path, next);
                      } else {
                        emitChange(path, opt.value);
                      }
                    }}
                  >
                    {opt.icon && <FilagoIcon name={opt.icon} size={15} />}
                    <span>{opt.label}</span>
                  </button>
                );
              })}
            </div>
            {renderFooter()}
          </div>
        );
      }

      if (node.kind === 'tags_input') {
        return (
          <div className="fg-fo-field" data-kind={node.kind} style={wrapStyle}>
            <FieldHeader node={node} path={path} onTriggerAction={onTriggerAction} />
            <TagsInputField
              node={node}
              path={path}
              value={value}
              onChange={(next) => emitChange(path, next)}
              onBlur={() => onBlur?.(path, node)}
            />
            {renderFooter()}
          </div>
        );
      }

      if (node.kind === 'key_value') {
        return (
          <div className="fg-fo-field" data-kind={node.kind} style={wrapStyle}>
            <FieldHeader node={node} path={path} onTriggerAction={onTriggerAction} />
            <KeyValueField
              node={node}
              value={value}
              onChange={(next) => emitChange(path, next)}
              onBlur={() => onBlur?.(path, node)}
            />
            {renderFooter()}
          </div>
        );
      }

      if (node.kind === 'toggle') {
        const checked = value === true || value === 1 || value === '1' || value === 'true';
        return (
          <div className="fg-fo-field" data-kind={node.kind} style={wrapStyle}>
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '0.75rem' }}>
              <label htmlFor={node.id} className="fg-switch-label">
                <span className="fg-switch" data-checked={String(checked)}>
                  <input
                    id={node.id}
                    name={path}
                    type="checkbox"
                    role="switch"
                    aria-checked={checked}
                    disabled={node.disabled}
                    checked={checked}
                    onChange={(e) => emitChange(path, e.target.checked)}
                    onBlur={() => onBlur?.(path, node)}
                  />
                  <span className="fg-switch-track">
                    <span className="fg-switch-thumb" />
                  </span>
                </span>
                <span className="fg-fo-label">
                  {node.label}
                  {node.required && <span aria-hidden="true"> *</span>}
                </span>
              </label>
            </div>
            {renderFooter()}
          </div>
        );
      }

      if (node.kind === 'checkbox') {
        const checked = value === true || value === 1 || value === '1' || value === 'true';
        return (
          <div className="fg-fo-field" data-kind={node.kind} style={wrapStyle}>
            <label htmlFor={node.id} className="fg-checkbox-item">
              <input
                id={node.id}
                name={path}
                type="checkbox"
                disabled={node.disabled}
                checked={checked}
                onChange={(e) => emitChange(path, e.target.checked)}
                onBlur={() => onBlur?.(path, node)}
              />
              <span className="fg-fo-label">
                {node.label}
                {node.required && <span aria-hidden="true"> *</span>}
              </span>
            </label>
            {renderFooter()}
          </div>
        );
      }

      if (node.kind === 'slider') {
        const min = typeof node.props?.min === 'number' ? node.props.min : 0;
        const max = typeof node.props?.max === 'number' ? node.props.max : 100;
        const step = typeof node.props?.step === 'number' ? node.props.step : 1;
        const numVal = value === undefined || value === null || value === '' ? min : Number(value);
        return (
          <div className="fg-fo-field" data-kind={node.kind} style={wrapStyle}>
            <div className="fg-fo-field-header">
              {node.label && (
                <label htmlFor={node.id} className="fg-fo-label">
                  {node.label}
                  {node.required && <span aria-hidden="true"> *</span>}
                </label>
              )}
              <span className="fg-ta-badge" data-color="primary">
                {numVal}
              </span>
            </div>
            <input
              id={node.id}
              name={path}
              type="range"
              min={min}
              max={max}
              step={step}
              disabled={node.disabled}
              value={numVal}
              onChange={(e) => emitChange(path, Number(e.target.value))}
              onBlur={() => onBlur?.(path, node)}
              style={{ width: '100%' }}
            />
            <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: '0.75rem', opacity: 0.7 }}>
              <span>{min}</span>
              {Boolean(node.props?.pips) && <span>{Math.round((min + max) / 2)}</span>}
              <span>{max}</span>
            </div>
            {renderFooter()}
          </div>
        );
      }

      if (node.kind === 'color_picker') {
        const strVal = String(value ?? '');
        const safeHex = /^#[0-9a-fA-F]{6}$/.test(strVal) ? strVal : '#f59e0b';
        return (
          <div className="fg-fo-field" data-kind={node.kind} style={wrapStyle}>
            <FieldHeader node={node} path={path} onTriggerAction={onTriggerAction} />
            <div style={{ display: 'flex', gap: '0.5rem', alignItems: 'center' }}>
              <input
                type="color"
                aria-label={`${node.label ?? path} swatch`}
                disabled={node.disabled}
                value={safeHex}
                onChange={(e) => emitChange(path, e.target.value)}
                className="fg-color-input"
              />
              <input
                id={node.id}
                name={path}
                type="text"
                className="fg-fo-input"
                disabled={node.disabled}
                readOnly={readOnly}
                placeholder={node.placeholder ?? '#000000'}
                value={strVal}
                onChange={(e) => emitChange(path, e.target.value)}
                onBlur={() => onBlur?.(path, node)}
              />
            </div>
            {renderFooter()}
          </div>
        );
      }

      if (
        node.kind === 'date_picker' ||
        node.kind === 'datetime_picker' ||
        node.kind === 'time_picker'
      ) {
        const minDate = typeof node.props?.min_date === 'string' ? node.props.min_date : undefined;
        const maxDate = typeof node.props?.max_date === 'string' ? node.props.max_date : undefined;
        const timezone = typeof node.props?.timezone === 'string' ? node.props.timezone : undefined;
        const seconds = Boolean(node.props?.seconds);
        const strVal = String(value ?? '');

        return (
          <div className="fg-fo-field" data-kind={node.kind} style={wrapStyle}>
            <FieldHeader node={node} path={path} onTriggerAction={onTriggerAction} />
            {node.kind === 'time_picker' ? (
              <div style={{ display: 'flex', gap: '0.4rem', alignItems: 'center' }}>
                <input
                  id={node.id}
                  name={path}
                  type="time"
                  className="fg-fo-input"
                  disabled={node.disabled}
                  readOnly={readOnly}
                  required={node.required}
                  min={minDate}
                  max={maxDate}
                  step={seconds ? 1 : undefined}
                  aria-describedby={node.a11y?.described_by}
                  value={strVal}
                  onChange={(e) => emitChange(path, e.target.value)}
                  onBlur={() => onBlur?.(path, node)}
                />
                {strVal && !node.disabled && !readOnly && (
                  <button
                    type="button"
                    className="fg-ac-btn fg-icon-btn fg-btn-xs"
                    aria-label="Clear time"
                    onClick={() => emitChange(path, '')}
                  >
                    <FilagoIcon name="heroicon-o-x-mark" size={14} />
                  </button>
                )}
              </div>
            ) : (
              <DateCalendarField
                node={node}
                path={path}
                value={strVal}
                readOnly={readOnly}
                onChange={(next) => emitChange(path, next)}
                onBlur={() => onBlur?.(path, node)}
              />
            )}
            {timezone && (
              <small style={{ opacity: 0.7, fontSize: '0.75rem' }}>Timezone: {timezone}</small>
            )}
            {renderFooter()}
          </div>
        );
      }

      if (node.kind === 'table_select' || node.kind === 'modal_table_select') {
        return (
          <div className="fg-fo-field" data-kind={node.kind} style={wrapStyle}>
            <FieldHeader node={node} path={path} onTriggerAction={onTriggerAction} />
            <TableSelectField
              node={node}
              path={path}
              value={value}
              options={options}
              modal={node.kind === 'modal_table_select'}
              onChange={(next) => emitChange(path, next)}
              onBlur={() => onBlur?.(path, node)}
              onSearchOptions={onSearchOptions}
            />
            {renderFooter()}
          </div>
        );
      }

      if (node.kind === 'custom_field') {
        const compLabel =
          typeof node.props?.component === 'string'
            ? node.props.component
            : typeof node.props?.view === 'string'
              ? node.props.view
              : 'custom_field';
        return (
          <div className="fg-fo-field" data-kind={node.kind} style={wrapStyle}>
            <FieldHeader node={node} path={path} onTriggerAction={onTriggerAction} />
            <input
              id={node.id}
              name={path}
              type="text"
              className="fg-fo-input"
              disabled={node.disabled}
              readOnly={readOnly}
              placeholder={node.placeholder ?? `Custom field (${compLabel})`}
              aria-describedby={node.a11y?.described_by}
              value={typeof value === 'object' && value !== null ? JSON.stringify(value) : String(value ?? '')}
              onChange={(e) => emitChange(path, e.target.value)}
              onBlur={() => onBlur?.(path, node)}
            />
            {renderFooter()}
          </div>
        );
      }

      if (node.kind === 'select') {
        return (
          <div className="fg-fo-field" data-kind={node.kind} style={wrapStyle}>
            <FieldHeader node={node} path={path} onTriggerAction={onTriggerAction} />
            <div style={{ display: 'flex', gap: '0.4rem', alignItems: 'center' }}>
              {renderInlineActions(prefixActions, path, onTriggerAction)}
              <div style={{ flex: 1, minWidth: 0 }}>
                <RichSelectField
                  node={node}
                  path={path}
                  value={value}
                  options={options}
                  onChange={(next) => emitChange(path, next)}
                  onBlur={() => onBlur?.(path, node)}
                  onSearchOptions={onSearchOptions}
                />
              </div>
              {renderInlineActions(suffixActions, path, onTriggerAction)}
            </div>
            {renderFooter()}
          </div>
        );
      }

      const extraAttr = safeExtraAttributes(node.props?.extra_attributes);

      if (node.kind === 'textarea') {
        const autosize = Boolean(node.props?.autosize);
        return (
          <div className="fg-fo-field" data-kind={node.kind} style={wrapStyle}>
            <FieldHeader node={node} path={path} onTriggerAction={onTriggerAction} />
            <textarea
              {...extraAttr.attrs}
              id={node.id}
              name={path}
              className={extraAttr.className ? `fg-fo-input ${extraAttr.className}` : 'fg-fo-input'}
              rows={Number(node.props?.rows ?? 4)}
              disabled={node.disabled}
              readOnly={readOnly}
              required={node.required}
              minLength={typeof node.props?.min_length === 'number' ? node.props.min_length : undefined}
              maxLength={typeof node.props?.max_length === 'number' ? node.props.max_length : undefined}
              placeholder={node.placeholder}
              aria-describedby={node.a11y?.described_by}
              style={autosize ? { resize: 'none', overflow: 'hidden' } : undefined}
              value={String(value ?? '')}
              onChange={(e) => {
                if (autosize) {
                  e.currentTarget.style.height = 'auto';
                  e.currentTarget.style.height = `${e.currentTarget.scrollHeight}px`;
                }
                emitChange(path, e.target.value);
              }}
              onBlur={() => onBlur?.(path, node)}
            />
            {renderFooter()}
          </div>
        );
      }

      // Default: text_input (supports prefix/suffix text & icons, prefix/suffix actions,
      // revealable password, mask, datalist, read_only, min/max/step/minLength/maxLength)
      const isPassword = inputType === 'password';
      const isRevealable = isPassword && Boolean(node.props?.revealable);
      const effectiveType = isRevealable && revealPassword ? 'text' : inputType;
      const mask = typeof node.props?.mask === 'string' ? node.props.mask : undefined;
      const moneyDecimals =
        typeof node.props?.money_decimals === 'number' ? node.props.money_decimals : 2;
      const datalist = (node.props?.datalist as string[] | undefined) ?? [];
      const datalistId = datalist.length > 0 ? `${node.id}_datalist` : undefined;
      const hasAffix = Boolean(prefixText || prefixIcon || suffixText || suffixIcon || isRevealable);
      const baseInputClass = hasAffix ? 'fg-input-bare' : 'fg-fo-input';

      return (
        <div className="fg-fo-field" data-kind={node.kind} style={wrapStyle}>
          <FieldHeader node={node} path={path} onTriggerAction={onTriggerAction} />

          <div style={{ display: 'flex', gap: '0.4rem', alignItems: 'center' }}>
            {renderInlineActions(prefixActions, path, onTriggerAction)}

            <div className={hasAffix ? 'fg-input-group' : 'fg-input-wrap'}>
              {(prefixIcon || prefixText) && (
                <span className="fg-input-affix fg-input-prefix">
                  {prefixIcon && <FilagoIcon name={prefixIcon} size={16} />}
                  {prefixText && <span>{prefixText}</span>}
                </span>
              )}

              <input
                {...extraAttr.attrs}
                id={node.id}
                name={path}
                type={effectiveType}
                list={datalistId}
                className={extraAttr.className ? `${baseInputClass} ${extraAttr.className}` : baseInputClass}
                disabled={node.disabled}
                readOnly={readOnly}
                required={node.required}
                autoFocus={Boolean(node.props?.auto_focus)}
                autoComplete={
                  typeof node.props?.autocomplete === 'string'
                    ? node.props.autocomplete
                    : (extraAttr.attrs.autoComplete as string | undefined)
                }
                min={typeof node.props?.min === 'number' ? node.props.min : undefined}
                max={typeof node.props?.max === 'number' ? node.props.max : undefined}
                step={typeof node.props?.step === 'number' ? node.props.step : undefined}
                minLength={
                  typeof node.props?.min_length === 'number' ? node.props.min_length : undefined
                }
                maxLength={
                  typeof node.props?.max_length === 'number' ? node.props.max_length : undefined
                }
                placeholder={node.placeholder}
                aria-describedby={node.a11y?.described_by}
                value={String(value ?? '')}
                onChange={(e) => {
                  const nextVal = mask
                    ? applyInputMask(e.target.value, mask, moneyDecimals)
                    : e.target.value;
                  emitChange(path, nextVal);
                }}
                onBlur={() => onBlur?.(path, node)}
              />

              {isRevealable && (
                <button
                  type="button"
                  className="fg-input-affix fg-input-affix-btn"
                  aria-label={revealPassword ? 'Hide password' : 'Show password'}
                  onClick={() => setRevealPassword((r) => !r)}
                >
                  <FilagoIcon
                    name={revealPassword ? 'heroicon-o-eye-slash' : 'heroicon-o-eye'}
                    size={16}
                  />
                </button>
              )}

              {(suffixIcon || suffixText) && (
                <span className="fg-input-affix fg-input-suffix">
                  {suffixText && <span>{suffixText}</span>}
                  {suffixIcon && <FilagoIcon name={suffixIcon} size={16} />}
                </span>
              )}
            </div>

            {renderInlineActions(suffixActions, path, onTriggerAction)}
          </div>

          {datalistId && (
            <datalist id={datalistId}>
              {datalist.map((opt) => (
                <option key={opt} value={opt} />
              ))}
            </datalist>
          )}

          {renderFooter()}
        </div>
      );
    }
  }
}

// -----------------------------------------------------------------------------
// Repeater & Builder Containers
// -----------------------------------------------------------------------------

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

function prefixNodeWithBase(node: SchemaNode, basePath: string, key: string): SchemaNode {
  const path = node.path ? `${basePath}.${node.path}` : undefined;
  return {
    ...node,
    id: `${node.id}_${key}`,
    path,
    children: node.children?.map((child) => prefixNodeWithBase(child, basePath, key)),
  };
}

function prefixFormChild(node: SchemaNode, prefix: string): SchemaNode {
  const path =
    node.path && !node.path.startsWith(`${prefix}.`) && node.path !== prefix
      ? `${prefix}.${node.path}`
      : node.path;
  return {
    ...node,
    id: `${prefix}_${node.id}`,
    path,
    children: node.children?.map((child) => prefixFormChild(child, prefix)),
  };
}

function clonePlainObject(val: unknown): unknown {
  if (val === null || typeof val !== 'object') return val;
  if (Array.isArray(val)) return val.map(clonePlainObject);
  const out: Record<string, unknown> = {};
  for (const [k, v] of Object.entries(val as Record<string, unknown>)) {
    out[k] = clonePlainObject(v);
  }
  return out;
}

function RepeaterField(props: NodeViewProps) {
  const { node, state, errors, onChange } = props;
  const path = node.path ?? '';
  const rawItems = getStatePath(state, path);
  const items: Record<string, unknown> =
    rawItems !== null && typeof rawItems === 'object' && !Array.isArray(rawItems)
      ? (rawItems as Record<string, unknown>)
      : {};
  const template = (node.props?.template as SchemaNode[] | undefined) ?? [];
  const wrappers = (node.children ?? []).filter((child) => child.kind === 'repeater_item');
  const keys = Object.keys(items);

  const collapsible = Boolean(node.props?.collapsible || node.collapsible);
  const defaultCollapsed = Boolean(node.props?.collapsed);
  const cloneable = Boolean(node.props?.cloneable);
  const reorderable = node.props?.reorderable !== false;
  const tableMode = Boolean(node.props?.table_mode);
  const gridColumns = typeof node.props?.grid_columns === 'number' ? node.props.grid_columns : 1;
  const minItems = typeof node.props?.min_items === 'number' ? node.props.min_items : 0;
  const maxItems = typeof node.props?.max_items === 'number' ? node.props.max_items : 0;
  const addLabel =
    typeof node.props?.add_action_label === 'string' ? node.props.add_action_label : 'Add item';
  const deleteLabel =
    typeof node.props?.delete_action_label === 'string'
      ? node.props.delete_action_label
      : 'Remove';

  const [collapsedMap, setCollapsedMap] = useState<Record<string, boolean>>({});
  const isItemCollapsed = (key: string) =>
    collapsedMap[key] !== undefined ? collapsedMap[key] : defaultCollapsed;

  const emit = (nextItems: Record<string, unknown>) => {
    const nextState = setStatePath(state, path, nextItems);
    onChange?.(path, nextItems, nextState, node);
  };

  const canAdd = !node.disabled && (maxItems <= 0 || keys.length < maxItems);
  const canRemove = !node.disabled && keys.length > minItems;

  const addItem = () => {
    if (!canAdd) return;
    emit({ ...items, [makeItemKey()]: {} });
  };

  const cloneItem = (key: string) => {
    if (!canAdd) return;
    emit({ ...items, [makeItemKey()]: clonePlainObject(items[key] ?? {}) });
  };

  const removeItem = (key: string) => {
    if (!canRemove) return;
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

  const childShared = {
    state,
    errors,
    onChange: props.onChange,
    onBlur: props.onBlur,
    onTriggerAction: props.onTriggerAction,
    onUpload: props.onUpload,
    onSearchOptions: props.onSearchOptions,
    onValidateWizardStep: props.onValidateWizardStep,
    onDeleteUpload: props.onDeleteUpload,
    uploadPreviewBaseUrl: props.uploadPreviewBaseUrl,
  };

  return (
    <div className="fg-fo-field" data-kind="repeater" data-table-mode={String(tableMode)}>
      <FieldHeader node={node} path={path} onTriggerAction={props.onTriggerAction} />

      {tableMode && template.length > 0 ? (
        <div className="fg-ta-card" style={{ overflowX: 'auto' }}>
          <table className="fg-ta-table">
            <thead>
              <tr>
                {template.map((colNode) => (
                  <th key={colNode.id}>{colNode.label || colNode.path}</th>
                ))}
                <th style={{ textAlign: 'end', width: '9rem' }}>Actions</th>
              </tr>
            </thead>
            <tbody>
              {keys.length === 0 ? (
                <tr>
                  <td colSpan={template.length + 1} style={{ textAlign: 'center', opacity: 0.7 }}>
                    No items yet.
                  </td>
                </tr>
              ) : (
                keys.map((key, idx) => {
                  const wrapper = wrappers.find((child) => child.props?.item_key === key);
                  const rowChildren =
                    wrapper?.children ??
                    template.map((child) => prefixTemplateNode(child, path, key));
                  return (
                    <tr key={key}>
                      {rowChildren.map((child) => (
                        <td key={child.id}>
                          <SchemaNodeView
                            {...childShared}
                            node={{ ...child, label: '' }}
                          />
                        </td>
                      ))}
                      <td style={{ textAlign: 'end', whiteSpace: 'nowrap' }}>
                        <div style={{ display: 'inline-flex', gap: '0.25rem' }}>
                          {reorderable && (
                            <>
                              <button type="button" className="fg-ac-btn fg-btn-xs" aria-label="Move item up" disabled={node.disabled || idx === 0} onClick={() => moveItem(key, -1)}>
                                <FilagoIcon name="heroicon-o-chevron-up" size={13} />
                              </button>
                              <button type="button" className="fg-ac-btn fg-btn-xs" aria-label="Move item down" disabled={node.disabled || idx === keys.length - 1} onClick={() => moveItem(key, 1)}>
                                <FilagoIcon name="heroicon-o-chevron-down" size={13} />
                              </button>
                            </>
                          )}
                          {cloneable && (
                            <button type="button" className="fg-ac-btn fg-btn-xs" aria-label="Clone item" disabled={!canAdd} onClick={() => cloneItem(key)}>
                              <FilagoIcon name="heroicon-o-document-duplicate" size={13} />
                            </button>
                          )}
                          <button type="button" className="fg-ac-btn fg-btn-xs" data-color="danger" aria-label={deleteLabel} disabled={!canRemove} onClick={() => removeItem(key)}>
                            <FilagoIcon name="heroicon-o-trash" size={13} />
                          </button>
                        </div>
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>
      ) : (
        <div
          style={{
            display: 'grid',
            gridTemplateColumns: `repeat(${Math.max(1, gridColumns)}, minmax(0, 1fr))`,
            gap: '0.75rem',
          }}
        >
          {keys.map((key, idx) => {
            const wrapper = wrappers.find((child) => child.props?.item_key === key);
            const children =
              wrapper?.children ?? template.map((child) => prefixTemplateNode(child, path, key));
            const itemLabel =
              (typeof wrapper?.props?.item_label === 'string' && wrapper.props.item_label) ||
              wrapper?.label ||
              `Item #${idx + 1}`;
            const itemCollapsed = collapsible && isItemCollapsed(key);
            return (
              <div key={key} className="fg-fo-section fg-repeater-item">
                <div className="fg-repeater-item-header">
                  <div style={{ display: 'inline-flex', alignItems: 'center', gap: '0.4rem' }}>
                    {collapsible && (
                      <button
                        type="button"
                        className="fg-ac-btn fg-icon-btn fg-btn-xs"
                        aria-expanded={!itemCollapsed}
                        aria-label={itemCollapsed ? 'Expand item' : 'Collapse item'}
                        onClick={() =>
                          setCollapsedMap((prev) => ({ ...prev, [key]: !itemCollapsed }))
                        }
                      >
                        <FilagoIcon
                          name={itemCollapsed ? 'heroicon-o-chevron-right' : 'heroicon-o-chevron-down'}
                          size={14}
                        />
                      </button>
                    )}
                    <strong style={{ fontSize: '0.875rem' }}>{itemLabel}</strong>
                  </div>
                  <div style={{ display: 'inline-flex', gap: '0.3rem' }}>
                    {reorderable && (
                      <>
                        <button
                          type="button"
                          className="fg-ac-btn fg-btn-xs"
                          aria-label="Move item up"
                          disabled={node.disabled || idx === 0}
                          onClick={() => moveItem(key, -1)}
                        >
                          <FilagoIcon name="heroicon-o-chevron-up" size={13} />
                        </button>
                        <button
                          type="button"
                          className="fg-ac-btn fg-btn-xs"
                          aria-label="Move item down"
                          disabled={node.disabled || idx === keys.length - 1}
                          onClick={() => moveItem(key, 1)}
                        >
                          <FilagoIcon name="heroicon-o-chevron-down" size={13} />
                        </button>
                      </>
                    )}
                    {cloneable && (
                      <button
                        type="button"
                        className="fg-ac-btn fg-btn-xs"
                        aria-label="Clone item"
                        disabled={!canAdd}
                        onClick={() => cloneItem(key)}
                      >
                        <FilagoIcon name="heroicon-o-document-duplicate" size={13} />
                      </button>
                    )}
                    <button
                      type="button"
                      className="fg-ac-btn fg-btn-xs"
                      data-color="danger"
                      aria-label={deleteLabel}
                      disabled={!canRemove}
                      onClick={() => removeItem(key)}
                    >
                      {deleteLabel}
                    </button>
                  </div>
                </div>
                {!itemCollapsed && (
                  <div
                    style={{
                      display: 'grid',
                      gridTemplateColumns: `repeat(${resolveResponsiveCount(node.columns, 1)}, minmax(0, 1fr))`,
                      gap: '0.85rem',
                    }}
                  >
                    {children.map((child) => (
                      <SchemaNodeView
                        key={child.id}
                        {...childShared}
                        parentColumns={resolveResponsiveCount(node.columns, 1)}
                        node={child}
                      />
                    ))}
                  </div>
                )}
              </div>
            );
          })}
        </div>
      )}

      <button
        type="button"
        className="fg-ac-btn"
        disabled={!canAdd}
        onClick={addItem}
        style={{ alignSelf: 'flex-start' }}
      >
        <FilagoIcon name="heroicon-o-plus" size={15} />
        <span>{addLabel}</span>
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

interface BuilderBlockMeta {
  type: string;
  label: string;
  icon?: string;
}

function BuilderFieldView(props: NodeViewProps) {
  const { node, state, errors, onChange } = props;
  const path = node.path ?? '';
  const rawItems = getStatePath(state, path);
  const items: Record<string, unknown> =
    rawItems !== null && typeof rawItems === 'object' && !Array.isArray(rawItems)
      ? (rawItems as Record<string, unknown>)
      : {};

  const blocks = (node.props?.blocks as BuilderBlockMeta[] | undefined) ?? [];
  const blockTemplates =
    (node.props?.block_templates as Record<string, SchemaNode[]> | undefined) ?? {};
  const wrappers = (node.children ?? []).filter(
    (c) => c.kind === 'builder_item' || c.kind === 'repeater_item',
  );
  const keys = Object.keys(items);

  const collapsible = node.props?.collapsible !== false;
  const defaultCollapsed = Boolean(node.props?.collapsed);
  const cloneable = node.props?.cloneable !== false;
  const reorderable = node.props?.reorderable !== false;
  const minItems = typeof node.props?.min_items === 'number' ? node.props.min_items : 0;
  const maxItems = typeof node.props?.max_items === 'number' ? node.props.max_items : 0;
  const addLabel =
    typeof node.props?.add_action_label === 'string' ? node.props.add_action_label : 'Add block';

  const [collapsedMap, setCollapsedMap] = useState<Record<string, boolean>>({});
  const [pickerOpen, setPickerOpen] = useState(false);
  const pickerRef = useRef<HTMLDivElement | null>(null);

  useOutsideClick(pickerRef, () => setPickerOpen(false), pickerOpen);

  const isItemCollapsed = (key: string) =>
    collapsedMap[key] !== undefined ? collapsedMap[key] : defaultCollapsed;

  const emit = (nextItems: Record<string, unknown>) => {
    const nextState = setStatePath(state, path, nextItems);
    onChange?.(path, nextItems, nextState, node);
  };

  const canAdd = !node.disabled && (maxItems <= 0 || keys.length < maxItems);
  const canRemove = !node.disabled && keys.length > minItems;

  const addBlock = (blockType: string) => {
    if (!canAdd) return;
    emit({
      ...items,
      [makeItemKey()]: { type: blockType, data: {} },
    });
    setPickerOpen(false);
  };

  const cloneBlock = (key: string) => {
    if (!canAdd) return;
    emit({ ...items, [makeItemKey()]: clonePlainObject(items[key] ?? {}) });
  };

  const removeBlock = (key: string) => {
    if (!canRemove) return;
    const next = { ...items };
    delete next[key];
    emit(next);
  };

  const moveBlock = (key: string, direction: -1 | 1) => {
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

  const childShared = {
    state,
    errors,
    onChange: props.onChange,
    onBlur: props.onBlur,
    onTriggerAction: props.onTriggerAction,
    onUpload: props.onUpload,
    onSearchOptions: props.onSearchOptions,
    onValidateWizardStep: props.onValidateWizardStep,
    onDeleteUpload: props.onDeleteUpload,
    uploadPreviewBaseUrl: props.uploadPreviewBaseUrl,
  };

  return (
    <div className="fg-fo-field" data-kind="builder">
      <FieldHeader node={node} path={path} onTriggerAction={props.onTriggerAction} />

      <div style={{ display: 'flex', flexDirection: 'column', gap: '0.75rem' }}>
        {keys.map((key, idx) => {
          const itemObj =
            items[key] && typeof items[key] === 'object'
              ? (items[key] as Record<string, unknown>)
              : {};
          const wrapper = wrappers.find((w) => w.props?.item_key === key);
          const blockType =
            typeof itemObj.type === 'string'
              ? itemObj.type
              : typeof wrapper?.props?.block_type === 'string'
                ? wrapper.props.block_type
                : '';
          const meta = blocks.find((b) => b.type === blockType);
          const hasDataBag =
            itemObj.data !== undefined &&
            itemObj.data !== null &&
            typeof itemObj.data === 'object' &&
            !Array.isArray(itemObj.data);
          const basePath = hasDataBag ? `${path}.${key}.data` : `${path}.${key}`;
          const tpl = blockType ? blockTemplates[blockType] ?? [] : [];
          const children =
            wrapper?.children ??
            tpl.map((child) => prefixNodeWithBase(child, basePath, key));
          const blockLabel =
            (typeof wrapper?.props?.item_label === 'string' && wrapper.props.item_label) ||
            wrapper?.label ||
            meta?.label ||
            blockType ||
            `Block #${idx + 1}`;
          const blockIcon =
            (typeof wrapper?.props?.block_icon === 'string' && wrapper.props.block_icon) ||
            meta?.icon;
          const itemCollapsed = collapsible && isItemCollapsed(key);

          return (
            <div key={key} className="fg-fo-section fg-repeater-item" data-block-type={blockType}>
              <div className="fg-repeater-item-header">
                <div style={{ display: 'inline-flex', alignItems: 'center', gap: '0.45rem' }}>
                  {collapsible && (
                    <button
                      type="button"
                      className="fg-ac-btn fg-icon-btn fg-btn-xs"
                      aria-expanded={!itemCollapsed}
                      aria-label={itemCollapsed ? 'Expand block' : 'Collapse block'}
                      onClick={() =>
                        setCollapsedMap((prev) => ({ ...prev, [key]: !itemCollapsed }))
                      }
                    >
                      <FilagoIcon
                        name={itemCollapsed ? 'heroicon-o-chevron-right' : 'heroicon-o-chevron-down'}
                        size={14}
                      />
                    </button>
                  )}
                  {blockIcon && <FilagoIcon name={blockIcon} size={16} />}
                  <strong style={{ fontSize: '0.875rem' }}>{blockLabel}</strong>
                  {blockType && (
                    <span className="fg-ta-badge" data-color="gray">
                      {blockType}
                    </span>
                  )}
                </div>
                <div style={{ display: 'inline-flex', gap: '0.3rem' }}>
                  {reorderable && (
                    <>
                      <button
                        type="button"
                        className="fg-ac-btn fg-btn-xs"
                        aria-label="Move block up"
                        disabled={node.disabled || idx === 0}
                        onClick={() => moveBlock(key, -1)}
                      >
                        <FilagoIcon name="heroicon-o-chevron-up" size={13} />
                      </button>
                      <button
                        type="button"
                        className="fg-ac-btn fg-btn-xs"
                        aria-label="Move block down"
                        disabled={node.disabled || idx === keys.length - 1}
                        onClick={() => moveBlock(key, 1)}
                      >
                        <FilagoIcon name="heroicon-o-chevron-down" size={13} />
                      </button>
                    </>
                  )}
                  {cloneable && (
                    <button
                      type="button"
                      className="fg-ac-btn fg-btn-xs"
                      aria-label="Clone block"
                      disabled={!canAdd}
                      onClick={() => cloneBlock(key)}
                    >
                      <FilagoIcon name="heroicon-o-document-duplicate" size={13} />
                    </button>
                  )}
                  <button
                    type="button"
                    className="fg-ac-btn fg-btn-xs"
                    data-color="danger"
                    aria-label="Remove block"
                    disabled={!canRemove}
                    onClick={() => removeBlock(key)}
                  >
                    Remove
                  </button>
                </div>
              </div>

              {!itemCollapsed && (
                <div style={{ display: 'flex', flexDirection: 'column', gap: '0.85rem' }}>
                  {children.map((child) => (
                    <SchemaNodeView key={child.id} {...childShared} node={child} />
                  ))}
                </div>
              )}
            </div>
          );
        })}
      </div>

      <div
        ref={pickerRef}
        className="fg-builder-picker"
        onKeyDown={(e) => {
          if (e.key === 'Escape' && pickerOpen) {
            e.preventDefault();
            e.stopPropagation();
            setPickerOpen(false);
          }
        }}
      >
        <button
          type="button"
          className="fg-ac-btn"
          disabled={!canAdd}
          aria-expanded={pickerOpen}
          onClick={() => {
            if (blocks.length === 1) {
              addBlock(blocks[0].type);
            } else {
              setPickerOpen((o) => !o);
            }
          }}
        >
          <FilagoIcon name="heroicon-o-plus" size={15} />
          <span>{addLabel}</span>
        </button>

        {pickerOpen && blocks.length > 0 && (
          <div className="fg-builder-menu fg-fo-section" role="menu">
            {blocks.map((b) => (
              <button
                key={b.type}
                type="button"
                role="menuitem"
                className="fg-dropdown-item"
                onClick={() => addBlock(b.type)}
              >
                {b.icon && <FilagoIcon name={b.icon} size={16} />}
                <span>{b.label}</span>
              </button>
            ))}
          </div>
        )}
      </div>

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
