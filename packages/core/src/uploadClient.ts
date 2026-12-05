import type { UploadStageResponse } from './wire.js';
import type { FetchFn } from './schemaClient.js';

/**
 * Uploads a single file to POST /{panel}/_uploads/stage (two-phase staging)
 * and returns the opaque signed upload token and preview metadata.
 */
export async function stageUpload(params: {
  url: string;
  file: Blob;
  filename?: string;
  fetchImpl?: FetchFn;
  headers?: Record<string, string>;
  signal?: AbortSignal;
}): Promise<UploadStageResponse> {
  const fetchImpl = params.fetchImpl ?? globalThis.fetch.bind(globalThis);
  const form = new FormData();
  form.append('file', params.file, params.filename ?? 'upload.bin');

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
    throw new Error(`Filago upload stage failed: HTTP ${res.status}`);
  }
  return (await res.json()) as UploadStageResponse;
}
