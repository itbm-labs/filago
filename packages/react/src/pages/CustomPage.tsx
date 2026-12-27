import React from 'react';
import type { ActionDescriptor, SchemaPayload, SharedProps, WidgetPayload } from '@filago/core';
import { ActionModalStack } from '../action/ActionModalStack.js';
import { PanelLayout } from '../shell/PanelLayout.js';
import { FormFields, HeaderActions, PageWidgets } from './PageParts.js';
import { usePanelPage, useUnsavedChangesWarning } from './support.js';
import { useActionStack } from './useActionStack.js';
import { useSchemaForm } from './useSchemaForm.js';

export interface CustomPageProps {
  filago: SharedProps;
  title?: string;
  schema?: SchemaPayload;
  submit_url?: string;
  method?: string;
  csrf_token?: string;
  /** Signed context of the page, for the actions of a page that has no schema. */
  context_token?: string;
  header_actions?: ActionDescriptor[];
  header_widgets?: WidgetPayload[];
  footer_widgets?: WidgetPayload[];
  children?: React.ReactNode;
}

export function CustomPage({
  filago,
  title,
  schema,
  submit_url,
  method = 'post',
  csrf_token,
  context_token,
  header_actions = [],
  header_widgets = [],
  footer_widgets = [],
  children,
}: CustomPageProps) {
  const page = usePanelPage(filago);
  const { t, router } = page;
  const form = useSchemaForm(page, schema);
  useUnsavedChangesWarning(Boolean(filago.panel.unsaved_changes_alerts) && form.isDirty);

  const actions = useActionStack(page, {
    contextToken: schema?.context_token || context_token,
    keyBindingActions: header_actions,
    onSettled: (outcome, stackIsEmpty) => {
      if (stackIsEmpty) form.applyOutcome(outcome);
      if (outcome.type === 'reload' || (outcome.type === 'close' && outcome.reload_props?.length)) {
        router.reload({ only: outcome.reload_props });
      }
    },
  });

  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    if (!submit_url) return;
    const body = await form.send(submit_url, method, csrf_token);
    if (!body) return;
    if (body.redirect_url) router.visit(body.redirect_url);
    else router.reload({ only: ['filago'] }); // Shows the message of the server.
  };

  return (
    <PanelLayout
      filago={filago}
      title={title}
      hasUnsavedChanges={form.isDirty}
      notifications={page.notifications}
      headerActions={
        <HeaderActions
          actions={header_actions}
          onTrigger={actions.trigger}
          onNavigate={(url) => router.visit(url)}
        />
      }
    >
      <PageWidgets page={page} widgets={header_widgets} />
      {schema && (
        <form noValidate onSubmit={(event) => void submit(event)} style={{ marginBottom: '1.5rem' }}>
          <FormFields form={form} onTriggerAction={(frame) => void actions.open(frame)} />
          {submit_url && (
            <div className="fg-form-actions">
              <button
                type="submit"
                className="fg-ac-btn"
                data-color="primary"
                disabled={form.submitting}
              >
                {form.submitting ? t('saving', 'Saving…') : t('save', 'Save changes')}
              </button>
            </div>
          )}
        </form>
      )}
      {children}
      <PageWidgets page={page} widgets={footer_widgets} footer />
      <ActionModalStack {...actions.modalProps} />
    </PanelLayout>
  );
}
