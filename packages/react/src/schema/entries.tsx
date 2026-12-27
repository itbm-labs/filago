import React from 'react';
import { isSafeLink, type SchemaNode } from '@filago/core';
import { Badge, CopyButton, SpaLink } from '../components/primitives.js';
import { ColorValue, IconValue, ImageValue, TextValue } from '../components/values.js';
import { useTranslate } from '../i18n.js';
import { useFilagoRouter } from '../registry.js';
import { listProp, numberProp, stringProp } from './context.js';
import { InlineActions, type InlineActionDescriptor } from './InlineActions.js';
import { SchemaNodeView } from './NodeView.js';

/** A read-only value of an infolist, with its label, hint, and actions. */
export function EntryView({ node }: { node: SchemaNode }) {
  const hint = stringProp(node, 'hint');
  const hintActions = listProp<InlineActionDescriptor>(node, 'hint_actions');
  const componentPath = node.path ?? node.id;
  return (
    <div className="fg-in-entry" data-kind={node.kind}>
      {(node.label || hint || hintActions.length > 0) && (
        <div className="fg-fo-field-header">
          {node.label && <span className="fg-in-label">{node.label}</span>}
          {(hint || hintActions.length > 0) && (
            <div className="fg-fo-hint">
              {hint && <span>{hint}</span>}
              <InlineActions actions={hintActions} componentPath={componentPath} />
            </div>
          )}
        </div>
      )}
      <div className="fg-cell-line" style={{ flexWrap: 'wrap' }}>
        <EntryValue node={node} />
        <InlineActions
          actions={listProp<InlineActionDescriptor>(node, 'suffix_actions')}
          componentPath={componentPath}
        />
      </div>
      {node.helper_text && <small className="fg-fo-helper">{node.helper_text}</small>}
    </div>
  );
}

function EntryValue({ node }: { node: SchemaNode }) {
  const value = node.props?.value;
  const text = String(node.props?.formatted ?? '');
  const copyable = Boolean(node.props?.copyable);
  const color = stringProp(node, 'color');
  const tooltip = stringProp(node, 'tooltip');

  switch (node.kind) {
    case 'icon_entry':
      return (
        <IconValue
          icon={stringProp(node, 'icon')}
          text={text}
          value={value}
          props={node.props}
          color={color}
          label={node.label ?? ''}
          tooltip={tooltip}
        />
      );
    case 'image_entry': {
      const images = Array.isArray(value) ? value.map(String).filter(Boolean) : text ? [text] : [];
      const limit = numberProp(node, 'limit_images') || images.length;
      return (
        <ImageValue
          images={images.slice(0, limit)}
          remaining={images.length - Math.min(limit, images.length)}
          props={node.props}
          label={node.label ?? ''}
          tooltip={tooltip}
        />
      );
    }
    case 'color_entry':
      return <ColorValue color={text} copyable={copyable} tooltip={tooltip} />;
    case 'code_entry':
      return text ? <CodeBlock code={text} language={stringProp(node, 'language')} /> : <span>—</span>;
    case 'key_value_entry':
      return <KeyValueTable node={node} value={value} />;
    default:
      return <TextEntry node={node} text={text} copyable={copyable} color={color} tooltip={tooltip} />;
  }
}

function TextEntry({
  node,
  text,
  copyable,
  color,
  tooltip,
}: {
  node: SchemaNode;
  text: string;
  copyable: boolean;
  color?: string;
  tooltip?: string;
}) {
  const router = useFilagoRouter();
  const url = stringProp(node, 'url');
  const content = (
    <TextValue
      text={text || '—'}
      items={node.props?.items}
      props={node.props}
      badgeColor={text && node.props?.badge ? color : undefined}
      color={color}
      icon={stringProp(node, 'icon')}
      tooltip={tooltip}
    />
  );
  return (
    <>
      {!isSafeLink(url) ? (
        content
      ) : node.props?.open_in_new_tab ? (
        <a href={url} className="fg-link" target="_blank" rel="noopener noreferrer">
          {content}
        </a>
      ) : (
        <SpaLink href={url} className="fg-link" onVisit={(target) => router.visit(target)}>
          {content}
        </SpaLink>
      )}
      {copyable && text && <CopyButton text={text} />}
    </>
  );
}

function CodeBlock({ code, language }: { code: string; language?: string }) {
  return (
    <div className="fg-code-entry">
      <div className="fg-code-entry-bar">
        {language && <Badge color="gray">{language}</Badge>}
        <CopyButton text={code} />
      </div>
      <pre className="fg-code-block">
        <code>{code}</code>
      </pre>
    </div>
  );
}

function KeyValueTable({ node, value }: { node: SchemaNode; value: unknown }) {
  const t = useTranslate();
  const entries =
    value && typeof value === 'object' && !Array.isArray(value) ? Object.entries(value) : [];
  if (entries.length === 0) return <span className="fg-muted">—</span>;
  return (
    <table className="fg-ta-table fg-kv-table">
      <thead>
        <tr>
          <th>{stringProp(node, 'key_label') ?? t('key', 'Key')}</th>
          <th>{stringProp(node, 'value_label') ?? t('value', 'Value')}</th>
        </tr>
      </thead>
      <tbody>
        {entries.map(([key, item]) => (
          <tr key={key}>
            <td>{key}</td>
            <td>{String(item ?? '')}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

/** A list of records. The server sends one child for each record. */
export function RepeatableEntry({ node }: { node: SchemaNode }) {
  const t = useTranslate();
  const items = node.children ?? [];
  return (
    <div className="fg-in-entry" data-kind={node.kind}>
      {node.label && <span className="fg-in-label">{node.label}</span>}
      {items.length === 0 && <span className="fg-muted">{t('no_items', 'No items yet')}</span>}
      <div className="fg-item-list">
        {items.map((item) => (
          <SchemaNodeView key={item.id} node={item} />
        ))}
      </div>
    </div>
  );
}
