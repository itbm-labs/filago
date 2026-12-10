/**
 * Interactive DOM test harness for @filago/react.
 *
 * Import this module FIRST in a test file (before `@testing-library/react`) so
 * that a jsdom window is installed on `globalThis` before React DOM and the
 * testing library read `document`. Tests are plain `node:test` files compiled
 * by `tsc -p tsconfig.test.json`; no bundler is involved.
 *
 *   import { installDom, mockFetch } from './dom-setup.js';
 *   installDom();
 *   const { render, screen, fireEvent } = await import('@testing-library/react');
 */
import { JSDOM } from 'jsdom';

let installed: JSDOM | null = null;

const COPIED_GLOBALS = [
  'window',
  'document',
  'navigator',
  'HTMLElement',
  'HTMLInputElement',
  'HTMLTextAreaElement',
  'HTMLSelectElement',
  'HTMLFormElement',
  'HTMLAnchorElement',
  'HTMLButtonElement',
  'Element',
  'Node',
  'NodeList',
  'Event',
  'CustomEvent',
  'KeyboardEvent',
  'MouseEvent',
  'FocusEvent',
  'InputEvent',
  'MutationObserver',
  'DOMParser',
  'FormData',
  'File',
  'FileList',
  'Blob',
  'getComputedStyle',
  'requestAnimationFrame',
  'cancelAnimationFrame',
  'localStorage',
  'sessionStorage',
] as const;

export function installDom(url = 'http://localhost/admin/acme/orders'): JSDOM {
  if (installed) return installed;
  const dom = new JSDOM('<!doctype html><html><head></head><body></body></html>', {
    url,
    pretendToBeVisual: true,
  });
  const g = globalThis as unknown as Record<string, unknown>;
  const win = dom.window as unknown as Record<string, unknown>;
  for (const key of COPIED_GLOBALS) {
    const value = win[key];
    if (value === undefined) continue;
    // Constructors must stay unbound (bind() breaks instanceof); functions such as
    // getComputedStyle/requestAnimationFrame need the window as receiver.
    const isClass = typeof value === 'function' && /^[A-Z]/.test(key);
    const exposed =
      typeof value === 'function' && !isClass ? (value as (...a: unknown[]) => unknown).bind(dom.window) : value;
    Object.defineProperty(globalThis, key, { configurable: true, writable: true, value: exposed });
  }
  g.IS_REACT_ACT_ENVIRONMENT = true;
  if (!('scrollTo' in dom.window)) (dom.window as unknown as Record<string, unknown>).scrollTo = () => {};
  // jsdom lacks layout APIs used by some widgets.
  const proto = dom.window.HTMLElement.prototype as unknown as Record<string, unknown>;
  proto.scrollIntoView ??= () => {};
  (dom.window as unknown as Record<string, unknown>).matchMedia ??= (query: string) => ({
    matches: false,
    media: query,
    addEventListener() {},
    removeEventListener() {},
    addListener() {},
    removeListener() {},
    dispatchEvent: () => false,
    onchange: null,
  });
  g.matchMedia = (dom.window as unknown as Record<string, unknown>).matchMedia;
  installed = dom;
  return dom;
}

export interface RecordedRequest {
  url: string;
  method: string;
  headers: Record<string, string>;
  body: unknown;
}

export interface MockFetch {
  calls: RecordedRequest[];
  restore(): void;
}

export type MockResponder = (req: RecordedRequest) => {
  status?: number;
  body?: unknown;
} | undefined;

/**
 * Replaces `globalThis.fetch` with a recorder. Unmatched requests resolve with
 * a 200 JSON `{}` response so components never hit the network.
 */
export function mockFetch(responder: MockResponder = () => undefined): MockFetch {
  const original = globalThis.fetch;
  const calls: RecordedRequest[] = [];
  globalThis.fetch = (async (input: unknown, init?: RequestInit) => {
    const url = typeof input === 'string' ? input : String((input as { url?: string }).url ?? input);
    const headers: Record<string, string> = {};
    const rawHeaders = init?.headers as Record<string, string> | Headers | undefined;
    if (rawHeaders instanceof Headers) {
      rawHeaders.forEach((v, k) => (headers[k.toLowerCase()] = v));
    } else if (rawHeaders) {
      for (const [k, v] of Object.entries(rawHeaders)) headers[k.toLowerCase()] = String(v);
    }
    let body: unknown = init?.body;
    if (typeof body === 'string') {
      try {
        body = JSON.parse(body);
      } catch {
        /* keep raw string */
      }
    }
    const req: RecordedRequest = { url, method: (init?.method ?? 'GET').toUpperCase(), headers, body };
    calls.push(req);
    const reply = responder(req) ?? { status: 200, body: {} };
    return new Response(JSON.stringify(reply.body ?? {}), {
      status: reply.status ?? 200,
      headers: { 'Content-Type': 'application/json' },
    });
  }) as typeof fetch;
  return {
    calls,
    restore() {
      globalThis.fetch = original;
    },
  };
}

export interface RouterCall {
  url: string;
  options?: Record<string, unknown>;
  method: string;
}

/** Builds a recording FilagoRouter replacement for page-level tests. */
export function recordingRouter() {
  const calls: RouterCall[] = [];
  return {
    calls,
    router: {
      visit(url: string, options?: Record<string, unknown>) {
        calls.push({ url, options, method: String(options?.method ?? 'get').toLowerCase() });
      },
      reload() {
        calls.push({ url: window.location.href, method: 'reload' });
      },
    },
  };
}
