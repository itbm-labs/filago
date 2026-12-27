import React, { useEffect, useRef, useState } from 'react';
import {
  SchemaEvaluatorClient,
  type ActionDescriptor,
  type ActiveModalLayer,
  type ModalLayerPatch,
  type MountFrame,
  type SchemaNode,
} from '@filago/core';
import { ActionButton } from '../components/ActionButton.js';
import { FilagoIcon } from '../components/Icon.js';
import { errorText, useTranslate } from '../i18n.js';
import { useFilagoRouter } from '../registry.js';
import { SchemaRenderer, type SchemaRendererProps } from '../schema/SchemaRenderer.js';
import { useFocusTrap } from '../utils/a11y.js';
import { semanticColorText } from '../utils/helpers.js';
import { useLatest } from '../utils/hooks.js';
import { useActionKeyBindings, type KeyBindingAction } from '../utils/keyBindings.js';

export interface ActionModalStackProps
  extends Pick<SchemaRendererProps, 'onUpload' | 'onDeleteUpload' | 'uploadPreviewBaseUrl'> {
  layers: readonly ActiveModalLayer[];
  onCloseTop: () => void;
  onSubmitTop: (state?: Record<string, unknown>) => void | Promise<void>;
  /** Receives the changes that the user or a live field makes to an open modal. */
  onLayerPatch: (layerIndex: number, patch: ModalLayerPatch) => void;
  /** Starts an action of a modal, on top of the modals that are open. */
  onPushAction?: (frame: MountFrame) => void;
  evaluateUrl?: string;
  optionsUrl?: string;
  validateStepUrl?: string;
  headers?: Record<string, string>;
  submitting?: boolean;
  /** True while a file uploads. The modal cannot submit then, because the file is missing. */
  uploading?: boolean;
  /** Error of the last submit that belongs to no field. */
  error?: string;
  /** Actions with key bindings that work while no modal is open. */
  actionsForKeyBindings?: KeyBindingAction[];
}

/** The action modals and slide-overs that are open, one on top of the other. */
export function ActionModalStack(props: ActionModalStackProps) {
  const { layers, onCloseTop, submitting = false, actionsForKeyBindings } = props;
  const topLayer = layers[layers.length - 1];
  const topIndex = layers.length - 1;

  // The modal with the focus handles its own Escape key first, for example to close a menu.
  const canEscape = topLayer !== undefined && topLayer.modal.close_by_escape !== false && !submitting;
  const onCloseTopRef = useLatest(onCloseTop);
  useEffect(() => {
    if (!canEscape) return;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key !== 'Escape' || event.defaultPrevented) return;
      event.preventDefault();
      onCloseTopRef.current();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [canEscape, onCloseTopRef]);

  useActionKeyBindings(
    actionsForKeyBindings?.map(({ action, onTrigger }) => ({
      action,
      // Another part of the page can have a dialog open, for example the search.
      onTrigger: () => {
        if (!document.querySelector('[aria-modal="true"]')) onTrigger();
      },
    })),
    topLayer === undefined,
  );

  return layers.map((layer, index) => (
    <ActionModal
      key={layer.actionToken}
      {...props}
      layer={layer}
      layerIndex={index}
      isTop={index === topIndex}
    />
  ));
}

function ActionModal({
  layer,
  layerIndex,
  isTop,
  onCloseTop,
  onSubmitTop,
  onLayerPatch,
  onPushAction,
  onUpload,
  onDeleteUpload,
  uploadPreviewBaseUrl,
  evaluateUrl,
  optionsUrl,
  validateStepUrl,
  headers,
  submitting = false,
  uploading = false,
  error,
}: ActionModalStackProps & { layer: ActiveModalLayer; layerIndex: number; isTop: boolean }) {
  const t = useTranslate();
  const router = useFilagoRouter();
  const dialogRef = useRef<HTMLDivElement>(null);
  const [announcements, setAnnouncements] = useState<string[]>([]);
  const [liveError, setLiveError] = useState('');
  const { modal, schema, errors } = layer;
  // A modal without fields has no other place for its errors.
  const messages = [isTop && error, liveError, ...(schema ? [] : Object.values(errors).flat())].filter(
    (message): message is string => Boolean(message),
  );
  const headingId = `fg-modal-heading-${layerIndex}`;
  useFocusTrap(dialogRef, true, isTop);

  // The evaluator starts with the state that the server evaluated, and stops with the modal.
  const [evaluator] = useState(() =>
    evaluateUrl && schema?.context_token
      ? new SchemaEvaluatorClient(
          { evaluateUrl, optionsUrl, validateStepUrl, headers, initialState: schema.state },
          schema.revision ?? 1,
        )
      : undefined,
  );
  useEffect(() => () => evaluator?.cancel(), [evaluator]);

  const layerRef = useLatest(layer);
  const evaluateLive = async (path: string, node: SchemaNode, state: Record<string, unknown>) => {
    if (!node.live || !evaluator || !schema) return;
    const event = node.live.mode === 'blur' ? 'blur' : 'change';
    try {
      const response = await evaluator.evaluate({
        contextToken: schema.context_token,
        triggerPath: path,
        triggerEvent: event,
        dirtyPaths: [path],
        state,
        debounceMs: event === 'blur' ? 0 : (node.live.debounce_ms ?? 0),
      });
      if (!response) return;
      setLiveError('');
      setAnnouncements(response.a11y_announcements ?? []);
      onLayerPatch(layerIndex, {
        state_patch: response.state_patch,
        node_patches: response.node_patches,
        errors: response.errors && { ...layerRef.current.errors, ...response.errors },
        revision: response.revision,
      });
    } catch (err) {
      setLiveError(errorText(t, err));
    }
  };

  const extraActions = modal.extra_footer_actions ?? [];
  const runExtraAction = ({ name }: ActionDescriptor) =>
    onPushAction?.({ action: name, record_key: layer.frame.record_key });
  useActionKeyBindings(
    extraActions.map((action) => ({ action, onTrigger: () => runExtraAction(action) })),
    isTop && !submitting,
  );

  return (
    <div
      className="fg-ac-modal-backdrop"
      data-slide-over={String(modal.slide_over)}
      style={{ zIndex: 50 + layerIndex }}
      role={modal.a11y_role || 'dialog'}
      aria-modal="true"
      aria-labelledby={headingId}
      onClick={(event) => {
        if (isTop && modal.close_by_click && event.target === event.currentTarget && !submitting) {
          onCloseTop();
        }
      }}
    >
      <div
        ref={dialogRef}
        className="fg-ac-modal"
        data-width={modal.width}
        data-sticky-header={modal.sticky_header ? 'true' : undefined}
        data-sticky-footer={modal.sticky_footer ? 'true' : undefined}
      >
        <div className="fg-modal-header">
          {modal.icon && (
            <span
              className="fg-modal-icon"
              style={{ color: semanticColorText(modal.icon_color ?? 'primary') }}
            >
              <FilagoIcon name={modal.icon} size={22} />
            </span>
          )}
          <div className="fg-modal-title">
            <h2 id={headingId} className="fg-modal-heading">
              {modal.heading}
            </h2>
            {modal.description && <p className="fg-modal-desc">{modal.description}</p>}
          </div>
          <button
            type="button"
            className="fg-ac-btn fg-icon-btn fg-btn-xs"
            aria-label={t('close', 'Close')}
            disabled={submitting}
            onClick={onCloseTop}
          >
            <FilagoIcon name="heroicon-o-x-mark" size={16} />
          </button>
        </div>

        <form
          className="fg-modal-form"
          noValidate
          onSubmit={(event) => {
            event.preventDefault();
            if (isTop && !submitting && !uploading && modal.submit_label) void onSubmitTop(schema?.state);
          }}
        >
          {messages.map((message) => (
            <p key={message} role="alert" className="fg-fo-error">
              {message}
            </p>
          ))}
          {schema && (
            <div className="fg-modal-body">
              <SchemaRenderer
                nodes={schema.nodes}
                state={schema.state}
                errors={errors}
                announcements={announcements}
                onChange={(path, _value, state, node) => {
                  const { [path]: _fixed, ...otherErrors } = errors;
                  onLayerPatch(layerIndex, { state, errors: otherErrors });
                  if (node.live?.mode !== 'blur') void evaluateLive(path, node, state);
                }}
                onBlur={(path, node, state) => {
                  if (node.live?.mode === 'blur') void evaluateLive(path, node, state);
                }}
                onTriggerAction={onPushAction}
                onUpload={onUpload}
                onDeleteUpload={onDeleteUpload}
                uploadPreviewBaseUrl={uploadPreviewBaseUrl}
                onSearchOptions={
                  evaluator &&
                  ((path, search) =>
                    evaluator.searchOptions(schema.context_token, path, search, schema.state))
                }
                onValidateWizardStep={
                  evaluator &&
                  ((wizardId, stepIndex, state) =>
                    evaluator.validateWizardStep({
                      contextToken: schema.context_token,
                      wizardId,
                      stepIndex,
                      state,
                    }))
                }
              />
            </div>
          )}

          <div className="fg-modal-footer">
            {extraActions.length > 0 && (
              <div className="fg-modal-extra-actions">
                {extraActions.map((action) => (
                  <ActionButton
                    key={action.name}
                    action={{ ...action, disabled: action.disabled || submitting }}
                    onTrigger={runExtraAction}
                    onNavigate={(url) => router.visit(url)}
                  />
                ))}
              </div>
            )}
            <div className="fg-modal-primary-actions">
              <button type="button" className="fg-ac-btn" disabled={submitting} onClick={onCloseTop}>
                {modal.cancel_label || t('cancel', 'Cancel')}
              </button>
              {modal.submit_label && (
                <button
                  type="submit"
                  className="fg-ac-btn"
                  data-color={modal.submit_color || 'primary'}
                  disabled={submitting || uploading}
                >
                  {submitting ? t('submitting', 'Submitting…') : modal.submit_label}
                </button>
              )}
            </div>
          </div>
        </form>
      </div>
    </div>
  );
}
