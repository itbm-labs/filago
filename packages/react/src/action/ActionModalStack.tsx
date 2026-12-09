import React, { useEffect, useMemo, useRef, useState } from 'react';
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
import { semanticColorText, translateUI } from '../utils/helpers.js';
import { useFocusTrap } from '../utils/a11y.js';

export interface ModalLayerClientPatch {
  state?: Record<string, unknown>;
  state_patch?: Record<string, unknown>;
  node_patches?: Record<string, NodePatch>;
  errors?: Record<string, string[]>;
  revision?: number;
}

export interface KeyBindingAction {
  action: ActionDescriptor;
  onTrigger: () => void;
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
 * Matches a browser KeyboardEvent against a Filament-style key binding string
 * such as "mod+s", "ctrl+enter", "shift+n", or "alt+d".
 */
export function matchesKeyBinding(event: KeyboardEvent, binding: string): boolean {
  const parts = binding
    .toLowerCase()
    .split('+')
    .map((p) => p.trim())
    .filter(Boolean);
  if (parts.length === 0) return false;

  let needCtrl = false;
  let needMeta = false;
  let needMod = false;
  let needShift = false;
  let needAlt = false;
  let key = '';

  for (const part of parts) {
    if (part === 'ctrl' || part === 'control') needCtrl = true;
    else if (part === 'meta' || part === 'cmd' || part === 'command') needMeta = true;
    else if (part === 'mod') needMod = true;
    else if (part === 'shift') needShift = true;
    else if (part === 'alt' || part === 'option') needAlt = true;
    else key = part;
  }

  if (!key) return false;
  const pressed = event.key.toLowerCase();
  const keyMatch =
    pressed === key ||
    (key === 'esc' && pressed === 'escape') ||
    (key === 'space' && pressed === ' ');
  if (!keyMatch) return false;

  if (needMod && !(event.metaKey || event.ctrlKey)) return false;
  if (!needMod && needCtrl !== event.ctrlKey) return false;
  if (!needMod && needMeta !== event.metaKey) return false;
  if (needShift !== event.shiftKey) return false;
  if (needAlt !== event.altKey) return false;
  return true;
}

/**
 * Binds ActionDescriptor.key_bindings globally in the browser (SSR-safe).
 */
export function useActionKeyBindings(bindings?: KeyBindingAction[], enabled = true): void {
  useEffect(() => {
    if (!enabled || !bindings || bindings.length === 0 || typeof window === 'undefined') return;
    const onKeyDown = (e: KeyboardEvent) => {
      for (const entry of bindings) {
        if (entry.action.disabled || !entry.action.key_bindings?.length) continue;
        if (entry.action.key_bindings.some((kb) => matchesKeyBinding(e, kb))) {
          e.preventDefault();
          entry.onTrigger();
          return;
        }
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [bindings, enabled]);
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
  const [localPatches, setLocalPatches] = useState<
    Record<
      number,
      {
        state?: Record<string, unknown>;
        nodes?: SchemaNode[];
        errors?: Record<string, string[]>;
        announcements?: string[];
      }
    >
  >({});

  const prevStatesRef = useRef<Record<number, Record<string, unknown>>>({});
  const evaluatorsRef = useRef<Map<string, SchemaEvaluatorClient>>(new Map());
  const topDialogRef = useRef<HTMLDivElement>(null);
  const isBusy = submitting || internalSubmitting;
  const topLayer = layers.length > 0 ? layers[layers.length - 1] : undefined;

  useFocusTrap(topDialogRef, layers.length > 0);

  // Clean up local patches when stack shrinks
  useEffect(() => {
    setLocalPatches((prev) => {
      const next: typeof prev = {};
      for (const [k, v] of Object.entries(prev)) {
        const idx = Number(k);
        if (idx < layers.length) next[idx] = v;
      }
      return next;
    });
  }, [layers.length]);

  // Cancel any in-flight modal evaluations on unmount
  useEffect(() => {
    return () => {
      for (const client of evaluatorsRef.current.values()) {
        client.cancel();
      }
      evaluatorsRef.current.clear();
    };
  }, []);

  const getEvaluator = (layer: ActiveModalLayer, idx: number): SchemaEvaluatorClient | null => {
    if (!evaluateUrl || !layer.schema?.context_token) return null;
    const key = `${idx}:${layer.actionToken}:${evaluateUrl}`;
    let client = evaluatorsRef.current.get(key);
    if (!client) {
      client = new SchemaEvaluatorClient(
        {
          evaluateUrl,
          optionsUrl,
          validateStepUrl,
          headers,
        },
        layer.schema.revision ?? 1,
      );
      evaluatorsRef.current.set(key, client);
    }
    return client;
  };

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

  // Key bindings for top modal extra footer actions
  const topModalBindings = useMemo<KeyBindingAction[]>(() => {
    const topIdx = layers.length - 1;
    const top = layers[topIdx];
    const list: KeyBindingAction[] = [];
    if (top?.modal.extra_footer_actions) {
      for (const act of top.modal.extra_footer_actions) {
        if (act.key_bindings?.length) {
          list.push({
            action: act,
            onTrigger: () => {
              if (onExtraFooterAction) onExtraFooterAction(act, topIdx);
              else if (act.opens_modal) onPushAction?.({ action: act.name, record_key: top.frame.record_key });
            },
          });
        }
      }
    }
    return list;
  }, [layers, onExtraFooterAction, onPushAction]);

  useActionKeyBindings(topModalBindings, layers.length > 0);
  useActionKeyBindings(actionsForKeyBindings, layers.length === 0);

  if (layers.length === 0) return null;

  const evaluateModalLive = (
    layer: ActiveModalLayer,
    idx: number,
    path: string,
    node: SchemaNode,
    prevState: Record<string, unknown>,
    nextState: Record<string, unknown>,
  ) => {
    if (!node.live || !layer.schema?.context_token) return;
    const client = getEvaluator(layer, idx);
    if (!client) return;
    const event = node.live.mode === 'blur' ? 'blur' : 'change';
    void client
      .evaluate({
        contextToken: layer.schema.context_token,
        triggerPath: path,
        triggerEvent: event,
        dirtyPaths: [path],
        prevState,
        state: nextState,
        debounceMs: event === 'blur' ? 0 : (node.live.debounce_ms ?? 0),
      })
      .then((resp) => {
        if (!resp) return;
        if (onLayerPatch) {
          onLayerPatch(idx, {
            state_patch: resp.state_patch,
            node_patches: resp.node_patches,
            errors: resp.errors ? { ...layer.errors, ...resp.errors } : undefined,
            revision: resp.revision,
          });
        } else {
          setLocalPatches((prev) => {
            const curr = prev[idx] ?? {};
            const baseState = curr.state ?? nextState;
            const baseNodes = curr.nodes ?? layer.schema?.nodes ?? [];
            const patchedState = resp.state_patch
              ? applyStatePatch(baseState, resp.state_patch)
              : baseState;
            const patchedNodes = resp.node_patches
              ? applyNodePatches(baseNodes, resp.node_patches)
              : baseNodes;
            if (resp.state_patch) {
              onLayerStateChange?.(idx, patchedState);
            }
            return {
              ...prev,
              [idx]: {
                state: patchedState,
                nodes: patchedNodes,
                errors: resp.errors ? { ...(curr.errors ?? layer.errors), ...resp.errors } : curr.errors,
                announcements: resp.a11y_announcements ?? curr.announcements,
              },
            };
          });
        }
      })
      .catch(() => {
        // Keep current modal state on transient network failure
      });
  };

  return (
    <>
      {layers.map((layer, idx) => {
        const isTop = idx === layers.length - 1;
        const local = localPatches[idx];
        const effectiveState = local?.state ?? layer.schema?.state ?? {};
        const effectiveNodes = local?.nodes ?? layer.schema?.nodes ?? [];
        const effectiveErrors = local?.errors ?? layer.errors;
        const modal = layer.modal;

        const handleSearchOptions = async (
          fieldPath: string,
          search: string,
        ): Promise<SelectOption[]> => {
          const client = getEvaluator(layer, idx);
          if (!client || !layer.schema?.context_token) return [];
          return client.searchOptions(layer.schema.context_token, fieldPath, search);
        };

        const handleValidateWizardStep = async (
          wizardId: string,
          stepIndex: number,
          st: Record<string, unknown>,
        ) => {
          const client = getEvaluator(layer, idx);
          if (!client || !layer.schema?.context_token) return { valid: true };
          const res = await client.validateWizardStep({
            contextToken: layer.schema.context_token,
            wizardId,
            stepIndex,
            state: st,
          });
          return { valid: res.valid, errors: res.errors };
        };

        return (
          <div
            key={`${layer.operation}-${idx}`}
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
                      announcements={local?.announcements}
                      onChange={(path, _val, nextState, node) => {
                        const prev = prevStatesRef.current[idx] ?? effectiveState;
                        prevStatesRef.current[idx] = nextState;
                        if (onLayerPatch) {
                          onLayerPatch(idx, { state: nextState });
                        } else {
                          setLocalPatches((p) => ({
                            ...p,
                            [idx]: { ...(p[idx] ?? {}), state: nextState },
                          }));
                        }
                        onLayerStateChange?.(idx, nextState);
                        if (node.live?.mode !== 'blur') {
                          evaluateModalLive(layer, idx, path, node, prev, nextState);
                        }
                      }}
                      onBlur={(path, node) => {
                        if (node.live?.mode === 'blur') {
                          const curr = prevStatesRef.current[idx] ?? effectiveState;
                          evaluateModalLive(layer, idx, path, node, effectiveState, curr);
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
                            {act.icon && <FilagoIcon name={act.icon} size={15} />}
                            <span>{act.label}</span>
                          </a>
                        ) : (
                          <button
                            key={act.name}
                            type="button"
                            className="fg-ac-btn"
                            data-color={act.color}
                            disabled={act.disabled || isBusy}
                            onClick={() => {
                              if (onExtraFooterAction) onExtraFooterAction(act, idx);
                              else if (act.opens_modal) {
                                onPushAction?.({
                                  action: act.name,
                                  record_key: layer.frame.record_key,
                                });
                              }
                            }}
                          >
                            {act.icon && <FilagoIcon name={act.icon} size={15} />}
                            <span>{act.label}</span>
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
