import React, { useEffect, useState } from 'react';
import type { ActionDescriptor, SharedProps, TablePayload, WidgetPayload } from '@filago/core';
import { ActionModalStack } from '../action/ActionModalStack.js';
import { FilagoIcon } from '../components/Icon.js';
import { SpaLink } from '../components/primitives.js';
import { PanelLayout } from '../shell/PanelLayout.js';
import { TableRenderer } from '../table/TableRenderer.js';
import { FormError, HeaderActions, PageWidgets } from './PageParts.js';
import { buildUpdatedUrl, usePanelPage, type PanelPage } from './support.js';
import { useTableQueryHandlers, useTableRequests } from './tableState.js';
import { useActionStack } from './useActionStack.js';

export interface ResourceIndexPageProps {
  filago: SharedProps;
  title: string;
  can_create?: boolean;
  create_url?: string;
  create_label?: string;
  /** Absent until it is loaded, when the table uses DeferLoading. */
  table?: TablePayload;
  header_actions?: ActionDescriptor[];
  header_widgets?: WidgetPayload[];
  footer_widgets?: WidgetPayload[];
}

export function ResourceIndexPage({
  filago,
  title,
  can_create,
  create_url,
  create_label,
  table,
  header_actions = [],
  header_widgets = [],
  footer_widgets = [],
}: ResourceIndexPageProps) {
  const page = usePanelPage(filago);
  const { t, router } = page;
  // The actions of the page need the signed context of the table.
  const pageActions = useActionStack(page, {
    contextToken: table?.context_token,
    keyBindingActions: header_actions,
    onSettled: reloadTable(page),
  });

  return (
    <PanelLayout
      filago={filago}
      title={title}
      notifications={page.notifications}
      headerActions={
        <>
          <HeaderActions
            actions={header_actions}
            onTrigger={pageActions.trigger}
            onNavigate={(url) => router.visit(url)}
          />
          {can_create && create_url && (
            <SpaLink
              href={create_url}
              className="fg-ac-btn"
              data-color="primary"
              onVisit={(url) => router.visit(url)}
            >
              <FilagoIcon name="heroicon-o-plus" size={16} />
              <span>{create_label ?? t('create', 'Create')}</span>
            </SpaLink>
          )}
        </>
      }
    >
      <PageWidgets page={page} widgets={header_widgets} />
      {table ? (
        <IndexTable page={page} table={table} />
      ) : (
        <div className="fg-fo-section" aria-busy="true" role="status" aria-label={t('loading', 'Loading…')}>
          {[90, 70, 80, 60].map((width) => (
            <div
              key={width}
              className="fg-skeleton-line"
              style={{ width: `${width}%`, height: '1rem', marginBottom: '1rem' }}
            />
          ))}
        </div>
      )}
      <PageWidgets page={page} widgets={footer_widgets} footer />
      <ActionModalStack {...pageActions.modalProps} />
    </PanelLayout>
  );
}

/** Loads the table again after an action that can have changed its records. */
function reloadTable({ router }: PanelPage) {
  return ({ type, reload_props }: { type: string; reload_props?: string[] }) => {
    if (type !== 'close' && type !== 'reload') return;
    const only = reload_props?.length ? reload_props : ['table'];
    router.reload({ only, preserveState: true, preserveScroll: true });
  };
}

function IndexTable({ page, table: loadedTable }: { page: PanelPage; table: TablePayload }) {
  const { router } = page;
  const [table, setTable] = useState(loadedTable);
  const [actionError, setActionError] = useState('');
  useEffect(() => setTable(loadedTable), [loadedTable]);

  const queryHandlers = useTableQueryHandlers(table, (updates) => {
    const url = buildUpdatedUrl(updates);
    if (url) router.visit(url, { preserveState: true, preserveScroll: true });
  });
  const requests = useTableRequests(page, table, setTable);
  const actions = useActionStack(page, {
    contextToken: table.context_token,
    tableQuery: table.query,
    keyBindingActions: table.header_actions,
    onErrorChange: setActionError,
    onSettled: reloadTable(page),
  });

  return (
    <>
      {actionError && <FormError message={actionError} />}
      <TableRenderer
        table={table}
        {...queryHandlers}
        {...requests}
        onRowNavigate={(url) => router.visit(url)}
        onPoll={() => router.reload({ only: ['table'], preserveState: true, preserveScroll: true })}
        onActionClick={actions.trigger}
      />
      <ActionModalStack {...actions.modalProps} />
    </>
  );
}
