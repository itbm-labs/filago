import { useMemo, useRef, useState } from 'react';
import {
  ActionStackClient,
  csrfHeaders,
  type ActionDescriptor,
  type ActionOutcome,
  type ActiveModalLayer,
  type MountFrame,
  type TableQueryState,
} from '@filago/core';
import type { ActionModalStackProps } from '../action/ActionModalStack.js';
import type { TableActionClickOptions } from '../table/TableRenderer.js';
import { makeToast, type PanelPage } from './support.js';

export interface ActionStackOptions {
  /** Signed context of the page or table that owns the actions. */
  contextToken: string | undefined;
  /** Current table query, sent so that "select all" matches the visible filters. */
  tableQuery?: TableQueryState;
  /** Actions with key_bindings that work while no modal is open. */
  keyBindingActions?: ActionDescriptor[];
  /** Receives an error to show in the page, or '' to clear it. The default is a toast. */
  onErrorChange?: (message: string) => void;
  /** Receives the outcome after a submit, before a redirect or a download starts. */
  onSettled?: (outcome: ActionOutcome, stackIsEmpty: boolean) => void;
}

/** Connects a page or table to the lazy action modals of the server. */
export function useActionStack(
  { filago, router, endpoints, uploads, notify }: PanelPage,
  { contextToken, tableQuery, keyBindingActions = [], onErrorChange, onSettled }: ActionStackOptions,
) {
  const [layers, setLayers] = useState<readonly ActiveModalLayer[]>([]);
  const [submitting, setSubmitting] = useState(false);
  const mountingRef = useRef(false);
  const client = useMemo(
    () =>
      new ActionStackClient({
        mountUrl: endpoints.actionMount,
        submitUrl: endpoints.actionSubmit,
        headers: csrfHeaders(),
      }),
    [endpoints.actionMount, endpoints.actionSubmit],
  );

  const syncLayers = () => setLayers([...client.stack]);
  const reportError = (err: unknown) => {
    const message = (err as Error).message || 'The action failed.';
    if (onErrorChange) onErrorChange(message);
    else notify(makeToast(message, 'danger'));
  };

  /**
   * Mounts an action on top of the open modals. It resolves to false when the mount fails,
   * or when another one is still in progress, for example after a double click.
   */
  const mount = async (frame: MountFrame, bulkRecordKeys?: string[], selectAll?: boolean) => {
    if (!contextToken || mountingRef.current) return false;
    mountingRef.current = true;
    onErrorChange?.('');
    try {
      await client.mount({ contextToken, frame, bulkRecordKeys, selectAll, tableQuery });
      return true;
    } catch (err) {
      reportError(err);
      return false;
    } finally {
      mountingRef.current = false;
    }
  };

  const push = async (frame: MountFrame) => {
    await mount(frame);
    syncLayers();
  };

  /** Closes all modals, then opens a new one. */
  const open = async (
    frame: MountFrame,
    bulkRecordKeys?: string[],
    options?: TableActionClickOptions,
  ) => {
    if (mountingRef.current) return;
    client.clear();
    await mount(frame, bulkRecordKeys, options?.selectAll);
    syncLayers();
  };

  /** Runs an action that has no modal: it mounts and submits in one step. */
  const run = async (
    frame: MountFrame,
    bulkRecordKeys?: string[],
    options?: TableActionClickOptions,
  ) => {
    if (mountingRef.current || submitting) return;
    client.clear();
    if (await mount(frame, bulkRecordKeys, options?.selectAll)) await submit();
  };

  /** Visits the URL of an action, opens its modal, or runs it. */
  const trigger = (
    action: ActionDescriptor,
    frame: MountFrame = { action: action.name },
    bulkRecordKeys?: string[],
    options?: TableActionClickOptions,
  ) => {
    if (action.opens_modal) void open(frame, bulkRecordKeys, options);
    else if (action.url) router.visit(action.url);
    else void run(frame, bulkRecordKeys, options);
  };

  const submit = async (state?: Record<string, unknown>) => {
    onErrorChange?.('');
    setSubmitting(true);
    try {
      const { outcome } = await client.submit(state);
      syncLayers();
      for (const notification of outcome.notifications ?? []) notify(notification);
      onSettled?.(outcome, client.stack.length === 0);
      if (outcome.type === 'redirect' && outcome.redirect_url) {
        router.visit(outcome.redirect_url);
      } else if (outcome.type === 'download' && outcome.download_url) {
        window.location.assign(outcome.download_url);
      } else if (outcome.type === 'push_modal' && outcome.push_frame) {
        await push(outcome.push_frame);
      }
    } catch (err) {
      reportError(err);
    } finally {
      setSubmitting(false);
    }
  };

  const modalProps: ActionModalStackProps = {
    ...uploads,
    layers,
    submitting,
    translations: filago.panel.translations,
    evaluateUrl: endpoints.schemaEvaluate,
    optionsUrl: endpoints.schemaOptions,
    validateStepUrl: endpoints.schemaValidateStep,
    headers: csrfHeaders(),
    actionsForKeyBindings: keyBindingActions
      .filter((action) => action.key_bindings?.length)
      .map((action) => ({ action, onTrigger: () => trigger(action) })),
    onCloseTop: () => {
      client.pop();
      syncLayers();
    },
    onSubmitTop: submit,
    onLayerPatch: (index, patch) => {
      client.patchLayer(index, patch);
      syncLayers();
    },
    onPushAction: (frame) => void push(frame),
  };

  return { open, trigger, modalProps };
}
