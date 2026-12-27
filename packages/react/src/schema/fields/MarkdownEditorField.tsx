import React, { useRef, useState } from 'react';
import type { SchemaNode } from '@filago/core';
import { useTranslate, type Translate } from '../../i18n.js';
import { renderSafeMarkdown } from '../../utils/helpers.js';
import { numberProp, useField } from '../context.js';
import { setTextAndSelection } from './textSelection.js';

interface MarkdownButton {
  title: string;
  content: React.ReactNode;
  before: string;
  after?: string;
  /** Puts before at the start of the line, and not at the caret. */
  isBlock?: boolean;
}

function markdownButtons(t: Translate): MarkdownButton[] {
  return [
    { title: t('bold', 'Bold'), content: <b>B</b>, before: '**', after: '**' },
    { title: t('italic', 'Italic'), content: <i>I</i>, before: '*', after: '*' },
    { title: t('heading_2', 'Heading 2'), content: 'H2', before: '## ', isBlock: true },
    { title: t('code', 'Code'), content: '{ }', before: '`', after: '`' },
    { title: t('insert_link', 'Insert link'), content: '🔗', before: '[', after: '](https://)' },
    { title: t('bullet_list', 'Bullet list'), content: '•', before: '- ', isBlock: true },
    { title: t('quote', 'Quote'), content: '❝', before: '> ', isBlock: true },
  ];
}

export function MarkdownEditorField({ node }: { node: SchemaNode }) {
  const t = useTranslate();
  const { id, control, value, readOnly, set, blur } = useField(node);
  const text = String(value ?? '');
  const [isPreview, setIsPreview] = useState(false);
  const textareaRef = useRef<HTMLTextAreaElement>(null);

  const insert = ({ before, after = '', isBlock }: MarkdownButton) => {
    const textarea = textareaRef.current;
    if (!textarea) return;
    const { selectionStart, selectionEnd } = textarea;
    const start = isBlock ? text.lastIndexOf('\n', selectionStart - 1) + 1 : selectionStart;
    const selected = text.slice(start, selectionEnd);
    setTextAndSelection(
      textarea,
      set,
      text.slice(0, start) + before + selected + after + text.slice(selectionEnd),
      selectionStart + before.length,
      selectionEnd + before.length,
    );
  };

  const modeButton = (label: string, preview: boolean) => (
    <button
      type="button"
      aria-pressed={isPreview === preview}
      className="fg-ac-btn fg-btn-xs"
      data-color={isPreview === preview ? 'primary' : undefined}
      onClick={() => setIsPreview(preview)}
    >
      {label}
    </button>
  );

  return (
    <div className="fg-markdown-editor">
      <div className="fg-editor-toolbar">
        <div className="fg-btn-group" role="group" aria-label={t('editor_mode', 'Editor mode')}>
          {modeButton(t('write', 'Write'), false)}
          {modeButton(t('preview', 'Preview'), true)}
        </div>
        {!isPreview &&
          markdownButtons(t).map((button) => (
            <button
              key={button.title}
              type="button"
              className="fg-ac-btn fg-btn-xs"
              disabled={node.disabled || readOnly}
              title={button.title}
              aria-label={button.title}
              onClick={() => insert(button)}
            >
              {button.content}
            </button>
          ))}
      </div>

      {isPreview ? (
        <div id={id} className="fg-markdown-preview">
          {text.trim() ? (
            <div dangerouslySetInnerHTML={{ __html: renderSafeMarkdown(text) }} />
          ) : (
            <p className="fg-muted">{t('nothing_to_preview', 'There is nothing to preview.')}</p>
          )}
        </div>
      ) : (
        <textarea
          {...control}
          ref={textareaRef}
          className="fg-fo-input fg-editor-textarea"
          rows={numberProp(node, 'rows') ?? 6}
          readOnly={readOnly}
          placeholder={node.placeholder}
          value={text}
          onChange={(event) => set(event.target.value)}
          onBlur={blur}
        />
      )}
    </div>
  );
}
