import React, { useEffect, useRef, useState } from 'react';
import {
  SchemaEvaluatorClient,
  applyNodePatches,
  applyStatePatch,
  type ActionDescriptor,
  type ActiveModalLayer,
  type MountFrame,
  type NodePatch,
  type SchemaNode,
  type SelectOption,
} from '@filago/core';
import { SchemaRenderer, type SchemaRendererProps } from '../schema/SchemaRenderer.js';
import { FilagoIcon } from '../components/Icon.js';
import { ActionContent } from '../components/ActionButton.js';
import { semanticColorText, translateUI } from '../utils/helpers.js';
import { useFocusTrap } from '../utils/a11y.js';
import { useLatest } from '../utils/hooks.js';
import { useActionKeyBindings, type KeyBindingAction } from '../utils/keyBindings.js';

export interface ModalLayerClientPatch {
  state?: Record<string, unknown>;
  state_patch?: Record<string, unknown>;
  node_patches?: Record<string, NodePatch>;
  errors?: Record<string, string[]>;
  revision?: number;
}

/** Changes that the stack keeps itself when the host does not pass onLayerPatch. */
interface LocalLayerPatch {
  state?: Record<string, unknown>;
  nodes?: SchemaNode[];
  errors?: Record<string, string[]>;
}

/** Drops the entries of layers that are no longer open. */
function keepOpenLayers<T>(
  record: Record<string, T>,
  layers: readonly ActiveModalLayer[],
): Record<string, T> {
  const open = new Set(layers.map((layer) => layer.actionToken));
  const entries = Object.entries(record).filter(([token]) => open.has(token));
  return entries.length === Object.keys(record).length ? record : Object.fromEntries(entries);
}

export interface ActionModalStackProps {
  layers: readonly ActiveModalLayer[];
  onCloseTop: () => void;
  onSubmitTop: (state?: Record<string, unknown>) => void | Promise<void>;
  onLayerStateChange?: (layerIndex: number, nextState: Record<string, unknown>) => void;
  onLayerPatch?: (layerIndex: number, patch: ModalLayerClientPatch) => void;
  onPushAction?: (frame: MountFrame) => void;
  onExtraFooterAction?: (action: ActionDescriptor, layerIndex: number) => void;
  onUpload?: SchemaRendererProps['onUpload'];
  onDeleteUpload?: SchemaRendererProps['onDeleteUpload'];
  uploadPreviewBaseUrl?: string;
  evaluateUrl?: string;
  optionsUrl?: string;
  validateStepUrl?: string;
  headers?: Record<string, string>;
  submitting?: boolean;
  actionsForKeyBindings?: KeyBindingAction[];
  translations?: Record<string, string>;
}

/**
 * Renders stacked WCAG-accessible Action Modals and Slide-Overs hydrated via /_action/mount,
 * with full reactive SchemaEvaluatorClient support (`Live()`, async `Select`, `Wizard` validation).
 */
export function ActionModalStack({
  layers,
  onCloseTop,
  onSubmitTop,
  onLayerStateChange,
  onLayerPatch,
  onPushAction,
  onExtraFooterAction,
  onUpload,
  onDeleteUpload,
  uploadPreviewBaseUrl,
  evaluateUrl,
  optionsUrl,
  validateStepUrl,
  headers,
  submitting = false,
  actionsForKeyBindings,
  translations,
}: ActionModalStackProps) {
  const [internalSubmitting, setInternalSubmitting] = useState(false);
  // Everything below is keyed by action token, because a layer index can be reused by
  // another modal while an evaluation is still in flight.
  const [localPatches, setLocalPatches] = useState<Record<string, LocalLayerPatch>>({});
  const [announcements, setAnnouncements] = useState<Record<string, string[]>>({});
  const evaluatorsRef = useRef<Map<string, SchemaEvaluatorClient>>(new Map());
  const layersRef = useLatest(layers);
  const topDialogRef = useRef<HTMLDivElement>(null);
  const isBusy = submitting || internalSubmitting;
  const topLayer = layers.length > 0 ? layers[layers.length - 1] : undefined;

  useFocusTrap(topDialogRef, layers.length > 0, topLayer?.actionToken);

  // Create an evaluator for each new layer, while its state is still the one that the
  // server evaluated. Drop the data and cancel the evaluations of closed layers.
  useEffect(() => {
    const evaluators = evaluatorsRef.current;
    for (const { actionToken, schema } of layers) {
      if (!evaluateUrl || !schema?.context_token || evaluators.has(actionToken)) continue;
      evaluators.set(
        actionToken,
        new SchemaEvaluatorClient(
          { evaluateUrl, optionsUrl, validateStepUrl, headers, initialState: schema.state },
          schema.revision ?? 1,
        ),
      );
    }
    for (const [token, client] of evaluators) {
      if (layers.some((layer) => layer.actionToken === token)) continue;
      client.cancel();
      evaluators.delete(token);
    }
    setLocalPatches((prev) => keepOpenLayers(prev, layers));
    setAnnouncements((prev) => keepOpenLayers(prev, layers));
  }, [layers, evaluateUrl, optionsUrl, validateStepUrl, headers]);

  // Cancel any in-flight modal evaluations on unmount
  useEffect(() => {
    const evaluators = evaluatorsRef.current;
    return () => {
      for (const client of evaluators.values()) client.cancel();
      evaluators.clear();
    };
  }, []);

  // Escape closes top modal unless busy, already handled by nested widget, or close_by_escape === false
  useEffect(() => {
    if (layers.length === 0) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || e.defaultPrevented || isBusy) return;
      if (topLayer?.modal.close_by_escape === false) return;
      e.preventDefault();
      e.stopPropagation();
      onCloseTop();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [layers.length, isBusy, topLayer, onCloseTop]);

  const triggerExtraFooterAction = (action: ActionDescriptor, layerIndex: number) => {
    if (onExtraFooterAction) {
      onExtraFooterAction(action, layerIndex);
    } else if (action.opens_modal) {
      onPushAction?.({ action: action.name, record_key: layers[layerIndex].frame.record_key });
    }
  };

  const topModalBindings: KeyBindingAction[] = (topLayer?.modal.extra_footer_actions ?? []).map(
    (action) => ({
      action,
      onTrigger: () => triggerExtraFooterAction(action, layers.length - 1),
    }),
  );
  useActionKeyBindings(topModalBindings, layers.length > 0);
  useActionKeyBindings(actionsForKeyBindings, layers.length === 0);

  if (layers.length === 0) return null;

  const evaluateModalLive = (
    layer: ActiveModalLayer,
    path: string,
    node: SchemaNode,
    state: Record<string, unknown>,
  ) => {
    const client = evaluatorsRef.current.get(layer.actionToken);
    if (!node.live || !client || !layer.schema) return;
    const event = node.live.mode === 'blur' ? 'blur' : 'change';
    const token = layer.actionToken;
    void client
      .evaluate({
        contextToken: layer.schema.context_token,
        triggerPath: path,
        triggerEvent: event,
        dirtyPaths: [path],
        state,
        debounceMs: event === 'blur' ? 0 : (node.live.debounce_ms ?? 0),
      })
      .then((resp) => {
        const idx = layersRef.current.findIndex((item) => item.actionToken === token);
        if (!resp || idx < 0) return;
        const current = layersRef.current[idx];
        if (resp.a11y_announcements) {
          const next = resp.a11y_announcements;
          setAnnouncements((prev) => ({ ...prev, [token]: next }));
        }
        if (onLayerPatch) {
          onLayerPatch(idx, {
            state_patch: resp.state_patch,
            node_patches: resp.node_patches,
            errors: resp.errors ? { ...current.errors, ...resp.errors } : undefined,
            revision: resp.revision,
          });
          return;
        }
        setLocalPatches((prev) => {
          const local = prev[token] ?? {};
          return {
            ...prev,
            [token]: {
              state: applyStatePatch(local.state ?? state, resp.state_patch),
              nodes: applyNodePatches(local.nodes ?? current.schema?.nodes ?? [], resp.node_patches),
              errors: resp.errors
                ? { ...(local.errors ?? current.errors), ...resp.errors }
                : local.errors,
            },
          };
        });
      })
      .catch(() => {
        // Keep current modal state on transient network failure
      });
  };

  return (
    <>
      {layers.map((layer, idx) => {
        const isTop = idx === layers.length - 1;
        const local = localPatches[layer.actionToken];
        const effectiveState = local?.state ?? layer.schema?.state ?? {};
        const effectiveNodes = local?.nodes ?? layer.schema?.nodes ?? [];
        const effectiveErrors = local?.errors ?? layer.errors;
        const modal = layer.modal;

        const handleSearchOptions = async (
          fieldPath: string,
          search: string,
        ): Promise<SelectOption[]> => {
          const client = evaluatorsRef.current.get(layer.actionToken);
          if (!client || !layer.schema?.context_token) return [];
          return client.searchOptions(layer.schema.context_token, fieldPath, search);
        };

        const handleValidateWizardStep = async (
          wizardId: string,
          stepIndex: number,
          st: Record<string, unknown>,
        ) => {
          const client = evaluatorsRef.current.get(layer.actionToken);
          if (!client || !layer.schema?.context_token) return { valid: true };
          return client.validateWizardStep({
            contextToken: layer.schema.context_token,
            wizardId,
            stepIndex,
            state: st,
          });
        };

        return (
          <div
            key={layer.actionToken || idx}
            className="fg-ac-modal-backdrop"
            data-slide-over={String(modal.slide_over)}
            style={{ zIndex: 50 + idx }}
            role={modal.a11y_role || 'dialog'}
            aria-modal="true"
            aria-labelledby={`fg-modal-heading-${idx}`}
            onClick={(e) => {
              if (isTop && modal.close_by_click && e.target === e.currentTarget && !isBusy) {
                onCloseTop();
              }
            }}
          >
            <div
              ref={isTop ? topDialogRef : undefined}
              className="fg-ac-modal"
              data-width={modal.width}
              data-sticky-header={modal.sticky_header ? 'true' : undefined}
              data-sticky-footer={modal.sticky_footer ? 'true' : undefined}
            >
              <div className="fg-modal-header">
                <div style={{ display: 'flex', alignItems: 'flex-start', gap: '0.75rem', minWidth: 0 }}>
                  {modal.icon && (
                    <span
                      className="fg-modal-icon"
                      data-color={modal.icon_color ?? 'primary'}
                      style={{ color: semanticColorText(modal.icon_color ?? 'primary') }}
                    >
                      <FilagoIcon name={modal.icon} size={22} />
                    </span>
                  )}
                  <div style={{ minWidth: 0 }}>
                    <h2 id={`fg-modal-heading-${idx}`} className="fg-modal-heading">
                      {modal.heading}
                    </h2>
                    {modal.description && (
                      <p className="fg-modal-desc">{modal.description}</p>
                    )}
                  </div>
                </div>
                <button
                  type="button"
                  className="fg-ac-btn fg-icon-btn fg-btn-xs"
                  aria-label={translateUI(translations, 'close', 'Close')}
                  disabled={isBusy}
                  onClick={onCloseTop}
                >
                  <FilagoIcon name="heroicon-o-x-mark" size={16} />
                </button>
              </div>

              <form
                className="fg-modal-form"
                onSubmit={async (e) => {
                  e.preventDefault();
                  if (!isTop || isBusy) return;
                  setInternalSubmitting(true);
                  try {
                    await onSubmitTop(layer.schema ? effectiveState : undefined);
                  } finally {
                    setInternalSubmitting(false);
                  }
                }}
              >
                {layer.schema && (
                  <div className="fg-modal-body">
                    <SchemaRenderer
                      nodes={effectiveNodes}
                      state={effectiveState}
                      errors={effectiveErrors}
                      announcements={announcements[layer.actionToken]}
                      onChange={(path, _val, nextState, node) => {
                        if (onLayerPatch) {
                          onLayerPatch(idx, { state: nextState });
                        } else {
                          setLocalPatches((prev) => ({
                            ...prev,
                            [layer.actionToken]: { ...prev[layer.actionToken], state: nextState },
                          }));
                        }
                        onLayerStateChange?.(idx, nextState);
                        if (node.live?.mode !== 'blur') {
                          evaluateModalLive(layer, path, node, nextState);
                        }
                      }}
                      onBlur={(path, node) => {
                        if (node.live?.mode === 'blur') {
                          evaluateModalLive(layer, path, node, effectiveState);
                        }
                      }}
                      onTriggerAction={onPushAction}
                      onUpload={onUpload}
                      onDeleteUpload={onDeleteUpload}
                      uploadPreviewBaseUrl={uploadPreviewBaseUrl}
                      onSearchOptions={evaluateUrl ? handleSearchOptions : undefined}
                      onValidateWizardStep={evaluateUrl ? handleValidateWizardStep : undefined}
                    />
                  </div>
                )}

                <div className="fg-modal-footer">
                  {modal.extra_footer_actions && modal.extra_footer_actions.length > 0 && (
                    <div className="fg-modal-extra-actions">
                      {modal.extra_footer_actions.map((act) =>
                        act.url && !act.opens_modal ? (
                          <a
                            key={act.name}
                            href={act.url}
                            className="fg-ac-btn"
                            data-color={act.color}
                          >
                            <ActionContent action={act} />
                          </a>
                        ) : (
                          <button
                            key={act.name}
                            type="button"
                            className="fg-ac-btn"
                            data-color={act.color}
                            disabled={act.disabled || isBusy}
                            onClick={() => triggerExtraFooterAction(act, idx)}
                          >
                            <ActionContent action={act} />
                          </button>
                        ),
                      )}
                    </div>
                  )}

                  <div className="fg-modal-primary-actions">
                    <button
                      type="button"
                      className="fg-ac-btn"
                      disabled={isBusy}
                      onClick={onCloseTop}
                    >
                      {modal.cancel_label || translateUI(translations, 'cancel', 'Cancel')}
                    </button>
                    <button
                      type="submit"
                      className="fg-ac-btn"
                      data-color={modal.submit_color || 'primary'}
                      disabled={isBusy}
                    >
                      {isBusy
                        ? translateUI(translations, 'submitting', 'Submitting…')
                        : modal.submit_label || translateUI(translations, 'submit', 'Submit')}
                    </button>
                  </div>
                </div>
              </form>
            </div>
          </div>
        );
      })}
    </>
  );
}
