import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  ActionStackClient,
  SchemaEvaluatorClient,
  applyNodePatches,
  applyStatePatch,
  createFilagoEndpoints,
  csrfHeaders,
  deleteStagedUpload,
  mutateTableCell,
  reorderTableRows,
  stageUpload,
  type ActionDescriptor,
  type ActiveModalLayer,
  type ColorPalette,
  type MountFrame,
  type Notification,
  type SchemaNode,
  type SchemaPayload,
  type SharedProps,
  type TablePayload,
  type WidgetPayload,
} from '@filago/core';
import { PanelLayout } from '../shell/PanelLayout.js';
import { SchemaRenderer } from '../schema/SchemaRenderer.js';
import { TableRenderer, type TableActionClickOptions } from '../table/TableRenderer.js';
import { WidgetGrid } from '../widget/WidgetGrid.js';
import {
  ActionModalStack,
  type KeyBindingAction,
  type ModalLayerClientPatch,
} from '../action/ActionModalStack.js';
import { FilagoIcon } from '../components/Icon.js';
import { buildThemeVariables, copyTextToClipboard } from '../utils/helpers.js';
import { useFilagoRouter, type FilagoPageComponent } from '../registry.js';

// -----------------------------------------------------------------------------
// Shared Helpers
// -----------------------------------------------------------------------------

function buildUpdatedUrl(
  updates: Record<string, string | null | undefined>,
  resetPage = true,
): string | null {
  if (typeof window === 'undefined') return null;
  const url = new URL(window.location.href);
  for (const [key, value] of Object.entries(updates)) {
    if (value === null || value === undefined) {
      url.searchParams.delete(key);
    } else {
      url.searchParams.set(key, value);
    }
  }
  if (resetPage) {
    url.searchParams.delete('page');
  }
  return `${url.pathname}${url.search}${url.hash}`;
}

function singularizeTitle(title: string): string {
  const trimmed = title.trim();
  if (!trimmed) return 'Record';
  if (/ies$/i.test(trimmed) && trimmed.length > 3) {
    return trimmed.slice(0, -3) + 'y';
  }
  if (/(ses|xes|zes|ches|shes)$/i.test(trimmed) && trimmed.length > 3) {
    return trimmed.slice(0, -2);
  }
  if (/s$/i.test(trimmed) && !/(ss|us|is)$/i.test(trimmed) && trimmed.length > 2) {
    return trimmed.slice(0, -1);
  }
  return trimmed;
}

function makeUploadFn(uploadStageUrl: string) {
  return async (file: File, onProgress?: (percent: number) => void) => {
    const res = await stageUpload({
      url: uploadStageUrl,
      file,
      filename: file.name,
      headers: csrfHeaders(),
      onProgress,
    });
    return { token: res.token, meta: res.meta };
  };
}

function makeDeleteUploadFn(uploadDeleteUrl: string) {
  return async (token: string) => {
    await deleteStagedUpload({
      url: uploadDeleteUrl,
      token,
      headers: csrfHeaders(),
    });
  };
}

function makeToast(title: string, status: Notification['status'] = 'success', body?: string): Notification {
  return {
    id: `fg_toast_${Date.now()}_${Math.random().toString(36).slice(2, 7)}`,
    status,
    title,
    body,
  };
}

function renderHeaderActionButtons(
  actions: ActionDescriptor[] | undefined,
  onTrigger: (act: ActionDescriptor) => void,
  onNavigate: (url: string) => void,
) {
  if (!actions || actions.length === 0) return null;
  return actions.map((act) =>
    act.url && !act.opens_modal && !act.disabled ? (
      <a
        key={act.name}
        href={act.url}
        className="fg-ac-btn"
        data-color={act.color}
        onClick={(e) => {
          if (!e.metaKey && !e.ctrlKey && e.button === 0) {
            e.preventDefault();
            onNavigate(act.url!);
          }
        }}
      >
        {act.icon && <FilagoIcon name={act.icon} size={15} />}
        <span>{act.label}</span>
        {act.badge && (
          <span className="fg-ta-badge" data-color={act.badge_color ?? 'primary'}>
            {act.badge}
          </span>
        )}
      </a>
    ) : (
      <button
        key={act.name}
        type="button"
        className="fg-ac-btn"
        data-color={act.color}
        disabled={act.disabled}
        onClick={() => onTrigger(act)}
      >
        {act.icon && <FilagoIcon name={act.icon} size={15} />}
        <span>{act.label}</span>
        {act.badge && (
          <span className="fg-ta-badge" data-color={act.badge_color ?? 'primary'}>
            {act.badge}
          </span>
        )}
      </button>
    ),
  );
}

// -----------------------------------------------------------------------------
// Interactive Relation Manager Tabs (shared by ResourceFormPage & ResourceViewPage)
// -----------------------------------------------------------------------------

export interface RelationTab {
  key: string;
  title: string;
  relationship_type: string;
  table: TablePayload;
}

function InteractiveRelationSection({
  filago,
  relations,
  onNotify,
}: {
  filago: SharedProps;
  relations: RelationTab[];
  onNotify: (n: Notification) => void;
}) {
  const router = useFilagoRouter();
  const [activeIdx, setActiveIdx] = useState(0);
  const [tablesByKey, setTablesByKey] = useState<Record<string, TablePayload>>(() => {
    const map: Record<string, TablePayload> = {};
    for (const r of relations) map[r.key] = r.table;
    return map;
  });
  const [layers, setLayers] = useState<readonly ActiveModalLayer[]>([]);
  const [activeModalRelKey, setActiveModalRelKey] = useState<string>('');
  const [submitting, setSubmitting] = useState(false);
  const searchTimers = useRef<Record<string, ReturnType<typeof setTimeout>>>({});

  useEffect(() => {
    setTablesByKey((prev) => {
      const next: Record<string, TablePayload> = { ...prev };
      for (const r of relations) next[r.key] = r.table;
      return next;
    });
  }, [relations]);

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

  const fetchRelationTable = useCallback(
    async (relKey: string, currentTable: TablePayload, params: Record<string, string | null | undefined>) => {
      const q = new URLSearchParams();
      q.set('context_token', currentTable.context_token);
      if (currentTable.query.tab) q.set('tab', currentTable.query.tab);
      if (currentTable.query.search) q.set('search', currentTable.query.search);
      if (currentTable.query.sort) {
        q.set('sort', currentTable.query.sort.column);
        q.set('dir', currentTable.query.sort.direction);
      }
      if (currentTable.query.group_by) q.set('group_by', currentTable.query.group_by);
      if (currentTable.query.filters && Object.keys(currentTable.query.filters).length > 0) {
        q.set('filters', JSON.stringify(currentTable.query.filters));
      }
      if (currentTable.pagination.page) q.set('page', String(currentTable.pagination.page));
      if (currentTable.pagination.per_page) q.set('per_page', String(currentTable.pagination.per_page));

      for (const [k, v] of Object.entries(params)) {
        if (v === null || v === undefined || v === '') q.delete(k);
        else q.set(k, v);
      }

      try {
        const res = await fetch(`${endpoints.relationTable}?${q.toString()}`, {
          credentials: 'same-origin',
          headers: { Accept: 'application/json', ...csrfHeaders() },
        });
        if (!res.ok) return;
        const nextPayload = (await res.json()) as TablePayload;
        if (nextPayload && nextPayload.table_id) {
          setTablesByKey((prev) => ({ ...prev, [relKey]: nextPayload }));
        }
      } catch (err) {
        onNotify(makeToast((err as Error).message || 'Failed to load relation table', 'danger'));
      }
    },
    [endpoints.relationTable, onNotify],
  );

  if (relations.length === 0) return null;

  const safeIdx = Math.min(activeIdx, relations.length - 1);
  const activeRel = relations[safeIdx];
  const activeTable = tablesByKey[activeRel.key] ?? activeRel.table;

  const handleCellChange = async (recordKey: string, column: string, value: unknown) => {
    const prevCell = activeTable.rows.find((r) => r.key === recordKey)?.cells[column];
    setTablesByKey((prev) => {
      const cur = prev[activeRel.key] ?? activeRel.table;
      return {
        ...prev,
        [activeRel.key]: {
          ...cur,
          rows: cur.rows.map((r) =>
            r.key === recordKey
              ? { ...r, cells: { ...r.cells, [column]: { ...(r.cells[column] ?? { value: '' }), value } } }
              : r,
          ),
        },
      };
    });

    try {
      const outcome = await mutateTableCell({
        url: endpoints.tableCell,
        contextToken: activeTable.context_token,
        recordKey,
        column,
        value,
        headers: csrfHeaders(),
      });
      if (!outcome.ok) {
        if (prevCell) {
          setTablesByKey((prev) => {
            const cur = prev[activeRel.key] ?? activeRel.table;
            return {
              ...prev,
              [activeRel.key]: {
                ...cur,
                rows: cur.rows.map((r) =>
                  r.key === recordKey ? { ...r, cells: { ...r.cells, [column]: prevCell } } : r,
                ),
              },
            };
          });
        }
        onNotify(makeToast(outcome.error, 'danger'));
        return;
      }
      setTablesByKey((prev) => {
        const cur = prev[activeRel.key] ?? activeRel.table;
        return {
          ...prev,
          [activeRel.key]: {
            ...cur,
            rows: cur.rows.map((r) =>
              r.key === recordKey ? { ...r, cells: { ...r.cells, [column]: outcome.cell } } : r,
            ),
          },
        };
      });
      for (const n of outcome.notifications ?? []) onNotify(n);
    } catch (err) {
      if (prevCell) {
        setTablesByKey((prev) => {
          const cur = prev[activeRel.key] ?? activeRel.table;
          return {
            ...prev,
            [activeRel.key]: {
              ...cur,
              rows: cur.rows.map((r) =>
                r.key === recordKey ? { ...r, cells: { ...r.cells, [column]: prevCell } } : r,
              ),
            },
          };
        });
      }
      onNotify(makeToast((err as Error).message, 'danger'));
    }
  };

  const openRelAction = async (
    action: ActionDescriptor,
    frame: MountFrame,
    bulkKeys?: string[],
    opts?: TableActionClickOptions,
  ) => {
    try {
      actionClient.clear();
      setActiveModalRelKey(activeRel.key);
      await actionClient.mount({
        contextToken: activeTable.context_token,
        frame: { ...frame, action: frame.action || action.name },
        bulkRecordKeys: bulkKeys,
        selectAll: opts?.selectAll,
        tableQuery: activeTable.query,
      });
      setLayers([...actionClient.stack]);
    } catch (err) {
      onNotify(makeToast((err as Error).message, 'danger'));
    }
  };

  const submitRelAction = async (modalState?: Record<string, unknown>) => {
    setSubmitting(true);
    try {
      const result = await actionClient.submit(modalState);
      for (const n of result.outcome.notifications ?? []) onNotify(n);
      if (result.outcome.type === 'redirect' && result.outcome.redirect_url) {
        router.visit(result.outcome.redirect_url);
        return;
      }
      if (result.outcome.type === 'download' && result.outcome.download_url && typeof window !== 'undefined') {
        window.location.assign(result.outcome.download_url);
        return;
      }
      if (result.outcome.type === 'push_modal' && result.outcome.push_frame) {
        await actionClient.mount({
          contextToken: activeTable.context_token,
          frame: result.outcome.push_frame,
        });
      }
      setLayers([...actionClient.stack]);
      if (result.outcome.type === 'close' || result.outcome.type === 'reload') {
        const targetKey = activeModalRelKey || activeRel.key;
        const targetTbl = tablesByKey[targetKey] ?? activeTable;
        void fetchRelationTable(targetKey, targetTbl, {});
      }
    } catch (err) {
      onNotify(makeToast((err as Error).message, 'danger'));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <section style={{ marginTop: '1.5rem' }} aria-label="Related records">
      <div role="tablist" className="fg-tablist">
        {relations.map((rel, idx) => (
          <button
            key={rel.key}
            type="button"
            role="tab"
            aria-selected={idx === safeIdx}
            className="fg-ac-btn"
            data-color={idx === safeIdx ? 'primary' : undefined}
            onClick={() => setActiveIdx(idx)}
          >
            {rel.title}
          </button>
        ))}
      </div>

      <TableRenderer
        table={activeTable}
        translations={filago.panel.translations}
        onSearchChange={(search) => {
          if (searchTimers.current[activeRel.key]) {
            clearTimeout(searchTimers.current[activeRel.key]);
          }
          searchTimers.current[activeRel.key] = setTimeout(() => {
            void fetchRelationTable(activeRel.key, activeTable, {
              search: search || null,
              page: null,
            });
          }, 250);
        }}
        onTabChange={(tab) => void fetchRelationTable(activeRel.key, activeTable, { tab, page: null })}
        onSortChange={(column, direction) =>
          void fetchRelationTable(activeRel.key, activeTable, { sort: column, dir: direction, page: null })
        }
        onSortClear={() =>
          void fetchRelationTable(activeRel.key, activeTable, { sort: null, dir: null, page: null })
        }
        onFiltersChange={(filters) =>
          void fetchRelationTable(activeRel.key, activeTable, {
            filters: Object.keys(filters).length > 0 ? JSON.stringify(filters) : null,
            page: null,
          })
        }
        onResetFilters={() =>
          void fetchRelationTable(activeRel.key, activeTable, { filters: null, page: null })
        }
        onRemoveIndicator={(removeKey) => {
          const next = { ...(activeTable.query.filters ?? {}) };
          delete next[removeKey];
          void fetchRelationTable(activeRel.key, activeTable, {
            filters: Object.keys(next).length > 0 ? JSON.stringify(next) : null,
            page: null,
          });
        }}
        onGroupByChange={(groupBy) =>
          void fetchRelationTable(activeRel.key, activeTable, { group_by: groupBy || null, page: null })
        }
        onHiddenColumnsChange={(cols) =>
          void fetchRelationTable(activeRel.key, activeTable, {
            hidden_columns: cols.length > 0 ? cols.join(',') : null,
          })
        }
        onPageChange={(page) => void fetchRelationTable(activeRel.key, activeTable, { page: String(page) })}
        onPerPageChange={(perPage) =>
          void fetchRelationTable(activeRel.key, activeTable, { per_page: String(perPage), page: null })
        }
        onCursorChange={(cursor) => void fetchRelationTable(activeRel.key, activeTable, { cursor })}
        onInlineCellChange={handleCellChange}
        onReorderRows={async (orderedKeys) => {
          try {
            await reorderTableRows({
              url: endpoints.tableReorder,
              contextToken: activeTable.context_token,
              orderedKeys,
              headers: csrfHeaders(),
            });
          } catch (err) {
            onNotify(makeToast((err as Error).message, 'danger'));
            void fetchRelationTable(activeRel.key, activeTable, {});
          }
        }}
        onActionClick={(action, frame, bulkKeys, opts) => {
          if (action.url && !action.opens_modal) {
            router.visit(action.url);
            return;
          }
          if (action.opens_modal) {
            void openRelAction(action, frame, bulkKeys, opts);
          }
        }}
        onPoll={() => void fetchRelationTable(activeRel.key, activeTable, {})}
      />

      <ActionModalStack
        layers={layers}
        submitting={submitting}
        translations={filago.panel.translations}
        evaluateUrl={endpoints.schemaEvaluate}
        optionsUrl={endpoints.schemaOptions}
        validateStepUrl={endpoints.schemaValidateStep}
        headers={csrfHeaders()}
        onCloseTop={() => {
          actionClient.pop();
          setLayers([...actionClient.stack]);
        }}
        onSubmitTop={submitRelAction}
        onLayerPatch={(idx, patch) => {
          actionClient.patchLayer(idx, patch);
          setLayers([...actionClient.stack]);
        }}
        onLayerStateChange={(idx, nextState) => {
          actionClient.patchLayer(idx, { state: nextState });
          setLayers([...actionClient.stack]);
        }}
        onPushAction={(frame) => {
          void actionClient
            .mount({ contextToken: activeTable.context_token, frame })
            .then(() => setLayers([...actionClient.stack]));
        }}
        onUpload={makeUploadFn(endpoints.uploadsStage)}
        onDeleteUpload={makeDeleteUploadFn(endpoints.uploadsDelete)}
        uploadPreviewBaseUrl={endpoints.uploadsPreview}
      />
    </section>
  );
}

// -----------------------------------------------------------------------------
// DashboardPage (Filago/Dashboard)
// -----------------------------------------------------------------------------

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
  title = 'Dashboard',
  widgets = [],
  filters_schema,
  header_actions = [],
  context_token,
  ...deferredProps
}: DashboardPageProps) {
  const router = useFilagoRouter();
  const [filterState, setFilterState] = useState<Record<string, unknown>>(
    filters_schema?.state ?? {},
  );
  const [layers, setLayers] = useState<readonly ActiveModalLayer[]>([]);
  const [notifications, setNotifications] = useState<Notification[]>([]);
  const [submitting, setSubmitting] = useState(false);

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

  useEffect(() => {
    if (filters_schema?.state) {
      setFilterState(filters_schema.state);
    }
  }, [filters_schema?.state]);

  const deferredWidgets = Object.entries(deferredProps)
    .filter(([key, value]) => key.startsWith('widget_') && value && typeof value === 'object')
    .map(([, value]) => value as WidgetPayload);
  const allWidgets = [...widgets, ...deferredWidgets];

  const effectiveContextToken = context_token || filters_schema?.context_token || '';

  const openHeaderAction = async (act: ActionDescriptor) => {
    if (act.url && !act.opens_modal) {
      router.visit(act.url);
      return;
    }
    if (!act.opens_modal || !effectiveContextToken) return;
    try {
      actionClient.clear();
      await actionClient.mount({
        contextToken: effectiveContextToken,
        frame: { action: act.name },
      });
      setLayers([...actionClient.stack]);
    } catch (err) {
      setNotifications((prev) => [...prev, makeToast((err as Error).message, 'danger')]);
    }
  };

  const submitHeaderAction = async (modalState?: Record<string, unknown>) => {
    setSubmitting(true);
    try {
      const res = await actionClient.submit(modalState);
      if (res.outcome.notifications?.length) {
        setNotifications((prev) => [...prev, ...res.outcome.notifications!]);
      }
      if (res.outcome.type === 'redirect' && res.outcome.redirect_url) {
        router.visit(res.outcome.redirect_url);
        return;
      }
      if (res.outcome.type === 'download' && res.outcome.download_url && typeof window !== 'undefined') {
        window.location.assign(res.outcome.download_url);
        return;
      }
      if (res.outcome.type === 'push_modal' && res.outcome.push_frame) {
        await actionClient.mount({
          contextToken: effectiveContextToken,
          frame: res.outcome.push_frame,
        });
      }
      setLayers([...actionClient.stack]);
      if (res.outcome.type === 'reload' || (res.outcome.type === 'close' && res.outcome.reload_props?.length)) {
        router.reload({ only: res.outcome.reload_props, preserveState: true, preserveScroll: true });
      }
    } catch (err) {
      setNotifications((prev) => [...prev, makeToast((err as Error).message, 'danger')]);
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <PanelLayout
      filago={filago}
      title={title}
      notifications={notifications}
      headerActions={renderHeaderActionButtons(
        header_actions,
        (act) => void openHeaderAction(act),
        (url) => router.visit(url),
      )}
    >
      {filters_schema && (
        <div style={{ marginBottom: '1.5rem' }}>
          <SchemaRenderer
            nodes={filters_schema.nodes}
            state={filterState}
            onChange={(_path, _val, next) => {
              setFilterState(next);
              const queryUpdates: Record<string, string | null> = {};
              for (const [k, v] of Object.entries(next)) {
                queryUpdates[k] =
                  v === null || v === undefined || v === ''
                    ? null
                    : typeof v === 'object'
                      ? JSON.stringify(v)
                      : String(v);
              }
              const nextUrl = buildUpdatedUrl(queryUpdates, false);
              if (nextUrl) {
                router.visit(nextUrl, { preserveState: true, preserveScroll: true, replace: true });
              }
            }}
          />
        </div>
      )}
      <WidgetGrid
        widgets={allWidgets}
        reverbChannel={filago.panel.reverb.panel_channel}
      />
      <ActionModalStack
        layers={layers}
        submitting={submitting}
        translations={filago.panel.translations}
        evaluateUrl={endpoints.schemaEvaluate}
        optionsUrl={endpoints.schemaOptions}
        validateStepUrl={endpoints.schemaValidateStep}
        headers={csrfHeaders()}
        onCloseTop={() => {
          actionClient.pop();
          setLayers([...actionClient.stack]);
        }}
        onSubmitTop={submitHeaderAction}
        onLayerPatch={(idx, patch) => {
          actionClient.patchLayer(idx, patch);
          setLayers([...actionClient.stack]);
        }}
        onLayerStateChange={(idx, nextState) => {
          actionClient.patchLayer(idx, { state: nextState });
          setLayers([...actionClient.stack]);
        }}
        onPushAction={(frame) => {
          if (!effectiveContextToken) return;
          void actionClient
            .mount({ contextToken: effectiveContextToken, frame })
            .then(() => setLayers([...actionClient.stack]));
        }}
        onUpload={makeUploadFn(endpoints.uploadsStage)}
        onDeleteUpload={makeDeleteUploadFn(endpoints.uploadsDelete)}
        uploadPreviewBaseUrl={endpoints.uploadsPreview}
      />
    </PanelLayout>
  );
}

// -----------------------------------------------------------------------------
// ResourceIndexPage (Filago/ResourceIndex)
// -----------------------------------------------------------------------------

export interface ResourceIndexPageProps {
  filago: SharedProps;
  title: string;
  can_create?: boolean;
  create_url?: string;
  table: TablePayload;
  header_actions?: ActionDescriptor[];
  header_widgets?: WidgetPayload[];
  footer_widgets?: WidgetPayload[];
}

export function ResourceIndexPage({
  filago,
  title,
  can_create,
  create_url,
  table,
  header_actions = [],
  header_widgets = [],
  footer_widgets = [],
}: ResourceIndexPageProps) {
  const router = useFilagoRouter();
  const [tableState, setTableState] = useState<TablePayload>(table);
  const [layers, setLayers] = useState<readonly ActiveModalLayer[]>([]);
  const [notifications, setNotifications] = useState<Notification[]>([]);
  const [actionError, setActionError] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const searchTimer = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    setTableState(table);
  }, [table]);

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

  const pushNotification = useCallback((n: Notification) => {
    setNotifications((prev) => [...prev, n]);
  }, []);

  const visitQuery = useCallback(
    (updates: Record<string, string | null | undefined>, resetPage = true) => {
      const nextUrl = buildUpdatedUrl(updates, resetPage);
      if (nextUrl) {
        router.visit(nextUrl, { preserveState: true, preserveScroll: true });
      }
    },
    [router],
  );

  const openAction = useCallback(
    async (
      action: { name: string; label: string },
      frame: MountFrame,
      bulkKeys?: string[],
      opts?: TableActionClickOptions,
    ) => {
      setActionError('');
      try {
        actionClient.clear();
        await actionClient.mount({
          contextToken: tableState.context_token,
          frame: { ...frame, action: frame.action || action.name },
          bulkRecordKeys: bulkKeys,
          selectAll: opts?.selectAll,
          tableQuery: tableState.query,
        });
        setLayers([...actionClient.stack]);
      } catch (err) {
        setActionError((err as Error).message);
      }
    },
    [actionClient, tableState.context_token, tableState.query],
  );

  const submitAction = async (modalState?: Record<string, unknown>) => {
    setActionError('');
    setSubmitting(true);
    try {
      const result = await actionClient.submit(modalState, {
        tableQuery: tableState.query,
      });
      for (const n of result.outcome.notifications ?? []) {
        pushNotification(n);
      }
      if (result.outcome.type === 'redirect' && result.outcome.redirect_url) {
        router.visit(result.outcome.redirect_url);
        return;
      }
      if (
        result.outcome.type === 'download' &&
        result.outcome.download_url &&
        typeof window !== 'undefined'
      ) {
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
        const only =
          result.outcome.reload_props && result.outcome.reload_props.length > 0
            ? result.outcome.reload_props
            : ['table'];
        router.reload({ only, preserveState: true, preserveScroll: true });
      }
    } catch (err) {
      setActionError((err as Error).message);
    } finally {
      setSubmitting(false);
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
        const rollback = outcome.previousCell ?? previous;
        if (rollback) {
          setTableState((prev) => ({
            ...prev,
            rows: prev.rows.map((row) =>
              row.key === recordKey
                ? { ...row, cells: { ...row.cells, [column]: rollback } }
                : row,
            ),
          }));
        }
        pushNotification(makeToast(outcome.error, 'danger'));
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
      for (const n of outcome.notifications ?? []) pushNotification(n);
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
      pushNotification(makeToast((err as Error).message, 'danger'));
    }
  };

  const handleReorderRows = async (orderedKeys: string[]) => {
    const prevRows = tableState.rows;
    const byKey = new Map(prevRows.map((r) => [r.key, r]));
    const reordered = orderedKeys
      .map((k) => byKey.get(k))
      .filter((r): r is NonNullable<typeof r> => Boolean(r));
    setTableState((prev) => ({ ...prev, rows: reordered }));
    try {
      await reorderTableRows({
        url: endpoints.tableReorder,
        contextToken: tableState.context_token,
        orderedKeys,
        headers: csrfHeaders(),
      });
    } catch (err) {
      setTableState((prev) => ({ ...prev, rows: prevRows }));
      pushNotification(makeToast((err as Error).message, 'danger'));
    }
  };

  const keyBindings = useMemo<KeyBindingAction[]>(() => {
    const list: KeyBindingAction[] = [];
    for (const act of [...header_actions, ...(tableState.header_actions ?? [])]) {
      if (!act.key_bindings?.length) continue;
      list.push({
        action: act,
        onTrigger: () => {
          if (act.url && !act.opens_modal) router.visit(act.url);
          else if (act.opens_modal) void openAction(act, { action: act.name });
        },
      });
    }
    return list;
  }, [header_actions, tableState.header_actions, router, openAction]);

  const filterState = tableState.query.filters ?? {};

  return (
    <PanelLayout
      filago={filago}
      title={title}
      notifications={notifications}
      headerActions={
        <>
          {renderHeaderActionButtons(
            header_actions,
            (act) => void openAction(act, { action: act.name }),
            (url) => router.visit(url),
          )}
          {can_create && create_url && (
            <a
              href={create_url}
              className="fg-ac-btn"
              data-color="primary"
              onClick={(e) => {
                if (!e.metaKey && !e.ctrlKey && e.button === 0) {
                  e.preventDefault();
                  router.visit(create_url);
                }
              }}
            >
              <FilagoIcon name="heroicon-o-plus" size={16} />
              <span>New {singularizeTitle(title)}</span>
            </a>
          )}
        </>
      }
    >
      <WidgetGrid
        widgets={header_widgets}
        reverbChannel={filago.panel.reverb.panel_channel}
      />

      {actionError && (
        <p role="alert" className="fg-fo-error" style={{ marginBottom: '0.75rem' }}>
          {actionError}
        </p>
      )}

      <TableRenderer
        table={tableState}
        translations={filago.panel.translations}
        onSearchChange={(search) => {
          if (searchTimer.current) clearTimeout(searchTimer.current);
          searchTimer.current = setTimeout(() => visitQuery({ search }), 300);
        }}
        onTabChange={(tab) => visitQuery({ tab })}
        onSortChange={(column, direction) => visitQuery({ sort: column, dir: direction })}
        onSortClear={() => visitQuery({ sort: null, dir: null })}
        onFiltersChange={(filters) =>
          visitQuery({
            filters: JSON.stringify(filters),
          })
        }
        onResetFilters={() => visitQuery({ filters: '{}', search: '' })}
        onRemoveIndicator={(removeKey) => {
          const next = { ...filterState };
          if (removeKey.includes('.')) {
            const [parent, child] = removeKey.split('.', 2);
            const sub = next[parent];
            if (sub && typeof sub === 'object' && !Array.isArray(sub)) {
              const copy = { ...(sub as Record<string, unknown>) };
              delete copy[child];
              if (Object.keys(copy).length === 0) delete next[parent];
              else next[parent] = copy;
            }
          } else {
            delete next[removeKey];
          }
          visitQuery({ filters: Object.keys(next).length ? JSON.stringify(next) : '{}' });
        }}
        onGroupByChange={(groupBy) => visitQuery({ group_by: groupBy || null })}
        onHiddenColumnsChange={(cols) =>
          visitQuery({ hidden_columns: cols.join(',') }, false)
        }
        onPageChange={(page) => visitQuery({ page: String(page) }, false)}
        onPerPageChange={(perPage) => visitQuery({ per_page: String(perPage) })}
        onCursorChange={(cursor) => visitQuery({ cursor }, false)}
        onInlineCellChange={changeCell}
        onReorderRows={handleReorderRows}
        onRowNavigate={(url) => router.visit(url)}
        onPoll={() => router.reload({ only: ['table'], preserveState: true, preserveScroll: true })}
        onActionClick={(action, frame, bulkKeys, opts) => {
          if (action.url && !action.opens_modal) {
            router.visit(action.url);
            return;
          }
          if (action.opens_modal) {
            void openAction(action, frame, bulkKeys, opts);
          }
        }}
      />

      <div style={{ marginTop: '1.5rem' }}>
        <WidgetGrid
          widgets={footer_widgets}
          reverbChannel={filago.panel.reverb.panel_channel}
        />
      </div>

      <ActionModalStack
        layers={layers}
        submitting={submitting}
        translations={filago.panel.translations}
        evaluateUrl={endpoints.schemaEvaluate}
        optionsUrl={endpoints.schemaOptions}
        validateStepUrl={endpoints.schemaValidateStep}
        headers={csrfHeaders()}
        actionsForKeyBindings={keyBindings}
        onCloseTop={() => {
          actionClient.pop();
          setLayers([...actionClient.stack]);
        }}
        onSubmitTop={submitAction}
        onLayerPatch={(idx: number, patch: ModalLayerClientPatch) => {
          actionClient.patchLayer(idx, patch);
          setLayers([...actionClient.stack]);
        }}
        onLayerStateChange={(idx, nextState) => {
          actionClient.patchLayer(idx, { state: nextState });
          setLayers([...actionClient.stack]);
        }}
        onPushAction={(frame) => {
          void actionClient
            .mount({ contextToken: tableState.context_token, frame })
            .then(() => setLayers([...actionClient.stack]));
        }}
        onUpload={makeUploadFn(endpoints.uploadsStage)}
        onDeleteUpload={makeDeleteUploadFn(endpoints.uploadsDelete)}
        uploadPreviewBaseUrl={endpoints.uploadsPreview}
      />
    </PanelLayout>
  );
}

// -----------------------------------------------------------------------------
// ResourceFormPage (Filago/ResourceForm)
// -----------------------------------------------------------------------------

export interface ResourceFormPageProps {
  filago: SharedProps;
  title: string;
  operation?: 'create' | 'edit' | string;
  submit_url: string;
  method?: string;
  redirect_url?: string;
  cancel_url?: string;
  create_another?: boolean;
  schema: SchemaPayload;
  errors?: Record<string, string[]>;
  csrf_token?: string;
  header_actions?: ActionDescriptor[];
  header_widgets?: WidgetPayload[];
  footer_widgets?: WidgetPayload[];
  relation_managers?: RelationTab[];
  onSubmit?: (state: Record<string, unknown>) => void;
}

export function ResourceFormPage({
  filago,
  title,
  operation,
  submit_url,
  method = 'post',
  redirect_url,
  cancel_url,
  create_another,
  schema,
  errors: initialErrors = {},
  csrf_token,
  header_actions = [],
  header_widgets = [],
  footer_widgets = [],
  relation_managers = [],
  onSubmit,
}: ResourceFormPageProps) {
  const router = useFilagoRouter();
  const [state, setState] = useState<Record<string, unknown>>(schema.state ?? {});
  const [nodes, setNodes] = useState<SchemaNode[]>(schema.nodes ?? []);
  const [errors, setErrors] = useState<Record<string, string[]>>(initialErrors);
  const [announcements, setAnnouncements] = useState<string[]>([]);
  const [submitting, setSubmitting] = useState(false);
  const [formError, setFormError] = useState<string>('');
  const [isDirty, setIsDirty] = useState(false);
  const [layers, setLayers] = useState<readonly ActiveModalLayer[]>([]);
  const [modalSubmitting, setModalSubmitting] = useState(false);
  const [notifications, setNotifications] = useState<Notification[]>([]);

  const stateRef = useRef(state);
  stateRef.current = state;
  const prevStateRef = useRef<Record<string, unknown>>(schema.state ?? {});

  const endpoints = useMemo(
    () => createFilagoEndpoints(filago.panel, filago.auth),
    [filago.panel, filago.auth],
  );
  const evaluator = useMemo(
    () =>
      new SchemaEvaluatorClient(
        {
          evaluateUrl: endpoints.schemaEvaluate,
          optionsUrl: endpoints.schemaOptions,
          validateStepUrl: endpoints.schemaValidateStep,
          headers: csrfHeaders(),
        },
        schema.revision ?? 1,
      ),
    [
      endpoints.schemaEvaluate,
      endpoints.schemaOptions,
      endpoints.schemaValidateStep,
      schema.revision,
    ],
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

  // UnsavedChangesAlerts beforeunload protection
  useEffect(() => {
    if (!filago.panel.unsaved_changes_alerts || !isDirty || typeof window === 'undefined') {
      return;
    }
    const onBeforeUnload = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = '';
    };
    window.addEventListener('beforeunload', onBeforeUnload);
    return () => window.removeEventListener('beforeunload', onBeforeUnload);
  }, [filago.panel.unsaved_changes_alerts, isDirty]);

  useEffect(() => () => evaluator.cancel(), [evaluator]);

  const pushNotification = useCallback((n: Notification) => {
    setNotifications((prev) => [...prev, n]);
  }, []);

  const evaluateLive = (
    path: string,
    node: SchemaNode,
    prevSnapshot: Record<string, unknown>,
    nextState: Record<string, unknown>,
  ) => {
    if (!node.live || !schema.context_token) return;
    const event = node.live.mode === 'blur' ? 'blur' : 'change';
    void evaluator
      .evaluate({
        contextToken: schema.context_token,
        triggerPath: path,
        triggerEvent: event,
        dirtyPaths: [path],
        prevState: prevSnapshot,
        state: nextState,
        debounceMs: event === 'blur' ? 0 : (node.live.debounce_ms ?? 0),
      })
      .then((resp) => {
        if (!resp) return;
        if (resp.state_patch) {
          setState((prev) => {
            const patched = applyStatePatch(prev, resp.state_patch);
            prevStateRef.current = patched;
            return patched;
          });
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
    const prevSnapshot = prevStateRef.current;
    prevStateRef.current = nextState;
    setState(nextState);
    setIsDirty(true);
    setErrors((prev) => {
      if (!prev[path]) return prev;
      const next = { ...prev };
      delete next[path];
      return next;
    });
    if (node.live?.mode !== 'blur') {
      evaluateLive(path, node, prevSnapshot, nextState);
    }
  };

  const handleBlur = (path: string, node: SchemaNode) => {
    if (node.live?.mode === 'blur') {
      evaluateLive(path, node, prevStateRef.current, stateRef.current);
    }
  };

  const openModalFrame = async (frame: MountFrame) => {
    if (!schema.context_token) return;
    setFormError('');
    try {
      await actionClient.mount({
        contextToken: schema.context_token,
        frame,
      });
      setLayers([...actionClient.stack]);
    } catch (err) {
      setFormError((err as Error).message);
    }
  };

  const submitModalAction = async (modalState?: Record<string, unknown>) => {
    setModalSubmitting(true);
    try {
      const result = await actionClient.submit(modalState);
      for (const n of result.outcome.notifications ?? []) pushNotification(n);

      // Apply parent patches back onto this page's schema state & nodes (e.g., CreateOptionAction)
      if (actionClient.stack.length === 0) {
        if (result.outcome.parent_state_patch) {
          setState((prev) => {
            const patched = applyStatePatch(prev, result.outcome.parent_state_patch);
            prevStateRef.current = patched;
            return patched;
          });
          setIsDirty(true);
        }
        if (result.outcome.parent_node_patches) {
          setNodes((prev) => applyNodePatches(prev, result.outcome.parent_node_patches));
        }
      }

      if (result.outcome.type === 'redirect' && result.outcome.redirect_url) {
        setIsDirty(false);
        router.visit(result.outcome.redirect_url);
        return;
      }
      if (
        result.outcome.type === 'download' &&
        result.outcome.download_url &&
        typeof window !== 'undefined'
      ) {
        window.location.assign(result.outcome.download_url);
        return;
      }
      if (result.outcome.type === 'push_modal' && result.outcome.push_frame) {
        await actionClient.mount({
          contextToken: schema.context_token,
          frame: result.outcome.push_frame,
        });
      }
      setLayers([...actionClient.stack]);
      if (result.outcome.type === 'reload') {
        router.reload({ only: result.outcome.reload_props });
      }
    } catch (err) {
      setFormError((err as Error).message);
    } finally {
      setModalSubmitting(false);
    }
  };

  const runSubmit = async (createAnother = false) => {
    setFormError('');
    if (onSubmit) {
      setIsDirty(false);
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
        error?: string;
        message?: string;
      };
      if (response.status === 422 || body.errors) {
        setErrors(body.errors ?? {});
        setSubmitting(false);
        return;
      }
      if (!response.ok) {
        setFormError(body.error || body.message || `Save failed with HTTP ${response.status}.`);
        setSubmitting(false);
        return;
      }
      setIsDirty(false);
      if (createAnother) {
        const fresh = schema.state ?? {};
        setState(fresh);
        prevStateRef.current = fresh;
        setErrors({});
        setSubmitting(false);
        pushNotification(makeToast('Created successfully. Ready for another record.', 'success'));
        return;
      }
      const destination = redirect_url || body.redirect_url;
      if (destination) {
        router.visit(destination);
      } else if (body.key) {
        router.visit(`${submit_url.replace(/\/$/, '')}/${encodeURIComponent(body.key)}`);
      } else {
        router.reload();
      }
    } catch (err) {
      setFormError((err as Error).message);
      setSubmitting(false);
    }
  };

  const isCreateMode = operation === 'create' || (!operation && method.toLowerCase() === 'post');
  const showCreateAnother = isCreateMode && create_another !== false;
  const resolvedCancelUrl =
    cancel_url ||
    redirect_url ||
    (isCreateMode ? submit_url : submit_url.replace(/\/[^/]+$/, '')) ||
    filago.panel.path;

  return (
    <PanelLayout
      filago={filago}
      title={title}
      hasUnsavedChanges={isDirty}
      notifications={notifications}
      headerActions={renderHeaderActionButtons(
        header_actions,
        (act) => {
          actionClient.clear();
          void openModalFrame({ action: act.name });
        },
        (url) => router.visit(url),
      )}
    >
      <WidgetGrid
        widgets={header_widgets}
        reverbChannel={filago.panel.reverb.panel_channel}
      />

      <form
        onSubmit={(e) => {
          e.preventDefault();
          void runSubmit(false);
        }}
        method="post"
      >
        <SchemaRenderer
          nodes={nodes}
          state={state}
          errors={errors}
          announcements={announcements}
          onChange={handleChange}
          onBlur={handleBlur}
          onTriggerAction={(frame) => {
            actionClient.clear();
            void openModalFrame(frame);
          }}
          onUpload={makeUploadFn(endpoints.uploadsStage)}
          onDeleteUpload={makeDeleteUploadFn(endpoints.uploadsDelete)}
          uploadPreviewBaseUrl={endpoints.uploadsPreview}
          onSearchOptions={
            schema.context_token
              ? (fieldPath, q) => evaluator.searchOptions(schema.context_token, fieldPath, q)
              : undefined
          }
          onValidateWizardStep={
            schema.context_token
              ? async (wizardId, stepIndex, st) => {
                  const res = await evaluator.validateWizardStep({
                    contextToken: schema.context_token,
                    wizardId,
                    stepIndex,
                    state: st,
                  });
                  return { valid: res.valid, errors: res.errors };
                }
              : undefined
          }
        />

        {formError && (
          <p role="alert" className="fg-fo-error" style={{ marginTop: '0.75rem' }}>
            {formError}
          </p>
        )}

        <div className="fg-form-actions">
          <a
            href={resolvedCancelUrl}
            className="fg-ac-btn"
            onClick={(e) => {
              if (!e.metaKey && !e.ctrlKey && e.button === 0) {
                e.preventDefault();
                if (
                  filago.panel.unsaved_changes_alerts &&
                  isDirty &&
                  typeof window !== 'undefined' &&
                  !window.confirm('You have unsaved changes. Leave this page anyway?')
                ) {
                  return;
                }
                router.visit(resolvedCancelUrl);
              }
            }}
          >
            Cancel
          </a>
          {showCreateAnother && (
            <button
              type="button"
              className="fg-ac-btn"
              disabled={submitting}
              onClick={() => void runSubmit(true)}
            >
              Create &amp; create another
            </button>
          )}
          <button type="submit" className="fg-ac-btn" data-color="primary" disabled={submitting}>
            {submitting ? 'Saving…' : 'Save'}
          </button>
        </div>
      </form>

      <InteractiveRelationSection
        filago={filago}
        relations={relation_managers}
        onNotify={pushNotification}
      />

      <div style={{ marginTop: '1.5rem' }}>
        <WidgetGrid
          widgets={footer_widgets}
          reverbChannel={filago.panel.reverb.panel_channel}
        />
      </div>

      <ActionModalStack
        layers={layers}
        submitting={modalSubmitting}
        translations={filago.panel.translations}
        evaluateUrl={endpoints.schemaEvaluate}
        optionsUrl={endpoints.schemaOptions}
        validateStepUrl={endpoints.schemaValidateStep}
        headers={csrfHeaders()}
        onCloseTop={() => {
          actionClient.pop();
          setLayers([...actionClient.stack]);
        }}
        onSubmitTop={submitModalAction}
        onLayerPatch={(idx, patch) => {
          actionClient.patchLayer(idx, patch);
          setLayers([...actionClient.stack]);
        }}
        onLayerStateChange={(idx, nextState) => {
          actionClient.patchLayer(idx, { state: nextState });
          setLayers([...actionClient.stack]);
        }}
        onPushAction={(frame) => void openModalFrame(frame)}
        onUpload={makeUploadFn(endpoints.uploadsStage)}
        onDeleteUpload={makeDeleteUploadFn(endpoints.uploadsDelete)}
        uploadPreviewBaseUrl={endpoints.uploadsPreview}
      />
    </PanelLayout>
  );
}

// -----------------------------------------------------------------------------
// ResourceViewPage (Filago/ResourceView)
// -----------------------------------------------------------------------------

export interface ResourceViewPageProps {
  filago: SharedProps;
  title: string;
  can_edit?: boolean;
  can_delete?: boolean;
  edit_url?: string;
  delete_url?: string;
  index_url?: string;
  infolist: SchemaPayload;
  header_actions?: ActionDescriptor[];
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
  header_actions = [],
  relation_managers = [],
  header_widgets = [],
  footer_widgets = [],
}: ResourceViewPageProps) {
  const router = useFilagoRouter();
  const [deleting, setDeleting] = useState(false);
  const [layers, setLayers] = useState<readonly ActiveModalLayer[]>([]);
  const [submitting, setSubmitting] = useState(false);
  const [notifications, setNotifications] = useState<Notification[]>([]);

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

  const pushNotification = useCallback((n: Notification) => {
    setNotifications((prev) => [...prev, n]);
  }, []);

  const openActionFrame = async (frame: MountFrame) => {
    if (!infolist.context_token) return;
    try {
      await actionClient.mount({
        contextToken: infolist.context_token,
        frame,
      });
      setLayers([...actionClient.stack]);
    } catch (err) {
      pushNotification(makeToast((err as Error).message, 'danger'));
    }
  };

  const submitAction = async (modalState?: Record<string, unknown>) => {
    setSubmitting(true);
    try {
      const result = await actionClient.submit(modalState);
      for (const n of result.outcome.notifications ?? []) pushNotification(n);
      if (result.outcome.type === 'redirect' && result.outcome.redirect_url) {
        router.visit(result.outcome.redirect_url);
        return;
      }
      if (
        result.outcome.type === 'download' &&
        result.outcome.download_url &&
        typeof window !== 'undefined'
      ) {
        window.location.assign(result.outcome.download_url);
        return;
      }
      if (result.outcome.type === 'push_modal' && result.outcome.push_frame) {
        await actionClient.mount({
          contextToken: infolist.context_token,
          frame: result.outcome.push_frame,
        });
      }
      setLayers([...actionClient.stack]);
      if (result.outcome.type === 'close' || result.outcome.type === 'reload') {
        router.reload({
          only: result.outcome.reload_props?.length ? result.outcome.reload_props : undefined,
        });
      }
    } catch (err) {
      pushNotification(makeToast((err as Error).message, 'danger'));
    } finally {
      setSubmitting(false);
    }
  };

  const removeRecord = async () => {
    if (!delete_url || (typeof window !== 'undefined' && !window.confirm('Delete this record?'))) {
      return;
    }
    setDeleting(true);
    try {
      const res = await fetch(delete_url, {
        method: 'DELETE',
        credentials: 'same-origin',
        headers: {
          Accept: 'application/json',
          'X-Requested-With': 'XMLHttpRequest',
          ...csrfHeaders(),
        },
      });
      if (!res.ok) throw new Error(`Delete failed with HTTP ${res.status}`);
      router.visit(index_url || filago.panel.path);
    } catch (err) {
      pushNotification(makeToast((err as Error).message, 'danger'));
      setDeleting(false);
    }
  };

  return (
    <PanelLayout
      filago={filago}
      title={title}
      notifications={notifications}
      headerActions={
        <>
          {renderHeaderActionButtons(
            header_actions,
            (act) => {
              actionClient.clear();
              void openActionFrame({ action: act.name });
            },
            (url) => router.visit(url),
          )}
          {can_edit && edit_url && (
            <a
              href={edit_url}
              className="fg-ac-btn"
              data-color="primary"
              onClick={(e) => {
                if (!e.metaKey && !e.ctrlKey && e.button === 0) {
                  e.preventDefault();
                  router.visit(edit_url);
                }
              }}
            >
              <FilagoIcon name="heroicon-o-pencil-square" size={15} />
              <span>Edit</span>
            </a>
          )}
          {can_delete && delete_url && !header_actions.some((a) => a.name === 'delete') && (
            <button
              type="button"
              className="fg-ac-btn"
              data-color="danger"
              disabled={deleting}
              onClick={() => void removeRecord()}
            >
              <FilagoIcon name="heroicon-o-trash" size={15} />
              <span>{deleting ? 'Deleting…' : 'Delete'}</span>
            </button>
          )}
        </>
      }
    >
      <WidgetGrid
        widgets={header_widgets}
        reverbChannel={filago.panel.reverb.panel_channel}
      />

      <SchemaRenderer
        nodes={infolist.nodes}
        state={infolist.state ?? {}}
        onTriggerAction={(frame) => {
          actionClient.clear();
          void openActionFrame(frame);
        }}
      />

      <InteractiveRelationSection
        filago={filago}
        relations={relation_managers}
        onNotify={pushNotification}
      />

      <div style={{ marginTop: '1.5rem' }}>
        <WidgetGrid
          widgets={footer_widgets}
          reverbChannel={filago.panel.reverb.panel_channel}
        />
      </div>

      <ActionModalStack
        layers={layers}
        submitting={submitting}
        translations={filago.panel.translations}
        evaluateUrl={endpoints.schemaEvaluate}
        optionsUrl={endpoints.schemaOptions}
        validateStepUrl={endpoints.schemaValidateStep}
        headers={csrfHeaders()}
        onCloseTop={() => {
          actionClient.pop();
          setLayers([...actionClient.stack]);
        }}
        onSubmitTop={submitAction}
        onLayerPatch={(idx, patch) => {
          actionClient.patchLayer(idx, patch);
          setLayers([...actionClient.stack]);
        }}
        onLayerStateChange={(idx, nextState) => {
          actionClient.patchLayer(idx, { state: nextState });
          setLayers([...actionClient.stack]);
        }}
        onPushAction={(frame) => void openActionFrame(frame)}
        onUpload={makeUploadFn(endpoints.uploadsStage)}
        onDeleteUpload={makeDeleteUploadFn(endpoints.uploadsDelete)}
        uploadPreviewBaseUrl={endpoints.uploadsPreview}
      />
    </PanelLayout>
  );
}

// -----------------------------------------------------------------------------
// AuthPage (Filago/Auth — all 5 modes: login, register, password_reset, verify_email, mfa)
// -----------------------------------------------------------------------------

export interface AuthPageProps {
  mode: 'login' | 'register' | 'password_reset' | 'verify_email' | 'mfa';
  brand_name: string;
  brand_logo?: string;
  panel_id?: string;
  submit_url?: string;
  resend_url?: string;
  login_url?: string;
  register_url?: string;
  password_reset_url?: string;
  csrf_token?: string;
  errors?: Record<string, string[] | string>;
  status?: string;
  registration?: boolean;
  password_reset?: boolean;
  mfa_enabled?: boolean;
  mfa_enrollment_required?: boolean;
  mfa_methods?: string[];
  mfa_setup_url?: string;
  mfa_enable_url?: string;
  mfa_email_otp_url?: string;
  token?: string;
  email?: string;
  colors?: ColorPalette;
  dark_mode?: 'system' | 'light' | 'dark';
  dir?: 'ltr' | 'rtl';
}

function normalizeErrorList(val: string[] | string | undefined): string[] {
  if (!val) return [];
  return Array.isArray(val) ? val : [val];
}

export function AuthPage({
  mode,
  brand_name,
  brand_logo,
  submit_url,
  resend_url,
  login_url,
  register_url,
  password_reset_url,
  csrf_token,
  errors = {},
  status,
  registration,
  password_reset,
  mfa_enrollment_required = false,
  mfa_methods = [],
  mfa_setup_url,
  mfa_enable_url,
  mfa_email_otp_url,
  token,
  email: initialEmail = '',
  colors,
  dark_mode,
  dir = 'ltr',
}: AuthPageProps) {
  const [showPassword, setShowPassword] = useState(false);
  const [useRecoveryCode, setUseRecoveryCode] = useState(false);
  const [mfaMethod, setMfaMethod] = useState<'totp' | 'email_otp'>('totp');
  const [email, setEmail] = useState(initialEmail);

  // Interactive MFA enrolment & Email OTP state
  const [enrolSecret, setEnrolSecret] = useState('');
  const [enrolQrUri, setEnrolQrUri] = useState('');
  const [enrolQrSvg, setEnrolQrSvg] = useState('');
  const [enrolCode, setEnrolCode] = useState('');
  const [enrolRecoveryCodes, setEnrolRecoveryCodes] = useState<string[]>([]);
  const [enrolRedirectUrl, setEnrolRedirectUrl] = useState('');
  const [mfaBusy, setMfaBusy] = useState(false);
  const [mfaNotice, setMfaNotice] = useState('');
  const [mfaError, setMfaError] = useState('');

  const supportsEmailOtp = Boolean(mfa_email_otp_url) && mfa_methods.includes('email_otp');

  const postAuthJson = async (url: string, payload: Record<string, unknown>) => {
    const res = await fetch(url, {
      method: 'POST',
      credentials: 'same-origin',
      headers: {
        'Content-Type': 'application/json',
        Accept: 'application/json',
        'X-Requested-With': 'XMLHttpRequest',
        ...csrfHeaders(),
        ...(csrf_token ? { 'X-CSRF-TOKEN': csrf_token } : {}),
      },
      body: JSON.stringify(payload),
    });
    const body = (await res.json().catch(() => ({}))) as Record<string, unknown>;
    return { res, body };
  };

  const startMfaEnrolment = async () => {
    if (!mfa_setup_url) return;
    setMfaBusy(true);
    setMfaError('');
    try {
      const { res, body } = await postAuthJson(mfa_setup_url, {});
      if (!res.ok) {
        setMfaError(typeof body.error === 'string' ? body.error : `MFA setup failed (HTTP ${res.status}).`);
        return;
      }
      if (typeof body.secret === 'string') setEnrolSecret(body.secret);
      if (typeof body.provisioning_uri === 'string') setEnrolQrUri(body.provisioning_uri);
      else if (typeof body.qr_uri === 'string') setEnrolQrUri(body.qr_uri);
      if (typeof body.qr_svg === 'string') setEnrolQrSvg(body.qr_svg);
    } catch (err) {
      setMfaError((err as Error).message || 'MFA setup failed.');
    } finally {
      setMfaBusy(false);
    }
  };

  const confirmMfaEnrolment = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!mfa_enable_url) return;
    setMfaBusy(true);
    setMfaError('');
    try {
      const { res, body } = await postAuthJson(mfa_enable_url, {
        secret: enrolSecret,
        code: enrolCode,
      });
      if (!res.ok) {
        const errs = body.errors as Record<string, string[]> | undefined;
        const firstErr = errs?.code?.[0];
        setMfaError(
          firstErr || (typeof body.error === 'string' ? body.error : `Verification failed (HTTP ${res.status}).`),
        );
        return;
      }
      const nextCodes = Array.isArray(body.recovery_codes) ? body.recovery_codes.map(String) : [];
      const nextRedirect = typeof body.redirect_url === 'string' ? body.redirect_url : '';
      if (nextCodes.length > 0) {
        setEnrolRecoveryCodes(nextCodes);
        setEnrolRedirectUrl(nextRedirect);
        setMfaNotice('Two-factor authentication is now enabled. Save your recovery codes below.');
      } else if (nextRedirect && typeof window !== 'undefined') {
        window.location.assign(nextRedirect);
      }
    } catch (err) {
      setMfaError((err as Error).message || 'Verification failed.');
    } finally {
      setMfaBusy(false);
    }
  };

  const sendEmailOtp = async () => {
    if (!mfa_email_otp_url) return;
    setMfaBusy(true);
    setMfaError('');
    setMfaNotice('');
    try {
      const { res, body } = await postAuthJson(mfa_email_otp_url, {});
      if (!res.ok) {
        setMfaError(typeof body.error === 'string' ? body.error : `Could not send email code (HTTP ${res.status}).`);
        return;
      }
      setUseRecoveryCode(false);
      setMfaMethod('email_otp');
      setMfaNotice('A 6-digit verification code has been sent to your email.');
    } catch (err) {
      setMfaError((err as Error).message || 'Could not send email code.');
    } finally {
      setMfaBusy(false);
    }
  };

  const heading =
    mode === 'mfa'
      ? mfa_enrollment_required
        ? 'Set Up Two-Factor Authentication'
        : 'Two-Factor Verification'
      : mode === 'register'
        ? 'Create an account'
        : mode === 'password_reset'
          ? token
            ? 'Set new password'
            : 'Reset password'
          : mode === 'verify_email'
            ? 'Verify your email'
            : 'Sign in';

  const themeVars = useMemo(() => buildThemeVariables(colors), [colors]);
  const generalErrors = [
    ...normalizeErrorList(errors._general),
    ...normalizeErrorList(errors.error),
    ...(mfaError ? [mfaError] : []),
  ];
  const effectiveStatus = mfaNotice || status;

  const fieldError = (name: string) => {
    const list = normalizeErrorList(errors[name]);
    if (list.length === 0) return null;
    return list.map((msg, i) => (
      <span key={i} className="fg-fo-error" role="alert">
        {msg}
      </span>
    ));
  };

  return (
    <div
      className="fg-shell fg-auth-shell"
      dir={dir}
      data-fg-theme={dark_mode === 'dark' ? 'dark' : 'light'}
      style={themeVars}
    >
      <div className="fg-fo-section fg-auth-card">
        <div style={{ textAlign: 'center', marginBottom: '1.5rem' }}>
          {brand_logo ? (
            <img src={brand_logo} alt={brand_name} style={{ height: '2.25rem' }} />
          ) : (
            <strong style={{ fontSize: '1.125rem' }}>{brand_name}</strong>
          )}
          <h1 style={{ fontSize: '1.25rem', margin: '0.5rem 0 0' }}>{heading}</h1>
        </div>

        {effectiveStatus && (
          <div className="fg-fo-section fg-callout" data-color="success" role="status" style={{ marginBottom: '1rem' }}>
            <FilagoIcon name="heroicon-o-check-circle" size={18} />
            <span>{effectiveStatus}</span>
          </div>
        )}

        {generalErrors.length > 0 && (
          <div className="fg-fo-section fg-callout" data-color="danger" role="alert" style={{ marginBottom: '1rem' }}>
            <FilagoIcon name="heroicon-o-exclamation-triangle" size={18} />
            <div>
              {generalErrors.map((err, i) => (
                <div key={i}>{err}</div>
              ))}
            </div>
          </div>
        )}

        {mode === 'verify_email' ? (
          <div style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
            <p style={{ margin: 0, fontSize: '0.875rem', opacity: 0.85 }}>
              Thanks for signing up! Please verify your email address by clicking the link we sent to your inbox.
            </p>
            <form method="post" action={resend_url || submit_url} style={{ display: 'flex', flexDirection: 'column', gap: '0.75rem' }}>
              {csrf_token && <input type="hidden" name="_token" value={csrf_token} />}
              <button type="submit" className="fg-ac-btn" data-color="primary" style={{ width: '100%' }}>
                Resend verification email
              </button>
            </form>
            {login_url && (
              <a href={login_url} className="fg-link" style={{ textAlign: 'center', fontSize: '0.875rem' }}>
                Back to sign in
              </a>
            )}
          </div>
        ) : mode === 'mfa' && mfa_enrollment_required ? (
          <div style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
            {enrolRecoveryCodes.length > 0 ? (
              <>
                <div className="fg-recovery-codes">
                  {enrolRecoveryCodes.map((code) => (
                    <code key={code} className="fg-recovery-code">
                      {code}
                    </code>
                  ))}
                </div>
                <button
                  type="button"
                  className="fg-ac-btn"
                  onClick={() => void copyTextToClipboard(enrolRecoveryCodes.join('\n'))}
                >
                  <FilagoIcon name="heroicon-o-clipboard" size={15} />
                  <span>Copy recovery codes</span>
                </button>
                {enrolRedirectUrl && (
                  <a href={enrolRedirectUrl} className="fg-ac-btn" data-color="primary" style={{ width: '100%' }}>
                    Continue to panel
                  </a>
                )}
              </>
            ) : !enrolSecret ? (
              <>
                <p style={{ margin: 0, fontSize: '0.875rem', opacity: 0.85 }}>
                  This panel requires two-factor authentication before you can continue.
                </p>
                <button
                  type="button"
                  className="fg-ac-btn"
                  data-color="primary"
                  style={{ width: '100%' }}
                  disabled={mfaBusy || !mfa_setup_url}
                  onClick={() => void startMfaEnrolment()}
                >
                  <FilagoIcon name="heroicon-o-key" size={16} />
                  <span>{mfaBusy ? 'Preparing…' : 'Set up authenticator app'}</span>
                </button>
              </>
            ) : (
              <form onSubmit={(e) => void confirmMfaEnrolment(e)} style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
                <p style={{ margin: 0, fontSize: '0.875rem', opacity: 0.85 }}>
                  Scan this QR code with your authenticator app, or enter the setup key manually, then confirm with a 6-digit code.
                </p>
                {enrolQrSvg && (
                  <div className="fg-qr-wrap">
                    <img
                      src={`data:image/svg+xml;utf8,${encodeURIComponent(enrolQrSvg)}`}
                      alt="Authenticator setup QR code"
                      className="fg-qr-code"
                    />
                  </div>
                )}
                <div className="fg-fo-section" style={{ background: 'var(--fg-surface-muted)' }}>
                  <div style={{ fontSize: '0.75rem', opacity: 0.75 }}>TOTP Secret</div>
                  <code style={{ fontSize: '0.9rem', fontWeight: 600, wordBreak: 'break-all' }}>{enrolSecret}</code>
                  {enrolQrUri && (
                    <div style={{ marginTop: '0.4rem', fontSize: '0.72rem', wordBreak: 'break-all', opacity: 0.8 }}>
                      <code>{enrolQrUri}</code>
                    </div>
                  )}
                </div>
                <div className="fg-fo-field">
                  <label htmlFor="fg-mfa-enrol-code" className="fg-fo-label">
                    Confirmation Code
                  </label>
                  <input
                    id="fg-mfa-enrol-code"
                    type="text"
                    inputMode="numeric"
                    autoComplete="one-time-code"
                    placeholder="000000"
                    className="fg-fo-input"
                    value={enrolCode}
                    onChange={(e) => setEnrolCode(e.target.value)}
                    required
                  />
                </div>
                <button
                  type="submit"
                  className="fg-ac-btn"
                  data-color="primary"
                  style={{ width: '100%' }}
                  disabled={mfaBusy || !enrolCode.trim()}
                >
                  {mfaBusy ? 'Verifying…' : 'Confirm & Continue'}
                </button>
              </form>
            )}
          </div>
        ) : (
          <form method="post" action={submit_url} style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
            {csrf_token && <input type="hidden" name="_token" value={csrf_token} />}
            {token && <input type="hidden" name="token" value={token} />}
            {mode === 'mfa' && !useRecoveryCode && (
              <input type="hidden" name="method" value={mfaMethod} />
            )}

            {mode === 'mfa' ? (
              <>
                <div className="fg-fo-field">
                  <label htmlFor="fg-mfa-code" className="fg-fo-label">
                    {useRecoveryCode
                      ? 'Recovery Code'
                      : mfaMethod === 'email_otp'
                        ? 'Email Verification Code'
                        : 'Verification Code'}
                  </label>
                  <input
                    id="fg-mfa-code"
                    name={useRecoveryCode ? 'recovery_code' : 'code'}
                    type="text"
                    inputMode={useRecoveryCode ? 'text' : 'numeric'}
                    autoComplete={useRecoveryCode ? 'off' : 'one-time-code'}
                    placeholder={useRecoveryCode ? 'xxxx-xxxx' : '000000'}
                    className="fg-fo-input"
                    required
                  />
                  {fieldError(useRecoveryCode ? 'recovery_code' : 'code')}
                </div>
                <div style={{ display: 'flex', gap: '0.5rem', flexWrap: 'wrap' }}>
                  <button
                    type="button"
                    className="fg-ac-btn fg-btn-xs"
                    onClick={() => {
                      setUseRecoveryCode((u) => !u);
                      setMfaMethod('totp');
                    }}
                  >
                    {useRecoveryCode ? 'Use authenticator code instead' : 'Use a recovery code'}
                  </button>
                  {supportsEmailOtp && (
                    <button
                      type="button"
                      className="fg-ac-btn fg-btn-xs"
                      disabled={mfaBusy}
                      onClick={() => void sendEmailOtp()}
                    >
                      {mfaBusy ? 'Sending…' : 'Send code via email'}
                    </button>
                  )}
                </div>
              </>
            ) : (
              <>
                {mode === 'register' && (
                  <div className="fg-fo-field">
                    <label htmlFor="fg-name" className="fg-fo-label">
                      Name
                    </label>
                    <input
                      id="fg-name"
                      name="name"
                      type="text"
                      autoComplete="name"
                      className="fg-fo-input"
                      required
                    />
                    {fieldError('name')}
                  </div>
                )}

                <div className="fg-fo-field">
                  <label htmlFor="fg-email" className="fg-fo-label">
                    Email
                  </label>
                  <input
                    id="fg-email"
                    name="email"
                    type="email"
                    autoComplete="email"
                    className="fg-fo-input"
                    value={email}
                    onChange={(e) => setEmail(e.target.value)}
                    required
                  />
                  {fieldError('email')}
                </div>

                {(mode !== 'password_reset' || Boolean(token)) && (
                  <div className="fg-fo-field">
                    <label htmlFor="fg-password" className="fg-fo-label">
                      Password
                    </label>
                    <div className="fg-input-group">
                      <input
                        id="fg-password"
                        name="password"
                        type={showPassword ? 'text' : 'password'}
                        autoComplete={mode === 'login' ? 'current-password' : 'new-password'}
                        className="fg-input-bare"
                        required
                      />
                      <button
                        type="button"
                        className="fg-input-affix fg-input-affix-btn"
                        aria-label={showPassword ? 'Hide password' : 'Show password'}
                        onClick={() => setShowPassword((s) => !s)}
                      >
                        <FilagoIcon
                          name={showPassword ? 'heroicon-o-eye-slash' : 'heroicon-o-eye'}
                          size={16}
                        />
                      </button>
                    </div>
                    {fieldError('password')}
                  </div>
                )}

                {(mode === 'register' || (mode === 'password_reset' && Boolean(token))) && (
                  <div className="fg-fo-field">
                    <label htmlFor="fg-password-confirm" className="fg-fo-label">
                      Confirm Password
                    </label>
                    <input
                      id="fg-password-confirm"
                      name="password_confirmation"
                      type={showPassword ? 'text' : 'password'}
                      autoComplete="new-password"
                      className="fg-fo-input"
                      required
                    />
                    {fieldError('password_confirmation')}
                  </div>
                )}

                {mode === 'login' && (
                  <label className="fg-checkbox-item" style={{ fontSize: '0.875rem' }}>
                    <input type="checkbox" name="remember" value="1" />
                    <span>Remember me</span>
                  </label>
                )}
              </>
            )}

            <button type="submit" className="fg-ac-btn" data-color="primary" style={{ width: '100%' }}>
              {heading}
            </button>
          </form>
        )}

        <div className="fg-auth-links">
          {mode === 'login' && password_reset_url && (
            <a href={password_reset_url} className="fg-link">
              Forgot password?
            </a>
          )}
          {mode === 'login' && (registration || register_url) && register_url && (
            <a href={register_url} className="fg-link">
              Create an account
            </a>
          )}
          {(mode === 'register' || mode === 'password_reset') && login_url && (
            <a href={login_url} className="fg-link">
              Already have an account? Sign in
            </a>
          )}
          {mode === 'login' && password_reset && !password_reset_url && (
            <span style={{ opacity: 0.7 }}>Password reset available</span>
          )}
        </div>
      </div>
    </div>
  );
}

// -----------------------------------------------------------------------------
// ProfilePage (Filago/Profile — Profile info, Password update, MFA TOTP & Recovery Codes)
// -----------------------------------------------------------------------------

export interface ProfilePageProps {
  filago: SharedProps;
  title?: string;
  user?: { name?: string; email?: string; avatar_url?: string | null };
  profile_schema?: SchemaPayload;
  profile_url?: string;
  password_url?: string;
  mfa_url?: string;
  mfa_enabled?: boolean;
  mfa_confirmed?: boolean;
  mfa_secret?: string;
  mfa_qr_uri?: string;
  mfa_qr_svg?: string;
  recovery_codes?: string[];
  csrf_token?: string;
  errors?: Record<string, string[]>;
  status?: string;
}

export function ProfilePage({
  filago,
  title = 'Profile',
  user,
  profile_schema,
  profile_url,
  password_url,
  mfa_url,
  mfa_enabled = false,
  mfa_confirmed = false,
  mfa_secret,
  mfa_qr_uri,
  mfa_qr_svg,
  recovery_codes = [],
  csrf_token,
  errors: initialErrors = {},
  status,
}: ProfilePageProps) {
  const endpoints = useMemo(
    () => createFilagoEndpoints(filago.panel, filago.auth),
    [filago.panel, filago.auth],
  );
  const [profileState, setProfileState] = useState<Record<string, unknown>>(
    profile_schema?.state ?? {
      name: user?.name ?? filago.auth.user?.name ?? '',
      email: user?.email ?? '',
    },
  );
  const [passwordState, setPasswordState] = useState({
    current_password: '',
    password: '',
    password_confirmation: '',
  });
  const [totpCode, setTotpCode] = useState('');
  const [disableMfaPassword, setDisableMfaPassword] = useState('');
  const [mfaActive, setMfaActive] = useState(mfa_confirmed);
  const [secretState, setSecretState] = useState(mfa_secret ?? '');
  const [qrUriState, setQrUriState] = useState(mfa_qr_uri ?? '');
  const [qrSvgState, setQrSvgState] = useState(mfa_qr_svg ?? '');
  const [codes, setCodes] = useState<string[]>(recovery_codes);
  const [errors, setErrors] = useState<Record<string, string[]>>(initialErrors);
  const [notifications, setNotifications] = useState<Notification[]>(
    status ? [makeToast(status, 'success')] : [],
  );
  const [savingProfile, setSavingProfile] = useState(false);
  const [savingPassword, setSavingPassword] = useState(false);
  const [savingMfa, setSavingMfa] = useState(false);

  const postJson = async (url: string, method: string, payload: Record<string, unknown>) => {
    const res = await fetch(url, {
      method,
      credentials: 'same-origin',
      headers: {
        'Content-Type': 'application/json',
        Accept: 'application/json',
        'X-Requested-With': 'XMLHttpRequest',
        ...csrfHeaders(),
        ...(csrf_token ? { 'X-CSRF-TOKEN': csrf_token } : {}),
      },
      body: JSON.stringify(payload),
    });
    const body = (await res.json().catch(() => ({}))) as Record<string, unknown>;
    return { res, body };
  };

  const saveProfile = async (e: React.FormEvent) => {
    e.preventDefault();
    setSavingProfile(true);
    try {
      const { res, body } = await postJson(profile_url || endpoints.profile, 'PUT', {
        state: profileState,
        ...profileState,
      });
      if (res.status === 422 && body.errors) {
        setErrors(body.errors as Record<string, string[]>);
      } else if (!res.ok) {
        setNotifications((prev) => [...prev, makeToast(`Profile update failed (HTTP ${res.status})`, 'danger')]);
      } else {
        setErrors({});
        setNotifications((prev) => [...prev, makeToast('Profile updated.', 'success')]);
      }
    } finally {
      setSavingProfile(false);
    }
  };

  const savePassword = async (e: React.FormEvent) => {
    e.preventDefault();
    setSavingPassword(true);
    try {
      const { res, body } = await postJson(
        password_url || `${endpoints.profile}/password`,
        'PUT',
        passwordState,
      );
      if (res.status === 422 && body.errors) {
        setErrors(body.errors as Record<string, string[]>);
      } else if (!res.ok) {
        setNotifications((prev) => [...prev, makeToast(`Password update failed (HTTP ${res.status})`, 'danger')]);
      } else {
        setPasswordState({ current_password: '', password: '', password_confirmation: '' });
        setErrors({});
        setNotifications((prev) => [...prev, makeToast('Password updated.', 'success')]);
      }
    } finally {
      setSavingPassword(false);
    }
  };

  const runMfaAction = async (action: 'setup' | 'confirm' | 'disable' | 'regenerate') => {
    setSavingMfa(true);
    try {
      const target = mfa_url || endpoints.mfa;
      const payload: Record<string, unknown> = { action };
      if (action === 'confirm') {
        payload.code = totpCode;
        if (secretState) payload.secret = secretState;
      } else if (action === 'disable') {
        payload.password = disableMfaPassword;
      }
      const { res, body } = await postJson(target, 'POST', payload);
      if (!res.ok) {
        const bodyErrs = body.errors as Record<string, string[]> | undefined;
        const firstFieldErr = bodyErrs ? Object.values(bodyErrs).flat()[0] : undefined;
        const msg =
          firstFieldErr ||
          (typeof body.error === 'string'
            ? body.error
            : `MFA request failed (HTTP ${res.status})`);
        setNotifications((prev) => [...prev, makeToast(msg, 'danger')]);
        return;
      }
      if (typeof body.secret === 'string') setSecretState(body.secret);
      if (typeof body.provisioning_uri === 'string') setQrUriState(body.provisioning_uri);
      else if (typeof body.qr_uri === 'string') setQrUriState(body.qr_uri);
      if (typeof body.qr_svg === 'string') setQrSvgState(body.qr_svg);
      if (Array.isArray(body.recovery_codes)) setCodes(body.recovery_codes.map(String));
      if (action === 'confirm') {
        setMfaActive(true);
        setTotpCode('');
        setNotifications((prev) => [...prev, makeToast('Two-factor authentication enabled.', 'success')]);
      } else if (action === 'disable') {
        setMfaActive(false);
        setSecretState('');
        setQrUriState('');
        setQrSvgState('');
        setDisableMfaPassword('');
        setCodes([]);
        setNotifications((prev) => [...prev, makeToast('Two-factor authentication disabled.', 'info')]);
      } else if (action === 'regenerate') {
        setNotifications((prev) => [...prev, makeToast('Recovery codes regenerated.', 'success')]);
      }
    } finally {
      setSavingMfa(false);
    }
  };

  return (
    <PanelLayout filago={filago} title={title} notifications={notifications}>
      <div style={{ display: 'flex', flexDirection: 'column', gap: '1.5rem' }}>
        <section className="fg-fo-section" aria-label="Profile Information">
          <h2 className="fg-section-title" style={{ marginBottom: '1rem' }}>
            Profile Information
          </h2>
          <form onSubmit={saveProfile} style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
            {profile_schema ? (
              <SchemaRenderer
                nodes={profile_schema.nodes}
                state={profileState}
                errors={errors}
                onChange={(_p, _v, next) => setProfileState(next)}
                onUpload={makeUploadFn(endpoints.uploadsStage)}
                onDeleteUpload={makeDeleteUploadFn(endpoints.uploadsDelete)}
                uploadPreviewBaseUrl={endpoints.uploadsPreview}
              />
            ) : (
              <div style={{ display: 'grid', gridTemplateColumns: 'repeat(2, minmax(0, 1fr))', gap: '1rem' }}>
                <div className="fg-fo-field">
                  <label htmlFor="fg-profile-name" className="fg-fo-label">
                    Name
                  </label>
                  <input
                    id="fg-profile-name"
                    name="name"
                    className="fg-fo-input"
                    value={String(profileState.name ?? '')}
                    onChange={(e) => setProfileState((p) => ({ ...p, name: e.target.value }))}
                    required
                  />
                  {(errors.name ?? []).map((err, i) => (
                    <span key={i} className="fg-fo-error" role="alert">
                      {err}
                    </span>
                  ))}
                </div>
                <div className="fg-fo-field">
                  <label htmlFor="fg-profile-email" className="fg-fo-label">
                    Email
                  </label>
                  <input
                    id="fg-profile-email"
                    name="email"
                    type="email"
                    className="fg-fo-input"
                    value={String(profileState.email ?? '')}
                    onChange={(e) => setProfileState((p) => ({ ...p, email: e.target.value }))}
                    required
                  />
                  {(errors.email ?? []).map((err, i) => (
                    <span key={i} className="fg-fo-error" role="alert">
                      {err}
                    </span>
                  ))}
                </div>
              </div>
            )}
            <div style={{ display: 'flex', justifyContent: 'flex-end' }}>
              <button type="submit" className="fg-ac-btn" data-color="primary" disabled={savingProfile}>
                {savingProfile ? 'Saving…' : 'Save profile'}
              </button>
            </div>
          </form>
        </section>

        <section className="fg-fo-section" aria-label="Update Password">
          <h2 className="fg-section-title" style={{ marginBottom: '1rem' }}>
            Update Password
          </h2>
          <form onSubmit={savePassword} style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
            <div style={{ display: 'grid', gridTemplateColumns: 'repeat(3, minmax(0, 1fr))', gap: '1rem' }}>
              <div className="fg-fo-field">
                <label htmlFor="fg-cur-pw" className="fg-fo-label">
                  Current Password
                </label>
                <input
                  id="fg-cur-pw"
                  type="password"
                  className="fg-fo-input"
                  value={passwordState.current_password}
                  onChange={(e) =>
                    setPasswordState((p) => ({ ...p, current_password: e.target.value }))
                  }
                  required
                />
              </div>
              <div className="fg-fo-field">
                <label htmlFor="fg-new-pw" className="fg-fo-label">
                  New Password
                </label>
                <input
                  id="fg-new-pw"
                  type="password"
                  className="fg-fo-input"
                  value={passwordState.password}
                  onChange={(e) => setPasswordState((p) => ({ ...p, password: e.target.value }))}
                  required
                />
              </div>
              <div className="fg-fo-field">
                <label htmlFor="fg-confirm-pw" className="fg-fo-label">
                  Confirm Password
                </label>
                <input
                  id="fg-confirm-pw"
                  type="password"
                  className="fg-fo-input"
                  value={passwordState.password_confirmation}
                  onChange={(e) =>
                    setPasswordState((p) => ({ ...p, password_confirmation: e.target.value }))
                  }
                  required
                />
              </div>
            </div>
            <div style={{ display: 'flex', justifyContent: 'flex-end' }}>
              <button type="submit" className="fg-ac-btn" data-color="primary" disabled={savingPassword}>
                {savingPassword ? 'Updating…' : 'Update password'}
              </button>
            </div>
          </form>
        </section>

        {(mfa_enabled || mfaActive || Boolean(secretState) || codes.length > 0) && (
          <section className="fg-fo-section" aria-label="Two-Factor Authentication">
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: '1rem' }}>
              <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem' }}>
                <FilagoIcon name="heroicon-o-shield-check" size={20} />
                <h2 className="fg-section-title">Two-Factor Authentication (TOTP)</h2>
              </div>
              <span className="fg-ta-badge" data-color={mfaActive ? 'success' : 'gray'}>
                {mfaActive ? 'Enabled' : 'Not enabled'}
              </span>
            </div>

            {!mfaActive && !secretState && (
              <button
                type="button"
                className="fg-ac-btn"
                data-color="primary"
                disabled={savingMfa}
                onClick={() => void runMfaAction('setup')}
              >
                <FilagoIcon name="heroicon-o-key" size={15} />
                <span>Enable Two-Factor Authentication</span>
              </button>
            )}

            {!mfaActive && secretState && (
              <div style={{ display: 'flex', flexDirection: 'column', gap: '0.85rem' }}>
                <p style={{ margin: 0, fontSize: '0.875rem' }}>
                  Scan the QR code or add the secret key to your authenticator app, then enter the 6-digit confirmation code below.
                </p>
                {qrSvgState && (
                  <div className="fg-qr-wrap">
                    <img
                      src={`data:image/svg+xml;utf8,${encodeURIComponent(qrSvgState)}`}
                      alt="Authenticator QR code"
                      className="fg-qr-code"
                    />
                  </div>
                )}
                <div className="fg-fo-section" style={{ background: 'var(--fg-surface-muted)' }}>
                  <div style={{ fontSize: '0.75rem', opacity: 0.75 }}>TOTP Secret</div>
                  <code style={{ fontSize: '0.95rem', fontWeight: 600 }}>{secretState}</code>
                  {qrUriState && (
                    <div style={{ marginTop: '0.5rem', fontSize: '0.75rem', wordBreak: 'break-all', opacity: 0.8 }}>
                      URI: <code>{qrUriState}</code>
                    </div>
                  )}
                </div>
                <div style={{ display: 'flex', gap: '0.5rem', alignItems: 'flex-end', flexWrap: 'wrap' }}>
                  <div className="fg-fo-field" style={{ maxWidth: '14rem' }}>
                    <label htmlFor="fg-totp-confirm" className="fg-fo-label">
                      Confirmation Code
                    </label>
                    <input
                      id="fg-totp-confirm"
                      type="text"
                      inputMode="numeric"
                      className="fg-fo-input"
                      placeholder="000000"
                      value={totpCode}
                      onChange={(e) => setTotpCode(e.target.value)}
                    />
                  </div>
                  <button
                    type="button"
                    className="fg-ac-btn"
                    data-color="primary"
                    disabled={savingMfa || !totpCode.trim()}
                    onClick={() => void runMfaAction('confirm')}
                  >
                    Confirm &amp; Enable
                  </button>
                </div>
              </div>
            )}

            {codes.length > 0 && (
              <div style={{ marginTop: '1rem' }}>
                <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: '0.5rem' }}>
                  <strong style={{ fontSize: '0.875rem' }}>Recovery Codes</strong>
                  <div style={{ display: 'flex', gap: '0.4rem' }}>
                    <button
                      type="button"
                      className="fg-ac-btn fg-btn-xs"
                      onClick={() => void copyTextToClipboard(codes.join('\n'))}
                    >
                      <FilagoIcon name="heroicon-o-clipboard" size={13} />
                      <span>Copy all</span>
                    </button>
                    <button
                      type="button"
                      className="fg-ac-btn fg-btn-xs"
                      disabled={savingMfa}
                      onClick={() => void runMfaAction('regenerate')}
                    >
                      Regenerate
                    </button>
                  </div>
                </div>
                <div className="fg-recovery-codes">
                  {codes.map((code) => (
                    <code key={code} className="fg-recovery-code">
                      {code}
                    </code>
                  ))}
                </div>
              </div>
            )}

            {mfaActive && (
              <div style={{ marginTop: '1rem', display: 'flex', gap: '0.5rem', alignItems: 'flex-end', flexWrap: 'wrap' }}>
                <div className="fg-fo-field" style={{ maxWidth: '16rem' }}>
                  <label htmlFor="fg-mfa-disable-pw" className="fg-fo-label">
                    Current Password
                  </label>
                  <input
                    id="fg-mfa-disable-pw"
                    type="password"
                    autoComplete="current-password"
                    className="fg-fo-input"
                    placeholder="Confirm your password"
                    value={disableMfaPassword}
                    onChange={(e) => setDisableMfaPassword(e.target.value)}
                  />
                </div>
                <button
                  type="button"
                  className="fg-ac-btn"
                  data-color="danger"
                  disabled={savingMfa || !disableMfaPassword.trim()}
                  onClick={() => void runMfaAction('disable')}
                >
                  Disable Two-Factor Authentication
                </button>
              </div>
            )}
          </section>
        )}
      </div>
    </PanelLayout>
  );
}

// -----------------------------------------------------------------------------
// TenantFormPage (Filago/TenantForm — Workspace Registration & Settings)
// -----------------------------------------------------------------------------

export interface TenantFormPageProps {
  filago: SharedProps;
  title?: string;
  mode?: 'register' | 'profile';
  submit_url: string;
  method?: string;
  redirect_url?: string;
  schema?: SchemaPayload;
  errors?: Record<string, string[]>;
  csrf_token?: string;
}

export function TenantFormPage({
  filago,
  title,
  mode = 'profile',
  submit_url,
  method,
  redirect_url,
  schema,
  errors: initialErrors = {},
  csrf_token,
}: TenantFormPageProps) {
  const router = useFilagoRouter();
  const effectiveMethod = method ?? (mode === 'register' ? 'post' : 'put');
  const heading = title ?? (mode === 'register' ? 'Register Workspace' : 'Workspace Settings');

  const [state, setState] = useState<Record<string, unknown>>(
    schema?.state ?? {
      name: filago.auth.tenant?.name ?? '',
      slug: filago.auth.tenant?.slug ?? '',
    },
  );
  const [errors, setErrors] = useState<Record<string, string[]>>(initialErrors);
  const [formError, setFormError] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [notifications, setNotifications] = useState<Notification[]>([]);

  const endpoints = useMemo(
    () => createFilagoEndpoints(filago.panel, filago.auth),
    [filago.panel, filago.auth],
  );

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setFormError('');
    setSubmitting(true);
    try {
      const res = await fetch(submit_url, {
        method: effectiveMethod.toUpperCase(),
        credentials: 'same-origin',
        headers: {
          'Content-Type': 'application/json',
          Accept: 'application/json',
          'X-Requested-With': 'XMLHttpRequest',
          ...csrfHeaders(),
          ...(csrf_token ? { 'X-CSRF-TOKEN': csrf_token } : {}),
        },
        body: JSON.stringify({ state, ...state }),
      });
      const body = (await res.json().catch(() => ({}))) as {
        errors?: Record<string, string[]>;
        redirect_url?: string;
        slug?: string;
        error?: string;
      };
      if (res.status === 422 || body.errors) {
        setErrors(body.errors ?? {});
        setSubmitting(false);
        return;
      }
      if (!res.ok) {
        setFormError(body.error || `Save failed with HTTP ${res.status}.`);
        setSubmitting(false);
        return;
      }
      const dest =
        redirect_url ||
        body.redirect_url ||
        (body.slug ? `${filago.panel.path.replace(/\/$/, '')}/${body.slug}` : '');
      if (dest) {
        router.visit(dest);
      } else {
        setSubmitting(false);
        setNotifications((prev) => [...prev, makeToast('Workspace saved.', 'success')]);
      }
    } catch (err) {
      setFormError((err as Error).message);
      setSubmitting(false);
    }
  };

  return (
    <PanelLayout filago={filago} title={heading} notifications={notifications}>
      <form onSubmit={handleSubmit} className="fg-fo-section" style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
        {schema ? (
          <SchemaRenderer
            nodes={schema.nodes}
            state={state}
            errors={errors}
            onChange={(_p, _v, next) => setState(next)}
            onUpload={makeUploadFn(endpoints.uploadsStage)}
            onDeleteUpload={makeDeleteUploadFn(endpoints.uploadsDelete)}
            uploadPreviewBaseUrl={endpoints.uploadsPreview}
          />
        ) : (
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(2, minmax(0, 1fr))', gap: '1rem' }}>
            <div className="fg-fo-field">
              <label htmlFor="fg-tenant-name" className="fg-fo-label">
                Workspace Name
              </label>
              <input
                id="fg-tenant-name"
                name="name"
                className="fg-fo-input"
                value={String(state.name ?? '')}
                onChange={(e) => setState((prev) => ({ ...prev, name: e.target.value }))}
                required
              />
              {(errors.name ?? []).map((err, i) => (
                <span key={i} className="fg-fo-error" role="alert">
                  {err}
                </span>
              ))}
            </div>
            <div className="fg-fo-field">
              <label htmlFor="fg-tenant-slug" className="fg-fo-label">
                Slug
              </label>
              <input
                id="fg-tenant-slug"
                name="slug"
                className="fg-fo-input"
                value={String(state.slug ?? '')}
                onChange={(e) => setState((prev) => ({ ...prev, slug: e.target.value }))}
                required
              />
              {(errors.slug ?? []).map((err, i) => (
                <span key={i} className="fg-fo-error" role="alert">
                  {err}
                </span>
              ))}
            </div>
          </div>
        )}

        {formError && (
          <p role="alert" className="fg-fo-error">
            {formError}
          </p>
        )}

        <div style={{ display: 'flex', justifyContent: 'flex-end' }}>
          <button type="submit" className="fg-ac-btn" data-color="primary" disabled={submitting}>
            {submitting
              ? 'Saving…'
              : mode === 'register'
                ? 'Create workspace'
                : 'Save workspace'}
          </button>
        </div>
      </form>
    </PanelLayout>
  );
}

// -----------------------------------------------------------------------------
// CustomPage (Filago/CustomPage — optional schema, header_actions, header/footer widgets)
// -----------------------------------------------------------------------------

export interface CustomPageProps {
  filago: SharedProps;
  title?: string;
  schema?: SchemaPayload;
  submit_url?: string;
  method?: string;
  header_actions?: ActionDescriptor[];
  header_widgets?: WidgetPayload[];
  footer_widgets?: WidgetPayload[];
  children?: React.ReactNode;
}

export function CustomPage({
  filago,
  title = 'Page',
  schema,
  submit_url,
  method = 'post',
  header_actions = [],
  header_widgets = [],
  footer_widgets = [],
  children,
}: CustomPageProps) {
  const router = useFilagoRouter();
  const [state, setState] = useState<Record<string, unknown>>(schema?.state ?? {});
  const [nodes, setNodes] = useState<SchemaNode[]>(schema?.nodes ?? []);
  const [errors, setErrors] = useState<Record<string, string[]>>({});
  const [layers, setLayers] = useState<readonly ActiveModalLayer[]>([]);
  const [notifications, setNotifications] = useState<Notification[]>([]);
  const [submitting, setSubmitting] = useState(false);
  const [isDirty, setIsDirty] = useState(false);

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

  useEffect(() => {
    if (!filago.panel.unsaved_changes_alerts || !isDirty || typeof window === 'undefined') {
      return;
    }
    const onBeforeUnload = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = '';
    };
    window.addEventListener('beforeunload', onBeforeUnload);
    return () => window.removeEventListener('beforeunload', onBeforeUnload);
  }, [filago.panel.unsaved_changes_alerts, isDirty]);

  const openAction = async (act: ActionDescriptor) => {
    if (act.url && !act.opens_modal) {
      router.visit(act.url);
      return;
    }
    if (!act.opens_modal || !schema?.context_token) return;
    try {
      actionClient.clear();
      await actionClient.mount({
        contextToken: schema.context_token,
        frame: { action: act.name },
      });
      setLayers([...actionClient.stack]);
    } catch (err) {
      setNotifications((prev) => [...prev, makeToast((err as Error).message, 'danger')]);
    }
  };

  const submitPageForm = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!submit_url) return;
    setSubmitting(true);
    try {
      const res = await fetch(submit_url, {
        method: method.toUpperCase(),
        credentials: 'same-origin',
        headers: {
          'Content-Type': 'application/json',
          Accept: 'application/json',
          ...csrfHeaders(),
        },
        body: JSON.stringify({ state }),
      });
      const body = (await res.json().catch(() => ({}))) as { errors?: Record<string, string[]> };
      if (res.status === 422 || body.errors) {
        setErrors(body.errors ?? {});
      } else if (res.ok) {
        setErrors({});
        setIsDirty(false);
        setNotifications((prev) => [...prev, makeToast('Saved.', 'success')]);
      }
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <PanelLayout
      filago={filago}
      title={title}
      hasUnsavedChanges={isDirty}
      notifications={notifications}
      headerActions={renderHeaderActionButtons(
        header_actions,
        (act) => void openAction(act),
        (url) => router.visit(url),
      )}
    >
      <WidgetGrid
        widgets={header_widgets}
        reverbChannel={filago.panel.reverb.panel_channel}
      />

      {schema && (
        <form onSubmit={submitPageForm} style={{ marginBottom: '1.5rem' }}>
          <SchemaRenderer
            nodes={nodes}
            state={state}
            errors={errors}
            onChange={(_p, _v, next) => {
              setState(next);
              setIsDirty(true);
            }}
            onTriggerAction={(frame) => {
              if (!schema.context_token) return;
              actionClient.clear();
              void actionClient
                .mount({ contextToken: schema.context_token, frame })
                .then(() => setLayers([...actionClient.stack]));
            }}
            onUpload={makeUploadFn(endpoints.uploadsStage)}
            onDeleteUpload={makeDeleteUploadFn(endpoints.uploadsDelete)}
            uploadPreviewBaseUrl={endpoints.uploadsPreview}
          />
          {submit_url && (
            <div style={{ display: 'flex', justifyContent: 'flex-end', marginTop: '1rem' }}>
              <button type="submit" className="fg-ac-btn" data-color="primary" disabled={submitting}>
                {submitting ? 'Saving…' : 'Save'}
              </button>
            </div>
          )}
        </form>
      )}

      {children}

      <div style={{ marginTop: '1.5rem' }}>
        <WidgetGrid
          widgets={footer_widgets}
          reverbChannel={filago.panel.reverb.panel_channel}
        />
      </div>

      <ActionModalStack
        layers={layers}
        translations={filago.panel.translations}
        evaluateUrl={endpoints.schemaEvaluate}
        optionsUrl={endpoints.schemaOptions}
        validateStepUrl={endpoints.schemaValidateStep}
        headers={csrfHeaders()}
        onCloseTop={() => {
          actionClient.pop();
          setLayers([...actionClient.stack]);
        }}
        onSubmitTop={async (modalState) => {
          const res = await actionClient.submit(modalState);
          if (res.outcome.notifications?.length) {
            setNotifications((prev) => [...prev, ...res.outcome.notifications!]);
          }
          if (actionClient.stack.length === 0) {
            if (res.outcome.parent_state_patch) {
              setState((prev) => applyStatePatch(prev, res.outcome.parent_state_patch));
            }
            if (res.outcome.parent_node_patches) {
              setNodes((prev) => applyNodePatches(prev, res.outcome.parent_node_patches));
            }
          }
          setLayers([...actionClient.stack]);
        }}
        onLayerPatch={(idx, patch) => {
          actionClient.patchLayer(idx, patch);
          setLayers([...actionClient.stack]);
        }}
        onLayerStateChange={(idx, nextState) => {
          actionClient.patchLayer(idx, { state: nextState });
          setLayers([...actionClient.stack]);
        }}
      />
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
  'Filago/Profile': ProfilePage as unknown as FilagoPageComponent,
  'Filago/TenantForm': TenantFormPage as unknown as FilagoPageComponent,
  'Filago/CustomPage': CustomPage as unknown as FilagoPageComponent,
};
