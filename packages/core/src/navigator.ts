export type FilagoHttpMethod = 'get' | 'post' | 'put' | 'patch' | 'delete';

export interface FilagoVisitOptions {
  method?: FilagoHttpMethod;
  data?: Record<string, unknown>;
  preserveState?: boolean;
  preserveScroll?: boolean;
  replace?: boolean;
  only?: string[];
  headers?: Record<string, string>;
}

export interface FilagoRouter {
  visit(url: string, opts?: FilagoVisitOptions): void;
  reload(opts?: FilagoVisitOptions): void;
  prefetch?(url: string): void;
}

const LINK_SCHEMES = new Set(['http', 'https', 'mailto', 'tel', 'sms']);

/**
 * True for a URL that is safe as the target of a link: a relative URL, or one with the
 * http, https, mailto, tel, or sms scheme. A `javascript:` URL runs code in the page. The
 * rules are the same as in schema.SafeURL on the server.
 */
export function isSafeLink(url: string | null | undefined): url is string {
  const trimmed = url?.trim();
  // Browsers ignore some control characters, so "java\nscript:" is also a script URL.
  // eslint-disable-next-line no-control-regex
  if (!trimmed || /[\u0000-\u001f\u007f-\u009f]/.test(trimmed)) return false;
  const scheme = /^([^:/?#]*):/.exec(trimmed)?.[1];
  return scheme === undefined || LINK_SCHEMES.has(scheme.toLowerCase());
}

/** True for a URL that only the browser can open, because it is on another site. */
function leavesTheSite(url: string): boolean {
  if (typeof window === 'undefined' || !window.location?.origin) return false;
  const { origin } = window.location;
  return URL.canParse(url, origin) && new URL(url, origin).origin !== origin;
}

interface GlobalWithFilagoRouter {
  __filagoInertiaRouter?: Partial<FilagoRouter>;
}

function getGlobalInertiaRouter(): Partial<FilagoRouter> | undefined {
  return (globalThis as unknown as GlobalWithFilagoRouter).__filagoInertiaRouter;
}

function appendQueryData(url: string, data?: Record<string, unknown>): string {
  if (!data || Object.keys(data).length === 0) return url;
  const origin =
    typeof window !== 'undefined' && window.location?.origin
      ? window.location.origin
      : 'http://filago.local';
  const isAbsolute = /^https?:\/\//i.test(url);
  const parsed = new URL(url, origin);
  for (const [key, value] of Object.entries(data)) {
    if (value === undefined || value === null || value === '') {
      parsed.searchParams.delete(key);
    } else if (typeof value === 'object') {
      parsed.searchParams.set(key, JSON.stringify(value));
    } else {
      parsed.searchParams.set(key, String(value));
    }
  }
  return isAbsolute ? parsed.toString() : `${parsed.pathname}${parsed.search}${parsed.hash}`;
}

/**
 * Creates a FilagoRouter that delegates to:
 * 1. An explicitly provided custom / Inertia v3 router (e.g., `import { router } from '@inertiajs/react'`),
 * 2. A globally registered `(globalThis as any).__filagoInertiaRouter`, or
 * 3. Standard browser `window.location.assign` / `window.location.replace` / `window.location.reload`.
 */
export function createDefaultRouter(custom?: Partial<FilagoRouter>): FilagoRouter {
  return {
    visit(url: string, opts?: FilagoVisitOptions): void {
      if (url && !isSafeLink(url)) return;
      if (leavesTheSite(url)) {
        window.location.assign(url);
        return;
      }
      if (custom?.visit) {
        custom.visit(url, opts);
        return;
      }
      const globalRouter = getGlobalInertiaRouter();
      if (globalRouter?.visit) {
        globalRouter.visit(url, opts);
        return;
      }
      if (typeof window === 'undefined' || !window.location) {
        return;
      }
      const target =
        opts?.data && (!opts.method || opts.method === 'get')
          ? appendQueryData(url, opts.data)
          : url;
      if (opts?.replace && typeof window.location.replace === 'function') {
        window.location.replace(target);
      } else if (typeof window.location.assign === 'function') {
        window.location.assign(target);
      }
    },

    reload(opts?: FilagoVisitOptions): void {
      if (custom?.reload) {
        custom.reload(opts);
        return;
      }
      const globalRouter = getGlobalInertiaRouter();
      if (globalRouter?.reload) {
        globalRouter.reload(opts);
        return;
      }
      if (typeof window === 'undefined' || !window.location) {
        return;
      }
      if (typeof window.location.reload === 'function') {
        window.location.reload();
      }
    },

    prefetch(url: string): void {
      if (custom?.prefetch) {
        custom.prefetch(url);
        return;
      }
      const globalRouter = getGlobalInertiaRouter();
      if (globalRouter?.prefetch) {
        globalRouter.prefetch(url);
      }
    },
  };
}
