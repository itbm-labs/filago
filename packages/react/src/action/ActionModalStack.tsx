import React, { useEffect } from 'react';
import type { ActiveModalLayer, MountFrame } from '@filago/core';
import { SchemaRenderer } from '../schema/SchemaRenderer.js';

export interface ActionModalStackProps {
  layers: readonly ActiveModalLayer[];
  onCloseTop: () => void;
  onSubmitTop: (state?: Record<string, unknown>) => void;
  onLayerStateChange?: (layerIndex: number, nextState: Record<string, unknown>) => void;
  onPushAction?: (frame: MountFrame) => void;
  onUpload?: (file: File) => Promise<string>;
}

/**
 * Renders stacked WCAG-accessible Action Modals and Slide-Overs hydrated via /_action/mount.
 */
export function ActionModalStack({
  layers,
  onCloseTop,
  onSubmitTop,
  onLayerStateChange,
  onPushAction,
  onUpload,
}: ActionModalStackProps) {
  useEffect(() => {
    if (layers.length === 0) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        onCloseTop();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [layers.length, onCloseTop]);

  if (layers.length === 0) return null;

  return (
    <>
      {layers.map((layer, idx) => {
        const isTop = idx === layers.length - 1;
        return (
          <div
            key={`${layer.operation}-${idx}`}
            className="fg-ac-modal-backdrop"
            data-slide-over={String(layer.modal.slide_over)}
            style={{ zIndex: 50 + idx }}
            role={layer.modal.a11y_role || 'dialog'}
            aria-modal="true"
            aria-labelledby={`fg-modal-heading-${idx}`}
            onClick={(e) => {
              if (isTop && layer.modal.close_by_click && e.target === e.currentTarget) {
                onCloseTop();
              }
            }}
          >
            <div className="fg-ac-modal" data-width={layer.modal.width}>
              <h2 id={`fg-modal-heading-${idx}`} style={{ margin: '0 0 0.5rem', fontSize: '1.125rem' }}>
                {layer.modal.heading}
              </h2>
              {layer.modal.description && (
                <p style={{ margin: '0 0 1rem', fontSize: '0.875rem', opacity: 0.8 }}>
                  {layer.modal.description}
                </p>
              )}

              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  if (isTop) {
                    onSubmitTop(layer.schema?.state);
                  }
                }}
              >
                {layer.schema && (
                  <SchemaRenderer
                    nodes={layer.schema.nodes}
                    state={layer.schema.state}
                    errors={layer.errors}
                    onChange={(_path, _val, nextState) => onLayerStateChange?.(idx, nextState)}
                    onTriggerAction={onPushAction}
                    onUpload={onUpload}
                  />
                )}

                <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '0.5rem', marginTop: '1.25rem' }}>
                  <button type="button" className="fg-ac-btn" onClick={onCloseTop}>
                    {layer.modal.cancel_label || 'Cancel'}
                  </button>
                  <button type="submit" className="fg-ac-btn" data-color="primary">
                    {layer.modal.submit_label || 'Submit'}
                  </button>
                </div>
              </form>
            </div>
          </div>
        );
      })}
    </>
  );
}
