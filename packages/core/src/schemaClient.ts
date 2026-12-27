import {
  WIRE_VERSION,
  type NodePatch,
  type SchemaEvalRequest,
  type SchemaEvalResponse,
  type SchemaNode,
  type SchemaOptionsRequest,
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

/** Returns the error text in a response body, or '' when it has none. */
export function extractErrorMessage(body: unknown): string {
  if (body === null || typeof body !== 'object') return '';
  const { error, message } = body as Record<string, unknown>;
  for (const text of [error, message]) {
    if (typeof text === 'string' && text.trim()) return text.trim();
  }
  return '';
}

/**
 * Failed request to a Filago endpoint. The message is the text that the server sent for the
 * user, or a summary with the status when it sent none.
 */
export class FilagoRequestError extends Error {
  readonly status: number;
  /** True when message is text that the server sent for the user. */
  readonly fromServer: boolean;

  constructor(summary: string, body: unknown, status: number) {
    const serverMessage = extractErrorMessage(body);
    super(serverMessage || `${summary} (HTTP ${status})`);
    this.name = 'FilagoRequestError';
    this.status = status;
    this.fromServer = serverMessage !== '';
  }
}

/**
 * Sends body as JSON and returns the raw Response.
 */
export function sendJson(
  fetchImpl: FetchFn,
  url: string,
  method: string,
  body: unknown,
  options: { headers?: Record<string, string>; signal?: AbortSignal } = {},
): Promise<Response> {
  return fetchImpl(url, {
    method,
    headers: {
      'Content-Type': 'application/json',
      Accept: 'application/json',
      ...options.headers,
    },
    body: JSON.stringify(body),
    signal: options.signal,
  });
}

/**
 * Reads a dot-notation path (e.g. "shipping.city" or "items.<uuid>.qty") from state.
 */
export function getStatePath(state: Record<string, unknown>, path: string): unknown {
  if (!path) return undefined;
  if (Object.hasOwn(state, path)) return state[path];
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
        for (const [key, value] of Object.entries(patch.props_patch)) {
          // The server sends null for a prop that no longer applies.
          if (value === null) delete nextProps[key];
          else nextProps[key] = value;
        }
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
  /** State that the server used to evaluate the nodes currently on the page. */
  initialState?: Record<string, unknown>;
}

/** Searches the options of a field on the server via POST /{panel}/_schema/options. */
export async function searchSchemaOptions(params: {
  contextToken: string;
  path: string;
  search: string;
  /** Current state of the form. The server uses it to find dependent options. */
  state?: Record<string, unknown>;
  optionsUrl: string;
  fetchImpl?: FetchFn;
  headers?: Record<string, string>;
}): Promise<SelectOption[]> {
  const req: SchemaOptionsRequest = {
    wire_version: WIRE_VERSION,
    context_token: params.contextToken,
    path: params.path,
    search: params.search,
    state: params.state,
  };
  const res = await sendJson(params.fetchImpl ?? globalThis.fetch, params.optionsUrl, 'POST', req, {
    headers: params.headers,
  });
  const body = await safeParseJson<SchemaOptionsResponse>(res);
  if (!res.ok) throw new FilagoRequestError('Filago schema options failed', body, res.status);
  return body.options ?? [];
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

  const res = await sendJson(fetchImpl, url, 'POST', req, { headers: params.headers });

  const parsed = await safeParseJson<WizardValidateResponse>(res);
  if (!res.ok && res.status !== 422) {
    throw new FilagoRequestError('Filago wizard step validation failed', parsed, res.status);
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
 *
 * The server returns the difference between `prev_state` and `state`. The client
 * therefore keeps the last evaluated state and sends it as `prev_state`, so that
 * changes from superseded or unsent evaluations are not lost.
 */
export class SchemaEvaluatorClient {
  private revision: number;
  private evaluatedState: Record<string, unknown> | undefined;
  private settlePending: ((result: null) => void) | null = null;
  private controller: AbortController | null = null;
  private debounceTimer: ReturnType<typeof setTimeout> | null = null;
  private readonly fetchImpl: FetchFn;

  constructor(private readonly opts: SchemaEvaluatorOptions, initialRevision = 1) {
    this.revision = initialRevision;
    this.evaluatedState = opts.initialState;
    this.fetchImpl = opts.fetchImpl ?? globalThis.fetch.bind(globalThis);
  }

  get currentRevision(): number {
    return this.revision;
  }

  /**
   * Replaces the baseline that the next evaluation is compared with. Call this when
   * the page replaces both its state and its nodes.
   */
  resetState(state: Record<string, unknown> | undefined): void {
    this.cancel();
    this.evaluatedState = state;
  }

  private clearDebounce(): void {
    if (this.debounceTimer) {
      clearTimeout(this.debounceTimer);
      this.debounceTimer = null;
    }
    this.settlePending?.(null);
    this.settlePending = null;
  }

  /**
   * Cancels any pending debounce timer or in-flight evaluation request.
   */
  cancel(): void {
    this.clearDebounce();
    if (this.controller) {
      this.controller.abort();
      this.controller = null;
    }
  }

  /**
   * Dispatches a reactive schema evaluation immediately or after debounceMs.
   * Resolves to null if superseded or cancelled. When prevState is omitted, the last
   * evaluated state is sent.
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
    this.clearDebounce();

    const run = async (): Promise<SchemaEvalResponse | null> => {
      if (this.controller) {
        this.controller.abort();
      }
      const ctrl = new AbortController();
      this.controller = ctrl;

      const rev = ++this.revision;

      const body: SchemaEvalRequest = {
        wire_version: WIRE_VERSION,
        context_token: params.contextToken,
        revision: rev,
        trigger_path: params.triggerPath,
        trigger_event: params.triggerEvent,
        dirty_paths: params.dirtyPaths,
        prev_state: params.prevState ?? this.evaluatedState,
        state: params.state,
      };

      try {
        const res = await sendJson(this.fetchImpl, this.opts.evaluateUrl, 'POST', body, {
          headers: this.opts.headers,
          signal: ctrl.signal,
        });

        if (!res.ok) {
          const errBody = await safeParseJson(res);
          throw new FilagoRequestError('Filago schema evaluate failed', errBody, res.status);
        }

        const data = (await res.json()) as SchemaEvalResponse;
        // Guard against out-of-order responses clobbering newer user input.
        if (ctrl.signal.aborted || data.revision < this.revision) {
          return null;
        }
        this.evaluatedState = applyStatePatch(params.state, data.state_patch);
        return data;
      } catch (err) {
        if (ctrl.signal.aborted || (err as Error)?.name === 'AbortError') {
          return null;
        }
        throw err;
      }
    };

    const delay = params.debounceMs ?? 0;
    if (delay > 0) {
      return new Promise<SchemaEvalResponse | null>((resolve, reject) => {
        this.settlePending = resolve;
        this.debounceTimer = setTimeout(() => {
          this.debounceTimer = null;
          this.settlePending = null;
          run().then(resolve, reject);
        }, delay);
      });
    }
    return run();
  }

  /** Searches the options of the field at path, for the current state of the form. */
  searchOptions(
    contextToken: string,
    path: string,
    search: string,
    state?: Record<string, unknown>,
  ): Promise<SelectOption[]> {
    return searchSchemaOptions({
      contextToken,
      path,
      search,
      state,
      optionsUrl:
        this.opts.optionsUrl ??
        this.opts.evaluateUrl.replace('/_schema/evaluate', '/_schema/options'),
      fetchImpl: this.fetchImpl,
      headers: this.opts.headers,
    });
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
