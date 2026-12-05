import {
  WIRE_VERSION,
  type ActionMountRequest,
  type ActionMountResponse,
  type ActionOutcome,
  type ActionSubmitRequest,
  type ActionSubmitResponse,
  type ModalConfig,
  type MountFrame,
  type SchemaPayload,
} from './wire.js';
import { applyNodePatches, applyStatePatch, type FetchFn } from './schemaClient.js';

export interface ActiveModalLayer {
  frame: MountFrame;
  operation: string;
  actionToken: string;
  modal: ModalConfig;
  schema?: SchemaPayload;
  bulkRecordKeys?: string[];
  errors: Record<string, string[]>;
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
   * Lazily hydrates a modal layer via POST /{panel}/_action/mount.
   */
  async mount(params: {
    contextToken: string;
    frame: MountFrame;
    bulkRecordKeys?: string[];
  }): Promise<ActiveModalLayer> {
    const nextFrames = [...this.layers.map((l) => l.frame), params.frame];
    const req: ActionMountRequest = {
      wire_version: WIRE_VERSION,
      context_token: params.contextToken,
      mount_stack: nextFrames,
      bulk_record_keys: params.bulkRecordKeys,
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
      throw new Error(`Filago action mount failed: HTTP ${res.status}`);
    }

    const body = (await res.json()) as ActionMountResponse;
    const layer: ActiveModalLayer = {
      frame: params.frame,
      operation: body.operation,
      actionToken: body.action_token,
      modal: body.modal,
      schema: body.schema,
      bulkRecordKeys: params.bulkRecordKeys,
      errors: {},
    };
    this.layers = [...this.layers, layer];
    return layer;
  }

  /**
   * Executes the top mounted modal via POST /{panel}/_action/submit and
   * transitions the stack (close, halt, push_modal, patch parent state/nodes).
   */
  async submit(state?: Record<string, unknown>): Promise<ActionSubmitResponse> {
    const top = this.current;
    if (!top) {
      throw new Error('Filago action submit called with empty modal stack');
    }

    const req: ActionSubmitRequest = {
      wire_version: WIRE_VERSION,
      action_token: top.actionToken,
      mount_stack: this.layers.map((l) => l.frame),
      bulk_record_keys: top.bulkRecordKeys,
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

    const body = (await res.json()) as ActionSubmitResponse;

    if (res.status === 422 || body.outcome?.type === 'halt') {
      top.errors = body.errors ?? {};
      return body;
    }

    if (!res.ok) {
      throw new Error(`Filago action submit failed: HTTP ${res.status}`);
    }

    this.applyOutcome(body.outcome);
    return body;
  }

  private applyOutcome(outcome: ActionOutcome): void {
    if (outcome.type === 'halt') {
      return;
    }

    if (outcome.type === 'close' || outcome.type === 'reload' || outcome.type === 'redirect' || outcome.type === 'download') {
      this.pop();
      const parent = this.current;
      if (parent?.schema) {
        if (outcome.parent_state_patch) {
          parent.schema = {
            ...parent.schema,
            state: applyStatePatch(parent.schema.state, outcome.parent_state_patch),
          };
        }
        if (outcome.parent_node_patches) {
          parent.schema = {
            ...parent.schema,
            nodes: applyNodePatches(parent.schema.nodes, outcome.parent_node_patches),
          };
        }
      }
    }
  }
}
