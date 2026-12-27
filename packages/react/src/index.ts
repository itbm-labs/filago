export * from '@filago/core';
export * from './registry.js';
export * from './components/Icon.js';
export * from './i18n.js';
export * from './utils/helpers.js';
export * from './utils/grid.js';
export * from './utils/dates.js';
export * from './utils/theme.js';
export * from './utils/a11y.js';
export * from './utils/keyBindings.js';
export * from './utils/sanitize.js';
export * from './shell/PanelLayout.js';
export * from './shell/GlobalSearch.js';
export * from './shell/NotificationDrawer.js';
export * from './schema/context.js';
export { FieldFrame } from './schema/fields/FieldFrame.js';
export * from './schema/SchemaRenderer.js';
export * from './table/QueryBuilderInput.js';
export * from './table/TableRenderer.js';
export * from './action/ActionModalStack.js';
export * from './widget/WidgetGrid.js';
export * from './pages/Pages.js';

import { createFilagoApp as createBaseApp, type FilagoRegistryConfig } from './registry.js';
import { filagoPages } from './pages/Pages.js';

/**
 * Creates a Filago React app registry pre-loaded with all built-in Inertia v3 page shells
 * (`Filago/Dashboard`, `Filago/ResourceIndex`, `Filago/ResourceForm`, `Filago/ResourceView`,
 * `Filago/Auth`, `Filago/Profile`, `Filago/TenantForm`, `Filago/CustomPage`) merged with
 * your custom extensions.
 */
export function createFilagoReactApp(config: FilagoRegistryConfig = {}) {
  return createBaseApp(config, filagoPages);
}
