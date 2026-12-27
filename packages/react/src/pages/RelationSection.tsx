import React, { useEffect, useRef, useState } from 'react';
import {
  csrfHeaders,
  FilagoRequestError,
  safeParseJson,
  type TablePayload,
} from '@filago/core';
import { ActionModalStack } from '../action/ActionModalStack.js';
import { TableRenderer } from '../table/TableRenderer.js';
import { errorText } from '../i18n.js';
import { makeToast, type PanelPage } from './support.js';
import { useTableRequests, useTableQueryHandlers } from './tableState.js';
import { useActionStack } from './useActionStack.js';

export interface RelationTab {
  key: string;
  title: string;
  relationship_type: string;
  table: TablePayload;
  /** True when the server could not load the records. */
  failed?: boolean;
}

/** Query parameters that reproduce the table as it is shown. */
function currentTableParams(table: TablePayload): URLSearchParams {
  const { query, pagination } = table;
  const params = new URLSearchParams({
    context_token: table.context_token,
    hidden_columns: (table.hidden_columns ?? []).join(','),
  });
  if (query.tab) params.set('tab', query.tab);
  if (query.search) params.set('search', query.search);
  if (query.sort) {
    params.set('sort', query.sort.column);
    params.set('dir', query.sort.direction);
  }
  if (query.group_by) params.set('group_by', query.group_by);
  if (query.filters && Object.keys(query.filters).length > 0) {
    params.set('filters', JSON.stringify(query.filters));
  }
  if (pagination.per_page) params.set('per_page', String(pagination.per_page));
  if (pagination.page) params.set('page', String(pagination.page));
  return params;
}

/** Relation manager tabs with an interactive table for the edit and view pages. */
export function RelationSection({
  page,
  relations,
}: {
  page: PanelPage;
  relations: RelationTab[];
}) {
  const [activeKey, setActiveKey] = useState(relations[0]?.key);
  const [tables, setTables] = useState<Record<string, TablePayload>>({});
  // Tables that the server sends with the page replace the ones loaded here.
  useEffect(() => setTables({}), [relations]);

  const active = relations.find((relation) => relation.key === activeKey) ?? relations[0];
  if (!active) return null;

  return (
    <section style={{ marginTop: '1.5rem' }} aria-label={page.t('related_records', 'Related records')}>
      <div role="tablist" className="fg-tablist">
        {relations.map((relation) => (
          <button
            key={relation.key}
            type="button"
            role="tab"
            aria-selected={relation === active}
            className="fg-ac-btn"
            data-color={relation === active ? 'primary' : undefined}
            onClick={() => setActiveKey(relation.key)}
          >
            {relation.title}
          </button>
        ))}
      </div>
      {active.failed && !tables[active.key] ? (
        <p role="alert" className="fg-fo-error">
          {page.t('relation_failed', 'These records could not be loaded. Reload the page to try again.')}
        </p>
      ) : (
        <RelationTable
          key={active.key}
          page={page}
          table={tables[active.key] ?? active.table}
          updateTable={(update) =>
            setTables((prev) => ({
              ...prev,
              [active.key]: update(prev[active.key] ?? active.table),
            }))
          }
        />
      )}
    </section>
  );
}

function RelationTable({
  page,
  table,
  updateTable,
}: {
  page: PanelPage;
  table: TablePayload;
  updateTable: (update: (table: TablePayload) => TablePayload) => void;
}) {
  const { t, router, endpoints, notify } = page;
  const requestRef = useRef(0);

  const load = async (updates: Record<string, string | null> = {}, { silent = false } = {}) => {
    const params = currentTableParams(table);
    for (const [key, value] of Object.entries(updates)) {
      if (value === null) params.delete(key);
      else params.set(key, value);
    }
    const request = ++requestRef.current;
    try {
      const res = await fetch(`${endpoints.relationTable}?${params}`, {
        headers: { Accept: 'application/json', ...csrfHeaders() },
      });
      const body = await safeParseJson<TablePayload>(res);
      if (!res.ok || !body.table_id) {
        throw new FilagoRequestError('Could not load the related records', body, res.status);
      }
      if (request === requestRef.current) updateTable(() => body as TablePayload);
    } catch (err) {
      if (!silent) notify(makeToast(errorText(t, err), 'danger'));
    }
  };

  const queryHandlers = useTableQueryHandlers(table, (updates) => void load(updates));
  const requests = useTableRequests(page, table, updateTable);
  const actions = useActionStack(page, {
    contextToken: table.context_token,
    tableQuery: table.query,
    onSettled: ({ type }) => {
      if (type === 'close' || type === 'reload') void load();
    },
  });

  return (
    <>
      <TableRenderer
        table={table}
        {...queryHandlers}
        {...requests}
        onRowNavigate={(url) => router.visit(url)}
        onActionClick={actions.trigger}
        onPoll={() => void load({}, { silent: true })}
      />
      <ActionModalStack {...actions.modalProps} />
    </>
  );
}
