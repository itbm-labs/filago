import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  FilagoRequestError,
  createFilagoEndpoints,
  csrfHeaders,
  deleteStagedUpload,
  safeParseJson,
  sendJson,
  stageUpload,
  type Notification,
  type SharedProps,
} from '@filago/core';
import { createTranslate, errorText, type Translate } from '../i18n.js';
import type { SchemaRendererProps } from '../schema/SchemaRenderer.js';
import { useFilagoRouter } from '../registry.js';

export function buildUpdatedUrl(
  updates: Record<string, string | null | undefined>,
): string | null {
  if (typeof window === 'undefined') return null;
  const url = new URL(window.location.href);
  for (const [key, value] of Object.entries(updates)) {
    if (value === null || value === undefined) url.searchParams.delete(key);
    else url.searchParams.set(key, value);
  }
  return `${url.pathname}${url.search}${url.hash}`;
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
  state?: Record<string, unknown>;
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

/** Text for a failed page request: a field error, or the message for the response. */
export function failureMessage(t: Translate, res: Response, body: PageResponseBody): string {
  const fieldError = Object.values(body.errors ?? {}).flat()[0];
  return fieldError || errorText(t, new FilagoRequestError('', body, res.status));
}

/** The translations, shared props, router, endpoints, uploads, and notifications of a panel page. */
export function usePanelPage(filago: SharedProps, initialNotifications: Notification[] = []) {
  const router = useFilagoRouter();
  const t = useMemo(
    () => createTranslate(filago.panel.translations),
    [filago.panel.translations],
  );
  const [notifications, setNotifications] = useState(initialNotifications);
  const endpoints = useMemo(
    () => createFilagoEndpoints(filago.panel, filago.auth),
    [filago.panel, filago.auth],
  );
  const notify = useCallback((notification: Notification) => {
    setNotifications((prev) => [...prev, notification]);
  }, []);
  const [pendingUploads, setPendingUploads] = useState(0);
  const uploads = useMemo<
    Pick<SchemaRendererProps, 'onUpload' | 'onDeleteUpload' | 'uploadPreviewBaseUrl'>
  >(
    () => ({
      onUpload: (file, onProgress) => {
        setPendingUploads((count) => count + 1);
        return stageUpload({
          url: endpoints.uploadsStage,
          file,
          filename: file.name,
          headers: csrfHeaders(),
          onProgress,
        }).finally(() => setPendingUploads((count) => count - 1));
      },
      onDeleteUpload: (token) =>
        deleteStagedUpload({ url: endpoints.uploadsDelete, token, headers: csrfHeaders() }),
      uploadPreviewBaseUrl: endpoints.uploadsPreview,
    }),
    [endpoints],
  );
  return {
    t,
    filago,
    router,
    endpoints,
    uploads,
    /** True while a file uploads. A form must not submit then, because the file is missing. */
    uploading: pendingUploads > 0,
    notifications,
    notify,
  };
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
