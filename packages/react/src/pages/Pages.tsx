import React, { useMemo, useRef, useState } from 'react';
import {
  ActionStackClient,
  SchemaEvaluatorClient,
  applyNodePatches,
  applyStatePatch,
  createFilagoEndpoints,
  csrfHeaders,
  mutateTableCell,
  stageUpload,
  type ActiveModalLayer,
  type MountFrame,
  type SchemaNode,
  type SchemaPayload,
  type SharedProps,
  type TablePayload,
  type WidgetPayload,
} from '@filago/core';
import { PanelLayout } from '../shell/PanelLayout.js';
import { SchemaRenderer } from '../schema/SchemaRenderer.js';
import { TableRenderer } from '../table/TableRenderer.js';
import { WidgetGrid } from '../widget/WidgetGrid.js';
import { ActionModalStack } from '../action/ActionModalStack.js';
import type { FilagoPageComponent } from '../registry.js';

export interface DashboardPageProps {
  filago: SharedProps;
  title?: string;
  widgets?: WidgetPayload[];
  filters_schema?: SchemaPayload;
  [key: string]: unknown;
}

export function DashboardPage({
  filago,
  title = 'Dashboard',
  widgets = [],
  filters_schema,
  ...deferredProps
}: DashboardPageProps) {
  const [filterState, setFilterState] = useState<Record<string, unknown>>(
    filters_schema?.state ?? {},
  );
  const deferredWidgets = Object.entries(deferredProps)
    .filter(([key, value]) => key.startsWith('widget_') && value && typeof value === 'object')
    .map(([, value]) => value as WidgetPayload);
  const allWidgets = [...widgets, ...deferredWidgets];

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
      <WidgetGrid widgets={allWidgets} />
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

function updateQuery(updates: Record<string, string | null | undefined>, resetPage = true) {
  if (typeof window === 'undefined') return;
  const url = new URL(window.location.href);
  for (const [key, value] of Object.entries(updates)) {
    if (value === null || value === undefined || value === '') {
      url.searchParams.delete(key);
    } else {
      url.searchParams.set(key, value);
    }
  }
  if (resetPage) {
    url.searchParams.delete('page');
  }
  window.location.assign(url.toString());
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
  const [tableState, setTableState] = useState<TablePayload>(table);
  const [layers, setLayers] = useState<readonly ActiveModalLayer[]>([]);
  const [toasts, setToasts] = useState<Array<{ id: string; title: string; status: string }>>([]);
  const [actionError, setActionError] = useState('');
  const searchTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const endpoints = useMemo(
    () => createFilagoEndpoints(filago.panel, filago.auth),
    [filago.panel, filago.auth],
  );
  const actionClient = useMemo(
    () =>
      new ActionStackClient({
        mountUrl: endpoints.actionMount,
        submitUrl: endpoints.actionSubmit,
        headers: csrfHeaders(),
      }),
    [endpoints.actionMount, endpoints.actionSubmit],
  );

  const notify = (id: string, title: string, status = 'success') => {
    setToasts((prev) => [...prev, { id, title, status }]);
    window.setTimeout(() => setToasts((prev) => prev.filter((t) => t.id !== id)), 5000);
  };

  const openAction = async (action: { name: string; label: string }, frame: MountFrame, bulkKeys?: string[]) => {
    setActionError('');
    try {
      actionClient.clear();
      await actionClient.mount({
        contextToken: tableState.context_token,
        frame: { ...frame, action: frame.action || action.name },
        bulkRecordKeys: bulkKeys,
      });
      setLayers([...actionClient.stack]);
    } catch (err) {
      setActionError((err as Error).message);
    }
  };

  const submitAction = async (state?: Record<string, unknown>) => {
    setActionError('');
    try {
      const result = await actionClient.submit(state);
      for (const n of result.outcome.notifications ?? []) {
        notify(n.id || `ntf_${Date.now()}`, n.title, n.status);
      }
      if (result.outcome.type === 'redirect' && result.outcome.redirect_url) {
        window.location.assign(result.outcome.redirect_url);
        return;
      }
      if (result.outcome.type === 'download' && result.outcome.download_url) {
        window.location.assign(result.outcome.download_url);
        return;
      }
      if (result.outcome.type === 'push_modal' && result.outcome.push_frame) {
        await actionClient.mount({
          contextToken: tableState.context_token,
          frame: result.outcome.push_frame,
        });
      }
      setLayers([...actionClient.stack]);
      if (result.outcome.type === 'close' || result.outcome.type === 'reload') {
        window.setTimeout(() => window.location.reload(), 250);
      }
    } catch (err) {
      setActionError((err as Error).message);
    }
  };

  const updateLayerState = (index: number, nextState: Record<string, unknown>) => {
    const layer = actionClient.stack[index];
    if (layer?.schema) {
      layer.schema = { ...layer.schema, state: nextState };
      setLayers([...actionClient.stack]);
    }
  };

  const changeCell = async (recordKey: string, column: string, value: unknown) => {
    const previous = tableState.rows.find((row) => row.key === recordKey)?.cells[column];
    setTableState((prev) => ({
      ...prev,
      rows: prev.rows.map((row) =>
        row.key === recordKey
          ? { ...row, cells: { ...row.cells, [column]: { ...(row.cells[column] ?? { value: '' }), value } } }
          : row,
      ),
    }));
    try {
      const outcome = await mutateTableCell({
        url: endpoints.tableCell,
        contextToken: tableState.context_token,
        recordKey,
        column,
        value,
        headers: csrfHeaders(),
      });
      if (!outcome.ok) {
        if (previous) {
          setTableState((prev) => ({
            ...prev,
            rows: prev.rows.map((row) =>
              row.key === recordKey
                ? { ...row, cells: { ...row.cells, [column]: previous } }
                : row,
            ),
          }));
        }
        notify(`cell_${Date.now()}`, outcome.error, 'danger');
        return;
      }
      setTableState((prev) => ({
        ...prev,
        rows: prev.rows.map((row) =>
          row.key === recordKey
            ? { ...row, cells: { ...row.cells, [column]: outcome.cell } }
            : row,
        ),
      }));
    } catch (err) {
      if (previous) {
        setTableState((prev) => ({
          ...prev,
          rows: prev.rows.map((row) =>
            row.key === recordKey
              ? { ...row, cells: { ...row.cells, [column]: previous } }
              : row,
          ),
        }));
      }
      notify(`cell_${Date.now()}`, (err as Error).message, 'danger');
    }
  };

  const filterNodes = tableState.filters_schema?.nodes;
  const filterState = tableState.query.filters ?? {};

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

      {filterNodes && filterNodes.length > 0 && (
        <details className="fg-fo-section" style={{ marginBottom: '1rem' }}>
          <summary style={{ cursor: 'pointer', fontWeight: 600 }}>Filters</summary>
          <div style={{ marginTop: '1rem' }}>
            <SchemaRenderer
              nodes={filterNodes}
              state={filterState}
              onChange={(_path, _val, next) =>
                updateQuery({ filters: JSON.stringify(next), page: null })
              }
            />
          </div>
        </details>
      )}

      {tableState.groups && tableState.groups.length > 0 && (
        <label style={{ display: 'inline-flex', gap: '0.5rem', alignItems: 'center', marginBottom: '1rem' }}>
          <span>Group by</span>
          <select
            className="fg-fo-input"
            value={tableState.query.group_by ?? ''}
            onChange={(e) => updateQuery({ group_by: e.target.value || null })}
          >
            <option value="">None</option>
            {tableState.groups.map((group) => (
              <option key={group.key} value={group.key}>
                {group.label}
              </option>
            ))}
          </select>
        </label>
      )}

      {actionError && (
        <p role="alert" className="fg-fo-error" style={{ marginBottom: '0.75rem' }}>
          {actionError}
        </p>
      )}

      <TableRenderer
        table={tableState}
        onSearchChange={(search) => {
          if (searchTimer.current) clearTimeout(searchTimer.current);
          searchTimer.current = setTimeout(() => updateQuery({ search: search || null }), 300);
        }}
        onTabChange={(tab) => updateQuery({ tab })}
        onSortChange={(column, direction) => updateQuery({ sort: column, dir: direction })}
        onRemoveIndicator={(removeKey) => {
          const next = { ...filterState };
          delete next[removeKey];
          updateQuery({ filters: Object.keys(next).length ? JSON.stringify(next) : null });
        }}
        onPageChange={(page) => updateQuery({ page: String(page) }, false)}
        onPerPageChange={(perPage) => updateQuery({ per_page: String(perPage) })}
        onCursorChange={(cursor) => updateQuery({ cursor }, false)}
        onInlineCellChange={changeCell}
        onActionClick={(action, frame, bulkKeys) => {
          if (action.url && !action.opens_modal) {
            window.location.assign(action.url);
            return;
          }
          if (action.opens_modal) {
            void openAction(action, frame, bulkKeys);
          }
        }}
      />

      <div style={{ marginTop: '1.5rem' }}>
        <WidgetGrid widgets={footer_widgets} />
      </div>

      <ActionModalStack
        layers={layers}
        onCloseTop={() => {
          actionClient.pop();
          setLayers([...actionClient.stack]);
        }}
        onSubmitTop={submitAction}
        onLayerStateChange={updateLayerState}
        onPushAction={(frame) => {
          void actionClient.mount({ contextToken: tableState.context_token, frame }).then(() => {
            setLayers([...actionClient.stack]);
          });
        }}
        onUpload={async (file) => {
          const res = await stageUpload({
            url: endpoints.uploadsStage,
            file,
            filename: file.name,
            headers: csrfHeaders(),
          });
          return res.token;
        }}
      />

      {toasts.length > 0 && (
        <div
          aria-live="polite"
          style={{ position: 'fixed', right: '1rem', bottom: '1rem', display: 'flex', flexDirection: 'column', gap: '0.5rem', zIndex: 100 }}
        >
          {toasts.map((toast) => (
            <div key={toast.id} className="fg-fo-section" data-status={toast.status} role="status">
              {toast.title}
            </div>
          ))}
        </div>
      )}
    </PanelLayout>
  );
}

export interface RelationTab {
  key: string;
  title: string;
  relationship_type: string;
  table: TablePayload;
}

export interface ResourceFormPageProps {
  filago: SharedProps;
  title: string;
  submit_url: string;
  method?: string;
  redirect_url?: string;
  schema: SchemaPayload;
  errors?: Record<string, string[]>;
  csrf_token?: string;
  relation_managers?: RelationTab[];
  onSubmit?: (state: Record<string, unknown>) => void;
}

export function ResourceFormPage({
  filago,
  title,
  submit_url,
  method = 'post',
  redirect_url,
  schema,
  errors: initialErrors = {},
  csrf_token,
  relation_managers = [],
  onSubmit,
}: ResourceFormPageProps) {
  const [state, setState] = useState<Record<string, unknown>>(schema.state ?? {});
  const [nodes, setNodes] = useState<SchemaNode[]>(schema.nodes ?? []);
  const [errors, setErrors] = useState<Record<string, string[]>>(initialErrors);
  const [announcements, setAnnouncements] = useState<string[]>([]);
  const [submitting, setSubmitting] = useState(false);
  const [formError, setFormError] = useState<string>('');
  const [activeRelation, setActiveRelation] = useState(0);
  const stateRef = useRef(state);
  stateRef.current = state;
  const endpoints = useMemo(
    () => createFilagoEndpoints(filago.panel, filago.auth),
    [filago.panel, filago.auth],
  );
  const evaluator = useMemo(
    () => new SchemaEvaluatorClient({ evaluateUrl: endpoints.schemaEvaluate, headers: csrfHeaders() }),
    [endpoints.schemaEvaluate],
  );

  const evaluateLive = (path: string, node: SchemaNode, nextState: Record<string, unknown>) => {
    if (!node.live || !schema.context_token) return;
    const event = node.live.mode === 'blur' ? 'blur' : 'change';
    void evaluator
      .evaluate({
        contextToken: schema.context_token,
        triggerPath: path,
        triggerEvent: event,
        state: nextState,
        debounceMs: event === 'blur' ? 0 : (node.live.debounce_ms ?? 0),
      })
      .then((resp) => {
        if (!resp) return;
        if (resp.state_patch) {
          setState((prev) => applyStatePatch(prev, resp.state_patch));
        }
        if (resp.node_patches) {
          setNodes((prev) => applyNodePatches(prev, resp.node_patches));
        }
        if (resp.errors) {
          setErrors((prev) => ({ ...prev, ...resp.errors }));
        }
        if (resp.a11y_announcements) {
          setAnnouncements(resp.a11y_announcements);
        }
      })
      .catch((err: Error) => setFormError(err.message));
  };

  const handleChange = (
    path: string,
    _value: unknown,
    nextState: Record<string, unknown>,
    node: SchemaNode,
  ) => {
    setState(nextState);
    setErrors((prev) => {
      if (!prev[path]) return prev;
      const next = { ...prev };
      delete next[path];
      return next;
    });
    if (node.live?.mode !== 'blur') {
      evaluateLive(path, node, nextState);
    }
  };

  const handleBlur = (path: string, node: SchemaNode) => {
    if (node.live?.mode === 'blur') {
      evaluateLive(path, node, stateRef.current);
    }
  };

  const handleUpload = async (file: File): Promise<string> => {
    const res = await stageUpload({
      url: endpoints.uploadsStage,
      file,
      filename: file.name,
      headers: csrfHeaders(),
    });
    return res.token;
  };

  const submit = async (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setFormError('');
    if (onSubmit) {
      onSubmit(state);
      return;
    }
    setSubmitting(true);
    try {
      const response = await fetch(submit_url, {
        method: method.toUpperCase(),
        credentials: 'same-origin',
        headers: {
          'Content-Type': 'application/json',
          Accept: 'application/json',
          'X-Requested-With': 'XMLHttpRequest',
          ...csrfHeaders(),
          ...(csrf_token ? { 'X-CSRF-TOKEN': csrf_token } : {}),
        },
        body: JSON.stringify({ state }),
      });
      const body = (await response.json().catch(() => ({}))) as {
        errors?: Record<string, string[]>;
        key?: string;
        redirect_url?: string;
      };
      if (response.status === 422 || body.errors) {
        setErrors(body.errors ?? {});
        setSubmitting(false);
        return;
      }
      if (!response.ok) {
        setFormError(`Save failed with HTTP ${response.status}.`);
        setSubmitting(false);
        return;
      }
      const destination = redirect_url || body.redirect_url;
      if (destination) {
        window.location.assign(destination);
      } else if (body.key) {
        window.location.assign(`${submit_url.replace(/\/$/, '')}/${encodeURIComponent(body.key)}`);
      } else {
        window.location.reload();
      }
    } catch (err) {
      setFormError((err as Error).message);
      setSubmitting(false);
    }
  };

  return (
    <PanelLayout filago={filago} title={title}>
      <form onSubmit={submit} method="post">
        <SchemaRenderer
          nodes={nodes}
          state={state}
          errors={errors}
          announcements={announcements}
          onChange={handleChange}
          onBlur={handleBlur}
          onUpload={handleUpload}
        />
        {formError && (
          <p role="alert" className="fg-fo-error">
            {formError}
          </p>
        )}
        <div style={{ display: 'flex', justifyContent: 'flex-end', marginTop: '1.25rem' }}>
          <button type="submit" className="fg-ac-btn" data-color="primary" disabled={submitting}>
            {submitting ? 'Saving…' : 'Save'}
          </button>
        </div>
      </form>

      {relation_managers.length > 0 && (
        <section style={{ marginTop: '1.5rem' }} aria-label="Related records">
          <div role="tablist" style={{ display: 'flex', gap: '0.5rem', marginBottom: '0.75rem' }}>
            {relation_managers.map((rel, idx) => (
              <button
                key={rel.key}
                type="button"
                role="tab"
                aria-selected={idx === activeRelation}
                className="fg-ac-btn"
                data-color={idx === activeRelation ? 'primary' : undefined}
                onClick={() => setActiveRelation(idx)}
              >
                {rel.title}
              </button>
            ))}
          </div>
          {relation_managers[activeRelation] && (
            <TableRenderer table={relation_managers[activeRelation].table} />
          )}
        </section>
      )}
    </PanelLayout>
  );
}

export interface ResourceViewPageProps {
  filago: SharedProps;
  title: string;
  can_edit?: boolean;
  can_delete?: boolean;
  edit_url?: string;
  delete_url?: string;
  index_url?: string;
  infolist: SchemaPayload;
  relation_managers?: RelationTab[];
  header_widgets?: WidgetPayload[];
  footer_widgets?: WidgetPayload[];
}

export function ResourceViewPage({
  filago,
  title,
  can_edit,
  can_delete,
  edit_url,
  delete_url,
  index_url,
  infolist,
  relation_managers = [],
  header_widgets = [],
  footer_widgets = [],
}: ResourceViewPageProps) {
  const [activeRel, setActiveRel] = useState(0);
  const [deleting, setDeleting] = useState(false);

  const removeRecord = async () => {
    if (!delete_url || !window.confirm('Delete this record?')) return;
    setDeleting(true);
    try {
      const res = await fetch(delete_url, {
        method: 'DELETE',
        credentials: 'same-origin',
        headers: { Accept: 'application/json', 'X-Requested-With': 'XMLHttpRequest', ...csrfHeaders() },
      });
      if (!res.ok) throw new Error(`Delete failed with HTTP ${res.status}`);
      window.location.assign(index_url || filago.panel.path);
    } catch (err) {
      window.alert((err as Error).message);
      setDeleting(false);
    }
  };

  return (
    <PanelLayout
      filago={filago}
      title={title}
      headerActions={
        <>
          {can_edit && edit_url && (
            <a href={edit_url} className="fg-ac-btn" data-color="primary">
              Edit
            </a>
          )}
          {can_delete && delete_url && (
            <button type="button" className="fg-ac-btn" data-color="danger" disabled={deleting} onClick={removeRecord}>
              {deleting ? 'Deleting…' : 'Delete'}
            </button>
          )}
        </>
      }
    >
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
