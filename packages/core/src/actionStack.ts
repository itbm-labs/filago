import {
  WIRE_VERSION,
  type ActionMountRequest,
  type ActionMountResponse,
  type ActionOutcome,
  type ActionSubmitRequest,
  type ActionSubmitResponse,
  type ModalConfig,
  type MountFrame,
  type NodePatch,
  type SchemaNode,
  type SchemaPayload,
  type TableQueryState,
} from './wire.js';
import {
  applyNodePatches,
  applyStatePatch,
  formatHttpError,
  safeParseJson,
  type FetchFn,
} from './schemaClient.js';

export interface ActiveModalLayer {
  frame: MountFrame;
  operation: string;
  actionToken: string;
  modal: ModalConfig;
  schema?: SchemaPayload;
  bulkRecordKeys?: string[];
  selectAll?: boolean;
  tableQuery?: TableQueryState;
  errors: Record<string, string[]>;
}

export interface ModalLayerPatch {
  state?: Record<string, unknown>;
  statePatch?: Record<string, unknown>;
  state_patch?: Record<string, unknown>;
  nodes?: SchemaNode[];
  nodePatches?: Record<string, NodePatch>;
  node_patches?: Record<string, NodePatch>;
  revision?: number;
  errors?: Record<string, string[]>;
}

export interface ActionStackClientOptions {
  mountUrl: string;
  submitUrl: string;
  fetchImpl?: FetchFn;
  headers?: Record<string, string>;
}

/**
 * Manages Filago's lazy Action modal mounting and stacked modal transitions,
 * including applying parent_state_patch and parent_node_patches when a nested
 * modal (such as Select's createOption) completes.
 */
export class ActionStackClient {
  private layers: ActiveModalLayer[] = [];
  private readonly fetchImpl: FetchFn;

  constructor(private readonly opts: ActionStackClientOptions) {
    this.fetchImpl = opts.fetchImpl ?? globalThis.fetch.bind(globalThis);
  }

  get stack(): readonly ActiveModalLayer[] {
    return this.layers;
  }

  get current(): ActiveModalLayer | undefined {
    return this.layers[this.layers.length - 1];
  }

  pop(): void {
    this.layers = this.layers.slice(0, -1);
  }

  clear(): void {
    this.layers = [];
  }

  /**
   * Immutably patches a mounted modal layer's schema state, nodes, revision, or
   * validation errors — used for live reactive schema evaluation inside modals
   * and parent patching when nested modals close.
   */
  patchLayer(index: number, patch: ModalLayerPatch): ActiveModalLayer | undefined {
    if (index < 0 || index >= this.layers.length) {
      return undefined;
    }
    const layer = this.layers[index];
    let nextSchema = layer.schema;
    if (nextSchema) {
      let nextState = patch.state ?? nextSchema.state;
      if (patch.statePatch) {
        nextState = applyStatePatch(nextState, patch.statePatch);
      }
      if (patch.state_patch) {
        nextState = applyStatePatch(nextState, patch.state_patch);
      }

      let nextNodes = patch.nodes ?? nextSchema.nodes;
      if (patch.nodePatches) {
        nextNodes = applyNodePatches(nextNodes, patch.nodePatches);
      }
      if (patch.node_patches) {
        nextNodes = applyNodePatches(nextNodes, patch.node_patches);
      }

      const nextRevision = patch.revision !== undefined ? patch.revision : nextSchema.revision;
      nextSchema = {
        ...nextSchema,
        revision: nextRevision,
        state: nextState,
        nodes: nextNodes,
      };
    }

    const updated: ActiveModalLayer = {
      ...layer,
      schema: nextSchema,
      errors: patch.errors !== undefined ? patch.errors : layer.errors,
    };
    this.layers = this.layers.map((item, i) => (i === index ? updated : item));
    return updated;
  }

  /**
   * Lazily hydrates a modal layer via POST /{panel}/_action/mount.
   */
  async mount(params: {
    contextToken: string;
    frame: MountFrame;
    bulkRecordKeys?: string[];
    selectAll?: boolean;
    tableQuery?: TableQueryState;
  }): Promise<ActiveModalLayer> {
    const nextFrames = [...this.layers.map((l) => l.frame), params.frame];
    const req: ActionMountRequest = {
      wire_version: WIRE_VERSION,
      context_token: params.contextToken,
      mount_stack: nextFrames,
      bulk_record_keys: params.bulkRecordKeys,
      select_all: params.selectAll,
      table_query: params.tableQuery,
    };

    const res = await this.fetchImpl(this.opts.mountUrl, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Accept: 'application/json',
        ...this.opts.headers,
      },
      body: JSON.stringify(req),
    });

    if (!res.ok) {
      const errBody = await safeParseJson(res);
      throw new Error(formatHttpError('Filago action mount failed', errBody, res.status));
    }

    const body = (await res.json()) as ActionMountResponse;
    const layer: ActiveModalLayer = {
      frame: params.frame,
      operation: body.operation,
      actionToken: body.action_token,
      modal: body.modal,
      schema: body.schema,
      bulkRecordKeys: params.bulkRecordKeys,
      selectAll: params.selectAll,
      tableQuery: params.tableQuery,
      errors: {},
    };
    this.layers = [...this.layers, layer];
    return layer;
  }

  /**
   * Executes the top mounted modal via POST /{panel}/_action/submit and
   * transitions the stack (close, halt, push_modal, patch parent state/nodes).
   * When the last modal layer pops, outcome.parent_state_patch and
   * outcome.parent_node_patches are preserved on the returned ActionSubmitResponse
   * so host pages can patch their own form schema.
   */
  async submit(
    state?: Record<string, unknown>,
    options?: {
      selectAll?: boolean;
      tableQuery?: TableQueryState;
    },
  ): Promise<ActionSubmitResponse> {
    const top = this.current;
    if (!top) {
      throw new Error('Filago action submit called with empty modal stack');
    }

    const req: ActionSubmitRequest = {
      wire_version: WIRE_VERSION,
      action_token: top.actionToken,
      mount_stack: this.layers.map((l) => l.frame),
      bulk_record_keys: top.bulkRecordKeys,
      select_all: options?.selectAll ?? top.selectAll,
      table_query: options?.tableQuery ?? top.tableQuery,
      state: state ?? top.schema?.state,
    };

    const res = await this.fetchImpl(this.opts.submitUrl, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Accept: 'application/json',
        ...this.opts.headers,
      },
      body: JSON.stringify(req),
    });

    const parsed = await safeParseJson<ActionSubmitResponse & { error?: string; message?: string }>(res);

    if (!res.ok && res.status !== 422) {
      throw new Error(formatHttpError('Filago action submit failed', parsed, res.status));
    }

    const body: ActionSubmitResponse = {
      wire_version: parsed.wire_version ?? WIRE_VERSION,
      outcome: parsed.outcome ?? { type: 'halt' },
      ...(parsed.errors !== undefined ? { errors: parsed.errors } : {}),
    };

    if (res.status === 422 || body.outcome?.type === 'halt') {
      this.patchLayer(this.layers.length - 1, { errors: body.errors ?? {} });
      return body;
    }

    this.applyOutcome(body.outcome);
    return body;
  }

  private applyOutcome(outcome: ActionOutcome): void {
    if (outcome.type === 'halt') {
      return;
    }

    if (
      outcome.type === 'close' ||
      outcome.type === 'reload' ||
      outcome.type === 'redirect' ||
      outcome.type === 'download'
    ) {
      this.pop();
      if (this.current?.schema && (outcome.parent_state_patch || outcome.parent_node_patches)) {
        this.patchLayer(this.layers.length - 1, {
          state_patch: outcome.parent_state_patch,
          node_patches: outcome.parent_node_patches,
        });
      }
    }
  }
}
