import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import {
  ActionModalStack,
  AuthPage,
  CustomPage,
  DashboardPage,
  FilagoIcon,
  FilagoProvider,
  GlobalSearch,
  NotificationDrawer,
  PanelLayout,
  ProfilePage,
  QueryBuilderInput,
  ResourceFormPage,
  ResourceIndexPage,
  ResourceViewPage,
  SchemaRenderer,
  TableRenderer,
  TenantFormPage,
  WIRE_VERSION,
  WidgetGrid,
  applyInputMask,
  buildThemeVariables,
  createFilagoReactApp,
  matchesKeyBinding,
  parsePollIntervalMs,
  renderSafeMarkdown,
  resolveColumnSpanStyle,
  safeExtraAttributes,
  sanitizeHtml,
  translateUI,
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
      primary: 'indigo',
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
    sub_navigation_position: 'end',
    unread_notifications_count: 3,
    global_search_url: '/admin/acme/_search',
    reverb: {
      user_channel: 'filago.admin.tenant.org_42.user.usr_7',
      panel_channel: 'filago.admin.tenant.org_42.broadcast',
    },
  },
  auth: {
    user: { id: 'usr_7', name: 'Alex Rivera', avatar_url: null },
    tenant: { id: 'org_42', slug: 'acme', name: 'Acme Corp' },
    tenants: [
      { id: 'org_42', slug: 'acme', name: 'Acme Corp' },
      { id: 'org_99', slug: 'globex', name: 'Globex Inc' },
    ],
    tenant_profile_url: '/admin/acme/settings',
    tenant_billing_url: '/admin/acme/billing',
    tenant_registration_url: '/admin/tenants/new',
    tenant_menu: [{ label: 'Team Members', url: '/admin/acme/team', icon: 'heroicon-o-users' }],
    profile_url: '/admin/acme/profile',
    logout_url: '/admin/logout',
  },
  navigation: [
    {
      group: 'Commerce',
      icon: 'heroicon-o-shopping-bag',
      collapsible: true,
      items: [
        {
          label: 'Orders',
          url: '/admin/acme/orders',
          icon: 'heroicon-o-rectangle-stack',
          active: true,
          badge: { label: '14', color: 'primary' },
        },
        {
          label: 'Docs',
          url: 'https://docs.example.com',
          icon: 'heroicon-o-globe-alt',
          active: false,
          external: true,
          open_in_new_tab: true,
        },
      ],
    },
    {
      group: 'Archived',
      collapsible: true,
      collapsed: true,
      items: [{ label: 'Legacy Reports', url: '/admin/acme/legacy', active: false }],
    },
  ],
  sub_navigation: [
    { label: 'Overview', url: '/admin/acme/orders/1', icon: 'heroicon-o-eye', active: true },
    { label: 'Audit Log', url: '/admin/acme/orders/1/audit', icon: 'heroicon-o-clock', active: false },
  ],
  render_hooks: {
    'panels::topbar.end': [{ component: 'AcmeEnvBanner', props: { env: 'production' } }],
  },
  flash_notifications: [
    {
      id: 'flash_1',
      status: 'success',
      title: 'Order synced',
      body: 'Warehouse notified.',
      actions: [{ name: 'open', label: 'View order', url: '/admin/acme/orders/ord_104' }],
    },
  ],
};

const sampleTable: TablePayload = {
  table_id: 'orders_index',
  context_token: 'tok_1',
  persist_session: true,
  striped: true,
  select_all_across_pages: true,
  reorderable: { enabled: true, column: 'sort_order' },
  query: {},
  columns: [
    { key: 'number', kind: 'text', label: 'Order #', sortable: true, toggleable: false, visible: true, copyable: true },
    {
      key: 'status',
      kind: 'select_inline',
      label: 'Status',
      sortable: true,
      toggleable: true,
      visible: true,
      props: { options: [{ value: 'paid', label: 'Paid' }] },
    },
    { key: 'verified', kind: 'toggle_inline', label: 'Verified', sortable: false, toggleable: true, visible: true },
    { key: 'note', kind: 'text_input_inline', label: 'Note', sortable: false, toggleable: true, visible: true },
    { key: 'swatch', kind: 'color', label: 'Tag Color', sortable: false, toggleable: true, visible: true },
    { key: 'icon_flag', kind: 'icon', label: 'Flag', sortable: false, toggleable: true, visible: true },
    { key: 'avatars', kind: 'image', label: 'Avatars', sortable: false, toggleable: true, visible: true, props: { circular: true, stacked: true } },
    { key: 'secret_col', kind: 'text', label: 'Hidden By Default', sortable: false, toggleable: true, visible: false },
  ],
  bulk_actions: [{ name: 'export', label: 'Export', color: 'primary', opens_modal: true }],
  rows: [
    {
      key: 'ord_104',
      url: '/admin/acme/orders/ord_104',
      trashed: true,
      cells: {
        number: {
          value: 'INV-104',
          formatted: 'INV-104',
          description_above: 'Priority',
          description_below: 'Express shipping',
          tooltip: 'Order reference',
        },
        status: { value: 'paid', badge_color: 'success' },
        verified: { value: true },
        note: { value: 'Handle with care' },
        swatch: { value: '#10b981', formatted: '#10b981' },
        icon_flag: { value: true, icon: 'heroicon-o-check-circle', badge_color: 'success' },
        avatars: {
          value: ['https://cdn.test/a.png', 'https://cdn.test/b.png'],
          extra: { images: ['https://cdn.test/a.png', 'https://cdn.test/b.png'], remaining_count: 2 },
        },
      },
      actions: [
        { name: 'view', label: 'View', url: '/admin/acme/orders/ord_104', icon: 'heroicon-o-eye', opens_modal: false },
        {
          name: 'more',
          label: 'More',
          opens_modal: false,
          group: [
            { name: 'refund', label: 'Refund', color: 'danger', icon: 'heroicon-o-arrow-uturn-left', opens_modal: true },
          ],
        },
      ],
    },
  ],
  summaries: {
    number: [{ key: 'count', label: 'Count', formatted: '1' }],
  },
  pagination: { mode: 'offset', page: 1, per_page: 25, total: 50 },
};

describe('@filago/react runtime & Inertia page shells', () => {
  it('resolves all built-in Inertia pages and renders PanelLayout theme vars, icons, sub-nav, tenant/user menus, and toasts', () => {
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
    assert.ok(registry.resolvePage('Filago/Profile'));
    assert.ok(registry.resolvePage('Filago/TenantForm'));
    assert.ok(registry.resolvePage('Filago/CustomPage'));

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
              data: [
                {
                  label: 'MRR',
                  value: '£18,420',
                  icon: 'heroicon-o-chart-bar',
                  color: 'success',
                  description: '+12% vs last month',
                  description_icon: 'heroicon-o-sparkles',
                  description_color: 'success',
                  url: '/admin/acme/revenue',
                  chart: [10, 14, 13, 18, 22],
                },
              ],
            },
          ],
        }),
      ),
    );

    assert.match(html, /dir="rtl"/);
    assert.match(html, /--fg-primary-600:#4f46e5/);
    assert.match(html, /ENV:production/);
    assert.match(html, /£18,420/);
    assert.match(html, /fg-stat-sparkline/);
    assert.match(html, /Acme Ops/);
    // External link & collapsed nav group honored
    assert.match(html, /target="_blank"/);
    assert.doesNotMatch(html, /Legacy Reports/);
    // Sub-navigation at 'end' position
    assert.match(html, /data-position="end"/);
    assert.match(html, /Audit Log/);
    // Tenant switcher + menu + billing + registration
    assert.match(html, /Globex Inc/);
    assert.match(html, /Team Members/);
    assert.match(html, /Billing/);
    assert.match(html, /Register workspace/);
    // Auto-surfaced user menu Profile + Sign out
    assert.match(html, /Profile/);
    assert.match(html, /Sign out/);
    // Unread notification badge & global toast viewport
    assert.match(html, /3 unread/);
    assert.match(html, /fg-toast-viewport/);
    assert.match(html, /Order synced/);
    // Mobile menu hamburger button
    assert.match(html, /fg-mobile-menu-btn/);
  });

  it('renders GlobalSearch and NotificationDrawer with per-item Mark read and Mark all read', () => {
    const searchHtml = renderToStaticMarkup(
      React.createElement(GlobalSearch, {
        open: true,
        onSelect: () => {},
        onClose: () => {},
      }),
    );
    assert.match(searchHtml, /role="combobox"/);
    assert.match(searchHtml, /heroicon-o-magnifying-glass/);

    const drawerHtml = renderToStaticMarkup(
      React.createElement(NotificationDrawer, {
        open: true,
        notifications: [
          { id: 'n1', status: 'warning', title: 'Low stock', body: 'SKU-42 below threshold' },
          { id: 'n2', status: 'info', title: 'Already read', read_at: '2026-01-01T00:00:00Z' },
        ],
        onClose: () => {},
        onMarkRead: () => {},
        onMarkAllRead: () => {},
      }),
    );
    assert.match(drawerHtml, /Low stock/);
    assert.match(drawerHtml, /Mark read/);
    assert.match(drawerHtml, /Mark all read/);
    assert.match(drawerHtml, /data-unread="true"/);
    assert.match(drawerHtml, /data-unread="false"/);
  });

  it('renders all SchemaRenderer form fields, layouts, primes, QueryBuilderInput, and infolist entries', () => {
    const CustomBadgeEntry = ({ value }: { value: unknown }) =>
      React.createElement('div', { className: 'custom-entry-hit' }, `CUSTOM:${String(value)}`);

    const registry = createFilagoReactApp({
      entries: { CustomBadgeEntry },
    });

    const html = renderToStaticMarkup(
      React.createElement(
        FilagoProvider,
        { registry },
        React.createElement(SchemaRenderer, {
          state: {
            email: 'ops@acme.test',
            secret: 'hunter2',
            tags: ['vip', 'wholesale'],
            meta: { region: 'EU', tier: 'gold' },
            html_body: '<p>Hello <strong>world</strong></p>',
            md_body: '## Notes\n- Ready',
            code_body: 'const x = 1;\nconst y = 2;',
            active: true,
            volume: 65,
            accent: '#f59e0b',
            due_date: '2026-05-01',
            roles: ['admin'],
            channels: ['web', 'pos'],
            avatar: 'up_tok_123',
            lines: { row_1: { sku: 'SKU-1' } },
            blocks: { blk_1: { type: 'hero', data: { heading: 'Welcome' } } },
            qb: {
              combiner: 'and',
              children: [
                { key: 'total', operator: 'between', value: [100, 500] },
                {
                  combiner: 'or',
                  children: [{ key: 'status', operator: 'in', value: ['paid'] }],
                },
              ],
            },
            kv_info: { Plan: 'Enterprise' },
          },
          uploadPreviewBaseUrl: '/admin/_uploads/preview',
          nodes: [
            {
              id: 'sec_1',
              kind: 'section',
              label: 'Account Details',
              visible: true,
              collapsible: true,
              columns: { md: 2 },
              props: {
                aside: true,
                icon: 'heroicon-o-user',
                description: 'Primary account fields',
                header_actions: [{ name: 'sync', label: 'Sync' }],
                footer_actions: [{ name: 'verify', label: 'Verify' }],
              },
              children: [
                {
                  id: 'f_email',
                  kind: 'text_input',
                  path: 'email',
                  label: 'Email',
                  visible: true,
                  required: true,
                  column_span: { md: 1 },
                  props: {
                    prefix: '@',
                    suffix_icon: 'heroicon-o-check',
                    hint: 'Work email',
                    datalist: ['ops@acme.test'],
                  },
                },
                {
                  id: 'f_secret',
                  kind: 'text_input',
                  path: 'secret',
                  label: 'Password',
                  visible: true,
                  props: { input_type: 'password', revealable: true },
                },
                {
                  id: 'f_channels',
                  kind: 'select',
                  path: 'channels',
                  label: 'Channels',
                  visible: true,
                  props: {
                    multiple: true,
                    searchable: true,
                    options: [
                      { value: 'web', label: 'Web', icon: 'heroicon-o-globe-alt', color: 'info' },
                      { value: 'pos', label: 'POS', color: 'success' },
                    ],
                  },
                },
                {
                  id: 'f_rich',
                  kind: 'rich_editor',
                  path: 'html_body',
                  label: 'Description',
                  visible: true,
                  props: { merge_tags: ['customer_name'], custom_blocks: ['cta'] },
                },
                { id: 'f_md', kind: 'markdown_editor', path: 'md_body', label: 'Markdown', visible: true },
                { id: 'f_code', kind: 'code_editor', path: 'code_body', label: 'Snippet', visible: true, props: { language: 'typescript' } },
                { id: 'f_upload', kind: 'file_upload', path: 'avatar', label: 'Avatar', visible: true, props: { avatar: true, image_editor: true, max_size_kb: 2048 } },
                { id: 'f_tags', kind: 'tags_input', path: 'tags', label: 'Tags', visible: true, props: { suggestions: ['retail'] } },
                { id: 'f_kv', kind: 'key_value', path: 'meta', label: 'Metadata', visible: true, props: { key_label: 'Attr', value_label: 'Val' } },
                {
                  id: 'f_checks',
                  kind: 'checkbox_list',
                  path: 'roles',
                  label: 'Roles',
                  visible: true,
                  props: {
                    searchable: true,
                    bulk_toggleable: true,
                    columns: 2,
                    options: [
                      { value: 'admin', label: 'Admin', description: 'Full access' },
                      { value: 'editor', label: 'Editor', description: 'Content editing' },
                    ],
                  },
                },
                {
                  id: 'f_tbtns',
                  kind: 'toggle_buttons',
                  path: 'channels',
                  label: 'Modes',
                  visible: true,
                  props: {
                    multiple: true,
                    grouped: true,
                    options: [{ value: 'web', label: 'Web', icon: 'heroicon-o-globe-alt', color: 'primary' }],
                  },
                },
                { id: 'f_toggle', kind: 'toggle', path: 'active', label: 'Active', visible: true },
                { id: 'f_slider', kind: 'slider', path: 'volume', label: 'Volume', visible: true, props: { min: 0, max: 100 } },
                { id: 'f_color', kind: 'color_picker', path: 'accent', label: 'Accent', visible: true },
                { id: 'f_date', kind: 'date_picker', path: 'due_date', label: 'Due Date', visible: true, props: { min_date: '2026-01-01', timezone: 'UTC' } },
                {
                  id: 'f_qb',
                  kind: 'query_builder',
                  path: 'qb',
                  label: 'Segment Rules',
                  visible: true,
                  props: {
                    rules: [
                      { column: 'total', label: 'Total', kind: 'number', operators: ['eq', 'between', 'null'] },
                      {
                        column: 'status',
                        label: 'Status',
                        kind: 'select',
                        operators: ['eq', 'in'],
                        options: [{ value: 'paid', label: 'Paid' }],
                      },
                    ],
                  },
                },
                {
                  id: 'f_rep',
                  kind: 'repeater',
                  path: 'lines',
                  label: 'Line Items',
                  visible: true,
                  props: {
                    table_mode: true,
                    cloneable: true,
                    add_action_label: 'Add line',
                    template: [{ id: 'sku', kind: 'text_input', path: 'sku', label: 'SKU', visible: true }],
                  },
                },
                {
                  id: 'f_builder',
                  kind: 'builder',
                  path: 'blocks',
                  label: 'Page Blocks',
                  visible: true,
                  props: {
                    blocks: [{ type: 'hero', label: 'Hero Banner', icon: 'heroicon-o-sparkles' }],
                    block_templates: {
                      hero: [{ id: 'heading', kind: 'text_input', path: 'heading', label: 'Heading', visible: true }],
                    },
                  },
                },
              ],
            },
            {
              id: 'tabs_1',
              kind: 'tabs',
              visible: true,
              props: { active_tab: 1 },
              children: [
                { id: 't0', kind: 'tab', label: 'General', visible: true, props: { icon: 'heroicon-o-home' }, children: [] },
                {
                  id: 't1',
                  kind: 'tab',
                  label: 'Billing',
                  visible: true,
                  props: { badge: '2', badge_color: 'warning' },
                  children: [
                    { id: 'p_callout', kind: 'callout', label: 'Notice', visible: true, props: { color: 'warning', icon: 'heroicon-o-exclamation-triangle', description: 'Check invoice' } },
                    { id: 'p_icon', kind: 'icon_prime', visible: true, props: { icon: 'heroicon-o-shield-check', color: 'success' } },
                  ],
                },
              ],
            },
            {
              id: 'wiz_1',
              kind: 'wizard',
              visible: true,
              props: { skippable: true, start_on_step: 1 },
              children: [
                { id: 's0', kind: 'wizard_step', label: 'Step One', visible: true, children: [] },
                { id: 's1', kind: 'wizard_step', label: 'Step Two', visible: true, children: [] },
              ],
            },
            // Infolist entries
            {
              id: 'e_text',
              kind: 'text_entry',
              path: 'email',
              label: 'Email Entry',
              visible: true,
              props: { formatted: 'ops@acme.test', badge: true, color: 'info', copyable: true, url: 'mailto:ops@acme.test', open_in_new_tab: true },
            },
            { id: 'e_icon', kind: 'icon_entry', path: 'active', label: 'Icon Entry', visible: true, props: { icon: 'heroicon-o-check-circle', color: 'success' } },
            { id: 'e_img', kind: 'image_entry', path: 'avatar', label: 'Images', visible: true, props: { value: ['https://cdn.test/1.png', 'https://cdn.test/2.png'], stacked: true, circular: true, limit_images: 1 } },
            { id: 'e_color', kind: 'color_entry', path: 'accent', label: 'Brand Color', visible: true, props: { formatted: '#f59e0b', copyable: true } },
            { id: 'e_code', kind: 'code_entry', path: 'code_body', label: 'Code Entry', visible: true, props: { formatted: 'const x = 1;', language: 'ts' } },
            { id: 'e_kv', kind: 'key_value_entry', path: 'kv_info', label: 'Attributes', visible: true, props: { value: { Plan: 'Enterprise' } } },
            {
              id: 'e_rep',
              kind: 'repeatable_entry',
              path: 'lines',
              label: 'Rep Entry',
              visible: true,
              children: [
                {
                  id: 'e_rep_item_0',
                  kind: 'repeatable_entry_item',
                  visible: true,
                  children: [{ id: 'e_rep_sku', kind: 'text_entry', label: 'SKU', visible: true, props: { formatted: 'SKU-1' } }],
                },
              ],
            },
            { id: 'e_custom', kind: 'custom_entry', path: 'email', label: 'Custom', visible: true, props: { component: 'CustomBadgeEntry' } },
          ],
        }),
      ),
    );

    assert.match(html, /fg-section-aside/);
    assert.match(html, /Show password/);
    assert.match(html, /fg-select-chip/);
    assert.match(html, /fg-rich-editor/);
    assert.match(html, /\{\{customer_name\}\}/);
    assert.match(html, /fg-markdown-editor/);
    assert.match(html, /fg-code-gutter/);
    assert.match(html, /fg-upload-dropzone/);
    assert.match(html, /\/admin\/_uploads\/preview\/up_tok_123/);
    assert.match(html, /Add line/);
    assert.match(html, /Hero Banner/);
    assert.match(html, /fg-tags-input/);
    assert.match(html, /fg-kv-table/);
    assert.match(html, /Select all/);
    assert.match(html, /role="switch"/);
    assert.match(html, /Timezone: UTC/);
    assert.match(html, /fg-qb-group/);
    assert.match(html, /fg-wizard-steps/);
    assert.match(html, /Check invoice/);
    assert.match(html, /Enterprise/);
    assert.match(html, /\+1/);
    assert.match(html, /CUSTOM:ops@acme\.test/);
  });

  it('renders TableRenderer columns, CardGrid, ActionGroup, reorder handles, striped/trashed rows, empty state, and filters', () => {
    const idxHtml = renderToStaticMarkup(
      React.createElement(ResourceIndexPage, {
        filago: sampleShared,
        title: 'Orders',
        can_create: true,
        create_url: '/admin/acme/orders/create',
        table: {
          ...sampleTable,
          filters_schema: {
            layout: 'above_content',
            nodes: [{ id: 'f_s', kind: 'toggle', path: 'vip', label: 'VIP Only', visible: true }],
          },
          defer_filters: true,
        },
      }),
    );

    assert.match(idxHtml, /INV-104/);
    assert.match(idxHtml, /Priority/);
    assert.match(idxHtml, /Express shipping/);
    assert.match(idxHtml, /New Order/);
    assert.match(idxHtml, /data-striped="true"/);
    assert.match(idxHtml, /data-trashed="true"/);
    assert.match(idxHtml, /Trashed/);
    assert.match(idxHtml, /Move row ord_104 up/);
    assert.match(idxHtml, /#10b981/);
    assert.match(idxHtml, /\+2/);
    assert.match(idxHtml, /Refund/);
    assert.match(idxHtml, /Apply filters/);
    // Hidden by default column omitted from table headers
    assert.doesNotMatch(idxHtml, /<th>Hidden By Default<\/th>/);

    // CardGrid + custom EmptyState + Split/Stack/Panel columns
    const cardHtml = renderToStaticMarkup(
      React.createElement(TableRenderer, {
        table: {
          ...sampleTable,
          card_grid: { default: 1, md: 2, lg: 3 },
          columns: [
            {
              key: 'split_1',
              kind: 'split',
              label: '',
              sortable: false,
              toggleable: false,
              visible: true,
              children: [
                { key: 'number', kind: 'text', label: 'Order #', sortable: false, toggleable: false, visible: true },
                {
                  key: 'panel_1',
                  kind: 'panel',
                  label: 'More Details',
                  sortable: false,
                  toggleable: false,
                  visible: true,
                  props: { collapsible: true, collapsed: false },
                  children: [
                    { key: 'note', kind: 'text', label: 'Note', sortable: false, toggleable: false, visible: true },
                  ],
                },
              ],
            },
          ],
        },
      }),
    );
    assert.match(cardHtml, /fg-card-grid/);
    assert.match(cardHtml, /fg-col-split/);
    assert.match(cardHtml, /fg-col-panel/);
    assert.match(cardHtml, /Handle with care/);

    const emptyHtml = renderToStaticMarkup(
      React.createElement(TableRenderer, {
        table: {
          ...sampleTable,
          rows: [],
          empty_state: {
            heading: 'No orders yet',
            description: 'Create your first order to get started.',
            icon: 'heroicon-o-shopping-bag',
            actions: [{ name: 'create', label: 'Create Order', color: 'primary', opens_modal: true }],
          },
        },
      }),
    );
    assert.match(emptyHtml, /No orders yet/);
    assert.match(emptyHtml, /Create Order/);
  });

  it('renders all 5 pure-SVG WidgetGrid chart types and deferred widget skeletons', () => {
    const html = renderToStaticMarkup(
      React.createElement(WidgetGrid, {
        widgets: [
          {
            id: 'c_line',
            kind: 'chart',
            heading: 'Line Chart',
            column_span: { default: 6 },
            sort: 1,
            data: { type: 'line', labels: ['Jan', 'Feb'], datasets: [{ label: 'Sales', data: [10, 25], color: 'primary' }] },
          },
          {
            id: 'c_area',
            kind: 'chart',
            heading: 'Area Chart',
            column_span: { default: 6 },
            sort: 2,
            data: { type: 'area', labels: ['Jan', 'Feb'], datasets: [{ label: 'Traffic', data: [5, 15], color: 'info' }] },
          },
          {
            id: 'c_bar',
            kind: 'chart',
            heading: 'Bar Chart',
            column_span: { default: 6 },
            sort: 3,
            data: {
              type: 'bar',
              labels: ['Q1', 'Q2'],
              datasets: [
                { label: '2025', data: [100, 120] },
                { label: '2026', data: [140, 180] },
              ],
            },
          },
          {
            id: 'c_pie',
            kind: 'chart',
            heading: 'Pie Chart',
            column_span: { default: 6 },
            sort: 4,
            data: { type: 'pie', labels: ['Direct', 'Referral'], datasets: [{ label: 'Share', data: [60, 40] }] },
          },
          {
            id: 'c_doughnut',
            kind: 'chart',
            heading: 'Doughnut Chart',
            column_span: { default: 6 },
            sort: 5,
            data: { type: 'doughnut', labels: ['Paid', 'Open'], datasets: [{ label: 'Status', data: [80, 20] }] },
          },
          {
            id: 'w_deferred',
            kind: 'stats_overview',
            heading: 'Loading Metrics',
            column_span: { default: 12 },
            sort: 6,
            defer: true,
          },
        ],
      }),
    );

    assert.match(html, /data-chart-type="line"/);
    assert.match(html, /data-chart-type="area"/);
    assert.match(html, /data-chart-type="bar"/);
    assert.match(html, /data-chart-type="pie"/);
    assert.match(html, /data-chart-type="doughnut"/);
    assert.match(html, /<polyline/);
    assert.match(html, /<polygon/);
    assert.match(html, /<rect/);
    assert.match(html, /<path/);
    assert.match(html, /<title>Sales \(Jan\): 10<\/title>/);
    assert.match(html, /aria-busy="true"/);
    assert.match(html, /fg-widget-skeleton/);
  });

  it('renders ResourceFormPage, ResourceViewPage, ActionModalStack (sticky + icon + extra actions), AuthPage (all 5 modes), ProfilePage, TenantFormPage, and CustomPage', () => {
    const formHtml = renderToStaticMarkup(
      React.createElement(ResourceFormPage, {
        filago: sampleShared,
        title: 'Create Order',
        operation: 'create',
        submit_url: '/admin/acme/orders',
        schema: {
          context_token: 'tok_form',
          revision: 1,
          state: { number: 'INV-200' },
          nodes: [{ id: 'f_num', kind: 'text_input', path: 'number', label: 'Order #', visible: true }],
        },
        relation_managers: [
          { key: 'items', title: 'Line Items', relationship_type: 'has_many', table: sampleTable },
        ],
      }),
    );
    assert.match(formHtml, /Create &amp; create another/);
    assert.match(formHtml, /Cancel/);
    assert.match(formHtml, /Line Items/);

    const viewHtml = renderToStaticMarkup(
      React.createElement(ResourceViewPage, {
        filago: sampleShared,
        title: 'Order #104',
        can_edit: true,
        can_delete: true,
        edit_url: '/admin/acme/orders/ord_104/edit',
        delete_url: '/admin/acme/orders/ord_104',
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
    assert.match(viewHtml, /INV-104/);

    const modalHtml = renderToStaticMarkup(
      React.createElement(ActionModalStack, {
        layers: [
          {
            frame: { action: 'refund', record_key: 'ord_104' },
            operation: 'refund',
            actionToken: 'act_tok',
            modal: {
              heading: 'Confirm Refund',
              description: 'This action cannot be undone.',
              icon: 'heroicon-o-exclamation-triangle',
              icon_color: 'danger',
              width: 'md',
              slide_over: true,
              sticky_header: true,
              sticky_footer: true,
              submit_label: 'Refund',
              cancel_label: 'Cancel',
              close_by_click: false,
              a11y_role: 'alertdialog',
              extra_footer_actions: [{ name: 'preview', label: 'Preview PDF', opens_modal: false, url: '/pdf' }],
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
    assert.match(modalHtml, /data-sticky-header="true"/);
    assert.match(modalHtml, /data-sticky-footer="true"/);
    assert.match(modalHtml, /heroicon-o-exclamation-triangle/);
    assert.match(modalHtml, /Preview PDF/);
    assert.match(modalHtml, /Confirm Refund/);

    // All 5 AuthPage modes
    for (const [mode, expected] of [
      ['login', /Sign in/],
      ['register', /Confirm Password/],
      ['password_reset', /Reset password/],
      ['verify_email', /Resend verification email/],
      ['mfa', /Two-Factor Verification/],
    ] as const) {
      const authHtml = renderToStaticMarkup(
        React.createElement(AuthPage, {
          mode,
          brand_name: 'Acme Ops',
          csrf_token: 'csrf_123',
          status: 'Check your inbox',
          errors: { email: ['Invalid email'] },
        }),
      );
      assert.match(authHtml, expected);
      assert.match(authHtml, /csrf_123/);
      assert.match(authHtml, /Check your inbox/);
    }

    const profileHtml = renderToStaticMarkup(
      React.createElement(ProfilePage, {
        filago: sampleShared,
        user: { name: 'Alex Rivera', email: 'alex@acme.test' },
        mfa_enabled: true,
        mfa_secret: 'JBSWY3DPEHPK3PXP',
        recovery_codes: ['AAAA-1111', 'BBBB-2222'],
      }),
    );
    assert.match(profileHtml, /Profile Information/);
    assert.match(profileHtml, /Update Password/);
    assert.match(profileHtml, /JBSWY3DPEHPK3PXP/);
    assert.match(profileHtml, /AAAA-1111/);

    const tenantHtml = renderToStaticMarkup(
      React.createElement(TenantFormPage, {
        filago: sampleShared,
        mode: 'register',
        submit_url: '/admin/tenants',
      }),
    );
    assert.match(tenantHtml, /Register Workspace/);
    assert.match(tenantHtml, /Create workspace/);

    const customHtml = renderToStaticMarkup(
      React.createElement(CustomPage, {
        filago: sampleShared,
        title: 'Settings',
        header_actions: [{ name: 'clear_cache', label: 'Clear Cache', opens_modal: true }],
        schema: {
          context_token: 'tok_c',
          revision: 1,
          state: { site: 'Acme' },
          nodes: [{ id: 'f_site', kind: 'text_input', path: 'site', label: 'Site', visible: true }],
        },
      }),
    );
    assert.match(customHtml, /Clear Cache/);
    assert.match(customHtml, /value="Acme"/);
  });

  it('validates helper utilities, QueryBuilderInput standalone, FilagoIcon, and key binding matcher', () => {
    const vars = buildThemeVariables(sampleShared.panel.colors) as Record<string, string>;
    assert.equal(vars['--fg-primary-600'], '#4f46e5');
    assert.equal(vars['--fg-success-500'], '#10b981');

    assert.equal(parsePollIntervalMs('10s'), 10_000);
    assert.equal(parsePollIntervalMs('2m'), 120_000);
    assert.equal(parsePollIntervalMs('500ms'), 1_000);
    assert.equal(parsePollIntervalMs(''), null);

    assert.equal(applyInputMask('1234567890', '(999) 999-9999'), '(123) 456-7890');

    const safeHtml = renderSafeMarkdown('**Bold** <script>alert(1)</script> [ok](https://ok.test) [bad](javascript:alert(1))');
    assert.match(safeHtml, /<strong>Bold<\/strong>/);
    assert.doesNotMatch(safeHtml, /<script>/);
    assert.match(safeHtml, /href="https:\/\/ok\.test"/);
    assert.doesNotMatch(safeHtml, /javascript:/);

    const spanStyle = resolveColumnSpanStyle({ default: 12, md: 6 }, 12);
    assert.equal(spanStyle.gridColumn, 'span 6 / span 6');

    const iconHtml = renderToStaticMarkup(React.createElement(FilagoIcon, { name: 'heroicon-o-home' }));
    assert.match(iconHtml, /data-icon="heroicon-o-home"/);

    const qbHtml = renderToStaticMarkup(
      React.createElement(QueryBuilderInput, {
        rules: [{ column: 'name', label: 'Name', kind: 'text', operators: ['eq', 'contains', 'null'] }],
        value: { combiner: 'or', children: [{ key: 'name', operator: 'contains', value: 'Acme' }] },
        onChange: () => {},
      }),
    );
    assert.match(qbHtml, /fg-qb-group/);
    assert.match(qbHtml, /value="Acme"/);

    assert.equal(
      matchesKeyBinding(
        { key: 's', metaKey: true, ctrlKey: false, shiftKey: false, altKey: false } as KeyboardEvent,
        'mod+s',
      ),
      true,
    );
    assert.equal(
      matchesKeyBinding(
        { key: 'k', metaKey: false, ctrlKey: false, shiftKey: false, altKey: false } as KeyboardEvent,
        'mod+k',
      ),
      false,
    );
  });

  it('sanitizes untrusted HTML, filters unsafe extra attributes, masks money values, and translates UI strings', () => {
    const clean = sanitizeHtml(
      '<p>Hello <strong>world</strong></p><script>alert(1)</script><img src="x" onerror="evil()"><a href="javascript:alert(1)">Bad</a><a href="https://example.com" onclick="bad()">Good</a>',
    );
    assert.match(clean, /<p>Hello <strong>world<\/strong><\/p>/);
    assert.doesNotMatch(clean, /<script/i);
    assert.doesNotMatch(clean, /onerror/i);
    assert.doesNotMatch(clean, /onclick/i);
    assert.doesNotMatch(clean, /javascript:/i);
    assert.match(clean, /href="https:\/\/example\.com"/);

    const extra = safeExtraAttributes({
      class: 'custom-field-class',
      'data-testid': 'amount-input',
      'aria-describedby': 'amount-help',
      autoComplete: 'off',
      onclick: 'alert(1)',
      dangerouslySetInnerHTML: { __html: '<script>' },
      href: 'javascript:evil()',
    });
    assert.equal(extra.className, 'custom-field-class');
    assert.equal(extra.attrs['data-testid'], 'amount-input');
    assert.equal(extra.attrs['aria-describedby'], 'amount-help');
    assert.equal(extra.attrs.autoComplete, 'off');
    assert.equal('onclick' in extra.attrs, false);
    assert.equal('dangerouslySetInnerHTML' in extra.attrs, false);
    assert.equal('href' in extra.attrs, false);

    assert.equal(applyInputMask('12345.678', 'money', 2), '12,345.67');
    assert.equal(applyInputMask('9876543', 'money', 0), '9,876,543');

    assert.equal(
      translateUI({ 'table.search': 'Buscar registros' }, 'table.search', 'Search…'),
      'Buscar registros',
    );
    assert.equal(translateUI(undefined, 'table.search', 'Search…'), 'Search…');
  });

  it('renders FusedGroup, custom DateCalendarField, TableSelect, ModalTableSelect, CustomField, ARIA tabs, and sanitized HTML infolist entries', () => {
    const SignaturePad = ({ value }: { value: unknown }) =>
      React.createElement('div', { className: 'sig-pad' }, `SIG:${String(value ?? '')}`);

    const registry = createFilagoReactApp({
      fields: { SignaturePad },
    });

    const html = renderToStaticMarkup(
      React.createElement(
        FilagoProvider,
        { registry },
        React.createElement(SchemaRenderer, {
          state: {
            price: '1234.50',
            currency: 'GBP',
            due_date: '2026-06-15',
            customer_id: 'c1',
            reviewer_id: 'r2',
            signature: 'signed-ok',
            raw_html: '<p>Safe <em>markup</em></p><script>boom()</script>',
          },
          nodes: [
            {
              id: 'fg_price',
              kind: 'fused_group',
              visible: true,
              children: [
                {
                  id: 'f_price',
                  kind: 'text_input',
                  path: 'price',
                  label: 'Amount',
                  visible: true,
                  props: { mask: 'money', money_decimals: 2, extra_attributes: { 'data-qa': 'price-field', onclick: 'bad()' } },
                },
                {
                  id: 'f_currency',
                  kind: 'text_input',
                  path: 'currency',
                  label: 'Currency',
                  visible: true,
                },
              ],
            },
            {
              id: 'f_cal',
              kind: 'date_picker',
              path: 'due_date',
              label: 'Scheduled Date',
              visible: true,
              props: { native: false, disabled_dates: ['2026-06-16'] },
            },
            {
              id: 'f_ts',
              kind: 'table_select',
              path: 'customer_id',
              label: 'Customer',
              visible: true,
              props: {
                options: [
                  { value: 'c1', label: 'Northwind', description: 'Gold' },
                  { value: 'c2', label: 'Globex', description: 'Silver' },
                ],
              },
            },
            {
              id: 'f_mts',
              kind: 'modal_table_select',
              path: 'reviewer_id',
              label: 'Reviewer',
              visible: true,
              props: {
                options: [{ value: 'r2', label: 'Priya Shah', description: 'Lead Reviewer' }],
              },
            },
            {
              id: 'f_sig',
              kind: 'custom_field',
              path: 'signature',
              label: 'Signature',
              visible: true,
              props: { component: 'SignaturePad' },
            },
            {
              id: 'tabs_aria',
              kind: 'tabs',
              visible: true,
              children: [
                { id: 'ta0', kind: 'tab', label: 'Overview', visible: true, children: [] },
                { id: 'ta1', kind: 'tab', label: 'Security', visible: true, children: [] },
              ],
            },
            {
              id: 'e_html',
              kind: 'text_entry',
              path: 'raw_html',
              label: 'Formatted Notes',
              visible: true,
              props: { html: true, formatted: '<p>Safe <em>markup</em></p><script>boom()</script>' },
            },
          ],
        }),
      ),
    );

    assert.match(html, /fg-fused-group/);
    assert.match(html, /data-qa="price-field"/);
    assert.doesNotMatch(html, /onclick=/);
    assert.match(html, /fg-datepicker-trigger/);
    assert.match(html, /fg-table-select/);
    assert.match(html, /Northwind/);
    assert.match(html, /fg-modal-table-select/);
    assert.match(html, /Priya Shah/);
    assert.match(html, /SIG:signed-ok/);
    assert.match(html, /aria-controls="tabs_aria_panel_0"/);
    assert.match(html, /aria-labelledby="tabs_aria_tab_0"/);
    assert.match(html, /<em>markup<\/em>/);
    assert.doesNotMatch(html, /<script>boom/);
  });

  it('renders TableRenderer aria-sort, row classes, reorderable columns, numbered offset pagination, and sanitized HTML cells', () => {
    const html = renderToStaticMarkup(
      React.createElement(TableRenderer, {
        translations: { 'table.search': 'Filter orders…' },
        table: {
          ...sampleTable,
          reorderable_columns: true,
          query: { sort: { column: 'number', direction: 'asc' } },
          columns: [
            { key: 'number', kind: 'text', label: 'Order #', sortable: true, toggleable: false, visible: true },
            { key: 'bio', kind: 'text', label: 'Notes', sortable: false, toggleable: true, visible: true, props: { html: true } },
          ],
          rows: [
            {
              key: 'ord_500',
              classes: 'order-priority-row',
              cells: {
                number: { value: 'INV-500', formatted: 'INV-500' },
                bio: { value: '<b>VIP</b><script>xss()</script>', formatted: '<b>VIP</b><script>xss()</script>' },
              },
              actions: [],
            },
          ],
          pagination: { mode: 'offset', page: 3, per_page: 10, total: 100 },
        },
      }),
    );

    assert.match(html, /aria-sort="ascending"/);
    assert.match(html, /order-priority-row/);
    assert.match(html, /<b>VIP<\/b>/);
    assert.doesNotMatch(html, /<script>xss/);
    assert.match(html, /fg-pagination/);
    assert.match(html, /aria-current="page"/);
    assert.match(html, /Move Order # left/);
    assert.match(html, /Filter orders…/);
  });

  it('renders PanelLayout branding/layout toggles, ActionModalStack submit_color, AuthPage MFA enrolment/email OTP, and ProfilePage QR SVG & disable password', () => {
    const layoutHtml = renderToStaticMarkup(
      <PanelLayout
        filago={{
          ...sampleShared,
          panel: {
            ...sampleShared.panel,
            brand_logo: '/logo-light.svg',
            dark_mode_brand_logo: '/logo-dark.svg',
            brand_logo_height: '2.25rem',
            font: 'Plus Jakarta Sans',
            max_content_width: '96rem',
            dark_mode: 'dark',
            layout: {
              top_navigation: false,
              sidebar_collapsible: true,
              spa_prefetch: true,
              topbar: false,
              navigation: false,
            },
          },
          render_hooks: {
            'panels::footer': [{ component: 'CustomFooter' }],
          },
        }}
        title="Clean Canvas"
      >
        <p>Body content</p>
      </PanelLayout>,
    );
    assert.match(layoutHtml, /--fg-max-content-width:96rem/);
    assert.match(layoutHtml, /Plus Jakarta Sans/);
    assert.doesNotMatch(layoutHtml, /class="fg-topbar"/);
    assert.doesNotMatch(layoutHtml, /class="fg-sidebar"/);

    const modalHtml = renderToStaticMarkup(
      React.createElement(ActionModalStack, {
        layers: [
          {
            frame: { action: 'delete', record_key: '1' },
            operation: 'delete',
            actionToken: 'tok_del',
            modal: {
              heading: 'Delete Record',
              width: 'sm',
              slide_over: false,
              submit_label: 'Confirm Delete',
              submit_color: 'danger',
              cancel_label: 'Cancel',
              close_by_click: false,
              close_by_escape: false,
              a11y_role: 'alertdialog',
            },
            errors: {},
          },
        ],
        onCloseTop: () => {},
        onSubmitTop: () => {},
      }),
    );
    assert.match(modalHtml, /data-color="danger"[^>]*>Confirm Delete<\/button>/);

    const mfaEnrolHtml = renderToStaticMarkup(
      React.createElement(AuthPage, {
        mode: 'mfa',
        brand_name: 'Acme Ops',
        mfa_enrollment_required: true,
        mfa_methods: ['totp', 'email_otp'],
        mfa_setup_url: '/admin/mfa/setup',
        mfa_enable_url: '/admin/mfa/enable',
        mfa_email_otp_url: '/admin/mfa/email-otp/send',
      }),
    );
    assert.match(mfaEnrolHtml, /Set Up Two-Factor Authentication/);
    assert.match(mfaEnrolHtml, /Set up authenticator app/);

    const mfaEmailHtml = renderToStaticMarkup(
      React.createElement(AuthPage, {
        mode: 'mfa',
        brand_name: 'Acme Ops',
        mfa_methods: ['totp', 'email_otp'],
        mfa_email_otp_url: '/admin/mfa/email-otp/send',
      }),
    );
    assert.match(mfaEmailHtml, /Send code via email/);

    const profileSetupHtml = renderToStaticMarkup(
      React.createElement(ProfilePage, {
        filago: sampleShared,
        user: { name: 'Alex Rivera', email: 'alex@acme.test' },
        mfa_enabled: false,
        mfa_secret: 'JBSWY3DPEHPK3PXP',
        mfa_qr_svg: '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 21 21"><rect width="21" height="21"/></svg>',
      }),
    );
    assert.match(profileSetupHtml, /fg-qr-code/);
    assert.match(profileSetupHtml, /data:image\/svg\+xml;utf8,/);

    const profileEnabledHtml = renderToStaticMarkup(
      React.createElement(ProfilePage, {
        filago: sampleShared,
        user: { name: 'Alex Rivera', email: 'alex@acme.test' },
        mfa_enabled: true,
        mfa_confirmed: true,
      }),
    );
    assert.match(profileEnabledHtml, /id="fg-mfa-disable-pw"/);
    assert.match(profileEnabledHtml, /Confirm your password/);
  });
});
