import React from 'react';
import type { ActionDescriptor, SchemaPayload, SharedProps, WidgetPayload } from '@filago/core';
import { ActionModalStack } from '../action/ActionModalStack.js';
import { SpaLink } from '../components/primitives.js';
import { PanelLayout } from '../shell/PanelLayout.js';
import { FormFields, HeaderActions, PageWidgets } from './PageParts.js';
import { RelationSection, type RelationTab } from './RelationSection.js';
import { usePanelPage, useUnsavedChangesWarning } from './support.js';
import { useActionStack } from './useActionStack.js';
import { useSchemaForm } from './useSchemaForm.js';

export interface ResourceFormPageProps {
  filago: SharedProps;
  title: string;
  operation?: 'create' | 'edit';
  submit_url: string;
  method?: string;
  redirect_url?: string;
  cancel_url?: string;
  /** Set to false to hide the button that creates one record after another. */
  create_another?: boolean;
  schema: SchemaPayload;
  errors?: Record<string, string[]>;
  csrf_token?: string;
  header_actions?: ActionDescriptor[];
  header_widgets?: WidgetPayload[];
  footer_widgets?: WidgetPayload[];
  relation_managers?: RelationTab[];
  /** Receives the state in place of the request to submit_url. */
  onSubmit?: (state: Record<string, unknown>) => void;
}

export function ResourceFormPage({
  filago,
  title,
  submit_url,
  method = 'post',
  operation = method.toLowerCase() === 'post' ? 'create' : 'edit',
  redirect_url,
  cancel_url,
  create_another = true,
  schema,
  errors,
  csrf_token,
  header_actions = [],
  header_widgets = [],
  footer_widgets = [],
  relation_managers = [],
  onSubmit,
}: ResourceFormPageProps) {
  const page = usePanelPage(filago);
  const { t, router } = page;
  const form = useSchemaForm(page, schema, { initialErrors: errors });
  const warnBeforeLeaving = Boolean(filago.panel.unsaved_changes_alerts) && form.isDirty;
  useUnsavedChangesWarning(warnBeforeLeaving);

  const actions = useActionStack(page, {
    contextToken: schema.context_token,
    keyBindingActions: header_actions,
    onErrorChange: form.setFormError,
    onSettled: (outcome, stackIsEmpty) => {
      // A modal such as "create option" can change this form when the last layer closes.
      if (stackIsEmpty) form.applyOutcome(outcome);
      if (outcome.type === 'reload') router.reload({ only: outcome.reload_props });
    },
  });

  const submit = async (createAnother = false) => {
    if (onSubmit) {
      form.markSaved();
      onSubmit(form.state);
      return;
    }
    const body = await form.send(submit_url, method, csrf_token);
    if (!body) return;
    const destination = redirect_url || body.redirect_url;
    if (createAnother) {
      form.reset();
      router.reload({ only: ['filago', 'schema'] });
    } else if (destination) {
      router.visit(destination);
    } else if (body.key) {
      router.visit(`${submit_url.replace(/\/$/, '')}/${encodeURIComponent(body.key)}`);
    } else {
      router.reload();
    }
  };

  const isCreate = operation === 'create';
  const cancelUrl =
    cancel_url ||
    redirect_url ||
    (isCreate ? submit_url : submit_url.replace(/\/[^/]+$/, '')) ||
    filago.panel.path;
  const cancel = () => {
    const question = t(
      'unsaved_changes_confirm',
      'You have unsaved changes. Are you sure you want to leave this page?',
    );
    if (!warnBeforeLeaving || window.confirm(question)) router.visit(cancelUrl);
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
      <form
        noValidate
        onSubmit={(event) => {
          event.preventDefault();
          void submit();
        }}
      >
        <FormFields form={form} onTriggerAction={(frame) => void actions.open(frame)} />
        <div className="fg-form-actions">
          <SpaLink href={cancelUrl} className="fg-ac-btn" onVisit={cancel}>
            {t('cancel', 'Cancel')}
          </SpaLink>
          {isCreate && create_another && (
            <button
              type="button"
              className="fg-ac-btn"
              disabled={form.submitting}
              onClick={() => void submit(true)}
            >
              {t('create_another', 'Create & create another')}
            </button>
          )}
          <button type="submit" className="fg-ac-btn" data-color="primary" disabled={form.submitting}>
            {form.submitting ? t('saving', 'Saving…') : t('save', 'Save changes')}
          </button>
        </div>
      </form>
      <RelationSection page={page} relations={relation_managers} />
      <PageWidgets page={page} widgets={footer_widgets} footer />
      <ActionModalStack {...actions.modalProps} />
    </PanelLayout>
  );
}
