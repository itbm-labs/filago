import React, { useEffect, useRef } from 'react';
import type {
  ActionDescriptor,
  SchemaPayload,
  SharedProps,
  WidgetPayload,
} from '@filago/core';
import { ActionModalStack } from '../action/ActionModalStack.js';
import { SchemaRenderer } from '../schema/SchemaRenderer.js';
import { PanelLayout } from '../shell/PanelLayout.js';
import { HeaderActions, PageWidgets } from './PageParts.js';
import { buildUpdatedUrl, usePanelPage } from './support.js';
import { useActionStack } from './useActionStack.js';
import { useSchemaForm } from './useSchemaForm.js';

const FILTER_DEBOUNCE_MS = 300;

/** Serializes a dashboard filter value for the query string. */
function filterQueryValue(value: unknown): string {
  if (value === null || value === undefined) return '';
  return typeof value === 'object' ? JSON.stringify(value) : String(value);
}

export interface DashboardPageProps {
  filago: SharedProps;
  title?: string;
  widgets?: WidgetPayload[];
  filters_schema?: SchemaPayload;
  header_actions?: ActionDescriptor[];
  context_token?: string;
  [key: string]: unknown;
}

export function DashboardPage({
  filago,
  title,
  widgets = [],
  filters_schema,
  header_actions = [],
  context_token,
  ...deferredProps
}: DashboardPageProps) {
  const page = usePanelPage(filago);
  const { t, router } = page;
  const filters = useSchemaForm(page, filters_schema);
  const actions = useActionStack(page, {
    contextToken: context_token || filters_schema?.context_token,
    keyBindingActions: header_actions,
    onSettled: ({ type, reload_props }) => {
      if (type === 'reload' || (type === 'close' && reload_props?.length)) {
        router.reload({ only: reload_props, preserveState: true, preserveScroll: true });
      }
    },
  });

  const filterTimer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  useEffect(() => () => clearTimeout(filterTimer.current), []);

  /** Loads the widgets for the filters after the user stops typing. */
  const applyFilters = (state: Record<string, unknown>) => {
    clearTimeout(filterTimer.current);
    filterTimer.current = setTimeout(() => {
      // An empty value is sent, not removed, so that it replaces the default of the filter.
      const url = buildUpdatedUrl(
        Object.fromEntries(
          Object.entries(state).map(([key, value]) => [key, filterQueryValue(value)]),
        ),
      );
      filters.markSaved();
      if (url) router.visit(url, { preserveState: true, preserveScroll: true, replace: true });
    }, FILTER_DEBOUNCE_MS);
  };

  // The data of a deferred widget comes after the page, in a prop of its own.
  const shownWidgets = widgets.map(
    (widget) => (deferredProps[`widget_${widget.id}`] as WidgetPayload | undefined) ?? widget,
  );

  return (
    <PanelLayout
      filago={filago}
      title={title ?? t('dashboard', 'Dashboard')}
      notifications={page.notifications}
      headerActions={
        <HeaderActions
          actions={header_actions}
          onTrigger={actions.trigger}
          onNavigate={(url) => router.visit(url)}
        />
      }
    >
      {filters_schema && (
        <div style={{ marginBottom: '1.5rem' }}>
          <SchemaRenderer
            {...filters.rendererProps}
            onChange={(path, value, next, node) => {
              filters.changeField(path, value, node, next);
              applyFilters(next);
            }}
          />
        </div>
      )}
      <PageWidgets page={page} widgets={shownWidgets} />
      <ActionModalStack {...actions.modalProps} />
    </PanelLayout>
  );
}
