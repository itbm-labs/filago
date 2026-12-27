import React, { useState } from 'react';
import type { SchemaNode } from '@filago/core';
import { FilagoIcon } from '../components/Icon.js';
import { Badge } from '../components/primitives.js';
import { useTranslate } from '../i18n.js';
import { gridProps, resolveColumns } from '../utils/grid.js';
import { semanticColorText } from '../utils/helpers.js';
import {
  listProp,
  stringProp,
  useHasErrors,
  useRevealErrors,
  useSchema,
} from './context.js';
import { InlineActions, type InlineActionDescriptor } from './InlineActions.js';
import { NodeGrid, SchemaNodeView } from './NodeView.js';

interface LayoutProps {
  node: SchemaNode;
}

export function Section({ node }: LayoutProps) {
  const t = useTranslate();
  const [collapsed, setCollapsed] = useState(Boolean(node.props?.collapsed));
  useRevealErrors([node], -1, () => setCollapsed(false));
  const icon = stringProp(node, 'icon');
  const description = stringProp(node, 'description');
  const headerActions = listProp<InlineActionDescriptor>(node, 'header_actions');
  const footerActions = listProp<InlineActionDescriptor>(node, 'footer_actions');
  const hasHeader =
    node.label || description || icon || headerActions.length > 0 || node.collapsible;

  const header = hasHeader && (
    <div className="fg-section-header" data-collapsed={collapsed ? 'true' : undefined}>
      {icon && (
        <span className="fg-section-icon">
          <FilagoIcon name={icon} size={20} />
        </span>
      )}
      <div className="fg-section-text">
        {node.label && <h2 className="fg-section-title">{node.label}</h2>}
        {description && <p className="fg-section-desc">{description}</p>}
      </div>
      <InlineActions actions={headerActions} componentPath={node.id} />
      {node.collapsible && (
        <button
          type="button"
          className="fg-ac-btn fg-btn-xs"
          aria-expanded={!collapsed}
          onClick={() => setCollapsed(!collapsed)}
        >
          <FilagoIcon
            name={collapsed ? 'heroicon-o-chevron-down' : 'heroicon-o-chevron-up'}
            size={14}
          />
          <span>{collapsed ? t('expand', 'Expand') : t('collapse', 'Collapse')}</span>
        </button>
      )}
    </div>
  );
  const body = !collapsed && (
    <>
      <NodeGrid nodes={node.children} columns={resolveColumns(node.columns)} />
      {footerActions.length > 0 && (
        <div className="fg-section-footer">
          <InlineActions actions={footerActions} componentPath={node.id} />
        </div>
      )}
    </>
  );

  const compact = node.props?.compact ? 'true' : undefined;
  if (node.props?.aside) {
    return (
      <section className="fg-section-aside" aria-label={node.label}>
        <div>{header}</div>
        <div className="fg-fo-section" data-compact={compact}>
          {body}
        </div>
      </section>
    );
  }
  return (
    <section className="fg-fo-section" data-compact={compact} aria-label={node.label}>
      {header}
      {body}
    </section>
  );
}

export function FlexLayout({ node }: LayoutProps) {
  return (
    <div className="fg-layout-flex">
      {node.children?.map((child) => (
        <SchemaNodeView key={child.id} node={child} />
      ))}
    </div>
  );
}

/** Puts the children next to each other on a medium screen or larger. */
export function SplitLayout({ node }: LayoutProps) {
  const count = Math.max(2, node.children?.length ?? 0);
  return <NodeGrid nodes={node.children} columns={resolveColumns({ default: 1, md: count })} />;
}

export function FusedGroup({ node }: LayoutProps) {
  const columns = resolveColumns(node.columns, node.children?.length || 1);
  const { className, style } = gridProps(columns);
  return (
    <div className="fg-fo-field" data-kind="fused_group" role="group" aria-label={node.label}>
      {node.label && <span className="fg-fo-label">{node.label}</span>}
      <div className={`${className} fg-fused-group`} style={style}>
        {node.children?.map((child) => (
          <SchemaNodeView key={child.id} node={child} columns={columns} />
        ))}
      </div>
      {node.helper_text && <small className="fg-fo-helper">{node.helper_text}</small>}
    </div>
  );
}

export function Fieldset({ node }: LayoutProps) {
  return (
    <fieldset className="fg-fo-section">
      {node.label && <legend className="fg-fo-legend">{node.label}</legend>}
      <NodeGrid nodes={node.children} columns={resolveColumns(node.columns)} />
    </fieldset>
  );
}

/** The fields of one table filter. Their paths are relative to the path of the filter. */
export function FormGroup({ node }: LayoutProps) {
  const children = node.path
    ? node.children?.map((child) => withPathPrefix(child, node.path as string))
    : node.children;
  return (
    <div className="fg-fo-field" data-kind="form" role="group" aria-label={node.label}>
      {node.label && <span className="fg-fo-label">{node.label}</span>}
      <NodeGrid nodes={children} columns={resolveColumns(node.columns)} />
    </div>
  );
}

function withPathPrefix(node: SchemaNode, prefix: string): SchemaNode {
  const isRelative = node.path && node.path !== prefix && !node.path.startsWith(`${prefix}.`);
  return {
    ...node,
    id: `${prefix}_${node.id}`,
    path: isRelative ? `${prefix}.${node.path}` : node.path,
    children: node.children?.map((child) => withPathPrefix(child, prefix)),
  };
}

export function TabsLayout({ node }: LayoutProps) {
  const id = useSchema().domId(node.id);
  const hasErrors = useHasErrors();
  const t = useTranslate();
  const tabs = (node.children ?? []).filter((tab) => tab.visible);
  const [activeId, setActiveId] = useState(() => node.children?.[Number(node.props?.active_tab ?? 0)]?.id);
  // The active tab can become hidden.
  const active = Math.max(0, tabs.findIndex((tab) => tab.id === activeId));
  const current = tabs[active];
  useRevealErrors(tabs, active, (index) => setActiveId(tabs[index].id));
  if (!current) return null;

  const moveFocus = (event: React.KeyboardEvent) => {
    const next = {
      ArrowRight: (active + 1) % tabs.length,
      ArrowLeft: (active - 1 + tabs.length) % tabs.length,
      Home: 0,
      End: tabs.length - 1,
    }[event.key];
    if (next === undefined) return;
    event.preventDefault();
    setActiveId(tabs[next].id);
    document.getElementById(`${id}_tab_${next}`)?.focus();
  };

  return (
    <div className={node.props?.contained === false ? 'fg-tabs-uncontained' : 'fg-fo-section'}>
      <div role="tablist" aria-label={node.label} className="fg-tablist" onKeyDown={moveFocus}>
        {tabs.map((tab, index) => {
          const icon = stringProp(tab, 'icon');
          const badge = stringProp(tab, 'badge');
          return (
            <button
              key={tab.id}
              id={`${id}_tab_${index}`}
              type="button"
              role="tab"
              tabIndex={index === active ? 0 : -1}
              aria-selected={index === active}
              aria-controls={index === active ? `${id}_panel` : undefined}
              className="fg-tab-btn"
              data-active={String(index === active)}
              onClick={() => setActiveId(tab.id)}
            >
              {icon && <FilagoIcon name={icon} size={15} />}
              <span>{tab.label}</span>
              {badge && <Badge color={stringProp(tab, 'badge_color')}>{badge}</Badge>}
              {hasErrors(tab) && (
                <span className="fg-error-mark">
                  <FilagoIcon
                    name="heroicon-o-exclamation-triangle"
                    size={14}
                    aria-label={t('has_errors', 'Has errors')}
                  />
                </span>
              )}
            </button>
          );
        })}
      </div>
      <div id={`${id}_panel`} role="tabpanel" aria-labelledby={`${id}_tab_${active}`}>
        <NodeGrid
          key={current.id}
          nodes={current.children}
          columns={resolveColumns(current.columns ?? node.columns)}
        />
      </div>
    </div>
  );
}

export function Callout({ node }: LayoutProps) {
  const color = stringProp(node, 'color') ?? 'info';
  const icon = stringProp(node, 'icon');
  const description = stringProp(node, 'description');
  const actions = listProp<InlineActionDescriptor>(node, 'actions');
  const isEmptyState = node.kind === 'empty_state';
  return (
    <div
      className={`fg-fo-section ${isEmptyState ? 'fg-empty-state' : 'fg-callout'}`}
      data-kind={node.kind}
      data-color={color}
    >
      {icon && (
        <span style={{ color: semanticColorText(color), display: 'inline-flex' }}>
          <FilagoIcon name={icon} size={isEmptyState ? 28 : 20} />
        </span>
      )}
      <div style={{ flex: 1 }}>
        {node.label && <strong>{node.label}</strong>}
        {description && <p className="fg-callout-text">{description}</p>}
        {actions.length > 0 && (
          <div className="fg-callout-actions">
            <InlineActions actions={actions} componentPath={node.id} />
          </div>
        )}
      </div>
    </div>
  );
}

export function TextPrime({ node }: LayoutProps) {
  return (
    <p style={{ margin: 0, color: semanticColorText(stringProp(node, 'color')) }}>{node.label}</p>
  );
}

export function ImagePrime({ node }: LayoutProps) {
  return (
    <img
      src={stringProp(node, 'src')}
      alt={stringProp(node, 'alt') ?? node.label ?? ''}
      style={{ maxWidth: '100%', borderRadius: '0.5rem' }}
    />
  );
}

export function IconPrime({ node }: LayoutProps) {
  return (
    <span style={{ color: semanticColorText(stringProp(node, 'color')), display: 'inline-flex' }}>
      <FilagoIcon name={stringProp(node, 'icon') ?? ''} aria-label={node.label || undefined} />
    </span>
  );
}

export function UnorderedList({ node }: LayoutProps) {
  return (
    <ul style={{ margin: 0, paddingInlineStart: '1.25rem' }}>
      {listProp<string>(node, 'items').map((item, index) => (
        <li key={index}>{item}</li>
      ))}
    </ul>
  );
}

export function ActionsRow({ node }: LayoutProps) {
  return (
    <div className="fg-ta-toolbar-group">
      <InlineActions
        actions={listProp<InlineActionDescriptor>(node, 'actions')}
        componentPath={node.id}
      />
    </div>
  );
}
