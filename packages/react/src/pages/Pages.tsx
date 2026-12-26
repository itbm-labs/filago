import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  SchemaEvaluatorClient,
  applyNodePatches,
  applyStatePatch,
  csrfHeaders,
  type ActionDescriptor,
  type ColorPalette,
  type SchemaNode,
  type SchemaPayload,
  type SharedProps,
  type TablePayload,
  type WidgetPayload,
} from '@filago/core';
import { PanelLayout } from '../shell/PanelLayout.js';
import { SchemaRenderer, type SchemaRendererProps } from '../schema/SchemaRenderer.js';
import { TableRenderer } from '../table/TableRenderer.js';
import { WidgetGrid } from '../widget/WidgetGrid.js';
import { ActionModalStack } from '../action/ActionModalStack.js';
import { ActionButton } from '../components/ActionButton.js';
import { FilagoIcon } from '../components/Icon.js';
import { Badge, SpaLink } from '../components/primitives.js';
import { buildThemeVariables, copyTextToClipboard } from '../utils/helpers.js';
import type { FilagoPageComponent } from '../registry.js';
import { RelationSection, type RelationTab } from './RelationSection.js';
import {
  FieldErrors,
  LabelledInput,
  buildUpdatedUrl,
  failureMessage,
  makeToast,
  requestJson,
  singularizeTitle,
  usePanelPage,
  useUnsavedChangesWarning,
  type PageResponseBody,
} from './support.js';
import { useTableMutations, useTableQueryHandlers } from './tableState.js';
import { useActionStack } from './useActionStack.js';

export type { RelationTab } from './RelationSection.js';

function HeaderActions({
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

function PageWidgets({
  filago,
  widgets,
  footer = false,
}: {
  filago: SharedProps;
  widgets: WidgetPayload[];
  footer?: boolean;
}) {
  if (widgets.length === 0) return null;
  const grid = <WidgetGrid widgets={widgets} reverbChannel={filago.panel.reverb.panel_channel} />;
  return footer ? <div style={{ marginTop: '1.5rem' }}>{grid}</div> : grid;
}

/** Serializes a dashboard filter value for the query string. */
function filterQueryValue(value: unknown): string | null {
  if (value === null || value === undefined || value === '') return null;
  return typeof value === 'object' ? JSON.stringify(value) : String(value);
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
  const page = usePanelPage(filago);
  const { router } = page;
  const [filterState, setFilterState] = useState<Record<string, unknown>>(
    filters_schema?.state ?? {},
  );
  const actions = useActionStack(page, {
    contextToken: context_token || filters_schema?.context_token,
    keyBindingActions: header_actions,
    onSettled: ({ type, reload_props }) => {
      if (type === 'reload' || (type === 'close' && reload_props?.length)) {
        router.reload({ only: reload_props, preserveState: true, preserveScroll: true });
      }
    },
  });

  useEffect(() => {
    if (filters_schema?.state) setFilterState(filters_schema.state);
  }, [filters_schema?.state]);

  const deferredWidgets = Object.entries(deferredProps)
    .filter(([key, value]) => key.startsWith('widget_') && value && typeof value === 'object')
    .map(([, value]) => value as WidgetPayload);

  const changeFilters = (next: Record<string, unknown>) => {
    setFilterState(next);
    const url = buildUpdatedUrl(
      Object.fromEntries(
        Object.entries(next).map(([key, value]) => [key, filterQueryValue(value)]),
      ),
      false,
    );
    if (url) router.visit(url, { preserveState: true, preserveScroll: true, replace: true });
  };

  return (
    <PanelLayout
      filago={filago}
      title={title}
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
            nodes={filters_schema.nodes}
            state={filterState}
            onChange={(_path, _value, next) => changeFilters(next)}
          />
        </div>
      )}
      <PageWidgets filago={filago} widgets={[...widgets, ...deferredWidgets]} />
      <ActionModalStack {...actions.modalProps} />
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
  const page = usePanelPage(filago);
  const { router, endpoints, notify } = page;
  const [tableState, setTableState] = useState<TablePayload>(table);
  const [actionError, setActionError] = useState('');

  useEffect(() => {
    setTableState(table);
  }, [table]);

  const queryHandlers = useTableQueryHandlers(tableState, (updates, resetPage) => {
    const url = buildUpdatedUrl(updates, resetPage);
    if (url) router.visit(url, { preserveState: true, preserveScroll: true });
  });
  const mutations = useTableMutations({
    table: tableState,
    cellUrl: endpoints.tableCell,
    reorderUrl: endpoints.tableReorder,
    updateTable: setTableState,
    notify,
  });
  const actions = useActionStack(page, {
    contextToken: tableState.context_token,
    tableQuery: tableState.query,
    keyBindingActions: [...header_actions, ...(tableState.header_actions ?? [])],
    onErrorChange: setActionError,
    onSettled: ({ type, reload_props }) => {
      if (type !== 'close' && type !== 'reload') return;
      const only = reload_props?.length ? reload_props : ['table'];
      router.reload({ only, preserveState: true, preserveScroll: true });
    },
  });

  return (
    <PanelLayout
      filago={filago}
      title={title}
      notifications={page.notifications}
      headerActions={
        <>
          <HeaderActions
            actions={header_actions}
            onTrigger={actions.trigger}
            onNavigate={(url) => router.visit(url)}
          />
          {can_create && create_url && (
            <SpaLink
              href={create_url}
              className="fg-ac-btn"
              data-color="primary"
              onVisit={(url) => router.visit(url)}
            >
              <FilagoIcon name="heroicon-o-plus" size={16} />
              <span>New {singularizeTitle(title)}</span>
            </SpaLink>
          )}
        </>
      }
    >
      <PageWidgets filago={filago} widgets={header_widgets} />

      {actionError && (
        <p role="alert" className="fg-fo-error" style={{ marginBottom: '0.75rem' }}>
          {actionError}
        </p>
      )}

      <TableRenderer
        table={tableState}
        translations={filago.panel.translations}
        {...queryHandlers}
        {...mutations}
        onRowNavigate={(url) => router.visit(url)}
        onPoll={() => router.reload({ only: ['table'], preserveState: true, preserveScroll: true })}
        onActionClick={actions.trigger}
      />

      <PageWidgets filago={filago} widgets={footer_widgets} footer />
      <ActionModalStack {...actions.modalProps} />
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
  const page = usePanelPage(filago);
  const { router, endpoints, uploads, notify } = page;
  const [state, setState] = useState<Record<string, unknown>>(schema.state ?? {});
  const [nodes, setNodes] = useState<SchemaNode[]>(schema.nodes ?? []);
  const [errors, setErrors] = useState<Record<string, string[]>>(initialErrors);
  const [announcements, setAnnouncements] = useState<string[]>([]);
  const [submitting, setSubmitting] = useState(false);
  const [formError, setFormError] = useState('');
  const [isDirty, setIsDirty] = useState(false);
  const warnBeforeLeaving = Boolean(filago.panel.unsaved_changes_alerts) && isDirty;
  useUnsavedChangesWarning(warnBeforeLeaving);

  // The evaluator lives as long as the page, so it uses the first schema of the page.
  const initialSchemaRef = useRef(schema);
  const evaluator = useMemo(
    () =>
      new SchemaEvaluatorClient(
        {
          evaluateUrl: endpoints.schemaEvaluate,
          optionsUrl: endpoints.schemaOptions,
          validateStepUrl: endpoints.schemaValidateStep,
          headers: csrfHeaders(),
          initialState: initialSchemaRef.current.state,
        },
        initialSchemaRef.current.revision ?? 1,
      ),
    [endpoints.schemaEvaluate, endpoints.schemaOptions, endpoints.schemaValidateStep],
  );
  useEffect(() => () => evaluator.cancel(), [evaluator]);

  const actions = useActionStack(page, {
    contextToken: schema.context_token,
    keyBindingActions: header_actions,
    onErrorChange: setFormError,
    onSettled: (outcome, stackIsEmpty) => {
      // A modal such as "create option" can change this form when the last layer closes.
      if (stackIsEmpty && outcome.parent_state_patch) {
        setState((prev) => applyStatePatch(prev, outcome.parent_state_patch));
        setIsDirty(true);
      }
      if (stackIsEmpty) setNodes((prev) => applyNodePatches(prev, outcome.parent_node_patches));
      if (outcome.type === 'redirect') setIsDirty(false);
      if (outcome.type === 'reload') router.reload({ only: outcome.reload_props });
    },
  });

  const evaluateLive = (path: string, node: SchemaNode, nextState: Record<string, unknown>) => {
    if (!node.live || !schema.context_token) return;
    const event = node.live.mode === 'blur' ? 'blur' : 'change';
    void evaluator
      .evaluate({
        contextToken: schema.context_token,
        triggerPath: path,
        triggerEvent: event,
        dirtyPaths: [path],
        state: nextState,
        debounceMs: event === 'blur' ? 0 : (node.live.debounce_ms ?? 0),
      })
      .then((resp) => {
        if (!resp) return;
        setState((prev) => applyStatePatch(prev, resp.state_patch));
        setNodes((prev) => applyNodePatches(prev, resp.node_patches));
        if (resp.errors) setErrors((prev) => ({ ...prev, ...resp.errors }));
        if (resp.a11y_announcements) setAnnouncements(resp.a11y_announcements);
      })
      .catch((err: Error) => setFormError(err.message));
  };

  const handleChange: SchemaRendererProps['onChange'] = (path, _value, nextState, node) => {
    setState(nextState);
    setIsDirty(true);
    setErrors((prev) => {
      if (!prev[path]) return prev;
      const next = { ...prev };
      delete next[path];
      return next;
    });
    if (node.live?.mode !== 'blur') evaluateLive(path, node, nextState);
  };

  const handleBlur = (path: string, node: SchemaNode) => {
    if (node.live?.mode === 'blur') evaluateLive(path, node, state);
  };

  const resetForm = () => {
    setState(schema.state ?? {});
    setNodes(schema.nodes ?? []);
    setErrors({});
    evaluator.resetState(schema.state);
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
      const { res, body } = await requestJson(submit_url, method, { state }, csrf_token);
      if (res.status === 422 || body.errors) {
        setErrors(body.errors ?? {});
        return;
      }
      if (!res.ok) {
        setFormError(failureMessage(res, body, 'Save failed'));
        return;
      }
      setIsDirty(false);
      const destination = redirect_url || body.redirect_url;
      if (createAnother) {
        resetForm();
        notify(makeToast('Created successfully. Ready for another record.'));
      } else if (destination) {
        router.visit(destination);
      } else if (body.key) {
        router.visit(`${submit_url.replace(/\/$/, '')}/${encodeURIComponent(body.key)}`);
      } else {
        router.reload();
      }
    } catch (err) {
      setFormError((err as Error).message);
    } finally {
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

  const cancel = () => {
    if (
      warnBeforeLeaving &&
      !window.confirm('You have unsaved changes. Leave this page anyway?')
    ) {
      return;
    }
    router.visit(resolvedCancelUrl);
  };

  return (
    <PanelLayout
      filago={filago}
      title={title}
      hasUnsavedChanges={isDirty}
      notifications={page.notifications}
      headerActions={
        <HeaderActions
          actions={header_actions}
          onTrigger={actions.trigger}
          onNavigate={(url) => router.visit(url)}
        />
      }
    >
      <PageWidgets filago={filago} widgets={header_widgets} />

      <form
        onSubmit={(e) => {
          e.preventDefault();
          void runSubmit(false);
        }}
        method="post"
      >
        <SchemaRenderer
          {...uploads}
          nodes={nodes}
          state={state}
          errors={errors}
          announcements={announcements}
          onChange={handleChange}
          onBlur={handleBlur}
          onTriggerAction={(frame) => void actions.open(frame)}
          onSearchOptions={
            schema.context_token
              ? (path, search) => evaluator.searchOptions(schema.context_token, path, search)
              : undefined
          }
          onValidateWizardStep={
            schema.context_token
              ? (wizardId, stepIndex, stepState) =>
                  evaluator.validateWizardStep({
                    contextToken: schema.context_token,
                    wizardId,
                    stepIndex,
                    state: stepState,
                  })
              : undefined
          }
        />

        {formError && (
          <p role="alert" className="fg-fo-error" style={{ marginTop: '0.75rem' }}>
            {formError}
          </p>
        )}

        <div className="fg-form-actions">
          <SpaLink href={resolvedCancelUrl} className="fg-ac-btn" onVisit={cancel}>
            Cancel
          </SpaLink>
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

      <RelationSection page={page} relations={relation_managers} />
      <PageWidgets filago={filago} widgets={footer_widgets} footer />
      <ActionModalStack {...actions.modalProps} />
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
  const page = usePanelPage(filago);
  const { router, notify } = page;
  const [deleting, setDeleting] = useState(false);
  const actions = useActionStack(page, {
    contextToken: infolist.context_token,
    keyBindingActions: header_actions,
    onSettled: ({ type, reload_props }) => {
      if (type === 'close' || type === 'reload') {
        router.reload({ only: reload_props?.length ? reload_props : undefined });
      }
    },
  });

  const removeRecord = async () => {
    if (!delete_url || !window.confirm('Delete this record?')) return;
    setDeleting(true);
    try {
      const { res, body } = await requestJson(delete_url, 'delete');
      if (!res.ok) throw new Error(failureMessage(res, body, 'Delete failed'));
      router.visit(index_url || filago.panel.path);
    } catch (err) {
      notify(makeToast((err as Error).message, 'danger'));
      setDeleting(false);
    }
  };

  return (
    <PanelLayout
      filago={filago}
      title={title}
      notifications={page.notifications}
      headerActions={
        <>
          <HeaderActions
            actions={header_actions}
            onTrigger={actions.trigger}
            onNavigate={(url) => router.visit(url)}
          />
          {can_edit && edit_url && (
            <SpaLink
              href={edit_url}
              className="fg-ac-btn"
              data-color="primary"
              onVisit={(url) => router.visit(url)}
            >
              <FilagoIcon name="heroicon-o-pencil-square" size={15} />
              <span>Edit</span>
            </SpaLink>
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
      <PageWidgets filago={filago} widgets={header_widgets} />

      <SchemaRenderer
        nodes={infolist.nodes}
        state={infolist.state ?? {}}
        onTriggerAction={(frame) => void actions.open(frame)}
      />

      <RelationSection page={page} relations={relation_managers} />
      <PageWidgets filago={filago} widgets={footer_widgets} footer />
      <ActionModalStack {...actions.modalProps} />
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

interface MfaSetup {
  secret: string;
  qrUri: string;
  qrSvg: string;
}

function readMfaSetup(body: PageResponseBody): MfaSetup {
  const text = (value: unknown) => (typeof value === 'string' ? value : '');
  return {
    secret: text(body.secret),
    qrUri: text(body.provisioning_uri) || text(body.qr_uri),
    qrSvg: text(body.qr_svg),
  };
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
  const [enrolment, setEnrolment] = useState<MfaSetup>(readMfaSetup({}));
  const [enrolCode, setEnrolCode] = useState('');
  const [enrolRecoveryCodes, setEnrolRecoveryCodes] = useState<string[]>([]);
  const [enrolRedirectUrl, setEnrolRedirectUrl] = useState('');
  const [mfaBusy, setMfaBusy] = useState(false);
  const [mfaNotice, setMfaNotice] = useState('');
  const [mfaError, setMfaError] = useState('');

  const supportsEmailOtp = Boolean(mfa_email_otp_url) && mfa_methods.includes('email_otp');

  /** Runs one MFA request with the busy state and the error message. */
  const runMfaRequest = async (
    url: string,
    payload: Record<string, unknown>,
    failure: string,
    onSuccess: (body: PageResponseBody) => void,
  ) => {
    setMfaBusy(true);
    setMfaError('');
    try {
      const { res, body } = await requestJson(url, 'post', payload, csrf_token);
      if (res.ok) onSuccess(body);
      else setMfaError(failureMessage(res, body, failure));
    } catch (err) {
      setMfaError((err as Error).message || failure);
    } finally {
      setMfaBusy(false);
    }
  };

  const startMfaEnrolment = async () => {
    if (!mfa_setup_url) return;
    await runMfaRequest(mfa_setup_url, {}, 'MFA setup failed.', (body) => {
      setEnrolment(readMfaSetup(body));
    });
  };

  const confirmMfaEnrolment = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!mfa_enable_url) return;
    const payload = { secret: enrolment.secret, code: enrolCode };
    await runMfaRequest(mfa_enable_url, payload, 'Verification failed.', (body) => {
      const codes = Array.isArray(body.recovery_codes) ? body.recovery_codes.map(String) : [];
      if (codes.length > 0) {
        setEnrolRecoveryCodes(codes);
        setEnrolRedirectUrl(body.redirect_url ?? '');
        setMfaNotice('Two-factor authentication is now enabled. Save your recovery codes below.');
      } else if (body.redirect_url) {
        window.location.assign(body.redirect_url);
      }
    });
  };

  const sendEmailOtp = async () => {
    if (!mfa_email_otp_url) return;
    setMfaNotice('');
    await runMfaRequest(mfa_email_otp_url, {}, 'Could not send email code.', () => {
      setUseRecoveryCode(false);
      setMfaMethod('email_otp');
      setMfaNotice('A 6-digit verification code has been sent to your email.');
    });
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

  const fieldErrors = (name: string) => normalizeErrorList(errors[name]);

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
            ) : !enrolment.secret ? (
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
                {enrolment.qrSvg && (
                  <div className="fg-qr-wrap">
                    <img
                      src={`data:image/svg+xml;utf8,${encodeURIComponent(enrolment.qrSvg)}`}
                      alt="Authenticator setup QR code"
                      className="fg-qr-code"
                    />
                  </div>
                )}
                <div className="fg-fo-section" style={{ background: 'var(--fg-surface-muted)' }}>
                  <div style={{ fontSize: '0.75rem', opacity: 0.75 }}>TOTP Secret</div>
                  <code style={{ fontSize: '0.9rem', fontWeight: 600, wordBreak: 'break-all' }}>{enrolment.secret}</code>
                  {enrolment.qrUri && (
                    <div style={{ marginTop: '0.4rem', fontSize: '0.72rem', wordBreak: 'break-all', opacity: 0.8 }}>
                      <code>{enrolment.qrUri}</code>
                    </div>
                  )}
                </div>
                <LabelledInput
                  id="fg-mfa-enrol-code"
                  label="Confirmation Code"
                  inputMode="numeric"
                  autoComplete="one-time-code"
                  placeholder="000000"
                  value={enrolCode}
                  onChange={(e) => setEnrolCode(e.target.value)}
                  required
                />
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
                <LabelledInput
                  id="fg-mfa-code"
                  label={
                    useRecoveryCode
                      ? 'Recovery Code'
                      : mfaMethod === 'email_otp'
                        ? 'Email Verification Code'
                        : 'Verification Code'
                  }
                  name={useRecoveryCode ? 'recovery_code' : 'code'}
                  inputMode={useRecoveryCode ? 'text' : 'numeric'}
                  autoComplete={useRecoveryCode ? 'off' : 'one-time-code'}
                  placeholder={useRecoveryCode ? 'xxxx-xxxx' : '000000'}
                  required
                  errors={fieldErrors(useRecoveryCode ? 'recovery_code' : 'code')}
                />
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
                  <LabelledInput
                    id="fg-name"
                    label="Name"
                    name="name"
                    autoComplete="name"
                    required
                    errors={fieldErrors('name')}
                  />
                )}

                <LabelledInput
                  id="fg-email"
                  label="Email"
                  name="email"
                  type="email"
                  autoComplete="email"
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  required
                  errors={fieldErrors('email')}
                />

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
                    <FieldErrors errors={fieldErrors('password')} />
                  </div>
                )}

                {(mode === 'register' || (mode === 'password_reset' && Boolean(token))) && (
                  <LabelledInput
                    id="fg-password-confirm"
                    label="Confirm Password"
                    name="password_confirmation"
                    type={showPassword ? 'text' : 'password'}
                    autoComplete="new-password"
                    required
                    errors={fieldErrors('password_confirmation')}
                  />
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
  const page = usePanelPage(filago, status ? [makeToast(status)] : []);
  const { endpoints, uploads, notify } = page;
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
  const [setup, setSetup] = useState<MfaSetup>({
    secret: mfa_secret ?? '',
    qrUri: mfa_qr_uri ?? '',
    qrSvg: mfa_qr_svg ?? '',
  });
  const [codes, setCodes] = useState<string[]>(recovery_codes);
  const [errors, setErrors] = useState<Record<string, string[]>>(initialErrors);
  const [savingProfile, setSavingProfile] = useState(false);
  const [savingPassword, setSavingPassword] = useState(false);
  const [savingMfa, setSavingMfa] = useState(false);

  /** Sends one form of the page. It resolves to the response body only on success. */
  const save = async (
    setBusy: (busy: boolean) => void,
    url: string,
    method: string,
    payload: Record<string, unknown>,
    failure: string,
    showFieldErrors = true,
  ): Promise<PageResponseBody | null> => {
    setBusy(true);
    try {
      const { res, body } = await requestJson(url, method, payload, csrf_token);
      if (res.ok || (showFieldErrors && body.errors)) setErrors(body.errors ?? {});
      else notify(makeToast(failureMessage(res, body, failure), 'danger'));
      if (res.ok) return body;
    } catch (err) {
      notify(makeToast((err as Error).message || failure, 'danger'));
    } finally {
      setBusy(false);
    }
    return null;
  };

  const saveProfile = async (e: React.FormEvent) => {
    e.preventDefault();
    const payload = { state: profileState, ...profileState };
    const url = profile_url || endpoints.profile;
    if (await save(setSavingProfile, url, 'put', payload, 'Profile update failed')) {
      notify(makeToast('Profile updated.'));
    }
  };

  const savePassword = async (e: React.FormEvent) => {
    e.preventDefault();
    const url = password_url || `${endpoints.profile}/password`;
    if (await save(setSavingPassword, url, 'put', passwordState, 'Password update failed')) {
      setPasswordState({ current_password: '', password: '', password_confirmation: '' });
      notify(makeToast('Password updated.'));
    }
  };

  const runMfaAction = async (action: 'setup' | 'confirm' | 'disable' | 'regenerate') => {
    const payload: Record<string, unknown> = { action };
    if (action === 'confirm') {
      payload.code = totpCode;
      if (setup.secret) payload.secret = setup.secret;
    } else if (action === 'disable') {
      payload.password = disableMfaPassword;
    }
    const url = mfa_url || endpoints.mfa;
    const body = await save(setSavingMfa, url, 'post', payload, 'MFA request failed', false);
    if (!body) return;

    if (Array.isArray(body.recovery_codes)) setCodes(body.recovery_codes.map(String));
    switch (action) {
      case 'setup':
        setSetup(readMfaSetup(body));
        break;
      case 'confirm':
        setMfaActive(true);
        setTotpCode('');
        notify(makeToast('Two-factor authentication enabled.'));
        break;
      case 'disable':
        setMfaActive(false);
        setSetup(readMfaSetup({}));
        setDisableMfaPassword('');
        setCodes([]);
        notify(makeToast('Two-factor authentication disabled.', 'info'));
        break;
      case 'regenerate':
        notify(makeToast('Recovery codes regenerated.'));
        break;
    }
  };

  return (
    <PanelLayout filago={filago} title={title} notifications={page.notifications}>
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
                {...uploads}
              />
            ) : (
              <div style={{ display: 'grid', gridTemplateColumns: 'repeat(2, minmax(0, 1fr))', gap: '1rem' }}>
                <LabelledInput
                  id="fg-profile-name"
                  label="Name"
                  name="name"
                  value={String(profileState.name ?? '')}
                  onChange={(e) => setProfileState((p) => ({ ...p, name: e.target.value }))}
                  required
                  errors={errors.name}
                />
                <LabelledInput
                  id="fg-profile-email"
                  label="Email"
                  name="email"
                  type="email"
                  value={String(profileState.email ?? '')}
                  onChange={(e) => setProfileState((p) => ({ ...p, email: e.target.value }))}
                  required
                  errors={errors.email}
                />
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
              <LabelledInput
                id="fg-cur-pw"
                label="Current Password"
                type="password"
                value={passwordState.current_password}
                onChange={(e) =>
                  setPasswordState((p) => ({ ...p, current_password: e.target.value }))
                }
                required
                errors={errors.current_password}
              />
              <LabelledInput
                id="fg-new-pw"
                label="New Password"
                type="password"
                value={passwordState.password}
                onChange={(e) => setPasswordState((p) => ({ ...p, password: e.target.value }))}
                required
                errors={errors.password}
              />
              <LabelledInput
                id="fg-confirm-pw"
                label="Confirm Password"
                type="password"
                value={passwordState.password_confirmation}
                onChange={(e) =>
                  setPasswordState((p) => ({ ...p, password_confirmation: e.target.value }))
                }
                required
                errors={errors.password_confirmation}
              />
            </div>
            <div style={{ display: 'flex', justifyContent: 'flex-end' }}>
              <button type="submit" className="fg-ac-btn" data-color="primary" disabled={savingPassword}>
                {savingPassword ? 'Updating…' : 'Update password'}
              </button>
            </div>
          </form>
        </section>

        {(mfa_enabled || mfaActive || Boolean(setup.secret) || codes.length > 0) && (
          <section className="fg-fo-section" aria-label="Two-Factor Authentication">
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: '1rem' }}>
              <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem' }}>
                <FilagoIcon name="heroicon-o-shield-check" size={20} />
                <h2 className="fg-section-title">Two-Factor Authentication (TOTP)</h2>
              </div>
              <Badge color={mfaActive ? 'success' : 'gray'}>
                {mfaActive ? 'Enabled' : 'Not enabled'}
              </Badge>
            </div>

            {!mfaActive && !setup.secret && (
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

            {!mfaActive && setup.secret && (
              <div style={{ display: 'flex', flexDirection: 'column', gap: '0.85rem' }}>
                <p style={{ margin: 0, fontSize: '0.875rem' }}>
                  Scan the QR code or add the secret key to your authenticator app, then enter the 6-digit confirmation code below.
                </p>
                {setup.qrSvg && (
                  <div className="fg-qr-wrap">
                    <img
                      src={`data:image/svg+xml;utf8,${encodeURIComponent(setup.qrSvg)}`}
                      alt="Authenticator QR code"
                      className="fg-qr-code"
                    />
                  </div>
                )}
                <div className="fg-fo-section" style={{ background: 'var(--fg-surface-muted)' }}>
                  <div style={{ fontSize: '0.75rem', opacity: 0.75 }}>TOTP Secret</div>
                  <code style={{ fontSize: '0.95rem', fontWeight: 600 }}>{setup.secret}</code>
                  {setup.qrUri && (
                    <div style={{ marginTop: '0.5rem', fontSize: '0.75rem', wordBreak: 'break-all', opacity: 0.8 }}>
                      URI: <code>{setup.qrUri}</code>
                    </div>
                  )}
                </div>
                <div style={{ display: 'flex', gap: '0.5rem', alignItems: 'flex-end', flexWrap: 'wrap' }}>
                  <LabelledInput
                    id="fg-totp-confirm"
                    label="Confirmation Code"
                    style={{ maxWidth: '14rem' }}
                    inputMode="numeric"
                    placeholder="000000"
                    value={totpCode}
                    onChange={(e) => setTotpCode(e.target.value)}
                  />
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
                <LabelledInput
                  id="fg-mfa-disable-pw"
                  label="Current Password"
                  style={{ maxWidth: '16rem' }}
                  type="password"
                  autoComplete="current-password"
                  placeholder="Confirm your password"
                  value={disableMfaPassword}
                  onChange={(e) => setDisableMfaPassword(e.target.value)}
                />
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
  const page = usePanelPage(filago);
  const { router, uploads, notify } = page;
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

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setFormError('');
    setSubmitting(true);
    try {
      const { res, body } = await requestJson(
        submit_url,
        effectiveMethod,
        { state, ...state },
        csrf_token,
      );
      if (res.status === 422 || body.errors) {
        setErrors(body.errors ?? {});
        return;
      }
      if (!res.ok) {
        setFormError(failureMessage(res, body, 'Save failed'));
        return;
      }
      setErrors({});
      const dest =
        redirect_url ||
        body.redirect_url ||
        (body.slug ? `${filago.panel.path.replace(/\/$/, '')}/${body.slug}` : '');
      if (dest) router.visit(dest);
      else notify(makeToast('Workspace saved.'));
    } catch (err) {
      setFormError((err as Error).message);
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <PanelLayout filago={filago} title={heading} notifications={page.notifications}>
      <form onSubmit={handleSubmit} className="fg-fo-section" style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
        {schema ? (
          <SchemaRenderer
            nodes={schema.nodes}
            state={state}
            errors={errors}
            onChange={(_p, _v, next) => setState(next)}
            {...uploads}
          />
        ) : (
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(2, minmax(0, 1fr))', gap: '1rem' }}>
            <LabelledInput
              id="fg-tenant-name"
              label="Workspace Name"
              name="name"
              value={String(state.name ?? '')}
              onChange={(e) => setState((prev) => ({ ...prev, name: e.target.value }))}
              required
              errors={errors.name}
            />
            <LabelledInput
              id="fg-tenant-slug"
              label="Slug"
              name="slug"
              value={String(state.slug ?? '')}
              onChange={(e) => setState((prev) => ({ ...prev, slug: e.target.value }))}
              required
              errors={errors.slug}
            />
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
  const page = usePanelPage(filago);
  const { router, uploads, notify } = page;
  const [state, setState] = useState<Record<string, unknown>>(schema?.state ?? {});
  const [nodes, setNodes] = useState<SchemaNode[]>(schema?.nodes ?? []);
  const [errors, setErrors] = useState<Record<string, string[]>>({});
  const [submitting, setSubmitting] = useState(false);
  const [isDirty, setIsDirty] = useState(false);
  useUnsavedChangesWarning(Boolean(filago.panel.unsaved_changes_alerts) && isDirty);

  const actions = useActionStack(page, {
    contextToken: schema?.context_token,
    keyBindingActions: header_actions,
    onSettled: (outcome, stackIsEmpty) => {
      if (stackIsEmpty) {
        setState((prev) => applyStatePatch(prev, outcome.parent_state_patch));
        setNodes((prev) => applyNodePatches(prev, outcome.parent_node_patches));
      }
      if (outcome.type === 'reload') router.reload({ only: outcome.reload_props });
    },
  });

  const submitPageForm = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!submit_url) return;
    setSubmitting(true);
    try {
      const { res, body } = await requestJson(submit_url, method, { state });
      if (res.status === 422 || body.errors) {
        setErrors(body.errors ?? {});
        return;
      }
      if (!res.ok) throw new Error(failureMessage(res, body, 'Save failed'));
      setErrors({});
      setIsDirty(false);
      notify(makeToast('Saved.'));
    } catch (err) {
      notify(makeToast((err as Error).message, 'danger'));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <PanelLayout
      filago={filago}
      title={title}
      hasUnsavedChanges={isDirty}
      notifications={page.notifications}
      headerActions={
        <HeaderActions
          actions={header_actions}
          onTrigger={actions.trigger}
          onNavigate={(url) => router.visit(url)}
        />
      }
    >
      <PageWidgets filago={filago} widgets={header_widgets} />

      {schema && (
        <form onSubmit={submitPageForm} style={{ marginBottom: '1.5rem' }}>
          <SchemaRenderer
            {...uploads}
            nodes={nodes}
            state={state}
            errors={errors}
            onChange={(_path, _value, next) => {
              setState(next);
              setIsDirty(true);
            }}
            onTriggerAction={(frame) => void actions.open(frame)}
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

      <PageWidgets filago={filago} widgets={footer_widgets} footer />
      <ActionModalStack {...actions.modalProps} />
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
