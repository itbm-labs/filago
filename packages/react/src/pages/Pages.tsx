import React, { useState } from 'react';
import type {
  SchemaPayload,
  SharedProps,
  TablePayload,
  WidgetPayload,
} from '@filago/core';
import { PanelLayout } from '../shell/PanelLayout.js';
import { SchemaRenderer } from '../schema/SchemaRenderer.js';
import { TableRenderer } from '../table/TableRenderer.js';
import { WidgetGrid } from '../widget/WidgetGrid.js';
import type { FilagoPageComponent } from '../registry.js';

export interface DashboardPageProps {
  filago: SharedProps;
  title?: string;
  widgets?: WidgetPayload[];
  filters_schema?: SchemaPayload;
}

export function DashboardPage({
  filago,
  title = 'Dashboard',
  widgets = [],
  filters_schema,
}: DashboardPageProps) {
  const [filterState, setFilterState] = useState<Record<string, unknown>>(
    filters_schema?.state ?? {},
  );

  return (
    <PanelLayout filago={filago} title={title}>
      {filters_schema && (
        <div style={{ marginBottom: '1.5rem' }}>
          <SchemaRenderer
            nodes={filters_schema.nodes}
            state={filterState}
            onChange={(_path, _val, next) => setFilterState(next)}
          />
        </div>
      )}
      <WidgetGrid widgets={widgets} />
    </PanelLayout>
  );
}

export interface ResourceIndexPageProps {
  filago: SharedProps;
  title: string;
  can_create?: boolean;
  create_url?: string;
  table: TablePayload;
  header_widgets?: WidgetPayload[];
  footer_widgets?: WidgetPayload[];
}

export function ResourceIndexPage({
  filago,
  title,
  can_create,
  create_url,
  table,
  header_widgets = [],
  footer_widgets = [],
}: ResourceIndexPageProps) {
  return (
    <PanelLayout
      filago={filago}
      title={title}
      headerActions={
        can_create && create_url ? (
          <a href={create_url} className="fg-ac-btn" data-color="primary">
            New {title}
          </a>
        ) : null
      }
    >
      <WidgetGrid widgets={header_widgets} />
      <TableRenderer table={table} />
      <div style={{ marginTop: '1.5rem' }}>
        <WidgetGrid widgets={footer_widgets} />
      </div>
    </PanelLayout>
  );
}

export interface ResourceFormPageProps {
  filago: SharedProps;
  title: string;
  submit_url: string;
  method?: string;
  schema: SchemaPayload;
  errors?: Record<string, string[]>;
  onSubmit?: (state: Record<string, unknown>) => void;
}

export function ResourceFormPage({
  filago,
  title,
  submit_url,
  schema,
  errors = {},
  onSubmit,
}: ResourceFormPageProps) {
  const [state, setState] = useState<Record<string, unknown>>(schema.state ?? {});

  return (
    <PanelLayout filago={filago} title={title}>
      <form
        action={submit_url}
        method="post"
        onSubmit={(e) => {
          if (onSubmit) {
            e.preventDefault();
            onSubmit(state);
          }
        }}
      >
        <SchemaRenderer
          nodes={schema.nodes}
          state={state}
          errors={errors}
          onChange={(_path, _val, next) => setState(next)}
        />
        <div style={{ display: 'flex', justifyContent: 'flex-end', marginTop: '1.25rem' }}>
          <button type="submit" className="fg-ac-btn" data-color="primary">
            Save
          </button>
        </div>
      </form>
    </PanelLayout>
  );
}

export interface RelationTab {
  key: string;
  title: string;
  relationship_type: string;
  table: TablePayload;
}

export interface ResourceViewPageProps {
  filago: SharedProps;
  title: string;
  infolist: SchemaPayload;
  relation_managers?: RelationTab[];
  header_widgets?: WidgetPayload[];
  footer_widgets?: WidgetPayload[];
}

export function ResourceViewPage({
  filago,
  title,
  infolist,
  relation_managers = [],
  header_widgets = [],
  footer_widgets = [],
}: ResourceViewPageProps) {
  const [activeRel, setActiveRel] = useState(0);

  return (
    <PanelLayout filago={filago} title={title}>
      <WidgetGrid widgets={header_widgets} />
      <SchemaRenderer nodes={infolist.nodes} state={infolist.state ?? {}} />

      {relation_managers.length > 0 && (
        <section style={{ marginTop: '1.5rem' }} aria-label="Related records">
          <div role="tablist" style={{ display: 'flex', gap: '0.5rem', marginBottom: '0.75rem' }}>
            {relation_managers.map((rel, idx) => (
              <button
                key={rel.key}
                type="button"
                role="tab"
                aria-selected={idx === activeRel}
                className="fg-ac-btn"
                data-color={idx === activeRel ? 'primary' : undefined}
                onClick={() => setActiveRel(idx)}
              >
                {rel.title}
              </button>
            ))}
          </div>
          {relation_managers[activeRel] && (
            <TableRenderer table={relation_managers[activeRel].table} />
          )}
        </section>
      )}

      <div style={{ marginTop: '1.5rem' }}>
        <WidgetGrid widgets={footer_widgets} />
      </div>
    </PanelLayout>
  );
}

export interface AuthPageProps {
  mode: 'login' | 'register' | 'password_reset' | 'mfa';
  brand_name: string;
  brand_logo?: string;
}

export function AuthPage({ mode, brand_name, brand_logo }: AuthPageProps) {
  const heading =
    mode === 'mfa'
      ? 'Two-Factor Verification'
      : mode === 'register'
        ? 'Create an account'
        : mode === 'password_reset'
          ? 'Reset password'
          : 'Sign in';

  return (
    <div className="fg-shell" style={{ alignItems: 'center', justifyContent: 'center', padding: '2rem' }}>
      <div className="fg-fo-section" style={{ width: '100%', maxWidth: '24rem' }}>
        <div style={{ textAlign: 'center', marginBottom: '1.5rem' }}>
          {brand_logo ? <img src={brand_logo} alt={brand_name} style={{ height: '2rem' }} /> : <strong>{brand_name}</strong>}
          <h1 style={{ fontSize: '1.25rem', marginTop: '0.5rem' }}>{heading}</h1>
        </div>

        <form method="post" style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
          {mode === 'mfa' ? (
            <div className="fg-fo-field">
              <label htmlFor="fg-mfa-code" className="fg-fo-label">Verification Code</label>
              <input id="fg-mfa-code" name="code" type="text" inputMode="numeric" className="fg-fo-input" required />
            </div>
          ) : (
            <>
              <div className="fg-fo-field">
                <label htmlFor="fg-email" className="fg-fo-label">Email</label>
                <input id="fg-email" name="email" type="email" className="fg-fo-input" required />
              </div>
              {mode !== 'password_reset' && (
                <div className="fg-fo-field">
                  <label htmlFor="fg-password" className="fg-fo-label">Password</label>
                  <input id="fg-password" name="password" type="password" className="fg-fo-input" required />
                </div>
              )}
            </>
          )}

          <button type="submit" className="fg-ac-btn" data-color="primary" style={{ width: '100%' }}>
            {heading}
          </button>
        </form>
      </div>
    </div>
  );
}

export interface CustomPageProps {
  filago: SharedProps;
  title?: string;
  children?: React.ReactNode;
}

export function CustomPage({ filago, title = 'Page', children }: CustomPageProps) {
  return (
    <PanelLayout filago={filago} title={title}>
      {children}
    </PanelLayout>
  );
}

/**
 * Built-in Inertia v3 page component map matching Filago Go handlers.
 */
export const filagoPages: Record<string, FilagoPageComponent> = {
  'Filago/Dashboard': DashboardPage as unknown as FilagoPageComponent,
  'Filago/ResourceIndex': ResourceIndexPage as unknown as FilagoPageComponent,
  'Filago/ResourceForm': ResourceFormPage as unknown as FilagoPageComponent,
  'Filago/ResourceView': ResourceViewPage as unknown as FilagoPageComponent,
  'Filago/Auth': AuthPage as unknown as FilagoPageComponent,
  'Filago/CustomPage': CustomPage as unknown as FilagoPageComponent,
};
