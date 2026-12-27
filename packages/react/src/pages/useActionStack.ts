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
import { errorText } from '../i18n.js';
import { makeToast, type PanelPage } from './support.js';

export interface ActionStackOptions {
  /** Signed context of the page or table that owns the actions. */
  contextToken: string | undefined;
  /** Current table query, sent so that "select all" matches the visible filters. */
  tableQuery?: TableQueryState;
  /** Actions with key_bindings that work while no modal is open. */
  keyBindingActions?: ActionDescriptor[];
  /** Receives an error to show in the page, or '' to clear it. The default is a toast. An
   * error of an open modal shows in the modal. */
  onErrorChange?: (message: string) => void;
  /** Receives the outcome after a submit, before a redirect or a download starts. */
  onSettled?: (outcome: ActionOutcome, stackIsEmpty: boolean) => void;
}

/** Connects a page or table to the lazy action modals of the server. */
export function useActionStack(
  { t, router, endpoints, uploads, uploading, notify }: PanelPage,
  { contextToken, tableQuery, keyBindingActions = [], onErrorChange, onSettled }: ActionStackOptions,
) {
  const [layers, setLayers] = useState<readonly ActiveModalLayer[]>([]);
  const [submitting, setSubmitting] = useState(false);
  const [modalError, setModalError] = useState('');
  const busyRef = useRef(false);
  const onSuccessRef = useRef<(() => void) | undefined>(undefined);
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
  /** Shows an error in the open modal, or else in the page. */
  const reportError = (message: string) => {
    if (client.current?.opensModal) setModalError(message);
    else if (onErrorChange) onErrorChange(message);
    else notify(makeToast(message, 'danger'));
  };

  /**
   * Starts an action on top of the open modals: it opens the modal, or runs the action when
   * it has none. A click while another action starts, such as a double click, does nothing.
   */
  const push = async (frame: MountFrame, bulkRecordKeys?: string[], selectAll?: boolean) => {
    if (!contextToken || busyRef.current) return;
    busyRef.current = true;
    onErrorChange?.('');
    setModalError('');
    try {
      const layer = await client.mount({
        contextToken,
        frame,
        bulkRecordKeys,
        selectAll,
        tableQuery,
      });
      if (layer.opensModal) syncLayers();
    } catch (err) {
      reportError(errorText(t, err));
      return;
    } finally {
      busyRef.current = false;
    }
    if (client.current && !client.current.opensModal) await submit();
  };

  /** Closes all modals, then starts an action. */
  const open = async (
    frame: MountFrame,
    bulkRecordKeys?: string[],
    options?: TableActionClickOptions,
  ) => {
    if (busyRef.current) return;
    client.clear();
    syncLayers();
    onSuccessRef.current = options?.onSuccess;
    await push(frame, bulkRecordKeys, options?.selectAll);
  };

  /** Visits the URL of an action, or starts it. */
  const trigger = (
    action: ActionDescriptor,
    frame: MountFrame = { action: action.name },
    bulkRecordKeys?: string[],
    options?: TableActionClickOptions,
  ) => {
    if (action.url && !action.opens_modal) router.visit(action.url);
    else void open(frame, bulkRecordKeys, options);
  };

  const submit = async (state?: Record<string, unknown>) => {
    if (busyRef.current || uploading) return;
    busyRef.current = true;
    onErrorChange?.('');
    setModalError('');
    setSubmitting(true);
    let next: MountFrame | undefined;
    try {
      const { outcome, errors } = await client.submit(state);
      for (const notification of outcome.notifications ?? []) notify(notification);
      if (outcome.type === 'halt') {
        // Without a modal, the action cannot stay open to show its errors.
        if (client.current && !client.current.opensModal) {
          client.pop();
          const messages = Object.values(errors ?? {}).flat();
          if (messages.length > 0) reportError(messages.join(' '));
        }
        return;
      }
      if (outcome.type === 'push_modal') {
        if (client.current && !client.current.opensModal) client.pop();
        next = outcome.push_frame;
        return;
      }
      const stackIsEmpty = client.stack.length === 0;
      onSettled?.(outcome, stackIsEmpty);
      if (stackIsEmpty) onSuccessRef.current?.();
      if (outcome.type === 'redirect' && outcome.redirect_url) {
        router.visit(outcome.redirect_url);
      } else if (outcome.type === 'download' && outcome.download_url) {
        window.location.assign(outcome.download_url);
      }
    } catch (err) {
      if (client.current && !client.current.opensModal) client.pop();
      reportError(errorText(t, err));
    } finally {
      syncLayers();
      setSubmitting(false);
      busyRef.current = false;
      if (next) void push(next);
    }
  };

  const modalProps: ActionModalStackProps = {
    ...uploads,
    layers,
    submitting,
    uploading,
    error: modalError,
    evaluateUrl: endpoints.schemaEvaluate,
    optionsUrl: endpoints.schemaOptions,
    validateStepUrl: endpoints.schemaValidateStep,
    headers: csrfHeaders(),
    actionsForKeyBindings: keyBindingActions
      .filter((action) => action.key_bindings?.length)
      .map((action) => ({ action, onTrigger: () => trigger(action) })),
    onCloseTop: () => {
      // An action that starts now belongs on top of the modal that is open.
      if (busyRef.current) return;
      client.pop();
      setModalError('');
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
