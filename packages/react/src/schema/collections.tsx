import React, { useRef, useState } from 'react';
import { getStatePath, type SchemaNode } from '@filago/core';
import { FilagoIcon } from '../components/Icon.js';
import { Badge } from '../components/primitives.js';
import { useTranslate } from '../i18n.js';
import { useDetailsOutsideClose } from '../utils/a11y.js';
import { gridProps, resolveColumns } from '../utils/grid.js';
import { listProp, lockReadOnly, numberProp, stringProp, useRevealErrors, useSchema } from './context.js';
import { FieldFrame } from './fields/FieldFrame.js';
import { NodeGrid, SchemaNodeView } from './NodeView.js';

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

/** Moves an item template below basePath, for example "items.<key>". */
export function withItemPath(node: SchemaNode, basePath: string, key: string): SchemaNode {
  return {
    ...node,
    id: `${node.id}_${key}`,
    path: node.path ? `${basePath}.${node.path}` : undefined,
    children: node.children?.map((child) => withItemPath(child, basePath, key)),
  };
}

/** Changes the item that the paths of node belong to. */
function withMovedPath(node: SchemaNode, from: string, to: string): SchemaNode {
  return {
    ...node,
    path: node.path?.startsWith(`${from}.`) ? to + node.path.slice(from.length) : node.path,
    children: node.children?.map((child) => withMovedPath(child, from, to)),
  };
}

interface CollectionItem {
  /** Key in the form state. It sets the position of the item. */
  key: string;
  /** Stays with the item when the item moves to another key. */
  id: string;
  value: Record<string, unknown>;
  /** The node that the server evaluated for the item. A new item has none yet. */
  node?: SchemaNode;
}

/** The items of a repeater or builder, and the operations on them. */
function useItemCollection(node: SchemaNode) {
  const { state, change } = useSchema();
  const path = node.path ?? node.id;
  const raw = getStatePath(state, path);
  const values =
    raw && typeof raw === 'object' && !Array.isArray(raw)
      ? (raw as Record<string, Record<string, unknown>>)
      : {};
  const [idByKey, setIdByKey] = useState<Record<string, string>>({});
  const [collapsedById, setCollapsedById] = useState<Record<string, boolean>>({});

  // Until the server evaluates the form again, a moved item uses the node of its old key.
  const [moved, setMoved] = useState({ children: node.children, keys: {} as Record<string, string> });
  const nodeKeys = moved.children === node.children ? moved.keys : {};
  const nodeOf = (key: string) => {
    const nodeKey = nodeKeys[key] ?? key;
    const found = node.children?.find((child) => child.props?.item_key === nodeKey);
    return found && nodeKey !== key
      ? withMovedPath(found, `${path}.${nodeKey}`, `${path}.${key}`)
      : found;
  };

  const items: CollectionItem[] = Object.keys(values)
    .sort()
    .map((key) => ({
      key,
      id: idByKey[key] ?? key,
      value: values[key] ?? {},
      node: nodeOf(key),
    }));
  const maxItems = numberProp(node, 'max_items') || Infinity;
  const canAdd = !node.disabled && items.length < maxItems;
  const canRemove = !node.disabled && items.length > (numberProp(node, 'min_items') ?? 0);
  const isCollapsed = (id: string) => collapsedById[id] ?? Boolean(node.props?.collapsed);

  useRevealErrors(
    items.map(({ id, key }) => ({ id, kind: 'item', visible: true, path: `${path}.${key}` })),
    -1,
    (index) => setCollapsedById((prev) => ({ ...prev, [items[index].id]: false })),
  );

  const add = (value: Record<string, unknown>) => {
    if (canAdd) change(node, path, { ...values, [makeItemKey(items.at(-1)?.key)]: value });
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
      const { [item.key]: _removed, ...rest } = values;
      change(node, path, rest);
    },
    move: (index: number, direction: -1 | 1) => {
      const from = items[index];
      const to = items[index + direction];
      if (!from || !to) return;
      setIdByKey((prev) => ({ ...prev, [from.key]: to.id, [to.key]: from.id }));
      setMoved({
        children: node.children,
        keys: {
          ...nodeKeys,
          [from.key]: nodeKeys[to.key] ?? to.key,
          [to.key]: nodeKeys[from.key] ?? from.key,
        },
      });
      change(node, path, { ...values, [from.key]: to.value, [to.key]: from.value });
    },
  };
}

type ItemCollection = ReturnType<typeof useItemCollection>;

interface ItemProps {
  node: SchemaNode;
  collection: ItemCollection;
  item: CollectionItem;
  index: number;
}

function ItemButton({
  icon,
  label,
  color,
  disabled,
  onClick,
}: {
  icon: string;
  label: string;
  color?: string;
  disabled: boolean;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      className="fg-ac-btn fg-icon-btn fg-btn-xs"
      data-color={color}
      aria-label={label}
      title={label}
      disabled={disabled}
      onClick={onClick}
    >
      <FilagoIcon name={icon} size={13} />
    </button>
  );
}

function ItemButtons({
  node,
  collection,
  item,
  index,
  cloneable,
}: ItemProps & { cloneable: boolean }) {
  const t = useTranslate();
  return (
    <div className="fg-move-buttons">
      {node.props?.reorderable !== false && (
        <>
          <ItemButton
            icon="heroicon-o-chevron-up"
            label={t('move_up', 'Move up')}
            disabled={Boolean(node.disabled) || index === 0}
            onClick={() => collection.move(index, -1)}
          />
          <ItemButton
            icon="heroicon-o-chevron-down"
            label={t('move_down', 'Move down')}
            disabled={Boolean(node.disabled) || index === collection.items.length - 1}
            onClick={() => collection.move(index, 1)}
          />
        </>
      )}
      {cloneable && (
        <ItemButton
          icon="heroicon-o-document-duplicate"
          label={t('clone', 'Clone')}
          disabled={!collection.canAdd}
          onClick={() => collection.clone(item)}
        />
      )}
      <ItemButton
        icon="heroicon-o-trash"
        label={stringProp(node, 'delete_action_label') ?? t('remove', 'Remove')}
        color="danger"
        disabled={!collection.canRemove}
        onClick={() => collection.remove(item)}
      />
    </div>
  );
}

function ItemCard({
  label,
  icon,
  badge,
  collapsible,
  cloneable,
  children,
  ...item
}: ItemProps & {
  label: string;
  icon?: string;
  badge?: string;
  collapsible: boolean;
  cloneable: boolean;
  children: React.ReactNode;
}) {
  const t = useTranslate();
  const { id } = item.item;
  const isCollapsed = collapsible && item.collection.isCollapsed(id);
  return (
    <div className="fg-fo-section fg-repeater-item">
      <div className="fg-repeater-item-header">
        <div className="fg-cell-line">
          {collapsible && (
            <button
              type="button"
              className="fg-ac-btn fg-icon-btn fg-btn-xs"
              aria-expanded={!isCollapsed}
              aria-label={isCollapsed ? t('expand', 'Expand') : t('collapse', 'Collapse')}
              onClick={() => item.collection.toggleCollapsed(id)}
            >
              <FilagoIcon
                name={isCollapsed ? 'heroicon-o-chevron-right' : 'heroicon-o-chevron-down'}
                size={14}
              />
            </button>
          )}
          {icon && <FilagoIcon name={icon} size={16} />}
          <strong>{label}</strong>
          {badge && <Badge color="gray">{badge}</Badge>}
        </div>
        <ItemButtons {...item} cloneable={cloneable} />
      </div>
      {!isCollapsed && children}
    </div>
  );
}

export function RepeaterField({ node: field }: { node: SchemaNode }) {
  const node = lockReadOnly(field);
  const t = useTranslate();
  const collection = useItemCollection(node);
  const { path, items } = collection;
  const template = listProp<SchemaNode>(node, 'template');
  const fieldsOf = (item: CollectionItem) =>
    item.node?.children ??
    template.map((child) => withItemPath(child, `${path}.${item.key}`, item.key));
  const cloneable = Boolean(node.props?.cloneable);
  const isSimple = Boolean(node.props?.simple);
  const isTable = !isSimple && Boolean(node.props?.table_mode) && template.length > 0;

  return (
    <FieldFrame node={node} group>
      {items.length === 0 && <p className="fg-muted">{t('no_items', 'No items yet')}</p>}
      {items.length > 0 && isTable && (
        <div className="fg-ta-card" style={{ overflowX: 'auto' }}>
          <table className="fg-ta-table">
            <thead>
              <tr>
                {template.map((column) => (
                  <th key={column.id}>{column.label || column.path}</th>
                ))}
                <th style={{ textAlign: 'end' }}>{t('actions', 'Actions')}</th>
              </tr>
            </thead>
            <tbody>
              {items.map((item, index) => (
                <tr key={item.id}>
                  {fieldsOf(item).map((child) => (
                    <td key={child.id} data-label-hidden="true">
                      <SchemaNodeView node={child} />
                    </td>
                  ))}
                  <td className="fg-ta-actions">
                    <ItemButtons
                      node={node}
                      collection={collection}
                      item={item}
                      index={index}
                      cloneable={cloneable}
                    />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {isSimple &&
        items.map((item, index) => (
          <div key={item.id} className="fg-simple-item" data-label-hidden="true">
            <NodeGrid nodes={fieldsOf(item)} columns={resolveColumns(node.columns)} />
            <ItemButtons
              node={node}
              collection={collection}
              item={item}
              index={index}
              cloneable={cloneable}
            />
          </div>
        ))}
      {items.length > 0 && !isTable && !isSimple && (
        <div {...gridProps(resolveColumns({ default: 1, md: numberProp(node, 'grid_columns') }))}>
          {items.map((item, index) => (
            <ItemCard
              key={item.id}
              node={node}
              collection={collection}
              item={item}
              index={index}
              label={
                (item.node && stringProp(item.node, 'item_label')) ||
                item.node?.label ||
                t('item_number', 'Item :number', { number: index + 1 })
              }
              collapsible={Boolean(node.props?.collapsible || node.collapsible)}
              cloneable={cloneable}
            >
              <NodeGrid nodes={fieldsOf(item)} columns={resolveColumns(node.columns)} />
            </ItemCard>
          ))}
        </div>
      )}
      <button
        type="button"
        className="fg-ac-btn fg-add-btn"
        disabled={!collection.canAdd}
        onClick={() => collection.add({})}
      >
        <FilagoIcon name="heroicon-o-plus" size={15} />
        <span>{stringProp(node, 'add_action_label') ?? t('add_item', 'Add item')}</span>
      </button>
    </FieldFrame>
  );
}

interface BuilderBlock {
  type: string;
  label: string;
  icon?: string;
}

export function BuilderField({ node: field }: { node: SchemaNode }) {
  const node = lockReadOnly(field);
  const t = useTranslate();
  const collection = useItemCollection(node);
  const { path, items } = collection;
  const blocks = listProp<BuilderBlock>(node, 'blocks');
  const templates = (node.props?.block_templates ?? {}) as Record<string, SchemaNode[]>;

  return (
    <FieldFrame node={node} group>
      <div className="fg-item-list">
        {items.map((item, index) => {
          const type = typeof item.value.type === 'string' ? item.value.type : '';
          const block = blocks.find((candidate) => candidate.type === type);
          // A block saved without a data object has its fields at the top level.
          const hasData = item.value.data !== null && typeof item.value.data === 'object';
          const basePath = `${path}.${item.key}${hasData ? '.data' : ''}`;
          return (
            <ItemCard
              key={item.id}
              node={node}
              collection={collection}
              item={item}
              index={index}
              label={
                (item.node && stringProp(item.node, 'item_label')) ||
                block?.label ||
                type ||
                t('item_number', 'Item :number', { number: index + 1 })
              }
              icon={block?.icon}
              badge={type}
              collapsible={node.props?.collapsible !== false}
              cloneable={node.props?.cloneable !== false}
            >
              <NodeGrid
                nodes={
                  item.node?.children ??
                  templates[type]?.map((child) => withItemPath(child, basePath, item.key))
                }
                columns={resolveColumns()}
              />
            </ItemCard>
          );
        })}
      </div>
      <BlockPicker
        blocks={blocks}
        label={stringProp(node, 'add_action_label') ?? t('add_block', 'Add block')}
        disabled={!collection.canAdd}
        onPick={(type) => collection.add({ type, data: {} })}
      />
    </FieldFrame>
  );
}

function BlockPicker({
  blocks,
  label,
  disabled,
  onPick,
}: {
  blocks: BuilderBlock[];
  label: string;
  disabled: boolean;
  onPick: (type: string) => void;
}) {
  const ref = useRef<HTMLDetailsElement>(null);
  useDetailsOutsideClose(ref);
  const content = (
    <>
      <FilagoIcon name="heroicon-o-plus" size={15} />
      <span>{label}</span>
    </>
  );
  if (disabled || blocks.length <= 1) {
    return (
      <button
        type="button"
        className="fg-ac-btn fg-add-btn"
        disabled={disabled || blocks.length === 0}
        onClick={() => onPick(blocks[0].type)}
      >
        {content}
      </button>
    );
  }
  return (
    <details ref={ref} className="fg-dropdown fg-add-btn">
      <summary className="fg-ac-btn">{content}</summary>
      <div className="fg-dropdown-panel fg-fo-section">
        {blocks.map((block) => (
          <button
            key={block.type}
            type="button"
            className="fg-dropdown-item"
            onClick={() => {
              if (ref.current) ref.current.open = false;
              onPick(block.type);
            }}
          >
            {block.icon && <FilagoIcon name={block.icon} size={16} />}
            <span>{block.label}</span>
          </button>
        ))}
      </div>
    </details>
  );
}
