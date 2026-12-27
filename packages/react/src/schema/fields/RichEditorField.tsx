import React, { useEffect, useRef, useState } from 'react';
import type { SchemaNode } from '@filago/core';
import { FilagoIcon } from '../../components/Icon.js';
import { useTranslate, type Translate } from '../../i18n.js';
import { escapeHtml } from '../../utils/helpers.js';
import { sanitizeHtml } from '../../utils/sanitize.js';
import { listProp, numberProp, useField } from '../context.js';

interface ToolbarButton {
  key: string;
  title: string;
  content: React.ReactNode;
  /** Command and argument for `document.execCommand`. The link button has none. */
  command?: [name: string, argument?: string];
}

function toolbarButtons(t: Translate): ToolbarButton[] {
  return [
    { key: 'bold', title: t('bold', 'Bold'), content: <b>B</b>, command: ['bold'] },
    { key: 'italic', title: t('italic', 'Italic'), content: <i>I</i>, command: ['italic'] },
    { key: 'underline', title: t('underline', 'Underline'), content: <u>U</u>, command: ['underline'] },
    { key: 'strike', title: t('strike', 'Strikethrough'), content: <s>S</s>, command: ['strikeThrough'] },
    { key: 'h2', title: t('heading_2', 'Heading 2'), content: 'H2', command: ['formatBlock', '<h2>'] },
    { key: 'h3', title: t('heading_3', 'Heading 3'), content: 'H3', command: ['formatBlock', '<h3>'] },
    {
      key: 'bulletList',
      title: t('bullet_list', 'Bullet list'),
      content: '•',
      command: ['insertUnorderedList'],
    },
    {
      key: 'orderedList',
      title: t('numbered_list', 'Numbered list'),
      content: '1.',
      command: ['insertOrderedList'],
    },
    {
      key: 'blockquote',
      title: t('quote', 'Quote'),
      content: '❝',
      command: ['formatBlock', '<blockquote>'],
    },
    {
      key: 'codeBlock',
      title: t('code_block', 'Code block'),
      content: '{ }',
      command: ['formatBlock', '<pre>'],
    },
    {
      key: 'link',
      title: t('insert_link', 'Insert link'),
      content: <FilagoIcon name="heroicon-o-link" size={13} />,
    },
    {
      key: 'undo',
      title: t('undo', 'Undo'),
      content: <FilagoIcon name="heroicon-o-arrow-uturn-left" size={13} />,
      command: ['undo'],
    },
    {
      key: 'redo',
      title: t('redo', 'Redo'),
      content: <FilagoIcon name="heroicon-o-arrow-uturn-right" size={13} />,
      command: ['redo'],
    },
  ];
}

/** An HTML editor. It has a view for the HTML source, and it sanitizes all input. */
export function RichEditorField({ node }: { node: SchemaNode }) {
  const t = useTranslate();
  const { id, control, value, readOnly, set, blur } = useField(node);
  const html = String(value ?? '');
  const isLocked = Boolean(node.disabled) || readOnly;
  const [sourceMode, setSourceMode] = useState(false);
  const [linkOpen, setLinkOpen] = useState(false);
  const editorRef = useRef<HTMLDivElement>(null);
  const linkRangeRef = useRef<Range | null>(null);
  // The browser owns the content of the editor, so React renders only the first value.
  const [initialHtml] = useState(() => sanitizeHtml(html));
  const editorHtmlRef = useRef(html);

  // Shows a value from elsewhere. The user's own input stays, because a write moves the caret.
  useEffect(() => {
    const editor = editorRef.current;
    if (!editor || html === editorHtmlRef.current) return;
    editorHtmlRef.current = html;
    editor.innerHTML = sanitizeHtml(html);
  }, [html, sourceMode]);

  const saveEditor = () => {
    if (!editorRef.current) return;
    editorHtmlRef.current = sanitizeHtml(editorRef.current.innerHTML);
    set(editorHtmlRef.current);
  };

  const runCommand = (name: string, argument?: string) => {
    if (isLocked) return;
    editorRef.current?.focus();
    // No other API edits the selection and keeps the undo history of the browser.
    document.execCommand(name, false, argument);
    saveEditor();
  };

  const insert = (snippet: string) => {
    if (sourceMode) set(html + snippet);
    else runCommand('insertHTML', snippet);
  };

  const openLinkBar = () => {
    const selection = window.getSelection();
    const range = selection?.rangeCount ? selection.getRangeAt(0) : null;
    const isInEditor = range && editorRef.current?.contains(range.commonAncestorContainer);
    linkRangeRef.current = isInEditor ? range.cloneRange() : null;
    setLinkOpen(true);
  };

  const applyLink = (url: string) => {
    setLinkOpen(false);
    editorRef.current?.focus();
    const range = linkRangeRef.current;
    if (range) {
      const selection = window.getSelection();
      selection?.removeAllRanges();
      selection?.addRange(range);
    }
    if (range && !range.collapsed) {
      runCommand('createLink', url);
    } else {
      const safeUrl = escapeHtml(url);
      runCommand('insertHTML', `<a href="${safeUrl}">${safeUrl}</a>`);
    }
  };

  const toggleSource = () => {
    setLinkOpen(false);
    if (sourceMode) {
      const clean = sanitizeHtml(html);
      if (clean !== html) set(clean);
      // The editor mounts again with its first content, so the effect must fill it.
      editorHtmlRef.current = initialHtml;
    }
    setSourceMode(!sourceMode);
  };

  const allowed = listProp<string>(node, 'toolbar_buttons');
  const disabled = listProp<string>(node, 'disable_toolbar_buttons');
  const buttons = toolbarButtons(t).filter(
    ({ key }) => !disabled.includes(key) && (allowed.length === 0 || allowed.includes(key)),
  );

  return (
    <div className="fg-rich-editor" data-disabled={String(Boolean(node.disabled))}>
      <div
        className="fg-editor-toolbar"
        role="toolbar"
        aria-label={t('formatting', 'Formatting')}
        aria-controls={id}
      >
        {buttons.map(({ key, title, content, command }) => (
          <button
            key={key}
            type="button"
            className="fg-ac-btn fg-btn-xs"
            title={title}
            aria-label={title}
            disabled={isLocked || sourceMode}
            // Keeps the selection in the editor.
            onMouseDown={(event) => event.preventDefault()}
            onClick={() => (command ? runCommand(...command) : openLinkBar())}
          >
            {content}
          </button>
        ))}
        <SnippetPicker
          label={t('insert_merge_tag', 'Insert merge tag')}
          items={listProp<string>(node, 'merge_tags')}
          disabled={isLocked}
          onPick={(tag) => insert(escapeHtml(`{{${tag}}}`))}
        />
        <SnippetPicker
          label={t('insert_block', 'Insert block')}
          items={listProp<string>(node, 'custom_blocks')}
          disabled={isLocked}
          onPick={(block) => {
            const type = escapeHtml(block);
            insert(`<div data-block-type="${type}"><p>${type}</p></div>`);
          }}
        />
        <button
          type="button"
          className="fg-ac-btn fg-btn-xs"
          data-color={sourceMode ? 'primary' : undefined}
          style={{ marginInlineStart: 'auto' }}
          title={t('html_source', 'HTML source')}
          aria-label={t('html_source', 'HTML source')}
          aria-pressed={sourceMode}
          disabled={node.disabled}
          onClick={toggleSource}
        >
          &lt;/&gt;
        </button>
      </div>

      {linkOpen && (
        <LinkBar
          onApply={applyLink}
          onCancel={() => {
            setLinkOpen(false);
            editorRef.current?.focus();
          }}
        />
      )}

      {sourceMode ? (
        <textarea
          {...control}
          className="fg-fo-input fg-code-textarea"
          rows={numberProp(node, 'rows') ?? 6}
          readOnly={readOnly}
          value={html}
          onChange={(event) => set(event.target.value)}
          onBlur={blur}
        />
      ) : (
        <div
          ref={editorRef}
          id={id}
          role="textbox"
          aria-multiline="true"
          aria-labelledby={node.label ? `${id}_label` : undefined}
          aria-describedby={control['aria-describedby']}
          aria-invalid={control['aria-invalid']}
          aria-required={node.required}
          aria-disabled={node.disabled}
          aria-readonly={readOnly}
          contentEditable={!isLocked}
          suppressContentEditableWarning
          className="fg-rich-surface"
          data-placeholder={node.placeholder ?? ''}
          dangerouslySetInnerHTML={{ __html: initialHtml }}
          onPaste={(event) => {
            const pasted = event.clipboardData.getData('text/html');
            if (isLocked || !pasted) return;
            event.preventDefault();
            runCommand('insertHTML', sanitizeHtml(pasted));
          }}
          onInput={saveEditor}
          onBlur={blur}
        />
      )}
    </div>
  );
}

function SnippetPicker({
  label,
  items,
  disabled,
  onPick,
}: {
  label: string;
  items: string[];
  disabled: boolean;
  onPick: (item: string) => void;
}) {
  if (items.length === 0) return null;
  return (
    <select
      className="fg-fo-input fg-toolbar-select"
      aria-label={label}
      disabled={disabled}
      value=""
      onChange={(event) => onPick(event.target.value)}
    >
      <option value="" disabled>
        {label}
      </option>
      {items.map((item) => (
        <option key={item} value={item}>
          {item}
        </option>
      ))}
    </select>
  );
}

function LinkBar({ onApply, onCancel }: { onApply: (url: string) => void; onCancel: () => void }) {
  const t = useTranslate();
  const [url, setUrl] = useState('https://');
  const [isInvalid, setIsInvalid] = useState(false);

  const apply = () => {
    const target = url.trim();
    if (/^(https?:\/\/.|mailto:.|\/|#)/i.test(target)) onApply(target);
    else setIsInvalid(true);
  };

  return (
    <div
      className="fg-editor-link-bar"
      onKeyDown={(event) => {
        if (event.key === 'Escape') onCancel();
        else if (event.key === 'Enter') apply();
        else return;
        event.preventDefault();
        event.stopPropagation();
      }}
    >
      <input
        type="url"
        className="fg-fo-input"
        aria-label={t('link_url', 'Link URL')}
        aria-invalid={isInvalid}
        autoFocus
        value={url}
        onChange={(event) => {
          setUrl(event.target.value);
          setIsInvalid(false);
        }}
      />
      <button type="button" className="fg-ac-btn fg-btn-xs" data-color="primary" onClick={apply}>
        {t('apply', 'Apply')}
      </button>
      <button type="button" className="fg-ac-btn fg-btn-xs" onClick={onCancel}>
        {t('cancel', 'Cancel')}
      </button>
      {isInvalid && (
        <span className="fg-fo-error" role="alert" style={{ flexBasis: '100%' }}>
          {t('link_url_invalid', 'Enter a URL that starts with https://, http://, mailto:, /, or #.')}
        </span>
      )}
    </div>
  );
}
