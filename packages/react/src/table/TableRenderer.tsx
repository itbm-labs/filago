import React, { useEffect, useRef, useState } from 'react';
import type {
  ActionDescriptor,
  MountFrame,
  SelectOption,
  TableColumn,
  TablePayload,
  TableRow,
} from '@filago/core';
import { ActionButton } from '../components/ActionButton.js';
import { FilagoIcon } from '../components/Icon.js';
import { Badge } from '../components/primitives.js';
import { useTranslate } from '../i18n.js';
import { useFilagoRouter } from '../registry.js';
import { useDetailsOutsideClose } from '../utils/a11y.js';
import { gridProps, resolveColumns } from '../utils/grid.js';
import { moveItem } from '../utils/helpers.js';
import { usePolling } from '../utils/hooks.js';
import { isLayoutColumn, TableCell } from './cells.js';
import { FiltersAboveTable, FiltersButton, type TableFiltersProps } from './TableFilters.js';
import { TableFooter } from './TableFooter.js';
import { useColumns } from './useColumns.js';
import { useDraft } from './useDraft.js';
import { useSelection } from './useSelection.js';

export interface TableActionClickOptions {
  /** Runs a bulk action on all records that match the query, not only on the given keys. */
  selectAll?: boolean;
  /** Called after the action finished without an error. */
  onSuccess?: () => void;
}

/** A part of the table is read-only, or not shown, when its handler is absent. */
export interface TableRendererProps {
  table: TablePayload;
  onSearchChange?: (search: string) => void;
  onTabChange?: (tabKey: string) => void;
  onSortChange?: (column: string, direction: 'asc' | 'desc') => void;
  onSortClear?: () => void;
  onRemoveIndicator?: (removeKey: string) => void;
  onPageChange?: (page: number) => void;
  onPerPageChange?: (perPage: number) => void;
  onCursorChange?: (cursor: string) => void;
  onInlineCellChange?: (recordKey: string, column: string, value: unknown) => Promise<void> | void;
  onActionClick?: (
    action: ActionDescriptor,
    frame: MountFrame,
    bulkKeys?: string[],
    options?: TableActionClickOptions,
  ) => void;
  onFiltersChange?: (filters: Record<string, unknown>) => void;
  onResetFilters?: () => void;
  onSearchFilterOptions?: (
    path: string,
    search: string,
    filters: Record<string, unknown>,
  ) => Promise<SelectOption[]>;
  onGroupByChange?: (groupBy: string) => void;
  onReorderRows?: (orderedKeys: string[]) => Promise<void> | void;
  onHiddenColumnsChange?: (hiddenColumns: string[]) => void;
  onRowNavigate?: (url: string) => void;
  onPoll?: () => void;
}

const INTERACTIVE = 'a,button,input,select,textarea,label,summary,details';

export function TableRenderer(props: TableRendererProps) {
  const { table, onActionClick, onPoll, onReorderRows } = props;
  const t = useTranslate();
  const router = useFilagoRouter();
  const columns = useColumns(table, props.onHiddenColumnsChange);
  const selection = useSelection(table);
  const [draggedKey, setDraggedKey] = useState<string | null>(null);
  usePolling(table.poll_interval, onPoll);

  const navigate = props.onRowNavigate ?? ((url: string) => router.visit(url));
  const hasBulk = Boolean(onActionClick && table.bulk_actions?.length);
  const canReorder = Boolean(onReorderRows && table.reorderable.enabled);

  const moveRow = (from: number, to: number) => {
    if (from < 0 || to < 0 || from === to) return;
    void onReorderRows?.(moveItem(table.rows, from, to).map((row) => row.key));
  };

  const rowView = (row: TableRow, index: number): RowView => ({
    row,
    t,
    columns: columns.visible,
    selected: selection.isSelected(row.key),
    onSelect: hasBulk ? () => selection.toggle(row.key) : undefined,
    onMove: canReorder ? (direction) => moveRow(index, index + direction) : undefined,
    isFirst: index === 0,
    isLast: index === table.rows.length - 1,
    cell: (column) => (
      <TableCell
        column={column}
        row={row}
        hiddenColumns={columns.hidden}
        onChange={props.onInlineCellChange}
        onNavigate={navigate}
      />
    ),
    actions: onActionClick && row.actions && row.actions.length > 0 && (
      <TableActions
        actions={row.actions}
        recordKey={row.key}
        onActionClick={onActionClick}
        onNavigate={navigate}
      />
    ),
    elementProps: {
      'data-clickable': row.url || row.record_action ? 'true' : undefined,
      'data-trashed': row.trashed ? 'true' : undefined,
      onClick: (event) => {
        if ((event.target as HTMLElement).closest(INTERACTIVE)) return;
        if (row.url) navigate(row.url);
        else if (row.record_action) onActionClick?.(recordAction(row), rowFrame(row));
      },
      ...(canReorder && {
        draggable: true,
        onDragStart: () => setDraggedKey(row.key),
        onDragEnd: () => setDraggedKey(null),
        onDragOver: (event) => event.preventDefault(),
        onDrop: () => moveRow(table.rows.findIndex(({ key }) => key === draggedKey), index),
      }),
    },
  });

  const filters: TableFiltersProps | undefined =
    props.onFiltersChange && table.filters_schema?.nodes.length
      ? {
          table,
          onChange: props.onFiltersChange,
          onReset: props.onResetFilters,
          onSearchOptions: props.onSearchFilterOptions,
        }
      : undefined;
  const filterLayout = table.filters_schema?.layout;
  const filtersAreAbove = filterLayout === 'above_content' || filterLayout === 'collapsible';

  const empty = table.rows.length === 0 && (
    <EmptyState table={table} onActionClick={onActionClick} onNavigate={navigate} />
  );

  return (
    <div className="fg-stack">
      {props.onTabChange && table.tabs && table.tabs.length > 0 && (
        <TableTabs tabs={table.tabs} onChange={props.onTabChange} />
      )}
      {filters && filtersAreAbove && <FiltersAboveTable {...filters} />}

      <div className="fg-ta-card">
        <div className="fg-ta-toolbar">
          <div className="fg-ta-toolbar-group">
            {props.onSearchChange && (
              <SearchInput value={table.query.search ?? ''} onChange={props.onSearchChange} />
            )}
            {props.onGroupByChange && table.groups && table.groups.length > 0 && (
              <label className="fg-toolbar-inline-label">
                <span>{t('group_by', 'Group by')}</span>
                <select
                  className="fg-fo-input"
                  value={table.query.group_by ?? ''}
                  onChange={(event) => props.onGroupByChange?.(event.target.value)}
                >
                  <option value="">{t('no_grouping', 'None')}</option>
                  {table.groups.map((group) => (
                    <option key={group.key} value={group.key}>
                      {group.label}
                    </option>
                  ))}
                </select>
              </label>
            )}
            {hasBulk && (selection.keys.length > 0 || selection.allMatching) && (
              <TableActions
                actions={table.bulk_actions}
                bulkKeys={selection.keys}
                count={
                  selection.allMatching
                    ? (table.pagination.total ?? selection.keys.length)
                    : selection.keys.length
                }
                options={{
                  selectAll: selection.allMatching || undefined,
                  onSuccess: table.deselect_after_bulk ? selection.clear : undefined,
                }}
                onActionClick={onActionClick}
                onNavigate={navigate}
              />
            )}
          </div>
          <div className="fg-ta-toolbar-group">
            {filters && !filtersAreAbove && <FiltersButton {...filters} />}
            <ColumnsMenu table={table} columns={columns} />
            <TableActions
              actions={table.header_actions}
              onActionClick={onActionClick}
              onNavigate={navigate}
            />
          </div>
        </div>

        {hasBulk && table.select_all_across_pages && (
          <SelectAllBanner table={table} selection={selection} />
        )}
        {table.active_indicators && table.active_indicators.length > 0 && (
          <div className="fg-ta-indicators">
            {table.active_indicators.map((indicator) => (
              <button
                key={indicator.remove_key}
                type="button"
                className="fg-ta-badge fg-indicator-btn"
                data-color="primary"
                aria-label={t('remove_filter', 'Remove filter: :filter', { filter: indicator.label })}
                onClick={() => props.onRemoveIndicator?.(indicator.remove_key)}
              >
                <span>{indicator.label}</span>
                <FilagoIcon name="heroicon-o-x-mark" size={12} />
              </button>
            ))}
          </div>
        )}

        {table.card_grid ? (
          empty || (
            <div {...gridProps(resolveColumns(table.card_grid))}>
              {table.rows.map((row, index) => (
                <RowCard key={row.key} view={rowView(row, index)} />
              ))}
            </div>
          )
        ) : (
          <DataTable
            table={table}
            columns={columns.visible}
            canReorder={canReorder}
            selection={hasBulk ? selection : undefined}
            empty={empty}
            rowView={rowView}
            onSortChange={props.onSortChange}
            onSortClear={props.onSortClear}
          />
        )}

        <TableFooter
          pagination={table.pagination}
          rowCount={table.rows.length}
          onPageChange={props.onPageChange}
          onPerPageChange={props.onPerPageChange}
          onCursorChange={props.onCursorChange}
        />
      </div>
    </div>
  );
}

function rowFrame(row: TableRow): MountFrame {
  return { action: row.record_action ?? '', record_key: row.key };
}

/** The action that a click on the row starts. The server knows if an action has a modal. */
function recordAction(row: TableRow): ActionDescriptor {
  const name = row.record_action ?? '';
  const known = row.actions
    ?.flatMap((action) => [action, ...(action.group ?? [])])
    .find((action) => action.name === name);
  return known ?? { name, label: name, opens_modal: true };
}

function TableActions({
  actions = [],
  recordKey,
  bulkKeys,
  count,
  options,
  onActionClick,
  onNavigate,
}: {
  actions?: ActionDescriptor[];
  recordKey?: string;
  bulkKeys?: string[];
  count?: number;
  options?: TableActionClickOptions;
  onActionClick?: TableRendererProps['onActionClick'];
  onNavigate: (url: string) => void;
}) {
  return actions.map((action) => (
    <ActionButton
      key={action.name}
      action={action}
      label={count === undefined ? undefined : `${action.label} (${count})`}
      onTrigger={(triggered) =>
        onActionClick?.(
          triggered,
          { action: triggered.name, ...(recordKey && { record_key: recordKey }) },
          bulkKeys,
          options,
        )
      }
      onNavigate={onNavigate}
    />
  ));
}

function TableTabs({
  tabs,
  onChange,
}: {
  tabs: NonNullable<TablePayload['tabs']>;
  onChange: (key: string) => void;
}) {
  return (
    <div role="tablist" className="fg-tablist">
      {tabs.map((tab) => (
        <button
          key={tab.key}
          type="button"
          role="tab"
          aria-selected={tab.active}
          className="fg-ac-btn"
          data-color={tab.active ? (tab.color ?? 'primary') : undefined}
          onClick={() => onChange(tab.key)}
        >
          {tab.icon && <FilagoIcon name={tab.icon} size={15} />}
          <span>{tab.label}</span>
          {tab.badge && <Badge color={tab.color ?? 'gray'}>{tab.badge}</Badge>}
        </button>
      ))}
    </div>
  );
}

function SearchInput({ value, onChange }: { value: string; onChange: (search: string) => void }) {
  const t = useTranslate();
  const ref = useRef<HTMLInputElement>(null);
  const [draft, setDraft] = useDraft(value, ref);
  return (
    <div className="fg-search-inline">
      <FilagoIcon name="heroicon-o-magnifying-glass" size={15} />
      <input
        ref={ref}
        type="search"
        className="fg-fo-input"
        aria-label={t('search', 'Search')}
        placeholder={t('search_placeholder', 'Search…')}
        value={draft}
        onChange={(event) => {
          setDraft(event.target.value);
          onChange(event.target.value);
        }}
      />
    </div>
  );
}

function ColumnsMenu({
  table,
  columns,
}: {
  table: TablePayload;
  columns: ReturnType<typeof useColumns>;
}) {
  const t = useTranslate();
  const ref = useRef<HTMLDetailsElement>(null);
  useDetailsOutsideClose(ref);
  const canMove = Boolean(table.reorderable_columns);
  // Only top-level columns have a position, but a column in a layout can be hidden too.
  const nested = columns.toggleable.filter((column) => !columns.columns.includes(column));
  const listed = canMove ? [...columns.columns, ...nested] : columns.toggleable;
  if (listed.length === 0) return null;

  return (
    <details ref={ref} className="fg-dropdown">
      <summary className="fg-ac-btn">
        <FilagoIcon name="heroicon-o-table-cells" size={15} />
        <span>{t('columns', 'Columns')}</span>
      </summary>
      <div className="fg-dropdown-panel fg-dropdown-end fg-fo-section">
        {listed.map((column) => {
          const label = column.label || column.key;
          const position = columns.columns.indexOf(column);
          return (
            <div key={column.key} className="fg-column-item">
              {column.toggleable ? (
                <label className="fg-checkbox-item">
                  <input
                    type="checkbox"
                    checked={!columns.hidden.includes(column.key)}
                    onChange={(event) => columns.setVisible(column.key, event.target.checked)}
                  />
                  <span>{label}</span>
                </label>
              ) : (
                <span>{label}</span>
              )}
              {canMove && position >= 0 && (
                <span className="fg-move-buttons">
                  <MoveButton
                    direction={-1}
                    label={t('move_column_left', 'Move :column left', { column: label })}
                    disabled={position === 0}
                    onMove={(direction) => columns.move(column.key, direction)}
                  />
                  <MoveButton
                    direction={1}
                    label={t('move_column_right', 'Move :column right', { column: label })}
                    disabled={position === columns.columns.length - 1}
                    onMove={(direction) => columns.move(column.key, direction)}
                  />
                </span>
              )}
            </div>
          );
        })}
      </div>
    </details>
  );
}

function MoveButton({
  direction,
  label,
  disabled,
  onMove,
}: {
  direction: -1 | 1;
  label: string;
  disabled: boolean;
  onMove: (direction: -1 | 1) => void;
}) {
  return (
    <button
      type="button"
      className="fg-ac-btn fg-icon-btn fg-btn-xs"
      aria-label={label}
      disabled={disabled}
      onClick={() => onMove(direction)}
    >
      <FilagoIcon
        name={direction < 0 ? 'heroicon-o-chevron-up' : 'heroicon-o-chevron-down'}
        size={12}
      />
    </button>
  );
}

/** Offers to select the records of all pages when all rows of this page are selected. */
function SelectAllBanner({
  table: { rows, pagination },
  selection,
}: {
  table: TablePayload;
  selection: ReturnType<typeof useSelection>;
}) {
  const t = useTranslate();
  const total = pagination.total ?? 0;
  if (total <= rows.length || !(selection.pageSelected || selection.allMatching)) return null;
  return (
    <div className="fg-ta-select-banner" role="status">
      <span>
        {selection.allMatching
          ? t('all_selected', 'All :total matching records are selected.', { total })
          : t('page_selected', 'All :count records on this page are selected.', {
              count: rows.length,
            })}
      </span>
      {selection.allMatching ? (
        <button type="button" className="fg-ac-btn fg-btn-xs" onClick={selection.clear}>
          {t('clear_selection', 'Clear selection')}
        </button>
      ) : (
        <button
          type="button"
          className="fg-ac-btn fg-btn-xs"
          data-color="primary"
          onClick={selection.selectAllMatching}
        >
          {t('select_all_records', 'Select all :total records', { total })}
        </button>
      )}
    </div>
  );
}

function EmptyState({
  table: { empty_state: state },
  onActionClick,
  onNavigate,
}: {
  table: TablePayload;
  onActionClick?: TableRendererProps['onActionClick'];
  onNavigate: (url: string) => void;
}) {
  const t = useTranslate();
  return (
    <div className="fg-empty-state fg-ta-empty">
      <FilagoIcon name={state?.icon || 'heroicon-o-table-cells'} size={32} />
      <strong>{state?.heading || t('no_records', 'No records found')}</strong>
      {state?.description && <p className="fg-muted">{state.description}</p>}
      {state?.actions && state.actions.length > 0 && (
        <div className="fg-ta-toolbar-group">
          <TableActions
            actions={state.actions}
            onActionClick={onActionClick}
            onNavigate={onNavigate}
          />
        </div>
      )}
    </div>
  );
}

/** What a table row and a card have in common. */
interface RowView {
  row: TableRow;
  t: ReturnType<typeof useTranslate>;
  columns: TableColumn[];
  selected: boolean;
  onSelect?: () => void;
  onMove?: (direction: -1 | 1) => void;
  isFirst: boolean;
  isLast: boolean;
  cell: (column: TableColumn) => React.ReactNode;
  actions: React.ReactNode;
  elementProps: React.HTMLAttributes<HTMLElement> & Record<`data-${string}`, string | undefined>;
}

function RowCheckbox({ view: { row, t, selected, onSelect } }: { view: RowView }) {
  return (
    <input
      type="checkbox"
      aria-label={t('select_row', 'Select row :record', { record: row.key })}
      checked={selected}
      onChange={onSelect}
    />
  );
}

function RowMoveButtons({ view: { row, t, isFirst, isLast, onMove } }: { view: RowView }) {
  if (!onMove) return null;
  return (
    <span className="fg-move-buttons">
      <span className="fg-drag-handle" aria-hidden="true" title={t('drag', 'Drag to reorder')}>
        <FilagoIcon name="heroicon-o-arrows-up-down" size={14} />
      </span>
      <MoveButton
        direction={-1}
        label={t('move_row_up', 'Move row :record up', { record: row.key })}
        disabled={isFirst}
        onMove={onMove}
      />
      <MoveButton
        direction={1}
        label={t('move_row_down', 'Move row :record down', { record: row.key })}
        disabled={isLast}
        onMove={onMove}
      />
    </span>
  );
}

function RowCard({ view }: { view: RowView }) {
  const { row, t, columns, cell } = view;
  const hasHeader = view.onSelect || view.onMove || row.trashed;
  return (
    <article className={`fg-fo-section fg-ta-card-item ${row.classes ?? ''}`} {...view.elementProps}>
      {hasHeader && (
        <div className="fg-card-item-header">
          <span className="fg-cell-line">
            {view.onSelect && <RowCheckbox view={view} />}
            {row.trashed && <Badge color="danger">{t('trashed', 'Trashed')}</Badge>}
          </span>
          <RowMoveButtons view={view} />
        </div>
      )}
      <div className="fg-card-item-body">
        {columns.map((column) => (
          <div key={column.key}>
            {!isLayoutColumn(column) && <span className="fg-in-label">{column.label}</span>}
            {cell(column)}
          </div>
        ))}
      </div>
      {view.actions && <div className="fg-card-item-actions">{view.actions}</div>}
    </article>
  );
}

function DataTable({
  table,
  columns,
  canReorder,
  selection,
  empty,
  rowView,
  onSortChange,
  onSortClear,
}: {
  table: TablePayload;
  columns: TableColumn[];
  canReorder: boolean;
  selection?: ReturnType<typeof useSelection>;
  empty: React.ReactNode;
  rowView: (row: TableRow, index: number) => RowView;
  onSortChange?: TableRendererProps['onSortChange'];
  onSortClear?: () => void;
}) {
  const t = useTranslate();
  const [collapsed, setCollapsed] = useState<Record<string, boolean>>({});
  const { rows, summaries } = table;
  const group = table.groups?.find(({ key }) => key === table.query.group_by);
  const hasActions = rows.some((row) => row.actions?.length);
  const columnCount =
    columns.length + (canReorder ? 1 : 0) + (selection ? 1 : 0) + (hasActions ? 1 : 0);
  const groupName = (row: TableRow) => row.group || t('ungrouped', 'Ungrouped');

  return (
    <div style={{ overflowX: 'auto' }}>
      <table className="fg-ta-table" data-striped={String(Boolean(table.striped))}>
        <thead>
          <tr>
            {canReorder && <th className="fg-ta-narrow" aria-label={t('reorder', 'Reorder')} />}
            {selection && (
              <th className="fg-ta-narrow">
                <PageCheckbox selection={selection} disabled={rows.length === 0} />
              </th>
            )}
            {columns.map((column) => (
              <ColumnHeader
                key={column.key}
                column={column}
                direction={
                  table.query.sort?.column === column.key ? table.query.sort.direction : undefined
                }
                onSortChange={onSortChange}
                onSortClear={onSortClear}
              />
            ))}
            {hasActions && <th style={{ textAlign: 'end' }}>{t('actions', 'Actions')}</th>}
          </tr>
        </thead>
        <tbody>
          {empty && (
            <tr>
              <td colSpan={columnCount}>{empty}</td>
            </tr>
          )}
          {rows.map((row, index) => {
            const name = groupName(row);
            const startsGroup = group && (index === 0 || groupName(rows[index - 1]) !== name);
            const isCollapsed = Boolean(group?.collapsible && collapsed[name]);
            return (
              <React.Fragment key={row.key}>
                {startsGroup && (
                  <tr className="fg-ta-group-row">
                    <td colSpan={columnCount}>
                      <GroupHeading
                        name={name}
                        description={group.description}
                        collapsed={isCollapsed}
                        onToggle={
                          group.collapsible
                            ? () => setCollapsed({ ...collapsed, [name]: !isCollapsed })
                            : undefined
                        }
                      />
                    </td>
                  </tr>
                )}
                {!isCollapsed && <DataRow view={rowView(row, index)} hasActions={hasActions} />}
              </React.Fragment>
            );
          })}
        </tbody>
        {summaries && Object.keys(summaries).length > 0 && (
          <tfoot>
            <tr>
              {canReorder && <td />}
              {selection && <td />}
              {columns.map((column) => (
                <td key={column.key} style={{ textAlign: column.align }}>
                  {summaries[column.key]?.map((item) => (
                    <div key={item.key}>
                      <small className="fg-muted">{item.label}: </small>
                      {item.formatted}
                    </div>
                  ))}
                </td>
              ))}
              {hasActions && <td />}
            </tr>
          </tfoot>
        )}
      </table>
    </div>
  );
}

function PageCheckbox({
  selection,
  disabled,
}: {
  selection: ReturnType<typeof useSelection>;
  disabled: boolean;
}) {
  const t = useTranslate();
  const ref = useRef<HTMLInputElement>(null);
  const isPartial = !selection.pageSelected && !selection.allMatching && selection.keys.length > 0;
  useEffect(() => {
    if (ref.current) ref.current.indeterminate = isPartial;
  }, [isPartial]);
  return (
    <input
      ref={ref}
      type="checkbox"
      aria-label={t('select_page', 'Select all rows on this page')}
      disabled={disabled}
      checked={selection.pageSelected || selection.allMatching}
      onChange={selection.allMatching ? selection.clear : selection.togglePage}
    />
  );
}

/** A click on a sortable column goes from ascending to descending to the default order. */
function ColumnHeader({
  column,
  direction,
  onSortChange,
  onSortClear,
}: {
  column: TableColumn;
  direction?: 'asc' | 'desc';
  onSortChange?: TableRendererProps['onSortChange'];
  onSortClear?: () => void;
}) {
  const style = { textAlign: column.align };
  if (!column.sortable || !onSortChange) return <th style={style}>{column.label}</th>;

  const ariaSort = { asc: 'ascending', desc: 'descending' } as const;
  const icon = { asc: 'heroicon-o-chevron-up', desc: 'heroicon-o-chevron-down' };
  return (
    <th style={style} aria-sort={direction ? ariaSort[direction] : 'none'}>
      <button
        type="button"
        className="fg-ta-sort-btn"
        onClick={() => {
          if (direction === 'desc' && onSortClear) onSortClear();
          else onSortChange(column.key, direction === 'asc' ? 'desc' : 'asc');
        }}
      >
        <span>{column.label}</span>
        <FilagoIcon
          name={direction ? icon[direction] : 'heroicon-o-arrows-up-down'}
          size={12}
          style={direction ? undefined : { opacity: 0.45 }}
        />
      </button>
    </th>
  );
}

function GroupHeading({
  name,
  description,
  collapsed,
  onToggle,
}: {
  name: string;
  description?: string;
  collapsed: boolean;
  onToggle?: () => void;
}) {
  const t = useTranslate();
  return (
    <div className="fg-cell-line" style={{ width: '100%', justifyContent: 'space-between' }}>
      <span>
        <strong>{name}</strong> {description && <small className="fg-muted">{description}</small>}
      </span>
      {onToggle && (
        <button
          type="button"
          className="fg-ac-btn fg-btn-xs"
          aria-expanded={!collapsed}
          onClick={onToggle}
        >
          <FilagoIcon
            name={collapsed ? 'heroicon-o-chevron-right' : 'heroicon-o-chevron-down'}
            size={14}
          />
          <span>{collapsed ? t('expand', 'Expand') : t('collapse', 'Collapse')}</span>
        </button>
      )}
    </div>
  );
}

function DataRow({ view, hasActions }: { view: RowView; hasActions: boolean }) {
  const { row, t, columns, cell } = view;
  const justify = { start: 'flex-start', center: 'center', end: 'flex-end' };
  return (
    <tr className={row.classes} {...view.elementProps}>
      {view.onMove && (
        <td className="fg-ta-narrow">
          <RowMoveButtons view={view} />
        </td>
      )}
      {view.onSelect && (
        <td className="fg-ta-narrow">
          <RowCheckbox view={view} />
        </td>
      )}
      {columns.map((column, index) => (
        <td
          key={column.key}
          style={{ textAlign: column.align, whiteSpace: column.wrap ? 'normal' : 'nowrap' }}
        >
          <div
            className="fg-ta-cell"
            style={{ justifyContent: column.align && justify[column.align] }}
          >
            {cell(column)}
            {index === 0 && row.trashed && (
              <Badge color="danger">{t('trashed', 'Trashed')}</Badge>
            )}
          </div>
        </td>
      ))}
      {hasActions && (
        <td className="fg-ta-actions">
          <div>{view.actions}</div>
        </td>
      )}
    </tr>
  );
}
