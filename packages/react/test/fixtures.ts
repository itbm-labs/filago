import { WIRE_VERSION, type SchemaNode, type SharedProps, type TablePayload } from '../src/index.js';

/** Minimal shared Inertia props for page-level DOM tests. */
export function sharedProps(overrides: Partial<SharedProps> = {}): SharedProps {
  return {
    wire_version: WIRE_VERSION,
    panel: {
      id: 'admin',
      path: '/admin',
      brand_name: 'Acme Ops',
      locale: 'en',
      dir: 'ltr',
      dark_mode: 'system',
      colors: { primary: 'indigo' },
      layout: { top_navigation: false, sidebar_collapsible: true, spa_prefetch: false },
      sub_navigation_position: 'start',
      unread_notifications_count: 0,
      reverb: { user_channel: '', panel_channel: '' },
    },
    auth: {
      user: { id: 'usr_7', name: 'Alex Rivera', avatar_url: null },
      profile_url: '/admin/acme/profile',
      logout_url: '/admin/logout',
    },
    navigation: [],
    sub_navigation: [],
    render_hooks: {},
    flash_notifications: [],
    ...overrides,
  } as SharedProps;
}

export function ordersTable(overrides: Partial<TablePayload> = {}): TablePayload {
  return {
    table_id: 'orders_index',
    context_token: 'tok_orders',
    query: {},
    columns: [{ key: 'number', kind: 'text', label: 'Order #', sortable: true, toggleable: false, visible: true }],
    rows: [
      {
        key: 'ord_1',
        cells: { number: { value: 'INV-1', formatted: 'INV-1' } },
        actions: [],
      },
    ],
    pagination: { mode: 'offset', page: 1, per_page: 25, total: 1 },
    reorderable: { enabled: false },
    ...overrides,
  } as TablePayload;
}

/** A schema node with the required wire fields. */
export function schemaNode(overrides: Partial<SchemaNode> & Pick<SchemaNode, 'id' | 'kind'>): SchemaNode {
  return { visible: true, disabled: false, required: false, dehydrated: true, ...overrides } as SchemaNode;
}
