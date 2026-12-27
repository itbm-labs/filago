import React, { useEffect, useRef, useState } from 'react';
import { FilagoIcon } from '../../components/Icon.js';
import { useTranslate } from '../../i18n.js';
import { useEscapeKey, useFocusTrap } from '../../utils/a11y.js';

const PREVIEW_MAX_PX = 640;

interface ImageEdit {
  /** Degrees, in steps of 90. */
  rotation: number;
  zoom: number;
  /** Aspect ratio such as "16:9", or "free". */
  ratio: string;
}

/** Returns the export type for an edited image, so that a JPEG or WebP keeps its format. */
export function imageMimeType(filename: string): string {
  const ext = /\.(\w+)$/.exec(filename)?.[1].toLowerCase();
  if (ext === 'jpg' || ext === 'jpeg') return 'image/jpeg';
  return ext === 'webp' ? 'image/webp' : 'image/png';
}

function drawEditedImage(
  canvas: HTMLCanvasElement,
  img: HTMLImageElement,
  { rotation, zoom, ratio }: ImageEdit,
  maxDimension = Infinity,
): void {
  const ctx = canvas.getContext('2d');
  if (!ctx) return;

  const isSideways = rotation % 180 !== 0;
  let width = isSideways ? img.height : img.width;
  let height = isSideways ? img.width : img.height;
  const parts = /^(\d+(?:\.\d+)?):(\d+(?:\.\d+)?)$/.exec(ratio);
  if (parts) {
    const target = Number(parts[1]) / Number(parts[2]);
    if (width / height > target) width = height * target;
    else height = width / target;
  }

  const fit = Math.min(1, maxDimension / Math.max(width, height));
  canvas.width = Math.max(1, Math.round(width * fit));
  canvas.height = Math.max(1, Math.round(height * fit));
  ctx.translate(canvas.width / 2, canvas.height / 2);
  ctx.rotate((rotation * Math.PI) / 180);
  ctx.scale(zoom * fit, zoom * fit);
  ctx.drawImage(img, -img.width / 2, -img.height / 2);
}

/** Rotates, zooms, and crops an image. */
export function ImageEditorModal({
  src,
  mimeType,
  aspectRatios,
  onCancel,
  onSave,
}: {
  src: string;
  mimeType: string;
  aspectRatios: string[];
  onCancel: () => void;
  onSave: (blob: Blob) => void;
}) {
  const t = useTranslate();
  const [edit, setEdit] = useState<ImageEdit>({
    rotation: 0,
    zoom: 1,
    ratio: aspectRatios[0] ?? 'free',
  });
  const [error, setError] = useState('');
  const [image, setImage] = useState<HTMLImageElement | null>(null);
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const dialogRef = useRef<HTMLDivElement>(null);
  useFocusTrap(dialogRef);
  useEscapeKey(true, onCancel);

  const loadError = t('image_load_failed', 'The image did not load.');
  useEffect(() => {
    const img = new Image();
    img.crossOrigin = 'anonymous';
    img.onload = () => setImage(img);
    img.onerror = () => setError(loadError);
    img.src = src;
    return () => {
      img.onload = null;
      img.onerror = null;
    };
  }, [src, loadError]);

  useEffect(() => {
    if (image && canvasRef.current) {
      drawEditedImage(canvasRef.current, image, edit, PREVIEW_MAX_PX);
    }
  }, [image, edit]);

  const rotate = (degrees: number) =>
    setEdit((prev) => ({ ...prev, rotation: (prev.rotation + degrees + 360) % 360 }));

  const save = () => {
    if (!image) return;
    // The canvas on the page is a small preview, so export from a canvas of the full size.
    const canvas = document.createElement('canvas');
    drawEditedImage(canvas, image, edit);
    canvas.toBlob((blob) => {
      if (blob) onSave(blob);
      else setError(t('image_save_failed', 'The edited image cannot be saved.'));
    }, mimeType);
  };

  const title = t('edit_image', 'Edit image');
  return (
    <div className="fg-ac-modal-backdrop" role="dialog" aria-modal="true" aria-label={title}>
      <div ref={dialogRef} className="fg-ac-modal" data-width="lg">
        <div className="fg-section-heading">
          <h3 className="fg-modal-heading">{title}</h3>
          <button
            type="button"
            className="fg-ac-btn fg-icon-btn"
            aria-label={t('close', 'Close')}
            onClick={onCancel}
          >
            <FilagoIcon name="heroicon-o-x-mark" size={16} />
          </button>
        </div>

        <div className="fg-image-editor-stage">
          <canvas ref={canvasRef} />
        </div>
        {error && (
          <p className="fg-fo-error" role="alert">
            {error}
          </p>
        )}

        <div className="fg-ta-toolbar-group">
          <button type="button" className="fg-ac-btn fg-btn-xs" onClick={() => rotate(-90)}>
            {t('rotate_left', 'Rotate left')}
          </button>
          <button type="button" className="fg-ac-btn fg-btn-xs" onClick={() => rotate(90)}>
            {t('rotate_right', 'Rotate right')}
          </button>
          <label className="fg-cell-line">
            <span>{t('zoom', 'Zoom')}</span>
            <input
              type="range"
              min={1}
              max={2.5}
              step={0.1}
              value={edit.zoom}
              onChange={(event) => setEdit({ ...edit, zoom: Number(event.target.value) })}
            />
          </label>
          {aspectRatios.length > 0 && (
            <select
              className="fg-fo-input fg-toolbar-select"
              aria-label={t('aspect_ratio', 'Aspect ratio')}
              value={edit.ratio}
              onChange={(event) => setEdit({ ...edit, ratio: event.target.value })}
            >
              <option value="free">{t('aspect_ratio_free', 'Free')}</option>
              {aspectRatios.map((ratio) => (
                <option key={ratio} value={ratio}>
                  {ratio}
                </option>
              ))}
            </select>
          )}
        </div>

        <div className="fg-modal-footer">
          <button type="button" className="fg-ac-btn" onClick={onCancel}>
            {t('cancel', 'Cancel')}
          </button>
          <button
            type="button"
            className="fg-ac-btn"
            data-color="primary"
            disabled={!image}
            onClick={save}
          >
            {t('apply', 'Apply')}
          </button>
        </div>
      </div>
    </div>
  );
}
