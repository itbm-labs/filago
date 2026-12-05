import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import {
  ActionModalStack,
  AuthPage,
  DashboardPage,
  FilagoProvider,
  ResourceIndexPage,
  ResourceViewPage,
  WIRE_VERSION,
  createFilagoReactApp,
  type SharedProps,
  type TablePayload,
} from '../src/index.js';

const sampleShared: SharedProps = {
  wire_version: WIRE_VERSION,
  panel: {
    id: 'admin',
    path: '/admin',
    brand_name: 'Acme Ops',
    locale: 'ar',
    dir: 'rtl',
    dark_mode: 'system',
    colors: {
      primary: 'amber',
      danger: 'rose',
      success: 'emerald',
      warning: 'amber',
      info: 'sky',
      gray: 'zinc',
    },
    layout: {
      top_navigation: false,
      sidebar_collapsible: true,
      spa_prefetch: true,
    },
    global_search_url: '/admin/acme/_search',
    reverb: {
      user_channel: 'filago.admin.tenant.org_42.user.usr_7',
      panel_channel: 'filago.admin.tenant.org_42.broadcast',
    },
  },
  auth: {
    user: { id: 'usr_7', name: 'Alex Rivera', avatar_url: null },
    tenant: { id: 'org_42', slug: 'acme', name: 'Acme Corp' },
  },
  navigation: [
    {
      group: 'Commerce',
      collapsible: true,
      items: [{ label: 'Orders', url: '/admin/acme/orders', active: true, badge: { label: '14' } }],
    },
  ],
  render_hooks: {
    'panels::topbar.end': [{ component: 'AcmeEnvBanner', props: { env: 'production' } }],
  },
};

const sampleTable: TablePayload = {
  table_id: 'orders_index',
  context_token: 'tok_1',
  persist_session: true,
  reorderable: { enabled: false },
  query: {},
  columns: [
    { key: 'number', kind: 'text', label: 'Order #', sortable: true, toggleable: false, visible: true },
    { key: 'status', kind: 'select_inline', label: 'Status', sortable: true, toggleable: true, visible: true, props: { options: [{ value: 'paid', label: 'Paid' }] } },
  ],
  rows: [
    {
      key: 'ord_104',
      cells: {
        number: { value: 'INV-104', formatted: 'INV-104' },
        status: { value: 'paid', badge_color: 'success' },
      },
      actions: [{ name: 'view', label: 'View', url: '/admin/acme/orders/ord_104', opens_modal: false }],
    },
  ],
  summaries: {
    number: [{ key: 'count', label: 'Count', formatted: '1' }],
  },
  pagination: { mode: 'offset', page: 1, per_page: 25, total: 1 },
};

describe('@filago/react runtime & Inertia page shells', () => {
  it('resolves built-in Inertia pages and custom RenderHook components with RTL support', () => {
    const AcmeEnvBanner = ({ env }: Record<string, unknown>) =>
      React.createElement('span', { className: 'env-pill' }, `ENV:${String(env)}`);

    const registry = createFilagoReactApp({
      hooks: { AcmeEnvBanner },
    });

    assert.ok(registry.resolvePage('Filago/Dashboard'));
    assert.ok(registry.resolvePage('Filago/ResourceIndex'));
    assert.ok(registry.resolvePage('Filago/ResourceForm'));
    assert.ok(registry.resolvePage('Filago/ResourceView'));
    assert.ok(registry.resolvePage('Filago/Auth'));

    const html = renderToStaticMarkup(
      React.createElement(
        FilagoProvider,
        { registry },
        React.createElement(DashboardPage, {
          filago: sampleShared,
          title: 'Overview',
          widgets: [
            {
              id: 'rev',
              kind: 'stats_overview',
              column_span: { default: 12 },
              sort: 1,
              data: [{ label: 'MRR', value: '£18,420' }],
            },
          ],
        }),
      ),
    );

    assert.match(html, /dir="rtl"/);
    assert.match(html, /ENV:production/);
    assert.match(html, /£18,420/);
    assert.match(html, /Acme Ops/);
  });

  it('renders ResourceIndex, ResourceView with RelationManager tabs, Auth MFA, and ActionModalStack', () => {
    const idxHtml = renderToStaticMarkup(
      React.createElement(ResourceIndexPage, {
        filago: sampleShared,
        title: 'Orders',
        can_create: true,
        create_url: '/admin/acme/orders/create',
        table: sampleTable,
      }),
    );
    assert.match(idxHtml, /INV-104/);
    assert.match(idxHtml, /New Orders/);

    const viewHtml = renderToStaticMarkup(
      React.createElement(ResourceViewPage, {
        filago: sampleShared,
        title: 'Order #104',
        infolist: {
          context_token: 'tok',
          revision: 1,
          state: { number: 'INV-104' },
          nodes: [
            {
              id: 'entry_number',
              kind: 'text_entry',
              path: 'number',
              label: 'Number',
              visible: true,
              props: { formatted: 'INV-104' },
            },
          ],
        },
        relation_managers: [
          { key: 'items', title: 'Line Items', relationship_type: 'has_many', table: sampleTable },
        ],
      }),
    );
    assert.match(viewHtml, /Line Items/);

    const mfaHtml = renderToStaticMarkup(
      React.createElement(AuthPage, { mode: 'mfa', brand_name: 'Acme Ops' }),
    );
    assert.match(mfaHtml, /Two-Factor Verification/);

    const modalHtml = renderToStaticMarkup(
      React.createElement(ActionModalStack, {
        layers: [
          {
            frame: { action: 'refund', record_key: 'ord_104' },
            operation: 'refund',
            actionToken: 'act_tok',
            modal: {
              heading: 'Confirm Refund',
              width: 'md',
              slide_over: true,
              submit_label: 'Refund',
              cancel_label: 'Cancel',
              close_by_click: false,
              a11y_role: 'alertdialog',
            },
            errors: {},
          },
        ],
        onCloseTop: () => {},
        onSubmitTop: () => {},
      }),
    );
    assert.match(modalHtml, /role="alertdialog"/);
    assert.match(modalHtml, /data-slide-over="true"/);
    assert.match(modalHtml, /Confirm Refund/);
  });
});
