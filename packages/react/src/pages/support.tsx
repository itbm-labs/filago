import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  createFilagoEndpoints,
  csrfHeaders,
  deleteStagedUpload,
  extractErrorMessage,
  safeParseJson,
  sendJson,
  stageUpload,
  type Notification,
  type SharedProps,
} from '@filago/core';
import type { SchemaRendererProps } from '../schema/SchemaRenderer.js';
import { useFilagoRouter } from '../registry.js';

export function buildUpdatedUrl(
  updates: Record<string, string | null | undefined>,
  resetPage = true,
): string | null {
  if (typeof window === 'undefined') return null;
  const url = new URL(window.location.href);
  if (resetPage) {
    url.searchParams.delete('page');
    url.searchParams.delete('cursor');
  }
  for (const [key, value] of Object.entries(updates)) {
    if (value === null || value === undefined) url.searchParams.delete(key);
    else url.searchParams.set(key, value);
  }
  return `${url.pathname}${url.search}${url.hash}`;
}

/** Guesses the singular of an English page title, for example "Companies" → "Company". */
export function singularizeTitle(title: string): string {
  const trimmed = title.trim();
  if (!trimmed) return 'Record';
  if (/.ies$/i.test(trimmed)) return `${trimmed.slice(0, -3)}y`;
  if (/(ss|x|zz|ch|sh|[^aeo]us)es$/i.test(trimmed)) return trimmed.slice(0, -2);
  if (/.[^sui]s$/i.test(trimmed)) return trimmed.slice(0, -1);
  return trimmed;
}

export function makeToast(
  title: string,
  status: Notification['status'] = 'success',
  body?: string,
): Notification {
  return {
    id: `fg_toast_${Date.now()}_${Math.random().toString(36).slice(2, 7)}`,
    status,
    title,
    body,
  };
}

/** Fields that Filago handlers can return for a page request. */
export interface PageResponseBody {
  errors?: Record<string, string[]>;
  error?: string;
  message?: string;
  redirect_url?: string;
  key?: string;
  slug?: string;
  [key: string]: unknown;
}

/** Sends a JSON page request with the CSRF headers. It rejects only for a network error. */
export async function requestJson(
  url: string,
  method: string,
  payload?: unknown,
  csrfToken?: string,
): Promise<{ res: Response; body: PageResponseBody }> {
  const res = await sendJson(globalThis.fetch, url, method.toUpperCase(), payload, {
    headers: {
      'X-Requested-With': 'XMLHttpRequest',
      ...csrfHeaders(),
      ...(csrfToken ? { 'X-CSRF-TOKEN': csrfToken } : {}),
    },
  });
  return { res, body: await safeParseJson<PageResponseBody>(res) };
}

/** Message for a failed page request: a field error, the server error, or the status. */
export function failureMessage(res: Response, body: PageResponseBody, prefix: string): string {
  const fieldError = Object.values(body.errors ?? {}).flat()[0];
  if (fieldError) return fieldError;
  const message = extractErrorMessage(body, res.status);
  return message === `HTTP ${res.status}` ? `${prefix} (${message})` : message;
}

/** The shared props, router, endpoints, uploads, and notifications of a panel page. */
export function usePanelPage(filago: SharedProps, initialNotifications: Notification[] = []) {
  const router = useFilagoRouter();
  const [notifications, setNotifications] = useState(initialNotifications);
  const endpoints = useMemo(
    () => createFilagoEndpoints(filago.panel, filago.auth),
    [filago.panel, filago.auth],
  );
  const notify = useCallback((notification: Notification) => {
    setNotifications((prev) => [...prev, notification]);
  }, []);
  const uploads = useMemo<
    Pick<SchemaRendererProps, 'onUpload' | 'onDeleteUpload' | 'uploadPreviewBaseUrl'>
  >(
    () => ({
      onUpload: (file, onProgress) =>
        stageUpload({
          url: endpoints.uploadsStage,
          file,
          filename: file.name,
          headers: csrfHeaders(),
          onProgress,
        }),
      onDeleteUpload: (token) =>
        deleteStagedUpload({ url: endpoints.uploadsDelete, token, headers: csrfHeaders() }),
      uploadPreviewBaseUrl: endpoints.uploadsPreview,
    }),
    [endpoints],
  );
  return { filago, router, endpoints, uploads, notifications, notify };
}

export type PanelPage = ReturnType<typeof usePanelPage>;

/** Asks for confirmation before the browser leaves a page with unsaved changes. */
export function useUnsavedChangesWarning(active: boolean): void {
  useEffect(() => {
    if (!active || typeof window === 'undefined') return;
    const onBeforeUnload = (event: BeforeUnloadEvent) => {
      event.preventDefault();
      event.returnValue = '';
    };
    window.addEventListener('beforeunload', onBeforeUnload);
    return () => window.removeEventListener('beforeunload', onBeforeUnload);
  }, [active]);
}

export function FieldErrors({ errors = [] }: { errors?: string[] }) {
  return errors.map((message, index) => (
    <span key={index} className="fg-fo-error" role="alert">
      {message}
    </span>
  ));
}

/** A plain labelled input for the pages that have no server schema. */
export function LabelledInput({
  label,
  errors,
  style,
  ...input
}: React.InputHTMLAttributes<HTMLInputElement> & {
  id: string;
  label: string;
  errors?: string[];
}) {
  return (
    <div className="fg-fo-field" style={style}>
      <label htmlFor={input.id} className="fg-fo-label">
        {label}
      </label>
      <input type="text" className="fg-fo-input" {...input} />
      <FieldErrors errors={errors} />
    </div>
  );
}
