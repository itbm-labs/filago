import {
  WIRE_VERSION,
  type NodePatch,
  type SchemaEvalRequest,
  type SchemaEvalResponse,
  type SchemaNode,
  type SchemaOptionsResponse,
  type SelectOption,
  type WizardValidateRequest,
  type WizardValidateResponse,
} from './wire.js';

export type FetchFn = (input: RequestInfo | URL, init?: RequestInit) => Promise<Response>;

/**
 * Safely parses an HTTP Response body as JSON without throwing SyntaxError on
 * empty bodies or HTML error pages (e.g., 403/404/500 responses).
 */
export async function safeParseJson<T = Record<string, unknown>>(res: Response): Promise<Partial<T>> {
  let text: string;
  try {
    text = await res.text();
  } catch {
    return {} as Partial<T>;
  }
  const trimmed = text.trim();
  if (!trimmed) {
    return {} as Partial<T>;
  }
  try {
    const parsed: unknown = JSON.parse(trimmed);
    if (parsed !== null && typeof parsed === 'object' && !Array.isArray(parsed)) {
      return parsed as Partial<T>;
    }
    return {} as Partial<T>;
  } catch {
    return {} as Partial<T>;
  }
}

/**
 * Extracts a human-readable error message from a parsed JSON body, falling back
 * to `HTTP <status>` when the payload has no error/message string.
 */
export function extractErrorMessage(body: unknown, fallbackStatus: number): string {
  if (body && typeof body === 'object') {
    const rec = body as Record<string, unknown>;
    if (typeof rec.error === 'string' && rec.error.trim().length > 0) {
      return rec.error.trim();
    }
    if (typeof rec.message === 'string' && rec.message.trim().length > 0) {
      return rec.message.trim();
    }
  }
  return `HTTP ${fallbackStatus}`;
}

/**
 * Formats an HTTP error message incorporating both status code and any server-returned
 * error string without throwing on non-JSON responses.
 */
export function formatHttpError(prefix: string, body: unknown, status: number): string {
  const msg = extractErrorMessage(body, status);
  if (msg === `HTTP ${status}`) {
    return `${prefix}: HTTP ${status}`;
  }
  return `${prefix} (HTTP ${status}): ${msg}`;
}

/**
 * Reads a dot-notation path (e.g. "shipping.city" or "items.<uuid>.qty") from state.
 */
export function getStatePath(state: Record<string, unknown>, path: string): unknown {
  if (!path) return undefined;
  if (path in state) return state[path];
  const parts = path.split('.');
  let curr: unknown = state;
  for (const seg of parts) {
    if (curr === null || typeof curr !== 'object') return undefined;
    curr = (curr as Record<string, unknown>)[seg];
  }
  return curr;
}

/**
 * Returns a new state object with dot-notation path set immutably.
 */
export function setStatePath(
  state: Record<string, unknown>,
  path: string,
  value: unknown,
): Record<string, unknown> {
  const parts = path.split('.');
  if (parts.length === 1) {
    return { ...state, [path]: value };
  }
  const [head, ...rest] = parts;
  const existing = state[head];
  const nested =
    existing !== null && typeof existing === 'object' && !Array.isArray(existing)
      ? (existing as Record<string, unknown>)
      : {};
  return {
    ...state,
    [head]: setStatePath(nested, rest.join('.'), value),
  };
}

/**
 * Applies a server-returned state_patch delta immutably.
 */
export function applyStatePatch(
  state: Record<string, unknown>,
  patch?: Record<string, unknown>,
): Record<string, unknown> {
  if (!patch) return state;
  let next = state;
  for (const [path, val] of Object.entries(patch)) {
    next = setStatePath(next, path, val);
  }
  return next;
}

/**
 * Applies server-returned node_patches recursively onto an evaluated SchemaNode tree.
 */
export function applyNodePatches(
  nodes: SchemaNode[],
  patches?: Record<string, NodePatch>,
): SchemaNode[] {
  if (!patches || Object.keys(patches).length === 0) return nodes;
  return nodes.map((node) => {
    const patch = patches[node.id];
    let updated = node;

    if (patch) {
      const nextProps: Record<string, unknown> = { ...(node.props ?? {}) };
      if (patch.clear_options === true) {
        nextProps.options = [];
      }
      if (patch.options) {
        nextProps.options = patch.options;
      }
      if (patch.options_append && patch.options_append.length > 0) {
        const existing = Array.isArray(nextProps.options)
          ? (nextProps.options as SelectOption[])
          : [];
        nextProps.options = [...existing, ...patch.options_append];
      }
      if (patch.props_patch) {
        Object.assign(nextProps, patch.props_patch);
      }

      updated = {
        ...node,
        visible: patch.visible !== undefined ? patch.visible : node.visible,
        disabled: patch.disabled !== undefined ? patch.disabled : node.disabled,
        required: patch.required !== undefined ? patch.required : node.required,
        label: patch.label !== undefined ? patch.label : node.label,
        helper_text: patch.helper_text !== undefined ? patch.helper_text : node.helper_text,
        props: Object.keys(nextProps).length > 0 ? nextProps : node.props,
        children: patch.children !== undefined ? patch.children : node.children,
      };
    }

    if (updated.children && updated.children.length > 0) {
      updated = {
        ...updated,
        children: applyNodePatches(updated.children, patches),
      };
    }

    return updated;
  });
}

export interface SchemaEvaluatorOptions {
  evaluateUrl: string;
  optionsUrl?: string;
  validateStepUrl?: string;
  fetchImpl?: FetchFn;
  headers?: Record<string, string>;
}

/**
 * Validates a single Wizard step on the server via POST /{panel}/_schema/validate-step.
 */
export async function validateWizardStep(params: {
  contextToken: string;
  wizardId: string;
  stepIndex: number;
  state: Record<string, unknown>;
  validateStepUrl?: string;
  fetchImpl?: FetchFn;
  headers?: Record<string, string>;
}): Promise<WizardValidateResponse> {
  const fetchImpl = params.fetchImpl ?? globalThis.fetch.bind(globalThis);
  const url = params.validateStepUrl ?? '/_schema/validate-step';
  const req: WizardValidateRequest = {
    wire_version: WIRE_VERSION,
    context_token: params.contextToken,
    wizard_id: params.wizardId,
    step_index: params.stepIndex,
    state: params.state,
  };

  const res = await fetchImpl(url, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      Accept: 'application/json',
      ...params.headers,
    },
    body: JSON.stringify(req),
  });

  const parsed = await safeParseJson<WizardValidateResponse>(res);
  if (!res.ok && res.status !== 422) {
    throw new Error(formatHttpError('Filago wizard step validation failed', parsed, res.status));
  }

  return {
    wire_version: parsed.wire_version ?? WIRE_VERSION,
    valid:
      parsed.valid ??
      (res.ok && (!parsed.errors || Object.keys(parsed.errors).length === 0)),
    ...(parsed.errors !== undefined ? { errors: parsed.errors } : {}),
  };
}

/**
 * Revision-monotonic reactive client for POST /{panel}/_schema/evaluate.
 * Prevents rapid-typing race conditions via AbortController cancellation,
 * client debouncing, and discarding responses whose revision is stale.
 */
export class SchemaEvaluatorClient {
  private revision = 1;
  private latestDispatched = 1;
  private controller: AbortController | null = null;
  private debounceTimer: ReturnType<typeof setTimeout> | null = null;
  private readonly fetchImpl: FetchFn;

  constructor(private readonly opts: SchemaEvaluatorOptions, initialRevision = 1) {
    this.revision = initialRevision;
    this.latestDispatched = initialRevision;
    this.fetchImpl = opts.fetchImpl ?? globalThis.fetch.bind(globalThis);
  }

  get currentRevision(): number {
    return this.revision;
  }

  /**
   * Cancels any pending debounce timer or in-flight evaluation request.
   */
  cancel(): void {
    if (this.debounceTimer) {
      clearTimeout(this.debounceTimer);
      this.debounceTimer = null;
    }
    if (this.controller) {
      this.controller.abort();
      this.controller = null;
    }
  }

  /**
   * Dispatches a reactive schema evaluation immediately or after debounceMs.
   * Returns null if superseded/aborted by a newer revision.
   */
  evaluate(params: {
    contextToken: string;
    triggerPath: string;
    triggerEvent: 'change' | 'blur';
    dirtyPaths?: string[];
    prevState?: Record<string, unknown>;
    state: Record<string, unknown>;
    debounceMs?: number;
  }): Promise<SchemaEvalResponse | null> {
    if (this.debounceTimer) {
      clearTimeout(this.debounceTimer);
      this.debounceTimer = null;
    }

    const run = async (): Promise<SchemaEvalResponse | null> => {
      if (this.controller) {
        this.controller.abort();
      }
      const ctrl = new AbortController();
      this.controller = ctrl;

      const rev = ++this.revision;
      this.latestDispatched = rev;

      const body: SchemaEvalRequest = {
        wire_version: WIRE_VERSION,
        context_token: params.contextToken,
        revision: rev,
        trigger_path: params.triggerPath,
        trigger_event: params.triggerEvent,
        dirty_paths: params.dirtyPaths,
        prev_state: params.prevState,
        state: params.state,
      };

      try {
        const res = await this.fetchImpl(this.opts.evaluateUrl, {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
            Accept: 'application/json',
            ...this.opts.headers,
          },
          body: JSON.stringify(body),
          signal: ctrl.signal,
        });

        if (!res.ok) {
          const errBody = await safeParseJson(res);
          throw new Error(formatHttpError('Filago schema evaluate failed', errBody, res.status));
        }

        const data = (await res.json()) as SchemaEvalResponse;
        // Guard against out-of-order responses clobbering newer user input.
        if (data.revision < this.latestDispatched) {
          return null;
        }
        return data;
      } catch (err) {
        if ((err as Error)?.name === 'AbortError') {
          return null;
        }
        throw err;
      }
    };

    const delay = params.debounceMs ?? 0;
    if (delay > 0) {
      return new Promise<SchemaEvalResponse | null>((resolve, reject) => {
        this.debounceTimer = setTimeout(() => {
          this.debounceTimer = null;
          run().then(resolve, reject);
        }, delay);
      });
    }
    return run();
  }

  /**
   * Queries GET /{panel}/_schema/options for async searchable Select fields.
   */
  async searchOptions(
    contextToken: string,
    path: string,
    search: string,
  ): Promise<SelectOption[]> {
    const base =
      this.opts.optionsUrl ??
      this.opts.evaluateUrl.replace('/_schema/evaluate', '/_schema/options');
    const url = new URL(base, 'http://filago.local');
    url.searchParams.set('context_token', contextToken);
    url.searchParams.set('path', path);
    url.searchParams.set('search', search);
    const target = base.startsWith('http') ? url.toString() : `${url.pathname}${url.search}`;

    const res = await this.fetchImpl(target, {
      method: 'GET',
      headers: { Accept: 'application/json', ...this.opts.headers },
    });
    if (!res.ok) {
      const errBody = await safeParseJson(res);
      throw new Error(formatHttpError('Filago schema options failed', errBody, res.status));
    }
    const payload = (await res.json()) as SchemaOptionsResponse;
    return payload.options ?? [];
  }

  /**
   * Validates a single Wizard step via POST /{panel}/_schema/validate-step.
   */
  async validateWizardStep(params: {
    contextToken: string;
    wizardId: string;
    stepIndex: number;
    state: Record<string, unknown>;
    validateStepUrl?: string;
  }): Promise<WizardValidateResponse> {
    const url =
      params.validateStepUrl ??
      this.opts.validateStepUrl ??
      this.opts.evaluateUrl.replace('/_schema/evaluate', '/_schema/validate-step');
    return validateWizardStep({
      ...params,
      validateStepUrl: url,
      fetchImpl: this.fetchImpl,
      headers: this.opts.headers,
    });
  }
}
