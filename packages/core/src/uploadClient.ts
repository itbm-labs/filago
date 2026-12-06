import type { UploadStageResponse } from './wire.js';
import { formatHttpError, safeParseJson, type FetchFn } from './schemaClient.js';

function parseJsonStringSafe(raw: string): Record<string, unknown> {
  const trimmed = raw.trim();
  if (!trimmed) return {};
  try {
    const parsed: unknown = JSON.parse(trimmed);
    if (parsed !== null && typeof parsed === 'object' && !Array.isArray(parsed)) {
      return parsed as Record<string, unknown>;
    }
    return {};
  } catch {
    return {};
  }
}

function createAbortError(message: string): Error {
  const err = new Error(message);
  err.name = 'AbortError';
  return err;
}

function stageUploadWithXhr(params: {
  url: string;
  form: FormData;
  headers?: Record<string, string>;
  signal?: AbortSignal;
  onProgress: (percent: number) => void;
}): Promise<UploadStageResponse> {
  return new Promise<UploadStageResponse>((resolve, reject) => {
    if (params.signal?.aborted) {
      reject(createAbortError('Filago upload stage aborted'));
      return;
    }

    const xhr = new XMLHttpRequest();
    xhr.open('POST', params.url, true);
    xhr.setRequestHeader('Accept', 'application/json');
    for (const [key, value] of Object.entries(params.headers ?? {})) {
      xhr.setRequestHeader(key, value);
    }

    const onAbort = () => {
      xhr.abort();
    };
    const cleanup = () => {
      params.signal?.removeEventListener('abort', onAbort);
    };
    params.signal?.addEventListener('abort', onAbort, { once: true });

    if (xhr.upload) {
      xhr.upload.onprogress = (evt: ProgressEvent) => {
        if (evt.lengthComputable && evt.total > 0) {
          const percent = Math.max(0, Math.min(100, Math.round((evt.loaded / evt.total) * 100)));
          params.onProgress(percent);
        }
      };
    }

    xhr.onload = () => {
      cleanup();
      const parsed = parseJsonStringSafe(xhr.responseText ?? '');
      if (xhr.status >= 200 && xhr.status < 300) {
        if (typeof parsed.token !== 'string') {
          reject(new Error(`Filago upload stage returned invalid JSON (HTTP ${xhr.status})`));
          return;
        }
        resolve(parsed as unknown as UploadStageResponse);
        return;
      }
      reject(new Error(formatHttpError('Filago upload stage failed', parsed, xhr.status)));
    };

    xhr.onerror = () => {
      cleanup();
      reject(new Error('Filago upload stage failed: network error'));
    };

    xhr.onabort = () => {
      cleanup();
      reject(createAbortError('Filago upload stage aborted'));
    };

    xhr.send(params.form);
  });
}

/**
 * Uploads a single file to POST /{panel}/_uploads/stage (two-phase staging)
 * and returns the opaque signed upload token and preview metadata.
 * Uses XMLHttpRequest when `onProgress` is provided, `XMLHttpRequest` exists,
 * and no custom `fetchImpl` is supplied; otherwise falls back to `fetchImpl`.
 */
export async function stageUpload(params: {
  url: string;
  file: Blob;
  filename?: string;
  fetchImpl?: FetchFn;
  headers?: Record<string, string>;
  signal?: AbortSignal;
  onProgress?: (percent: number) => void;
}): Promise<UploadStageResponse> {
  const form = new FormData();
  form.append('file', params.file, params.filename ?? 'upload.bin');

  if (params.onProgress && !params.fetchImpl && typeof XMLHttpRequest !== 'undefined') {
    return stageUploadWithXhr({
      url: params.url,
      form,
      headers: params.headers,
      signal: params.signal,
      onProgress: params.onProgress,
    });
  }

  const fetchImpl = params.fetchImpl ?? globalThis.fetch.bind(globalThis);
  const res = await fetchImpl(params.url, {
    method: 'POST',
    headers: {
      Accept: 'application/json',
      ...params.headers,
    },
    body: form,
    signal: params.signal,
  });

  if (!res.ok) {
    const errBody = await safeParseJson(res);
    throw new Error(formatHttpError('Filago upload stage failed', errBody, res.status));
  }
  return (await res.json()) as UploadStageResponse;
}

/**
 * Deletes a previously staged temporary upload via DELETE ${url}/${encodeURIComponent(token)}.
 */
export async function deleteStagedUpload(params: {
  url: string;
  token: string;
  fetchImpl?: FetchFn;
  headers?: Record<string, string>;
  signal?: AbortSignal;
}): Promise<void> {
  const fetchImpl = params.fetchImpl ?? globalThis.fetch.bind(globalThis);
  const base = params.url.replace(/\/$/, '');
  const target = `${base}/${encodeURIComponent(params.token)}`;

  const res = await fetchImpl(target, {
    method: 'DELETE',
    headers: {
      Accept: 'application/json',
      ...params.headers,
    },
    signal: params.signal,
  });

  if (!res.ok) {
    const errBody = await safeParseJson(res);
    throw new Error(formatHttpError('Filago upload delete failed', errBody, res.status));
  }
}
