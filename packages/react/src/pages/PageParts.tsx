import React from 'react';
import type { ActionDescriptor, WidgetPayload } from '@filago/core';
import { ActionButton } from '../components/ActionButton.js';
import { SchemaRenderer } from '../schema/SchemaRenderer.js';
import { WidgetGrid } from '../widget/WidgetGrid.js';
import type { PanelPage } from './support.js';
import type { useSchemaForm } from './useSchemaForm.js';

export function HeaderActions({
  actions,
  onTrigger,
  onNavigate,
}: {
  actions: ActionDescriptor[];
  onTrigger: (action: ActionDescriptor) => void;
  onNavigate: (url: string) => void;
}) {
  return actions.map((action) => (
    <ActionButton
      key={action.name}
      action={action}
      onTrigger={onTrigger}
      onNavigate={onNavigate}
    />
  ));
}

export function PageWidgets({
  page,
  widgets,
  footer = false,
}: {
  page: PanelPage;
  widgets: WidgetPayload[];
  footer?: boolean;
}) {
  if (widgets.length === 0) return null;
  const grid = (
    <WidgetGrid widgets={widgets} reverbChannel={page.filago.panel.reverb.panel_channel} />
  );
  return footer ? <div style={{ marginTop: '1.5rem' }}>{grid}</div> : grid;
}

/** The fields and the error message of a page form. */
export function FormFields({
  form,
  onTriggerAction,
}: {
  form: ReturnType<typeof useSchemaForm>;
  onTriggerAction?: React.ComponentProps<typeof SchemaRenderer>['onTriggerAction'];
}) {
  return (
    <>
      <SchemaRenderer {...form.rendererProps} onTriggerAction={onTriggerAction} />
      {form.formError && <FormError message={form.formError} />}
    </>
  );
}

export function FormError({ message }: { message: string }) {
  return (
    <p role="alert" className="fg-fo-error" style={{ marginTop: '0.75rem' }}>
      {message}
    </p>
  );
}
