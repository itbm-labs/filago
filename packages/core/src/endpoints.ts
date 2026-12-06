import type { AuthProps, PanelConfig } from './wire.js';

export interface FilagoEndpoints {
  base: string;
  search: string;
  schemaEvaluate: string;
  schemaOptions: string;
  schemaValidateStep: string;
  tableCell: string;
  tableReorder: string;
  relationTable: string;
  actionMount: string;
  actionSubmit: string;
  uploadsStage: string;
  uploadsPreview: string;
  uploadsDelete: string;
  exportDownload: string;
  importFailed: string;
  notifications: string;
  notificationsRead: string;
  logout: string;
  profile: string;
  mfa: string;
}

/**
 * Derives the canonical Filago sub-protocol URLs from the shared panel config
 * and active tenant. This keeps the React runtime independent of any extra
 * server-side URL props.
 */
export function createFilagoEndpoints(panel: PanelConfig, auth?: AuthProps): FilagoEndpoints {
  const panelPath = panel.path.replace(/\/$/, '');
  const tenant = auth?.tenant?.slug ? `/${auth.tenant.slug}` : '';
  const fallbackBase = `${panelPath}${tenant}`;
  const base = panel.upload_stage_url?.endsWith('/_uploads/stage')
    ? panel.upload_stage_url.slice(0, -'/_uploads/stage'.length)
    : fallbackBase;
  return {
    base,
    search: panel.global_search_url || `${base}/_search`,
    schemaEvaluate: `${base}/_schema/evaluate`,
    schemaOptions: `${base}/_schema/options`,
    schemaValidateStep: `${base}/_schema/validate-step`,
    tableCell: `${base}/_table/cell`,
    tableReorder: `${base}/_table/reorder`,
    relationTable: `${base}/_relation/table`,
    actionMount: `${base}/_action/mount`,
    actionSubmit: `${base}/_action/submit`,
    uploadsStage: panel.upload_stage_url || `${base}/_uploads/stage`,
    uploadsPreview: `${base}/_uploads/preview`,
    uploadsDelete: `${base}/_uploads`,
    exportDownload: `${base}/_exports/download`,
    importFailed: `${base}/_imports/failed`,
    notifications: `${base}/_notifications`,
    notificationsRead: `${base}/_notifications/read`,
    logout: auth?.logout_url || panel.auth_urls?.logout || `${panelPath}/logout`,
    profile: auth?.profile_url || panel.auth_urls?.profile || `${base}/profile`,
    mfa: panel.auth_urls?.mfa || `${panelPath}/mfa`,
  };
}

/**
 * Returns CSRF headers suitable for browser fetch() calls. Laravel Go writes a
 * readable XSRF-TOKEN cookie for the web middleware group; browser fetch does
 * not forward it automatically, so the React runtime forwards it explicitly.
 */
export function csrfHeaders(): Record<string, string> {
  if (typeof document === 'undefined' || !document.cookie) return {};
  const prefix = 'XSRF-TOKEN=';
  for (const part of document.cookie.split(';')) {
    const cookie = part.trim();
    if (cookie.startsWith(prefix)) {
      return { 'X-XSRF-TOKEN': decodeURIComponent(cookie.slice(prefix.length)) };
    }
  }
  return {};
}
