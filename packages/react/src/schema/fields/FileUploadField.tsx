import React, { useEffect, useRef, useState } from 'react';
import type { SchemaNode } from '@filago/core';
import { FilagoIcon } from '../../components/Icon.js';
import { errorText, useTranslate } from '../../i18n.js';
import { formatBytes, isImageUrl, moveItem } from '../../utils/helpers.js';
import { listProp, numberProp, useField, useSchema } from '../context.js';
import { ImageEditorModal, imageMimeType } from './ImageEditorModal.js';
import { toSelectedValues } from './options.js';

interface FileInfo {
  name: string;
  sizeBytes?: number;
  previewUrl?: string;
}

/** An uploaded file that the form has not saved yet has a token with this prefix. */
const TOKEN_PREFIX = 'up_';

function isAcceptedFile(file: File, acceptedTypes: string[]): boolean {
  const name = file.name.toLowerCase();
  const type = file.type.toLowerCase();
  return (
    acceptedTypes.length === 0 ||
    acceptedTypes.some((accepted) => {
      const rule = accepted.trim().toLowerCase();
      if (rule === '*/*') return true;
      if (rule.startsWith('.')) return name.endsWith(rule);
      return rule.endsWith('/*') ? type.startsWith(rule.slice(0, -1)) : type === rule;
    })
  );
}

/** Uploads files one after the other. The value has a token for each new file. */
function useUploads(node: SchemaNode) {
  const t = useTranslate();
  const { onUpload, onDeleteUpload, uploadPreviewBaseUrl, currentValue } = useSchema();
  const { path, set, blur } = useField(node);
  const isMultiple = Boolean(node.props?.multiple);
  const acceptedTypes = listProp<string>(node, 'accepted_file_types');
  const maxBytes = (numberProp(node, 'max_size_kb') ?? Infinity) * 1024;
  const maxFiles = isMultiple ? (numberProp(node, 'max_files') ?? Infinity) : 1;

  const [progress, setProgress] = useState<number | null>(null);
  const [error, setError] = useState('');
  const [infoByToken, setInfoByToken] = useState<Record<string, FileInfo>>({});
  const objectUrlsRef = useRef<string[]>([]);
  useEffect(() => () => objectUrlsRef.current.forEach((url) => URL.revokeObjectURL(url)), []);

  // The value can change while a file uploads, so do not use the value of the last render.
  const currentTokens = () => toSelectedValues(currentValue(path));

  const upload = async (file: File): Promise<string | undefined> => {
    if (!onUpload) return undefined;
    setProgress(0);
    try {
      const result = await onUpload(file, setProgress);
      const { token, meta } = typeof result === 'string' ? { token: result } : result;
      let previewUrl = meta?.preview_url;
      if (!previewUrl && file.type.startsWith('image/')) {
        previewUrl = URL.createObjectURL(file);
        objectUrlsRef.current.push(previewUrl);
      }
      setInfoByToken((prev) => ({
        ...prev,
        [token]: {
          name: meta?.name ?? file.name,
          sizeBytes: meta?.size_bytes ?? file.size,
          previewUrl,
        },
      }));
      return token;
    } catch (err) {
      setError(errorText(t, err));
      return undefined;
    } finally {
      setProgress(null);
    }
  };

  /** Deletes a file that no saved record uses. */
  const discard = async (token: string) => {
    if (!token.startsWith(TOKEN_PREFIX)) return;
    try {
      await onDeleteUpload?.(token);
    } catch {
      // The server deletes files that no form uses after some time.
    }
  };

  const checkFile = (file: File): string => {
    if (file.size > maxBytes) {
      return t('file_too_large', ':file is larger than the maximum of :size.', {
        file: file.name,
        size: formatBytes(maxBytes),
      });
    }
    if (!isAcceptedFile(file, acceptedTypes)) {
      return t('file_type_not_accepted', ':file has a type that is not accepted (:types).', {
        file: file.name,
        types: acceptedTypes.join(', '),
      });
    }
    return '';
  };

  return {
    progress,
    error,
    infoOf: (token: string): FileInfo => {
      const known = infoByToken[token];
      if (known) return known;
      const isToken = token.startsWith(TOKEN_PREFIX);
      let previewUrl = /^(https?:|\/|data:|blob:)/i.test(token) ? token : undefined;
      if (isToken && uploadPreviewBaseUrl) {
        previewUrl = `${uploadPreviewBaseUrl.replace(/\/$/, '')}/${encodeURIComponent(token)}`;
      }
      return { name: isToken ? t('uploaded_file', 'Uploaded file') : token.split('/').pop() || token, previewUrl };
    },
    add: async (files: File[]) => {
      if (!onUpload || files.length === 0) return;
      setError('');
      const free = isMultiple ? maxFiles - currentTokens().length : 1;
      if (files.length > free) {
        setError(t('too_many_files', 'Maximum number of files: :count.', { count: maxFiles }));
        return;
      }
      const rejected = files.map(checkFile).find(Boolean);
      if (rejected) {
        setError(rejected);
        return;
      }
      for (const file of files) {
        const token = await upload(file);
        if (!token) break;
        const previous = currentTokens();
        set(isMultiple ? [...previous, token] : token);
        if (!isMultiple) previous.forEach((old) => void discard(old));
      }
      blur();
    },
    replace: async (token: string, file: File) => {
      setError('');
      const next = await upload(file);
      if (!next) return;
      set(isMultiple ? currentTokens().map((old) => (old === token ? next : old)) : next);
      blur();
      void discard(token);
    },
    remove: (token: string) => {
      set(isMultiple ? currentTokens().filter((other) => other !== token) : '');
      blur();
      void discard(token);
    },
  };
}

export function FileUploadField({ node }: { node: SchemaNode }) {
  const t = useTranslate();
  const { value, readOnly, set, blur } = useField(node);
  const uploads = useUploads(node);
  const [editing, setEditing] = useState<string | null>(null);
  const tokens = toSelectedValues(value);
  const isLocked = Boolean(node.disabled) || readOnly;
  const editingInfo = editing ? uploads.infoOf(editing) : undefined;

  return (
    <div className="fg-upload">
      <DropZone
        node={node}
        disabled={isLocked || uploads.progress !== null}
        onFiles={(files) => void uploads.add(files)}
      />
      {uploads.progress !== null && (
        <div
          className="fg-upload-progress"
          role="progressbar"
          aria-label={t('uploading', 'Uploading…')}
          aria-valuenow={uploads.progress}
          aria-valuemin={0}
          aria-valuemax={100}
        >
          <div className="fg-upload-progress-bar" style={{ width: `${uploads.progress}%` }} />
        </div>
      )}
      {uploads.error && (
        <p className="fg-fo-error" role="alert">
          {uploads.error}
        </p>
      )}
      {tokens.length > 0 && (
        <ul className="fg-upload-list">
          {tokens.map((token, index) => (
            <UploadedFile
              key={token}
              node={node}
              info={uploads.infoOf(token)}
              isLocked={isLocked}
              isFirst={index === 0}
              isLast={index === tokens.length - 1}
              onEdit={() => setEditing(token)}
              onMove={(offset) => {
                set(moveItem(tokens, index, index + offset));
                blur();
              }}
              onRemove={() => uploads.remove(token)}
            />
          ))}
        </ul>
      )}
      {editing && editingInfo?.previewUrl && (
        <ImageEditorModal
          src={editingInfo.previewUrl}
          mimeType={imageMimeType(editingInfo.name)}
          aspectRatios={listProp<string>(node, 'image_editor_aspect_ratios')}
          onCancel={() => setEditing(null)}
          onSave={(blob) => {
            setEditing(null);
            void uploads.replace(editing, new File([blob], editingInfo.name, { type: blob.type }));
          }}
        />
      )}
    </div>
  );
}

function DropZone({
  node,
  disabled,
  onFiles,
}: {
  node: SchemaNode;
  disabled: boolean;
  onFiles: (files: File[]) => void;
}) {
  const t = useTranslate();
  const { control } = useField(node);
  const [isDragging, setIsDragging] = useState(false);
  const isAvatar = Boolean(node.props?.avatar);
  const acceptedTypes = listProp<string>(node, 'accepted_file_types');
  const maxSizeKb = numberProp(node, 'max_size_kb');
  const maxFiles = numberProp(node, 'max_files');
  const limits = [
    acceptedTypes.join(', '),
    maxSizeKb && t('max_file_size', 'Up to :size', { size: formatBytes(maxSizeKb * 1024) }),
    maxFiles && t('max_file_count', 'Up to :count files', { count: maxFiles }),
  ].filter(Boolean);

  return (
    // The label opens the file dialog, and the input has the focus and the keyboard.
    <label
      className="fg-upload-dropzone"
      data-dragging={String(isDragging)}
      data-avatar={String(isAvatar)}
      data-disabled={String(disabled)}
      onDragOver={(event) => {
        event.preventDefault();
        setIsDragging(!disabled);
      }}
      onDragLeave={() => setIsDragging(false)}
      onDrop={(event) => {
        event.preventDefault();
        setIsDragging(false);
        if (!disabled) onFiles(Array.from(event.dataTransfer.files));
      }}
    >
      <input
        {...control}
        required={undefined}
        aria-required={node.required}
        disabled={disabled}
        type="file"
        multiple={Boolean(node.props?.multiple)}
        accept={acceptedTypes.join(',') || undefined}
        className="fg-sr-only"
        onChange={(event) => {
          onFiles(Array.from(event.target.files ?? []));
          // The same file can then be chosen again.
          event.target.value = '';
        }}
      />
      <FilagoIcon
        name={node.props?.image || isAvatar ? 'heroicon-o-photo' : 'heroicon-o-arrow-up-tray'}
        size={22}
      />
      <span className="fg-upload-copy">
        <strong>
          {isAvatar
            ? t('upload_avatar', 'Upload an avatar')
            : t('upload_prompt', 'Drop files here, or select files')}
        </strong>
        {limits.length > 0 && <small>{limits.join(' · ')}</small>}
      </span>
    </label>
  );
}

function UploadedFile({
  node,
  info: { name, sizeBytes, previewUrl },
  isLocked,
  isFirst,
  isLast,
  onEdit,
  onMove,
  onRemove,
}: {
  node: SchemaNode;
  info: FileInfo;
  isLocked: boolean;
  isFirst: boolean;
  isLast: boolean;
  onEdit: () => void;
  onMove: (offset: -1 | 1) => void;
  onRemove: () => void;
}) {
  const t = useTranslate();
  const props = node.props ?? {};
  const isImage = Boolean(previewUrl && (props.image || props.avatar || isImageUrl(previewUrl)));
  const canMove = Boolean(props.multiple) && props.reorderable !== false && !(isFirst && isLast);

  const moveButton = (offset: -1 | 1, label: string, isEnd: boolean) => (
    <button
      type="button"
      className="fg-ac-btn fg-btn-xs"
      aria-label={label}
      title={label}
      disabled={isEnd}
      onClick={() => onMove(offset)}
    >
      <FilagoIcon
        name={offset < 0 ? 'heroicon-o-chevron-up' : 'heroicon-o-chevron-down'}
        size={13}
      />
    </button>
  );

  return (
    <li className="fg-upload-item">
      {isImage ? (
        <img
          src={previewUrl}
          alt=""
          className={props.avatar ? 'fg-upload-thumb fg-avatar-circle' : 'fg-upload-thumb'}
        />
      ) : (
        <span className="fg-upload-file-icon">
          <FilagoIcon name="heroicon-o-paper-clip" size={18} />
        </span>
      )}
      <div className="fg-upload-item-info">
        <span className="fg-truncate">{name}</span>
        {sizeBytes !== undefined && <small className="fg-muted">{formatBytes(sizeBytes)}</small>}
      </div>
      <div className="fg-upload-item-actions">
        {Boolean(props.openable) && previewUrl && (
          <a href={previewUrl} target="_blank" rel="noopener noreferrer" className="fg-ac-btn fg-btn-xs">
            {t('open', 'Open')}
          </a>
        )}
        {Boolean(props.downloadable) && previewUrl && (
          <a href={previewUrl} download={name} className="fg-ac-btn fg-btn-xs">
            {t('download', 'Download')}
          </a>
        )}
        {!isLocked && Boolean(props.image_editor) && isImage && (
          <button type="button" className="fg-ac-btn fg-btn-xs" onClick={onEdit}>
            {t('edit', 'Edit')}
          </button>
        )}
        {!isLocked && canMove && (
          <>
            {moveButton(-1, t('move_up', 'Move up'), isFirst)}
            {moveButton(1, t('move_down', 'Move down'), isLast)}
          </>
        )}
        {!isLocked && (
          <button
            type="button"
            className="fg-ac-btn fg-btn-xs"
            data-color="danger"
            aria-label={t('remove_item', 'Remove :item', { item: name })}
            onClick={onRemove}
          >
            <FilagoIcon name="heroicon-o-trash" size={13} />
          </button>
        )}
      </div>
    </li>
  );
}
