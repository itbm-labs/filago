import React, { createContext, useContext } from 'react';
import {
  createDefaultRouter,
  type CellValue,
  type FilagoRouter,
  type RenderHookEntry,
  type SchemaNode,
  type TableColumn,
  type WidgetPayload,
} from '@filago/core';

export interface CustomFieldProps {
  node: SchemaNode;
  value: unknown;
  onChange: (value: unknown) => void;
  onBlur?: () => void;
  errors?: string[];
}

export interface CustomColumnProps {
  column: TableColumn;
  cell: CellValue;
  recordKey: string;
}

export interface CustomWidgetProps {
  widget: WidgetPayload;
}

export type FilagoFieldComponent = React.ComponentType<CustomFieldProps>;
export type FilagoColumnComponent = React.ComponentType<CustomColumnProps>;
export type FilagoWidgetComponent = React.ComponentType<CustomWidgetProps>;
export type FilagoPageComponent = React.ComponentType<Record<string, unknown>>;
export type FilagoHookComponent = React.ComponentType<Record<string, unknown>>;
export type FilagoIconComponent = React.ComponentType<{ className?: string }>;

export interface FilagoRegistryConfig {
  fields?: Record<string, FilagoFieldComponent>;
  entries?: Record<string, FilagoFieldComponent>;
  columns?: Record<string, FilagoColumnComponent>;
  widgets?: Record<string, FilagoWidgetComponent>;
  pages?: Record<string, FilagoPageComponent>;
  hooks?: Record<string, FilagoHookComponent>;
  icons?: Record<string, FilagoIconComponent>;
  router?: Partial<FilagoRouter>;
}

export interface FilagoAppRegistry {
  fields: Record<string, FilagoFieldComponent>;
  entries: Record<string, FilagoFieldComponent>;
  columns: Record<string, FilagoColumnComponent>;
  widgets: Record<string, FilagoWidgetComponent>;
  pages: Record<string, FilagoPageComponent>;
  hooks: Record<string, FilagoHookComponent>;
  icons: Record<string, FilagoIconComponent>;
  router: FilagoRouter;
  resolvePage: (name: string) => FilagoPageComponent | undefined;
}

const defaultRegistry: FilagoAppRegistry = {
  fields: {},
  entries: {},
  columns: {},
  widgets: {},
  pages: {},
  hooks: {},
  icons: {},
  router: createDefaultRouter(),
  resolvePage: () => undefined,
};

const RegistryContext = createContext<FilagoAppRegistry>(defaultRegistry);

/**
 * Registers custom fields, entries, columns, widgets, pages, icons, router,
 * and render hooks without forking @filago/react.
 *
 * @example
 * const filago = createFilagoApp({
 *   fields: { SignaturePad },
 *   entries: { MapEntry },
 *   columns: { SparklineColumn },
 *   widgets: { LiveMapWidget },
 *   pages: { CustomAnalyticsPage },
 *   icons: { 'brand-logo': BrandLogoIcon },
 *   hooks: { 'panels::topbar.end': EnvironmentBadge },
 *   router,
 * });
 */
export function createFilagoApp(
  config: FilagoRegistryConfig = {},
  builtInPages: Record<string, FilagoPageComponent> = {},
): FilagoAppRegistry {
  const mergedPages: Record<string, FilagoPageComponent> = {
    ...builtInPages,
    ...(config.pages ?? {}),
  };
  return {
    fields: { ...(config.fields ?? {}) },
    entries: { ...(config.entries ?? {}) },
    columns: { ...(config.columns ?? {}) },
    widgets: { ...(config.widgets ?? {}) },
    pages: mergedPages,
    hooks: { ...(config.hooks ?? {}) },
    icons: { ...(config.icons ?? {}) },
    router: createDefaultRouter(config.router),
    resolvePage(name: string) {
      return mergedPages[name];
    },
  };
}

export function FilagoProvider({
  registry,
  children,
}: {
  registry: FilagoAppRegistry;
  children?: React.ReactNode;
}) {
  return <RegistryContext.Provider value={registry}>{children}</RegistryContext.Provider>;
}

export function useFilagoRegistry(): FilagoAppRegistry {
  return useContext(RegistryContext);
}

/**
 * Returns the active SPA FilagoRouter configured on the registry (falling back
 * to `createDefaultRouter` when no Inertia v3 router was injected).
 */
export function useFilagoRouter(): FilagoRouter {
  const registry = useFilagoRegistry();
  return registry.router ?? createDefaultRouter();
}

/**
 * Renders server-injected RenderHookEntry components and client-registered hook components for a named slot.
 */
export function RenderHookSlot({
  slot,
  entries,
}: {
  slot: string;
  entries?: RenderHookEntry[];
}) {
  const registry = useFilagoRegistry();
  const SlotHook = registry.hooks[slot];

  return (
    <>
      {entries?.map((entry, idx) => {
        const Comp = registry.hooks[entry.component];
        if (!Comp) return null;
        return <Comp key={`${slot}-${entry.component}-${idx}`} {...(entry.props ?? {})} />;
      })}
      {SlotHook ? <SlotHook /> : null}
    </>
  );
}
