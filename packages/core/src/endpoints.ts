import type { AuthProps, PanelConfig } from './wire.js';

export interface FilagoEndpoints {
  base: string;
  search: string;
  schemaEvaluate: string;
  schemaOptions: string;
  tableCell: string;
  tableReorder: string;
  actionMount: string;
  actionSubmit: string;
  uploadsStage: string;
  uploadsPreview: string;
  notifications: string;
  notificationsRead: string;
}

/**
 * Derives the canonical Filago sub-protocol URLs from the shared panel config
 * and active tenant. This keeps the React runtime independent of any extra
 * server-side URL props.
 */
export function createFilagoEndpoints(panel: PanelConfig, auth?: AuthProps): FilagoEndpoints {
  const tenant = auth?.tenant?.slug ? `/${auth.tenant.slug}` : '';
  const base = `${panel.path.replace(/\/$/, '')}${tenant}`;
  return {
    base,
    search: panel.global_search_url || `${base}/_search`,
    schemaEvaluate: `${base}/_schema/evaluate`,
    schemaOptions: `${base}/_schema/options`,
    tableCell: `${base}/_table/cell`,
    tableReorder: `${base}/_table/reorder`,
    actionMount: `${base}/_action/mount`,
    actionSubmit: `${base}/_action/submit`,
    uploadsStage: `${base}/_uploads/stage`,
    uploadsPreview: `${base}/_uploads/preview`,
    notifications: `${base}/_notifications`,
    notificationsRead: `${base}/_notifications/read`,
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
