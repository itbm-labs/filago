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
import { Badge, CopyButton } from '../components/primitives.js';
import { useOutsideClick } from '../utils/a11y.js';
import {
  applyInputMask,
  fontWeightValue,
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
  toSelectedValues,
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

function stringProp(node: SchemaNode, name: string): string | undefined {
  const value = node.props?.[name];
  return typeof value === 'string' ? value : undefined;
}

function numberProp(node: SchemaNode, name: string): number | undefined {
  const value = node.props?.[name];
  return typeof value === 'number' ? value : undefined;
}

function actionsProp(node: SchemaNode, name: string): InlineActionDescriptor[] {
  return (node.props?.[name] as InlineActionDescriptor[] | undefined) ?? [];
}

function isChecked(value: unknown): boolean {
  return value === true || value === 1 || value === '1' || value === 'true';
}

function columnGrid(columns: number): React.CSSProperties {
  return {
    display: 'grid',
    gridTemplateColumns: `repeat(${Math.max(1, columns)}, minmax(0, 1fr))`,
  };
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
  const hint = stringProp(node, 'hint');
  const hintIcon = stringProp(node, 'hint_icon');
  const hintColor = stringProp(node, 'hint_color');
  const hintActions = actionsProp(node, 'hint_actions');

  if (!node.label && !hint && !hintIcon && hintActions.length === 0) return null;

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

function FieldFooter({ node, errors = [] }: { node: SchemaNode; errors?: string[] }) {
  return (
    <>
      {node.helper_text && (
        <small id={`${node.id}_hint`} style={{ opacity: 0.75, fontSize: '0.75rem' }}>
          {node.helper_text}
        </small>
      )}
      {errors.map((err, i) => (
        <span key={i} className="fg-fo-error" role="alert">
          {err}
        </span>
      ))}
    </>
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
  const rawStartStep = numberProp(node, 'start_on_step') ?? 0;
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
    ...columnGrid(gridCols),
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
  const customCompName = stringProp(node, 'component') ?? stringProp(node, 'view') ?? node.kind;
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
        style={{ ...wrapStyle, ...gridStyle }}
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
      const icon = stringProp(node, 'icon');
      const description = stringProp(node, 'description');
      const headerActions = actionsProp(node, 'header_actions');
      const footerActions = actionsProp(node, 'footer_actions');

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
                ? { ...columnGrid(Math.max(2, node.children?.length ?? 2)), gap: '1rem' }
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
            style={columnGrid(resolveResponsiveCount(node.columns, node.children?.length ?? 2))}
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
        ...columnGrid(tabGridCols),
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
              const icon = stringProp(tab, 'icon');
              const badge = stringProp(tab, 'badge');
              const badgeColor = stringProp(tab, 'badge_color') ?? 'primary';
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
                    <Badge color={badgeColor}>{badge}</Badge>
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
        ...columnGrid(stepCols),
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
            // The server counts every step, including the hidden ones.
            const serverStep = (node.children ?? []).indexOf(current);
            const res = await onValidateWizardStep(node.id, serverStep, state);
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
              const icon = stringProp(s, 'icon');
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
      const color = stringProp(node, 'color') ?? 'info';
      const icon = stringProp(node, 'icon');
      const description = stringProp(node, 'description');
      const actions = actionsProp(node, 'actions');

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
      const color = stringProp(node, 'color');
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
      const color = stringProp(node, 'color');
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
      const actions = actionsProp(node, 'actions');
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
      const color = stringProp(node, 'color');
      const icon = stringProp(node, 'icon');
      const url = stringProp(node, 'url');
      const openInNewTab = Boolean(node.props?.open_in_new_tab);
      const tooltip = stringProp(node, 'tooltip');
      const hint = stringProp(node, 'hint');
      const hintActions = actionsProp(node, 'hint_actions');
      const suffixActions = actionsProp(node, 'suffix_actions');
      const fontWeight = fontWeightValue(node.props?.weight);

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
          const sizePx = numberProp(node, 'size');
          const ring = numberProp(node, 'ring') ?? (stacked ? 2 : 0);
          const limitImages = numberProp(node, 'limit_images') ?? 0;
          const fallback = stringProp(node, 'default_image_url') ?? '';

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
                <Badge color="gray">+{extraCount}</Badge>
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
          const lang = stringProp(node, 'language');
          return (
            <div className="fg-code-entry">
              <div className="fg-code-entry-bar">
                {lang && (
                  <Badge color="gray">{lang}</Badge>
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
          const keyLabel = stringProp(node, 'key_label') ?? 'Key';
          const valueLabel = stringProp(node, 'value_label') ?? 'Value';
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
            <Badge color={color ?? 'gray'} title={tooltip}>
              {icon && <FilagoIcon name={icon} size={13} />}
              <span>{formatted || '—'}</span>
            </Badge>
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
                  node={prefixTemplateNode(child, `${path}.${key}`, key)}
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
      const options = (node.props?.options as SelectOption[] | undefined) ?? [];
      const prefixActions = actionsProp(node, 'prefix_actions');
      const suffixActions = actionsProp(node, 'suffix_actions');
      const prefixText = stringProp(node, 'prefix');
      const suffixText = stringProp(node, 'suffix');
      const prefixIcon = stringProp(node, 'prefix_icon');
      const suffixIcon = stringProp(node, 'suffix_icon');
      const inputType = stringProp(node, 'input_type') ?? 'text';
      const readOnly = Boolean(node.props?.read_only);

      if (node.kind === 'hidden') {
        return <input type="hidden" name={path} value={String(value ?? '')} />;
      }

      const handleBlur = () => onBlur?.(path, node);
      const renderField = (
        control: React.ReactNode,
        header: React.ReactNode = (
          <FieldHeader node={node} path={path} onTriggerAction={onTriggerAction} />
        ),
      ) => (
        <div className="fg-fo-field" data-kind={node.kind} style={wrapStyle}>
          {header}
          {control}
          <FieldFooter node={node} errors={errors[path]} />
        </div>
      );

      if (node.kind === 'query_builder') {
        const rules = (node.props?.rules as QueryBuilderRuleConfig[] | undefined) ?? [];
        return renderField(
          <QueryBuilderInput
            rules={rules}
            value={value}
            disabled={node.disabled}
            label={node.label}
            onChange={(next) => emitChange(path, next)}
          />,
        );
      }

      if (node.kind === 'file_upload') {
        return renderField(
          <FileUploadField
            node={node}
            value={value}
            onChange={(next) => emitChange(path, next)}
            onUpload={onUpload}
            onDeleteUpload={onDeleteUpload}
            uploadPreviewBaseUrl={uploadPreviewBaseUrl}
          />,
        );
      }

      if (node.kind === 'rich_editor') {
        return renderField(
          <RichEditorField
            node={node}
            path={path}
            value={String(value ?? '')}
            onChange={(next) => emitChange(path, next)}
            onBlur={handleBlur}
          />,
        );
      }

      if (node.kind === 'markdown_editor') {
        return renderField(
          <MarkdownEditorField
            node={node}
            path={path}
            value={String(value ?? '')}
            onChange={(next) => emitChange(path, next)}
            onBlur={handleBlur}
          />,
        );
      }

      if (node.kind === 'code_editor') {
        return renderField(
          <CodeEditorField
            node={node}
            path={path}
            value={String(value ?? '')}
            onChange={(next) => emitChange(path, next)}
            onBlur={handleBlur}
          />,
        );
      }

      if (node.kind === 'checkbox_list') {
        return renderField(
          <CheckboxListField
            node={node}
            value={value}
            options={options}
            onChange={(next) => emitChange(path, next)}
            onBlur={handleBlur}
          />,
        );
      }

      if (node.kind === 'radio') {
        const inline = Boolean(node.props?.inline);
        const columns = Number(node.props?.columns ?? 1);
        return renderField(
          <div
            role="radiogroup"
            aria-label={node.label}
            style={
              inline
                ? { display: 'flex', gap: '1rem', flexWrap: 'wrap' }
                : { ...columnGrid(columns), gap: '0.5rem' }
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
                  onBlur={handleBlur}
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
          </div>,
        );
      }

      if (node.kind === 'toggle_buttons') {
        const isMultiple = Boolean(node.props?.multiple);
        const isGrouped = Boolean(node.props?.grouped);
        const selectedArr = toSelectedValues(value);

        return renderField(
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
          </div>,
        );
      }

      if (node.kind === 'tags_input') {
        return renderField(
          <TagsInputField
            node={node}
            path={path}
            value={value}
            onChange={(next) => emitChange(path, next)}
            onBlur={handleBlur}
          />,
        );
      }

      if (node.kind === 'key_value') {
        return renderField(
          <KeyValueField
            node={node}
            value={value}
            onChange={(next) => emitChange(path, next)}
            onBlur={handleBlur}
          />,
        );
      }

      if (node.kind === 'toggle') {
        const checked = isChecked(value);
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
                    onBlur={handleBlur}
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
            <FieldFooter node={node} errors={errors[path]} />
          </div>
        );
      }

      if (node.kind === 'checkbox') {
        const checked = isChecked(value);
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
                onBlur={handleBlur}
              />
              <span className="fg-fo-label">
                {node.label}
                {node.required && <span aria-hidden="true"> *</span>}
              </span>
            </label>
            <FieldFooter node={node} errors={errors[path]} />
          </div>
        );
      }

      if (node.kind === 'slider') {
        const min = numberProp(node, 'min') ?? 0;
        const max = numberProp(node, 'max') ?? 100;
        const step = numberProp(node, 'step') ?? 1;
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
              <Badge>{numVal}</Badge>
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
              onBlur={handleBlur}
              style={{ width: '100%' }}
            />
            <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: '0.75rem', opacity: 0.7 }}>
              <span>{min}</span>
              {Boolean(node.props?.pips) && <span>{Math.round((min + max) / 2)}</span>}
              <span>{max}</span>
            </div>
            <FieldFooter node={node} errors={errors[path]} />
          </div>
        );
      }

      if (node.kind === 'color_picker') {
        const strVal = String(value ?? '');
        const safeHex = /^#[0-9a-fA-F]{6}$/.test(strVal) ? strVal : '#f59e0b';
        return renderField(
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
              onBlur={handleBlur}
            />
          </div>,
        );
      }

      if (
        node.kind === 'date_picker' ||
        node.kind === 'datetime_picker' ||
        node.kind === 'time_picker'
      ) {
        const minDate = stringProp(node, 'min_date');
        const maxDate = stringProp(node, 'max_date');
        const timezone = stringProp(node, 'timezone');
        const seconds = Boolean(node.props?.seconds);
        const strVal = String(value ?? '');

        return renderField(
          <>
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
                  onBlur={handleBlur}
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
                onBlur={handleBlur}
              />
            )}
            {timezone && (
              <small style={{ opacity: 0.7, fontSize: '0.75rem' }}>Timezone: {timezone}</small>
            )}
          </>,
        );
      }

      if (node.kind === 'table_select' || node.kind === 'modal_table_select') {
        return renderField(
          <TableSelectField
            node={node}
            path={path}
            value={value}
            options={options}
            modal={node.kind === 'modal_table_select'}
            onChange={(next) => emitChange(path, next)}
            onBlur={handleBlur}
            onSearchOptions={onSearchOptions}
          />,
        );
      }

      if (node.kind === 'custom_field') {
        const compLabel = stringProp(node, 'component') ?? stringProp(node, 'view') ?? 'custom_field';
        return renderField(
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
            onBlur={handleBlur}
          />,
        );
      }

      if (node.kind === 'select') {
        return renderField(
          <div style={{ display: 'flex', gap: '0.4rem', alignItems: 'center' }}>
            {renderInlineActions(prefixActions, path, onTriggerAction)}
            <div style={{ flex: 1, minWidth: 0 }}>
              <RichSelectField
                node={node}
                path={path}
                value={value}
                options={options}
                onChange={(next) => emitChange(path, next)}
                onBlur={handleBlur}
                onSearchOptions={onSearchOptions}
              />
            </div>
            {renderInlineActions(suffixActions, path, onTriggerAction)}
          </div>,
        );
      }

      const extraAttr = safeExtraAttributes(node.props?.extra_attributes);

      if (node.kind === 'textarea') {
        const autosize = Boolean(node.props?.autosize);
        return renderField(
          <textarea
            {...extraAttr.attrs}
            id={node.id}
            name={path}
            className={extraAttr.className ? `fg-fo-input ${extraAttr.className}` : 'fg-fo-input'}
            rows={Number(node.props?.rows ?? 4)}
            disabled={node.disabled}
            readOnly={readOnly}
            required={node.required}
            minLength={numberProp(node, 'min_length')}
            maxLength={numberProp(node, 'max_length')}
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
            onBlur={handleBlur}
          />,
        );
      }

      // Default: text_input (supports prefix/suffix text & icons, prefix/suffix actions,
      // revealable password, mask, datalist, read_only, min/max/step/minLength/maxLength)
      const isPassword = inputType === 'password';
      const isRevealable = isPassword && Boolean(node.props?.revealable);
      const effectiveType = isRevealable && revealPassword ? 'text' : inputType;
      const mask = stringProp(node, 'mask');
      const moneyDecimals = numberProp(node, 'money_decimals') ?? 2;
      const datalist = (node.props?.datalist as string[] | undefined) ?? [];
      const datalistId = datalist.length > 0 ? `${node.id}_datalist` : undefined;
      const hasAffix = Boolean(prefixText || prefixIcon || suffixText || suffixIcon || isRevealable);
      const baseInputClass = hasAffix ? 'fg-input-bare' : 'fg-fo-input';

      return renderField(
        <>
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
                  stringProp(node, 'autocomplete') ?? (extraAttr.attrs.autoComplete as string | undefined)
                }
                min={numberProp(node, 'min')}
                max={numberProp(node, 'max')}
                step={numberProp(node, 'step')}
                minLength={numberProp(node, 'min_length')}
                maxLength={numberProp(node, 'max_length')}
                placeholder={node.placeholder}
                aria-describedby={node.a11y?.described_by}
                value={String(value ?? '')}
                onChange={(e) => {
                  const nextVal = mask
                    ? applyInputMask(e.target.value, mask, moneyDecimals)
                    : e.target.value;
                  emitChange(path, nextVal);
                }}
                onBlur={handleBlur}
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
        </>,
      );
    }
  }
}

// -----------------------------------------------------------------------------
// Repeater & Builder Containers
// -----------------------------------------------------------------------------

/**
 * Creates a repeater item key. The server and this renderer order items by key, so a new
 * key must sort after lastKey. Time-based UUIDs (version 7) do, except when lastKey has
 * another format or comes from the same millisecond.
 */
export function makeItemKey(lastKey = ''): string {
  const random = Array.from({ length: 19 }, () => Math.floor(Math.random() * 16).toString(16));
  const hex = `${Date.now().toString(16).padStart(12, '0')}7${random.join('')}`;
  const variant = '89ab'[Math.floor(Math.random() * 4)];
  const key = `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${variant}${hex.slice(17, 20)}-${hex.slice(20, 32)}`;
  return key > lastKey ? key : `${lastKey}_${hex.slice(-8)}`;
}

interface CollectionItem {
  /** Key in the form state. It sets the position of the item. */
  key: string;
  /** Stays with the item when the item moves to another key. */
  id: string;
  value: unknown;
}

/** Shared state operations for the Repeater and Builder fields. */
function useItemCollection({ node, state, onChange }: NodeViewProps) {
  const path = node.path ?? '';
  const raw = getStatePath(state, path);
  const values: Record<string, unknown> =
    raw !== null && typeof raw === 'object' && !Array.isArray(raw)
      ? (raw as Record<string, unknown>)
      : {};
  const [idByKey, setIdByKey] = useState<Record<string, string>>({});
  const [collapsedById, setCollapsedById] = useState<Record<string, boolean>>({});

  const items: CollectionItem[] = Object.keys(values)
    .sort()
    .map((key) => ({ key, id: idByKey[key] ?? key, value: values[key] ?? {} }));
  const minItems = numberProp(node, 'min_items') ?? 0;
  const maxItems = numberProp(node, 'max_items') ?? 0;
  const canAdd = !node.disabled && (maxItems <= 0 || items.length < maxItems);
  const canRemove = !node.disabled && items.length > minItems;
  const isCollapsed = (id: string) => collapsedById[id] ?? Boolean(node.props?.collapsed);

  const emit = (next: Record<string, unknown>) =>
    onChange?.(path, next, setStatePath(state, path, next), node);

  const add = (value: unknown) => {
    if (canAdd) emit({ ...values, [makeItemKey(items.at(-1)?.key)]: value });
  };

  return {
    path,
    items,
    canAdd,
    canRemove,
    isCollapsed,
    toggleCollapsed: (id: string) =>
      setCollapsedById((prev) => ({ ...prev, [id]: !isCollapsed(id) })),
    add,
    clone: (item: CollectionItem) => add(structuredClone(item.value)),
    remove: (item: CollectionItem) => {
      if (!canRemove) return;
      const next = { ...values };
      delete next[item.key];
      emit(next);
    },
    move: (index: number, direction: -1 | 1) => {
      const from = items[index];
      const to = items[index + direction];
      if (!from || !to) return;
      setIdByKey((prev) => ({ ...prev, [from.key]: to.id, [to.key]: from.id }));
      emit({ ...values, [from.key]: to.value, [to.key]: from.value });
    },
  };
}

type ItemCollection = ReturnType<typeof useItemCollection>;

function ItemControls({
  collection,
  item,
  index,
  noun,
  disabled = false,
  reorderable,
  cloneable,
  deleteLabel,
  iconOnly = false,
}: {
  collection: ItemCollection;
  item: CollectionItem;
  index: number;
  noun: 'item' | 'block';
  disabled?: boolean;
  reorderable: boolean;
  cloneable: boolean;
  deleteLabel: string;
  iconOnly?: boolean;
}) {
  return (
    <div style={{ display: 'inline-flex', gap: '0.3rem' }}>
      {reorderable && (
        <>
          <button
            type="button"
            className="fg-ac-btn fg-btn-xs"
            aria-label={`Move ${noun} up`}
            disabled={disabled || index === 0}
            onClick={() => collection.move(index, -1)}
          >
            <FilagoIcon name="heroicon-o-chevron-up" size={13} />
          </button>
          <button
            type="button"
            className="fg-ac-btn fg-btn-xs"
            aria-label={`Move ${noun} down`}
            disabled={disabled || index === collection.items.length - 1}
            onClick={() => collection.move(index, 1)}
          >
            <FilagoIcon name="heroicon-o-chevron-down" size={13} />
          </button>
        </>
      )}
      {cloneable && (
        <button
          type="button"
          className="fg-ac-btn fg-btn-xs"
          aria-label={`Clone ${noun}`}
          disabled={!collection.canAdd}
          onClick={() => collection.clone(item)}
        >
          <FilagoIcon name="heroicon-o-document-duplicate" size={13} />
        </button>
      )}
      <button
        type="button"
        className="fg-ac-btn fg-btn-xs"
        data-color="danger"
        aria-label={noun === 'block' ? 'Remove block' : deleteLabel}
        disabled={!collection.canRemove}
        onClick={() => collection.remove(item)}
      >
        {iconOnly ? <FilagoIcon name="heroicon-o-trash" size={13} /> : deleteLabel}
      </button>
    </div>
  );
}

function ItemCollapseToggle({
  collapsed,
  noun,
  onToggle,
}: {
  collapsed: boolean;
  noun: 'item' | 'block';
  onToggle: () => void;
}) {
  return (
    <button
      type="button"
      className="fg-ac-btn fg-icon-btn fg-btn-xs"
      aria-expanded={!collapsed}
      aria-label={`${collapsed ? 'Expand' : 'Collapse'} ${noun}`}
      onClick={onToggle}
    >
      <FilagoIcon
        name={collapsed ? 'heroicon-o-chevron-right' : 'heroicon-o-chevron-down'}
        size={14}
      />
    </button>
  );
}

/** Rebases an item template below basePath, for example "items.<key>". */
function prefixTemplateNode(node: SchemaNode, basePath: string, key: string): SchemaNode {
  return {
    ...node,
    id: `${node.id}_${key}`,
    path: node.path ? `${basePath}.${node.path}` : undefined,
    children: node.children?.map((child) => prefixTemplateNode(child, basePath, key)),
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

function RepeaterField(props: NodeViewProps) {
  const { node, errors, ...shared } = props;
  const childShared = { ...shared, errors, parentColumns: undefined, defaultFullSpan: undefined };
  const collection = useItemCollection(props);
  const { path, items } = collection;
  const template = (node.props?.template as SchemaNode[] | undefined) ?? [];
  const wrappers = (node.children ?? []).filter((child) => child.kind === 'repeater_item');

  const collapsible = Boolean(node.props?.collapsible || node.collapsible);
  const cloneable = Boolean(node.props?.cloneable);
  const reorderable = node.props?.reorderable !== false;
  const tableMode = Boolean(node.props?.table_mode);
  const gridColumns = numberProp(node, 'grid_columns') ?? 1;
  const addLabel = stringProp(node, 'add_action_label') ?? 'Add item';
  const deleteLabel = stringProp(node, 'delete_action_label') ?? 'Remove';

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
              {items.length === 0 ? (
                <tr>
                  <td colSpan={template.length + 1} style={{ textAlign: 'center', opacity: 0.7 }}>
                    No items yet.
                  </td>
                </tr>
              ) : (
                items.map((item, idx) => {
                  const { key, id } = item;
                  const wrapper = wrappers.find((child) => child.props?.item_key === key);
                  const rowChildren =
                    wrapper?.children ??
                    template.map((child) => prefixTemplateNode(child, `${path}.${key}`, key));
                  return (
                    <tr key={id}>
                      {rowChildren.map((child) => (
                        <td key={child.id}>
                          <SchemaNodeView
                            {...childShared}
                            node={{ ...child, label: '' }}
                          />
                        </td>
                      ))}
                      <td style={{ textAlign: 'end', whiteSpace: 'nowrap' }}>
                        <ItemControls
                          collection={collection}
                          item={item}
                          index={idx}
                          noun="item"
                          disabled={node.disabled}
                          reorderable={reorderable}
                          cloneable={cloneable}
                          deleteLabel={deleteLabel}
                          iconOnly
                        />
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
            ...columnGrid(gridColumns),
            gap: '0.75rem',
          }}
        >
          {items.map((item, idx) => {
            const { key, id } = item;
            const wrapper = wrappers.find((child) => child.props?.item_key === key);
            const children =
              wrapper?.children ?? template.map((child) => prefixTemplateNode(child, `${path}.${key}`, key));
            const itemLabel =
              (typeof wrapper?.props?.item_label === 'string' && wrapper.props.item_label) ||
              wrapper?.label ||
              `Item #${idx + 1}`;
            const itemCollapsed = collapsible && collection.isCollapsed(id);
            return (
              <div key={id} className="fg-fo-section fg-repeater-item">
                <div className="fg-repeater-item-header">
                  <div style={{ display: 'inline-flex', alignItems: 'center', gap: '0.4rem' }}>
                    {collapsible && (
                      <ItemCollapseToggle
                        collapsed={itemCollapsed}
                        noun="item"
                        onToggle={() => collection.toggleCollapsed(id)}
                      />
                    )}
                    <strong style={{ fontSize: '0.875rem' }}>{itemLabel}</strong>
                  </div>
                  <ItemControls
                    collection={collection}
                    item={item}
                    index={idx}
                    noun="item"
                    disabled={node.disabled}
                    reorderable={reorderable}
                    cloneable={cloneable}
                    deleteLabel={deleteLabel}
                  />
                </div>
                {!itemCollapsed && (
                  <div
                    style={{
                      ...columnGrid(resolveResponsiveCount(node.columns, 1)),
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
        disabled={!collection.canAdd}
        onClick={() => collection.add({})}
        style={{ alignSelf: 'flex-start' }}
      >
        <FilagoIcon name="heroicon-o-plus" size={15} />
        <span>{addLabel}</span>
      </button>

      <FieldFooter node={node} errors={errors[path]} />
    </div>
  );
}

interface BuilderBlockMeta {
  type: string;
  label: string;
  icon?: string;
}

function BuilderFieldView(props: NodeViewProps) {
  const { node, errors, ...shared } = props;
  const childShared = { ...shared, errors, parentColumns: undefined, defaultFullSpan: undefined };
  const collection = useItemCollection(props);
  const { path, items } = collection;

  const blocks = (node.props?.blocks as BuilderBlockMeta[] | undefined) ?? [];
  const blockTemplates =
    (node.props?.block_templates as Record<string, SchemaNode[]> | undefined) ?? {};
  const wrappers = (node.children ?? []).filter(
    (c) => c.kind === 'builder_item' || c.kind === 'repeater_item',
  );

  const collapsible = node.props?.collapsible !== false;
  const cloneable = node.props?.cloneable !== false;
  const reorderable = node.props?.reorderable !== false;
  const addLabel = stringProp(node, 'add_action_label') ?? 'Add block';

  const [pickerOpen, setPickerOpen] = useState(false);
  const pickerRef = useRef<HTMLDivElement | null>(null);

  useOutsideClick(pickerRef, () => setPickerOpen(false), pickerOpen);

  const addBlock = (type: string) => {
    collection.add({ type, data: {} });
    setPickerOpen(false);
  };

  return (
    <div className="fg-fo-field" data-kind="builder">
      <FieldHeader node={node} path={path} onTriggerAction={props.onTriggerAction} />

      <div style={{ display: 'flex', flexDirection: 'column', gap: '0.75rem' }}>
        {items.map((item, idx) => {
          const { key, id } = item;
          const itemObj = item.value as Record<string, unknown>;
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
          // After a move, the wrapper of this key can still describe the other block.
          const isStaleWrapper =
            wrapper?.props?.block_type !== undefined && wrapper.props.block_type !== blockType;
          const children =
            (isStaleWrapper ? undefined : wrapper?.children) ??
            tpl.map((child) => prefixTemplateNode(child, basePath, key));
          const blockLabel =
            (!isStaleWrapper && wrapper && stringProp(wrapper, 'item_label')) ||
            (!isStaleWrapper && wrapper?.label) ||
            meta?.label ||
            blockType ||
            `Block #${idx + 1}`;
          const blockIcon =
            (!isStaleWrapper && wrapper && stringProp(wrapper, 'block_icon')) || meta?.icon;
          const itemCollapsed = collapsible && collection.isCollapsed(id);

          return (
            <div key={id} className="fg-fo-section fg-repeater-item" data-block-type={blockType}>
              <div className="fg-repeater-item-header">
                <div style={{ display: 'inline-flex', alignItems: 'center', gap: '0.45rem' }}>
                  {collapsible && (
                    <ItemCollapseToggle
                      collapsed={itemCollapsed}
                      noun="block"
                      onToggle={() => collection.toggleCollapsed(id)}
                    />
                  )}
                  {blockIcon && <FilagoIcon name={blockIcon} size={16} />}
                  <strong style={{ fontSize: '0.875rem' }}>{blockLabel}</strong>
                  {blockType && (
                    <Badge color="gray">{blockType}</Badge>
                  )}
                </div>
                <ItemControls
                  collection={collection}
                  item={item}
                  index={idx}
                  noun="block"
                  disabled={node.disabled}
                  reorderable={reorderable}
                  cloneable={cloneable}
                  deleteLabel="Remove"
                />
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
          disabled={!collection.canAdd}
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

      <FieldFooter node={node} errors={errors[path]} />
    </div>
  );
}
