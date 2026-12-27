import React from 'react';
import { getStatePath, type SchemaNode } from '@filago/core';
import { useFilagoRegistry, type FilagoFieldComponent } from '../registry.js';
import { gridItemProps, gridProps, resolveColumns, type GridColumns } from '../utils/grid.js';
import { BuilderField, RepeaterField } from './collections.js';
import { stringProp, useSchema } from './context.js';
import { EntryView, RepeatableEntry } from './entries.js';
import { FieldView } from './fields/FieldView.js';
import {
  ActionsRow,
  Callout,
  Fieldset,
  FlexLayout,
  FormGroup,
  FusedGroup,
  IconPrime,
  ImagePrime,
  Section,
  SplitLayout,
  TabsLayout,
  TextPrime,
  UnorderedList,
} from './layouts.js';
import { Wizard } from './Wizard.js';

/** A grid with nodes. With fullSpan, a node without a column span fills the row. */
export function NodeGrid({
  nodes = [],
  columns,
  fullSpan = false,
}: {
  nodes?: SchemaNode[];
  columns: GridColumns;
  fullSpan?: boolean;
}) {
  return (
    <div {...gridProps(columns)}>
      {nodes.map((node) => (
        <SchemaNodeView key={node.id} node={node} columns={columns} fullSpan={fullSpan} />
      ))}
    </div>
  );
}

const ONE_COLUMN = resolveColumns();

/** One node, in a cell of a grid that has the given columns. */
export function SchemaNodeView({
  node,
  columns = ONE_COLUMN,
  fullSpan = false,
}: {
  node: SchemaNode;
  columns?: GridColumns;
  fullSpan?: boolean;
}) {
  if (!node.visible) return null;
  if (node.kind === 'hidden') return <FieldView node={node} />;
  const span = node.column_span ?? (fullSpan ? { default: 12 } : undefined);
  return (
    <div {...gridItemProps(span, columns)}>
      <NodeContent node={node} />
    </div>
  );
}

function NodeContent({ node }: { node: SchemaNode }) {
  const Custom = useCustomComponent(node);
  if (Custom) return <CustomNode node={node} component={Custom} />;

  switch (node.kind) {
    case 'section':
      return <Section node={node} />;
    case 'grid':
    case 'group':
      return <NodeGrid nodes={node.children} columns={resolveColumns(node.columns)} />;
    case 'repeatable_entry_item':
      return (
        <div className="fg-fo-section">
          <NodeGrid nodes={node.children} columns={ONE_COLUMN} />
        </div>
      );
    case 'flex':
      return <FlexLayout node={node} />;
    case 'split':
      return <SplitLayout node={node} />;
    case 'fused_group':
      return <FusedGroup node={node} />;
    case 'fieldset':
      return <Fieldset node={node} />;
    case 'form':
      return <FormGroup node={node} />;
    case 'tabs':
      return <TabsLayout node={node} />;
    case 'wizard':
      return <Wizard node={node} />;
    case 'callout':
    case 'empty_state':
      return <Callout node={node} />;
    case 'text_prime':
      return <TextPrime node={node} />;
    case 'image_prime':
      return <ImagePrime node={node} />;
    case 'icon_prime':
      return <IconPrime node={node} />;
    case 'unordered_list':
      return <UnorderedList node={node} />;
    case 'actions':
      return <ActionsRow node={node} />;
    case 'repeater':
      return <RepeaterField node={node} />;
    case 'builder':
      return <BuilderField node={node} />;
    case 'repeatable_entry':
      return <RepeatableEntry node={node} />;
    default:
      return node.kind.endsWith('_entry') ? <EntryView node={node} /> : <FieldView node={node} />;
  }
}

/** Finds the field or entry component that the app registered for a node. */
function useCustomComponent(node: SchemaNode): FilagoFieldComponent | undefined {
  const { fields, entries } = useFilagoRegistry();
  if (!node.path && !['custom', 'custom_field', 'custom_entry'].includes(node.kind)) return undefined;
  const name = stringProp(node, 'component') ?? stringProp(node, 'view') ?? node.kind;
  return (node.kind.endsWith('_entry') && entries[name]) || fields[name];
}

function CustomNode({ node, component: Component }: { node: SchemaNode; component: FilagoFieldComponent }) {
  const { state, errors, change, blur } = useSchema();
  const { path } = node;
  // The state has only the values of form fields.
  const isEntry = !path || node.kind.endsWith('_entry');
  return (
    <Component
      node={node}
      value={isEntry ? (node.props?.value ?? node.props?.formatted) : getStatePath(state, path)}
      onChange={(value) => {
        if (path) change(node, path, value);
      }}
      onBlur={() => {
        if (path) blur(node, path);
      }}
      errors={path ? errors[path] : undefined}
    />
  );
}
