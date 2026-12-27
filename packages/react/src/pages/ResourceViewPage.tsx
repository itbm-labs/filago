import React, { useState } from 'react';
import type { ActionDescriptor, SchemaPayload, SharedProps, WidgetPayload } from '@filago/core';
import { ActionModalStack } from '../action/ActionModalStack.js';
import { FilagoIcon } from '../components/Icon.js';
import { SpaLink } from '../components/primitives.js';
import { errorText } from '../i18n.js';
import { SchemaRenderer } from '../schema/SchemaRenderer.js';
import { PanelLayout } from '../shell/PanelLayout.js';
import { HeaderActions, PageWidgets } from './PageParts.js';
import { RelationSection, type RelationTab } from './RelationSection.js';
import { failureMessage, makeToast, requestJson, usePanelPage } from './support.js';
import { useActionStack } from './useActionStack.js';

export interface ResourceViewPageProps {
  filago: SharedProps;
  title: string;
  can_edit?: boolean;
  can_delete?: boolean;
  edit_url?: string;
  delete_url?: string;
  index_url?: string;
  infolist: SchemaPayload;
  header_actions?: ActionDescriptor[];
  relation_managers?: RelationTab[];
  header_widgets?: WidgetPayload[];
  footer_widgets?: WidgetPayload[];
}

export function ResourceViewPage({
  filago,
  title,
  can_edit,
  can_delete,
  edit_url,
  delete_url,
  index_url,
  infolist,
  header_actions = [],
  relation_managers = [],
  header_widgets = [],
  footer_widgets = [],
}: ResourceViewPageProps) {
  const page = usePanelPage(filago);
  const { t, router, notify } = page;
  const [deleting, setDeleting] = useState(false);
  const actions = useActionStack(page, {
    contextToken: infolist.context_token,
    keyBindingActions: header_actions,
    onSettled: ({ type, reload_props }) => {
      if (type === 'close' || type === 'reload') {
        router.reload({ only: reload_props?.length ? reload_props : undefined });
      }
    },
  });

  const removeRecord = async () => {
    if (!delete_url || !window.confirm(t('delete_confirm', 'Delete this record?'))) return;
    setDeleting(true);
    try {
      const { res, body } = await requestJson(delete_url, 'delete');
      if (res.ok) {
        router.visit(index_url || filago.panel.path);
        return;
      }
      notify(makeToast(failureMessage(t, res, body), 'danger'));
    } catch (err) {
      notify(makeToast(errorText(t, err), 'danger'));
    }
    setDeleting(false);
  };

  return (
    <PanelLayout
      filago={filago}
      title={title}
      notifications={page.notifications}
      headerActions={
        <>
          {can_edit && edit_url && (
            <SpaLink
              href={edit_url}
              className="fg-ac-btn"
              data-color="primary"
              onVisit={(url) => router.visit(url)}
            >
              <FilagoIcon name="heroicon-o-pencil-square" size={15} />
              <span>{t('edit', 'Edit')}</span>
            </SpaLink>
          )}
          <HeaderActions
            actions={header_actions}
            onTrigger={actions.trigger}
            onNavigate={(url) => router.visit(url)}
          />
          {can_delete && delete_url && !header_actions.some(({ name }) => name === 'delete') && (
            <button
              type="button"
              className="fg-ac-btn"
              data-color="danger"
              disabled={deleting}
              onClick={() => void removeRecord()}
            >
              <FilagoIcon name="heroicon-o-trash" size={15} />
              <span>{deleting ? t('deleting', 'Deleting…') : t('delete', 'Delete')}</span>
            </button>
          )}
        </>
      }
    >
      <PageWidgets page={page} widgets={header_widgets} />
      <SchemaRenderer
        nodes={infolist.nodes}
        state={infolist.state ?? {}}
        onTriggerAction={(frame) => void actions.open(frame)}
      />
      <RelationSection page={page} relations={relation_managers} />
      <PageWidgets page={page} widgets={footer_widgets} footer />
      <ActionModalStack {...actions.modalProps} />
    </PanelLayout>
  );
}
