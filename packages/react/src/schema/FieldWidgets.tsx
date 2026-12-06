import React, { useEffect, useMemo, useRef, useState } from 'react';
import type { FileMeta, SchemaNode, SelectOption } from '@filago/core';
import { FilagoIcon } from '../components/Icon.js';
import {
  formatBytes,
  isImageUrl,
  renderSafeMarkdown,
  semanticColorText,
} from '../utils/helpers.js';

export type UploadHandler = (
  file: File,
  onProgress?: (percent: number) => void,
) => Promise<string | { token: string; meta?: FileMeta }>;

export interface InlineActionDescriptor {
  name: string;
  label?: string;
  icon?: string;
  color?: string;
  a11y_label?: string;
}

// -----------------------------------------------------------------------------
// Rich Select (Searchable / Async / Multi-Select Chips / Rich Options)
// -----------------------------------------------------------------------------

export function RichSelectField({
  node,
  path,
  value,
  options,
  onChange,
  onBlur,
  onSearchOptions,
}: {
  node: SchemaNode;
  path: string;
  value: unknown;
  options: SelectOption[];
  onChange: (next: unknown) => void;
  onBlur?: () => void;
  onSearchOptions?: (path: string, search: string) => Promise<SelectOption[]>;
}) {
  const isMultiple = Boolean(node.props?.multiple);
  const isSearchable = Boolean(node.props?.searchable || node.props?.async_options);
  const isAsync = Boolean(node.props?.async_options);
  const hasRichMeta = options.some((o) => o.icon || o.color || o.description);
  const useNative = !isMultiple && !isSearchable && !hasRichMeta && node.props?.native !== false;

  const [open, setOpen] = useState(false);
  const [search, setSearch] = useState('');
  const [asyncOptions, setAsyncOptions] = useState<SelectOption[] | null>(null);
  const [searching, setSearching] = useState(false);
  const [knownOptions, setKnownOptions] = useState<SelectOption[]>(options);

  useEffect(() => {
    setKnownOptions((prev) => {
      const byVal = new Map(prev.map((o) => [o.value, o]));
      for (const o of options) byVal.set(o.value, o);
      return Array.from(byVal.values());
    });
  }, [options]);

  useEffect(() => {
    if (!open || !isSearchable || !onSearchOptions) return;
    if (!isAsync && !search.trim()) {
      setAsyncOptions(null);
      return;
    }
    let cancelled = false;
    setSearching(true);
    const timer = setTimeout(() => {
      onSearchOptions(path, search)
        .then((fetched) => {
          if (cancelled) return;
          setAsyncOptions(fetched);
          setKnownOptions((prev) => {
            const byVal = new Map(prev.map((o) => [o.value, o]));
            for (const o of fetched) byVal.set(o.value, o);
            return Array.from(byVal.values());
          });
        })
        .catch(() => {
          if (!cancelled) setAsyncOptions([]);
        })
        .finally(() => {
          if (!cancelled) setSearching(false);
        });
    }, 220);
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [open, search, isSearchable, isAsync, onSearchOptions, path]);

  if (useNative) {
    return (
      <select
        id={node.id}
        name={path}
        className="fg-fo-input"
        disabled={node.disabled}
        required={node.required}
        aria-describedby={node.a11y?.described_by}
        value={String(value ?? '')}
        onChange={(e) => onChange(e.target.value)}
        onBlur={onBlur}
      >
        <option value="">{node.placeholder ?? 'Select an option'}</option>
        {options.map((opt) => (
          <option key={opt.value} value={opt.value} disabled={opt.disabled}>
            {opt.label}
          </option>
        ))}
      </select>
    );
  }

  const selectedValues = isMultiple
    ? Array.isArray(value)
      ? value.map(String)
      : value
        ? [String(value)]
        : []
    : value !== undefined && value !== null && value !== ''
      ? [String(value)]
      : [];

  const optionByValue = new Map(knownOptions.map((o) => [o.value, o]));
  const baseList = asyncOptions ?? options;
  const q = search.trim().toLowerCase();
  const filteredOptions =
    !isAsync && q
      ? baseList.filter(
          (o) =>
            o.label.toLowerCase().includes(q) ||
            o.value.toLowerCase().includes(q) ||
            (o.description && o.description.toLowerCase().includes(q)),
        )
      : baseList;

  const toggleValue = (val: string) => {
    if (isMultiple) {
      const next = selectedValues.includes(val)
        ? selectedValues.filter((v) => v !== val)
        : [...selectedValues, val];
      onChange(next);
    } else {
      onChange(val);
      setOpen(false);
      onBlur?.();
    }
  };

  const clearSelection = (e: React.MouseEvent) => {
    e.stopPropagation();
    onChange(isMultiple ? [] : '');
    onBlur?.();
  };

  return (
    <div
      className="fg-select"
      data-open={String(open)}
      onKeyDown={(e) => {
        if (e.key === 'Escape') {
          setOpen(false);
          onBlur?.();
        }
      }}
    >
      <div
        id={node.id}
        role="combobox"
        aria-expanded={open}
        aria-haspopup="listbox"
        aria-controls={`${node.id}_listbox`}
        aria-disabled={node.disabled}
        tabIndex={node.disabled ? -1 : 0}
        className="fg-fo-input fg-select-trigger"
        onClick={() => {
          if (!node.disabled) setOpen((prev) => !prev);
        }}
        onKeyDown={(e) => {
          if ((e.key === 'Enter' || e.key === ' ') && !node.disabled) {
            e.preventDefault();
            setOpen((prev) => !prev);
          }
        }}
      >
        <div className="fg-select-values">
          {selectedValues.length === 0 ? (
            <span className="fg-select-placeholder">
              {node.placeholder ?? 'Select an option'}
            </span>
          ) : isMultiple ? (
            selectedValues.map((val) => {
              const opt = optionByValue.get(val);
              return (
                <span
                  key={val}
                  className="fg-ta-badge fg-select-chip"
                  data-color={opt?.color ?? 'primary'}
                >
                  {opt?.icon && <FilagoIcon name={opt.icon} size={13} />}
                  <span>{opt?.label ?? val}</span>
                  {!node.disabled && (
                    <button
                      type="button"
                      className="fg-chip-remove"
                      aria-label={`Remove ${opt?.label ?? val}`}
                      onClick={(e) => {
                        e.stopPropagation();
                        toggleValue(val);
                      }}
                    >
                      ×
                    </button>
                  )}
                </span>
              );
            })
          ) : (
            (() => {
              const opt = optionByValue.get(selectedValues[0]);
              return (
                <span className="fg-select-single">
                  {opt?.icon && (
                    <span style={{ color: semanticColorText(opt.color), display: 'inline-flex' }}>
                      <FilagoIcon name={opt.icon} size={15} />
                    </span>
                  )}
                  <span>{opt?.label ?? selectedValues[0]}</span>
                </span>
              );
            })()
          )}
        </div>

        <div className="fg-select-controls">
          {selectedValues.length > 0 && !node.disabled && (
            <button
              type="button"
              className="fg-chip-remove"
              aria-label="Clear selection"
              onClick={clearSelection}
            >
              <FilagoIcon name="heroicon-o-x-mark" size={14} />
            </button>
          )}
          <FilagoIcon name="heroicon-o-chevron-down" size={15} />
        </div>
      </div>

      {open && !node.disabled && (
        <div className="fg-select-popover fg-fo-section">
          {isSearchable && (
            <div className="fg-select-search">
              <FilagoIcon name="heroicon-o-magnifying-glass" size={15} />
              <input
                type="search"
                className="fg-fo-input"
                placeholder="Search options..."
                aria-label="Filter options"
                autoFocus
                value={search}
                onChange={(e) => setSearch(e.target.value)}
              />
            </div>
          )}

          {searching && (
            <div style={{ padding: '0.5rem', fontSize: '0.8125rem', opacity: 0.7 }}>
              Searching…
            </div>
          )}

          <ul id={`${node.id}_listbox`} role="listbox" aria-multiselectable={isMultiple} className="fg-select-list">
            {filteredOptions.length === 0 ? (
              <li style={{ padding: '0.5rem 0.65rem', fontSize: '0.8125rem', opacity: 0.7 }}>
                No options found.
              </li>
            ) : (
              filteredOptions.map((opt) => {
                const isSelected = selectedValues.includes(opt.value);
                return (
                  <li key={opt.value} role="option" aria-selected={isSelected}>
                    <button
                      type="button"
                      className="fg-select-option"
                      data-selected={String(isSelected)}
                      disabled={opt.disabled}
                      onClick={() => toggleValue(opt.value)}
                    >
                      <span className="fg-select-option-main">
                        {opt.icon && (
                          <span style={{ color: semanticColorText(opt.color), display: 'inline-flex' }}>
                            <FilagoIcon name={opt.icon} size={15} />
                          </span>
                        )}
                        {opt.color && !opt.icon && (
                          <span
                            className="fg-color-dot"
                            style={{ backgroundColor: semanticColorText(opt.color) }}
                          />
                        )}
                        <span className="fg-select-option-text">
                          <span>{opt.label}</span>
                          {opt.description && (
                            <small className="fg-select-option-desc">{opt.description}</small>
                          )}
                        </span>
                      </span>
                      {isSelected && <FilagoIcon name="heroicon-o-check" size={15} />}
                    </button>
                  </li>
                );
              })
            )}
          </ul>
        </div>
      )}
    </div>
  );
}

// -----------------------------------------------------------------------------
// Rich Editor (Real contentEditable WYSIWYG + Toolbar + HTML Source + Merge Tags + Custom Blocks)
// -----------------------------------------------------------------------------

interface RichToolbarAction {
  key: string;
  label: string;
  title: string;
  run: (exec: (cmd: string, val?: string) => void) => void;
}

const RICH_TOOLBAR_ACTIONS: RichToolbarAction[] = [
  { key: 'bold', label: 'B', title: 'Bold', run: (exec) => exec('bold') },
  { key: 'italic', label: 'I', title: 'Italic', run: (exec) => exec('italic') },
  { key: 'underline', label: 'U', title: 'Underline', run: (exec) => exec('underline') },
  { key: 'strike', label: 'S', title: 'Strikethrough', run: (exec) => exec('strikeThrough') },
  { key: 'h2', label: 'H2', title: 'Heading 2', run: (exec) => exec('formatBlock', '<h2>') },
  { key: 'h3', label: 'H3', title: 'Heading 3', run: (exec) => exec('formatBlock', '<h3>') },
  { key: 'bulletList', label: '• List', title: 'Bullet list', run: (exec) => exec('insertUnorderedList') },
  { key: 'orderedList', label: '1. List', title: 'Numbered list', run: (exec) => exec('insertOrderedList') },
  { key: 'blockquote', label: '“ ”', title: 'Blockquote', run: (exec) => exec('formatBlock', '<blockquote>') },
  { key: 'codeBlock', label: 'Code', title: 'Code block', run: (exec) => exec('formatBlock', '<pre>') },
  {
    key: 'link',
    label: 'Link',
    title: 'Insert link',
    run: (exec) => {
      if (typeof window === 'undefined') return;
      const url = window.prompt('Enter URL (https://...)');
      if (url && /^(https?:|mailto:|\/|#)/i.test(url.trim())) {
        exec('createLink', url.trim());
      }
    },
  },
  { key: 'undo', label: '↶', title: 'Undo', run: (exec) => exec('undo') },
  { key: 'redo', label: '↷', title: 'Redo', run: (exec) => exec('redo') },
];

export function RichEditorField({
  node,
  path,
  value,
  onChange,
  onBlur,
}: {
  node: SchemaNode;
  path: string;
  value: string;
  onChange: (next: string) => void;
  onBlur?: () => void;
}) {
  const [sourceMode, setSourceMode] = useState(false);
  const [mounted, setMounted] = useState(false);
  const editorRef = useRef<HTMLDivElement | null>(null);
  const lastHtmlRef = useRef<string>(value);

  useEffect(() => {
    setMounted(true);
  }, []);

  const allowedButtons = node.props?.toolbar_buttons as string[] | undefined;
  const disabledButtons = new Set((node.props?.disable_toolbar_buttons as string[] | undefined) ?? []);
  const mergeTags = (node.props?.merge_tags as string[] | undefined) ?? [];
  const customBlocks = (node.props?.custom_blocks as string[] | undefined) ?? [];

  const visibleButtons = useMemo(
    () =>
      RICH_TOOLBAR_ACTIONS.filter((btn) => {
        if (disabledButtons.has(btn.key)) return false;
        if (allowedButtons && allowedButtons.length > 0) {
          return allowedButtons.includes(btn.key);
        }
        return true;
      }),
    [allowedButtons, node.props?.disable_toolbar_buttons],
  );

  // Sync external state or sourceMode toggle into contentEditable without clobbering user caret
  useEffect(() => {
    if (sourceMode) return;
    const el = editorRef.current;
    if (!el) return;
    if (el.innerHTML !== value && (value !== lastHtmlRef.current || el.innerHTML === '')) {
      el.innerHTML = value;
      lastHtmlRef.current = value;
    }
  }, [value, sourceMode, mounted]);

  const execCommand = (cmd: string, arg?: string) => {
    if (node.disabled || typeof document === 'undefined') return;
    editorRef.current?.focus();
    try {
      document.execCommand(cmd, false, arg);
    } catch {
      // Fallback no-op in unsupported environments
    }
    if (editorRef.current) {
      const next = editorRef.current.innerHTML;
      lastHtmlRef.current = next;
      onChange(next);
    }
  };

  const insertSnippet = (html: string) => {
    if (node.disabled) return;
    if (sourceMode) {
      onChange(`${value}${html}`);
      return;
    }
    execCommand('insertHTML', html);
  };

  return (
    <div className="fg-rich-editor" data-disabled={String(Boolean(node.disabled))}>
      <div className="fg-editor-toolbar" role="toolbar" aria-label={`${node.label ?? 'Rich text'} formatting`}>
        {visibleButtons.map((btn) => (
          <button
            key={btn.key}
            type="button"
            className="fg-ac-btn fg-btn-xs"
            title={btn.title}
            aria-label={btn.title}
            disabled={node.disabled || sourceMode}
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => btn.run(execCommand)}
          >
            {btn.label}
          </button>
        ))}

        {mergeTags.length > 0 && (
          <select
            className="fg-fo-input fg-toolbar-select"
            aria-label="Insert merge tag"
            disabled={node.disabled}
            value=""
            onChange={(e) => {
              if (!e.target.value) return;
              insertSnippet(`{{${e.target.value}}}`);
            }}
          >
            <option value="">+ Merge tag</option>
            {mergeTags.map((tag) => (
              <option key={tag} value={tag}>
                {`{{${tag}}}`}
              </option>
            ))}
          </select>
        )}

        {customBlocks.length > 0 && (
          <select
            className="fg-fo-input fg-toolbar-select"
            aria-label="Insert custom block"
            disabled={node.disabled}
            value=""
            onChange={(e) => {
              if (!e.target.value) return;
              insertSnippet(`<div data-block="${e.target.value}"><p>${e.target.value}</p></div>`);
            }}
          >
            <option value="">+ Block</option>
            {customBlocks.map((blk) => (
              <option key={blk} value={blk}>
                {blk}
              </option>
            ))}
          </select>
        )}

        <button
          type="button"
          className="fg-ac-btn fg-btn-xs"
          data-color={sourceMode ? 'primary' : undefined}
          style={{ marginInlineStart: 'auto' }}
          title="Toggle HTML source"
          aria-pressed={sourceMode}
          onClick={() => setSourceMode((prev) => !prev)}
        >
          &lt;/&gt;
        </button>
      </div>

      {sourceMode ? (
        <textarea
          id={node.id}
          name={path}
          className="fg-fo-input fg-code-textarea"
          rows={Number(node.props?.rows ?? 6)}
          disabled={node.disabled}
          value={value}
          onChange={(e) => {
            lastHtmlRef.current = e.target.value;
            onChange(e.target.value);
          }}
          onBlur={onBlur}
        />
      ) : (
        <div
          ref={editorRef}
          id={node.id}
          role="textbox"
          aria-multiline="true"
          aria-label={node.label ?? path}
          aria-describedby={node.a11y?.described_by}
          contentEditable={!node.disabled}
          suppressContentEditableWarning
          className="fg-rich-surface"
          data-placeholder={node.placeholder ?? ''}
          onInput={(e) => {
            const next = e.currentTarget.innerHTML;
            lastHtmlRef.current = next;
            onChange(next);
          }}
          onBlur={onBlur}
          {...(!mounted ? { dangerouslySetInnerHTML: { __html: value } } : {})}
        />
      )}
    </div>
  );
}

// -----------------------------------------------------------------------------
// Markdown Editor (Write / Preview Tabs + Toolbar + Safe Markdown Preview)
// -----------------------------------------------------------------------------

export function MarkdownEditorField({
  node,
  path,
  value,
  onChange,
  onBlur,
}: {
  node: SchemaNode;
  path: string;
  value: string;
  onChange: (next: string) => void;
  onBlur?: () => void;
}) {
  const [tab, setTab] = useState<'write' | 'preview'>('write');
  const textareaRef = useRef<HTMLTextAreaElement | null>(null);

  const wrapSelection = (before: string, after = '', fallback = 'text') => {
    const el = textareaRef.current;
    if (!el || node.disabled) {
      onChange(`${value}${before}${fallback}${after}`);
      return;
    }
    const start = el.selectionStart ?? value.length;
    const end = el.selectionEnd ?? value.length;
    const selected = value.slice(start, end) || fallback;
    const next = `${value.slice(0, start)}${before}${selected}${after}${value.slice(end)}`;
    onChange(next);
  };

  return (
    <div className="fg-markdown-editor">
      <div className="fg-editor-toolbar">
        <div className="fg-btn-group" role="tablist" aria-label="Markdown editor mode">
          <button
            type="button"
            role="tab"
            aria-selected={tab === 'write'}
            className="fg-ac-btn fg-btn-xs"
            data-color={tab === 'write' ? 'primary' : undefined}
            onClick={() => setTab('write')}
          >
            Write
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={tab === 'preview'}
            className="fg-ac-btn fg-btn-xs"
            data-color={tab === 'preview' ? 'primary' : undefined}
            onClick={() => setTab('preview')}
          >
            Preview
          </button>
        </div>

        {tab === 'write' && (
          <div style={{ display: 'inline-flex', gap: '0.25rem', flexWrap: 'wrap' }}>
            <button type="button" className="fg-ac-btn fg-btn-xs" disabled={node.disabled} title="Bold" onClick={() => wrapSelection('**', '**', 'bold')}>
              B
            </button>
            <button type="button" className="fg-ac-btn fg-btn-xs" disabled={node.disabled} title="Italic" onClick={() => wrapSelection('*', '*', 'italic')}>
              I
            </button>
            <button type="button" className="fg-ac-btn fg-btn-xs" disabled={node.disabled} title="Heading" onClick={() => wrapSelection('## ', '', 'Heading')}>
              H2
            </button>
            <button type="button" className="fg-ac-btn fg-btn-xs" disabled={node.disabled} title="Code" onClick={() => wrapSelection('`', '`', 'code')}>
              Code
            </button>
            <button type="button" className="fg-ac-btn fg-btn-xs" disabled={node.disabled} title="Link" onClick={() => wrapSelection('[', '](https://example.com)', 'link')}>
              Link
            </button>
            <button type="button" className="fg-ac-btn fg-btn-xs" disabled={node.disabled} title="Bullet list" onClick={() => wrapSelection('- ', '', 'item')}>
              • List
            </button>
            <button type="button" className="fg-ac-btn fg-btn-xs" disabled={node.disabled} title="Quote" onClick={() => wrapSelection('> ', '', 'quote')}>
              “ ”
            </button>
          </div>
        )}
      </div>

      {tab === 'write' ? (
        <textarea
          ref={textareaRef}
          id={node.id}
          name={path}
          className="fg-fo-input fg-editor-textarea"
          rows={Number(node.props?.rows ?? 6)}
          disabled={node.disabled}
          required={node.required}
          placeholder={node.placeholder ?? 'Write Markdown…'}
          aria-describedby={node.a11y?.described_by}
          value={value}
          onChange={(e) => onChange(e.target.value)}
          onBlur={onBlur}
        />
      ) : (
        <div
          className="fg-markdown-preview"
          dangerouslySetInnerHTML={{
            __html: value.trim()
              ? renderSafeMarkdown(value)
              : '<p style="opacity:0.65">Nothing to preview.</p>',
          }}
        />
      )}
    </div>
  );
}

// -----------------------------------------------------------------------------
// Code Editor (Line-numbered Monospace + Tab Indentation + Language Badge)
// -----------------------------------------------------------------------------

export function CodeEditorField({
  node,
  path,
  value,
  onChange,
  onBlur,
}: {
  node: SchemaNode;
  path: string;
  value: string;
  onChange: (next: string) => void;
  onBlur?: () => void;
}) {
  const language = typeof node.props?.language === 'string' ? node.props.language : 'plain';
  const lines = value.split('\n');
  const minRows = Math.max(Number(node.props?.rows ?? 6), lines.length);

  return (
    <div className="fg-code-editor">
      <div className="fg-code-editor-header">
        <span className="fg-ta-badge" data-color="gray">
          <FilagoIcon name="heroicon-o-code-bracket" size={13} />
          <span style={{ marginInlineStart: '0.25rem' }}>{language}</span>
        </span>
        <small style={{ opacity: 0.7 }}>{lines.length} line(s)</small>
      </div>
      <div className="fg-code-editor-body">
        <div className="fg-code-gutter" aria-hidden="true">
          {Array.from({ length: minRows }, (_, i) => (
            <div key={i}>{i + 1}</div>
          ))}
        </div>
        <textarea
          id={node.id}
          name={path}
          className="fg-code-textarea"
          rows={minRows}
          spellCheck={false}
          disabled={node.disabled}
          required={node.required}
          placeholder={node.placeholder}
          aria-describedby={node.a11y?.described_by}
          value={value}
          onChange={(e) => onChange(e.target.value)}
          onBlur={onBlur}
          onKeyDown={(e) => {
            if (e.key === 'Tab' && !node.disabled) {
              e.preventDefault();
              const el = e.currentTarget;
              const start = el.selectionStart;
              const end = el.selectionEnd;
              if (e.shiftKey) {
                const lineStart = value.lastIndexOf('\n', start - 1) + 1;
                if (value.slice(lineStart, lineStart + 2) === '  ') {
                  const next = value.slice(0, lineStart) + value.slice(lineStart + 2);
                  onChange(next);
                }
              } else {
                const next = `${value.slice(0, start)}  ${value.slice(end)}`;
                onChange(next);
              }
            }
          }}
        />
      </div>
    </div>
  );
}

// -----------------------------------------------------------------------------
// Tags Input (Interactive Pills + Enter/Comma/Split Keys + Backspace + Suggestions)
// -----------------------------------------------------------------------------

export function TagsInputField({
  node,
  path,
  value,
  onChange,
  onBlur,
}: {
  node: SchemaNode;
  path: string;
  value: unknown;
  onChange: (next: string[]) => void;
  onBlur?: () => void;
}) {
  const [draft, setDraft] = useState('');
  const tags = Array.isArray(value)
    ? value.map(String).filter(Boolean)
    : typeof value === 'string' && value.trim()
      ? value
          .split(typeof node.props?.separator === 'string' ? node.props.separator : ',')
          .map((s) => s.trim())
          .filter(Boolean)
      : [];
  const suggestions = (node.props?.suggestions as string[] | undefined) ?? [];
  const splitKeys = new Set<string>([
    'Enter',
    ',',
    ...((node.props?.split_keys as string[] | undefined) ?? []),
  ]);

  const commitTag = (raw: string) => {
    const clean = raw.trim();
    if (!clean) return;
    if (!tags.includes(clean)) {
      onChange([...tags, clean]);
    }
    setDraft('');
  };

  const removeTag = (tag: string) => {
    onChange(tags.filter((t) => t !== tag));
  };

  const listId = suggestions.length > 0 ? `${node.id}_suggestions` : undefined;

  return (
    <div className="fg-tags-input fg-fo-input" data-disabled={String(Boolean(node.disabled))}>
      {tags.map((tag) => (
        <span key={tag} className="fg-ta-badge fg-select-chip" data-color="primary">
          <FilagoIcon name="heroicon-o-tag" size={12} />
          <span>{tag}</span>
          {!node.disabled && (
            <button
              type="button"
              className="fg-chip-remove"
              aria-label={`Remove tag ${tag}`}
              onClick={() => removeTag(tag)}
            >
              ×
            </button>
          )}
        </span>
      ))}
      <input
        id={node.id}
        name={path}
        type="text"
        list={listId}
        className="fg-tags-text"
        disabled={node.disabled}
        placeholder={tags.length === 0 ? (node.placeholder ?? 'Add tag…') : ''}
        value={draft}
        onChange={(e) => {
          const raw = e.target.value;
          if (splitKeys.has(',') && raw.includes(',')) {
            const parts = raw.split(',');
            const remainder = parts.pop() ?? '';
            const additions = parts.map((p) => p.trim()).filter((p) => p && !tags.includes(p));
            if (additions.length > 0) {
              const deduped = Array.from(new Set([...tags, ...additions]));
              onChange(deduped);
            }
            setDraft(remainder);
            return;
          }
          setDraft(raw);
        }}
        onKeyDown={(e) => {
          if (splitKeys.has(e.key)) {
            if (draft.trim()) {
              e.preventDefault();
              e.stopPropagation();
              commitTag(draft);
            } else if (e.key === 'Enter') {
              e.preventDefault();
              e.stopPropagation();
            }
          } else if (e.key === 'Backspace' && !draft && tags.length > 0 && !node.disabled) {
            onChange(tags.slice(0, -1));
          }
        }}
        onBlur={() => {
          if (draft.trim()) commitTag(draft);
          onBlur?.();
        }}
      />
      {listId && (
        <datalist id={listId}>
          {suggestions
            .filter((s) => !tags.includes(s))
            .map((s) => (
              <option key={s} value={s} />
            ))}
        </datalist>
      )}
    </div>
  );
}

// -----------------------------------------------------------------------------
// Key-Value Field (Interactive Two-Column Table with Add/Remove Rows)
// -----------------------------------------------------------------------------

interface KVRow {
  id: number;
  k: string;
  v: string;
}

export function KeyValueField({
  node,
  value,
  onChange,
  onBlur,
}: {
  node: SchemaNode;
  value: unknown;
  onChange: (next: Record<string, string>) => void;
  onBlur?: () => void;
}) {
  const keyLabel = typeof node.props?.key_label === 'string' ? node.props.key_label : 'Key';
  const valueLabel = typeof node.props?.value_label === 'string' ? node.props.value_label : 'Value';
  const editableKeys = node.props?.editable_keys !== false;
  const editableValues = node.props?.editable_values !== false;
  const nextIdRef = useRef(1);

  const objectEntries = useMemo(() => {
    if (value && typeof value === 'object' && !Array.isArray(value)) {
      return Object.entries(value as Record<string, unknown>).map(([k, v]) => [k, String(v ?? '')] as const);
    }
    return [] as Array<readonly [string, string]>;
  }, [value]);

  const [rows, setRows] = useState<KVRow[]>(() =>
    objectEntries.map(([k, v]) => ({ id: nextIdRef.current++, k, v })),
  );

  const emitRows = (nextRows: KVRow[]) => {
    setRows(nextRows);
    const out: Record<string, string> = {};
    for (const r of nextRows) {
      const trimmed = r.k.trim();
      if (trimmed) out[trimmed] = r.v;
    }
    onChange(out);
  };

  return (
    <div className="fg-kv-editor">
      <table className="fg-ta-table fg-kv-table">
        <thead>
          <tr>
            <th>{keyLabel}</th>
            <th>{valueLabel}</th>
            <th style={{ width: '3rem' }} />
          </tr>
        </thead>
        <tbody>
          {rows.length === 0 ? (
            <tr>
              <td colSpan={3} style={{ textAlign: 'center', opacity: 0.7, fontSize: '0.8125rem' }}>
                No entries yet.
              </td>
            </tr>
          ) : (
            rows.map((row) => (
              <tr key={row.id}>
                <td>
                  <input
                    type="text"
                    className="fg-fo-input"
                    aria-label={keyLabel}
                    disabled={node.disabled || !editableKeys}
                    value={row.k}
                    onChange={(e) =>
                      emitRows(rows.map((r) => (r.id === row.id ? { ...r, k: e.target.value } : r)))
                    }
                    onBlur={onBlur}
                  />
                </td>
                <td>
                  <input
                    type="text"
                    className="fg-fo-input"
                    aria-label={valueLabel}
                    disabled={node.disabled || !editableValues}
                    value={row.v}
                    onChange={(e) =>
                      emitRows(rows.map((r) => (r.id === row.id ? { ...r, v: e.target.value } : r)))
                    }
                    onBlur={onBlur}
                  />
                </td>
                <td>
                  <button
                    type="button"
                    className="fg-ac-btn fg-icon-btn fg-btn-xs"
                    aria-label="Remove row"
                    disabled={node.disabled}
                    onClick={() => emitRows(rows.filter((r) => r.id !== row.id))}
                  >
                    <FilagoIcon name="heroicon-o-trash" size={14} />
                  </button>
                </td>
              </tr>
            ))
          )}
        </tbody>
      </table>
      {!node.disabled && (
        <button
          type="button"
          className="fg-ac-btn fg-btn-xs"
          style={{ marginTop: '0.5rem' }}
          onClick={() => setRows((prev) => [...prev, { id: nextIdRef.current++, k: '', v: '' }])}
        >
          <FilagoIcon name="heroicon-o-plus" size={13} />
          <span>Add row</span>
        </button>
      )}
    </div>
  );
}

// -----------------------------------------------------------------------------
// Checkbox List (Search Filter + Bulk Select All/Deselect All + Multi-Column + Descriptions)
// -----------------------------------------------------------------------------

export function CheckboxListField({
  node,
  value,
  options,
  onChange,
  onBlur,
}: {
  node: SchemaNode;
  value: unknown;
  options: SelectOption[];
  onChange: (next: string[]) => void;
  onBlur?: () => void;
}) {
  const [search, setSearch] = useState('');
  const selected = Array.isArray(value) ? value.map(String) : value ? [String(value)] : [];
  const searchable = Boolean(node.props?.searchable);
  const bulkToggleable = Boolean(node.props?.bulk_toggleable);
  const columns = Number(node.props?.columns ?? 1);

  const q = search.trim().toLowerCase();
  const visibleOpts = q
    ? options.filter(
        (o) =>
          o.label.toLowerCase().includes(q) ||
          (o.description && o.description.toLowerCase().includes(q)),
      )
    : options;

  const selectableValues = visibleOpts.filter((o) => !o.disabled).map((o) => o.value);
  const allVisibleSelected =
    selectableValues.length > 0 && selectableValues.every((v) => selected.includes(v));

  return (
    <div className="fg-checkbox-list">
      {(searchable || bulkToggleable) && (
        <div className="fg-checkbox-list-controls">
          {searchable && (
            <input
              type="search"
              className="fg-fo-input"
              aria-label={`Search ${node.label ?? 'options'}`}
              placeholder="Search…"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
            />
          )}
          {bulkToggleable && !node.disabled && (
            <button
              type="button"
              className="fg-ac-btn fg-btn-xs"
              onClick={() => {
                if (allVisibleSelected) {
                  onChange(selected.filter((v) => !selectableValues.includes(v)));
                } else {
                  const next = Array.from(new Set([...selected, ...selectableValues]));
                  onChange(next);
                }
              }}
            >
              {allVisibleSelected ? 'Deselect all' : 'Select all'}
            </button>
          )}
        </div>
      )}

      <div
        className="fg-checkbox-grid"
        style={{
          gridTemplateColumns: `repeat(${Math.max(1, columns)}, minmax(0, 1fr))`,
        }}
      >
        {visibleOpts.map((opt) => (
          <label key={opt.value} className="fg-checkbox-item">
            <input
              type="checkbox"
              checked={selected.includes(opt.value)}
              disabled={node.disabled || opt.disabled}
              onChange={(e) => {
                const next = e.target.checked
                  ? [...selected, opt.value]
                  : selected.filter((v) => v !== opt.value);
                onChange(next);
              }}
              onBlur={onBlur}
            />
            <span>
              <span style={{ display: 'block', fontWeight: 500 }}>{opt.label}</span>
              {opt.description && (
                <small style={{ display: 'block', opacity: 0.72, fontSize: '0.75rem' }}>
                  {opt.description}
                </small>
              )}
            </span>
          </label>
        ))}
      </div>
    </div>
  );
}

// -----------------------------------------------------------------------------
// File Upload (Dropzone, Previews, Progress, Reorder, Delete, Avatar, Inline Canvas Image Editor)
// -----------------------------------------------------------------------------

interface StagedMeta {
  name: string;
  sizeBytes?: number;
  previewUrl?: string;
}

export function FileUploadField({
  node,
  value,
  onChange,
  onUpload,
  onDeleteUpload,
  uploadPreviewBaseUrl,
}: {
  node: SchemaNode;
  value: unknown;
  onChange: (next: unknown) => void;
  onUpload?: UploadHandler;
  onDeleteUpload?: (token: string) => Promise<void> | void;
  uploadPreviewBaseUrl?: string;
}) {
  const isMultiple = Boolean(node.props?.multiple);
  const isAvatar = Boolean(node.props?.avatar);
  const isImage = Boolean(node.props?.image || isAvatar);
  const imageEditorEnabled = Boolean(node.props?.image_editor);
  const aspectRatios = (node.props?.image_editor_aspect_ratios as string[] | undefined) ?? [];
  const acceptedTypes = (node.props?.accepted_file_types as string[] | undefined) ?? [];
  const maxSizeKb = typeof node.props?.max_size_kb === 'number' ? node.props.max_size_kb : undefined;
  const maxFiles = typeof node.props?.max_files === 'number' ? node.props.max_files : undefined;
  const canReorder = isMultiple && node.props?.reorderable !== false;
  const downloadable = Boolean(node.props?.downloadable);
  const openable = Boolean(node.props?.openable);

  const tokens = Array.isArray(value)
    ? value.map(String).filter(Boolean)
    : value
      ? [String(value)]
      : [];

  const [dragging, setDragging] = useState(false);
  const [progress, setProgress] = useState<number | null>(null);
  const [uploadErr, setUploadErr] = useState('');
  const [metaMap, setMetaMap] = useState<Record<string, StagedMeta>>({});
  const [editingToken, setEditingToken] = useState<string | null>(null);
  const inputRef = useRef<HTMLInputElement | null>(null);

  const resolvePreviewUrl = (tok: string): string | undefined => {
    const cached = metaMap[tok]?.previewUrl;
    if (cached) return cached;
    if (tok.startsWith('up_') && uploadPreviewBaseUrl) {
      return `${uploadPreviewBaseUrl.replace(/\/$/, '')}/${encodeURIComponent(tok)}`;
    }
    if (/^(https?:|\/|data:|blob:)/i.test(tok)) {
      return tok;
    }
    return undefined;
  };

  const handleFiles = async (fileList: File[]) => {
    if (!onUpload || fileList.length === 0 || node.disabled) return;
    setUploadErr('');
    const allowed = maxFiles ? Math.max(0, maxFiles - tokens.length) : fileList.length;
    const toProcess = isMultiple ? fileList.slice(0, allowed || fileList.length) : [fileList[0]];
    const added: string[] = [];
    setProgress(5);
    try {
      for (const file of toProcess) {
        const res = await onUpload(file, (pct) => setProgress(pct));
        const token = typeof res === 'string' ? res : res.token;
        const meta = typeof res === 'string' ? undefined : res.meta;
        added.push(token);
        const localUrl =
          file.type.startsWith('image/') && typeof URL !== 'undefined' && URL.createObjectURL
            ? URL.createObjectURL(file)
            : undefined;
        setMetaMap((prev) => ({
          ...prev,
          [token]: {
            name: meta?.name ?? file.name,
            sizeBytes: meta?.size_bytes ?? file.size,
            previewUrl: meta?.preview_url || localUrl,
          },
        }));
      }
      onChange(isMultiple ? [...tokens, ...added] : added[0]);
    } catch (err) {
      setUploadErr((err as Error).message || 'Upload failed.');
    } finally {
      setProgress(null);
    }
  };

  const removeToken = async (tok: string) => {
    if (tok.startsWith('up_') && onDeleteUpload) {
      try {
        await onDeleteUpload(tok);
      } catch {
        // Still detach from client state
      }
    }
    const next = tokens.filter((t) => t !== tok);
    onChange(isMultiple ? next : '');
  };

  const moveToken = (idx: number, dir: -1 | 1) => {
    const target = idx + dir;
    if (target < 0 || target >= tokens.length) return;
    const next = [...tokens];
    const tmp = next[idx];
    next[idx] = next[target];
    next[target] = tmp;
    onChange(next);
  };

  const replaceEditedImage = async (originalTok: string, blob: Blob) => {
    if (!onUpload) return;
    const filename = metaMap[originalTok]?.name || 'edited-image.png';
    const editedFile = new File([blob], filename, { type: blob.type || 'image/png' });
    const res = await onUpload(editedFile);
    const nextTok = typeof res === 'string' ? res : res.token;
    const meta = typeof res === 'string' ? undefined : res.meta;
    const localUrl =
      typeof URL !== 'undefined' && URL.createObjectURL ? URL.createObjectURL(blob) : undefined;
    setMetaMap((prev) => ({
      ...prev,
      [nextTok]: {
        name: meta?.name ?? filename,
        sizeBytes: meta?.size_bytes ?? blob.size,
        previewUrl: meta?.preview_url || localUrl,
      },
    }));
    if (isMultiple) {
      onChange(tokens.map((t) => (t === originalTok ? nextTok : t)));
    } else {
      onChange(nextTok);
    }
    setEditingToken(null);
  };

  const editingSrc = editingToken ? resolvePreviewUrl(editingToken) : undefined;

  return (
    <div className="fg-upload" data-avatar={String(isAvatar)}>
      <div
        className="fg-upload-dropzone"
        data-dragging={String(dragging)}
        data-avatar={String(isAvatar)}
        onDragOver={(e) => {
          e.preventDefault();
          if (!node.disabled) setDragging(true);
        }}
        onDragLeave={() => setDragging(false)}
        onDrop={(e) => {
          e.preventDefault();
          setDragging(false);
          const dropped = Array.from(e.dataTransfer?.files ?? []);
          void handleFiles(dropped);
        }}
        onClick={() => {
          if (!node.disabled) inputRef.current?.click();
        }}
      >
        <input
          ref={inputRef}
          id={node.id}
          type="file"
          multiple={isMultiple}
          accept={acceptedTypes.length > 0 ? acceptedTypes.join(',') : undefined}
          disabled={node.disabled}
          className="fg-sr-only"
          onChange={(e) => {
            const files = Array.from(e.target.files ?? []);
            void handleFiles(files);
            e.target.value = '';
          }}
        />
        <FilagoIcon name={isImage ? 'heroicon-o-photo' : 'heroicon-o-arrow-up-tray'} size={22} />
        <div className="fg-upload-copy">
          <strong>{isAvatar ? 'Upload avatar' : 'Drop files here or click to browse'}</strong>
          <small>
            {acceptedTypes.length > 0 ? acceptedTypes.join(', ') : 'Any file type'}
            {maxSizeKb ? ` · Max ${formatBytes(maxSizeKb * 1024)}` : ''}
            {maxFiles ? ` · Up to ${maxFiles} file(s)` : ''}
          </small>
        </div>
      </div>

      {progress !== null && (
        <div className="fg-upload-progress" role="progressbar" aria-valuenow={progress} aria-valuemin={0} aria-valuemax={100}>
          <div className="fg-upload-progress-bar" style={{ width: `${progress}%` }} />
        </div>
      )}

      {uploadErr && (
        <span className="fg-fo-error" role="alert">
          {uploadErr}
        </span>
      )}

      {tokens.length > 0 && (
        <ul className="fg-upload-list">
          {tokens.map((tok, idx) => {
            const meta = metaMap[tok];
            const previewUrl = resolvePreviewUrl(tok);
            const showImg = Boolean(previewUrl && (isImage || isImageUrl(previewUrl)));
            const displayName = meta?.name || tok.split('/').pop() || tok;
            return (
              <li key={`${tok}-${idx}`} className="fg-upload-item">
                {showImg && previewUrl ? (
                  <img
                    src={previewUrl}
                    alt={displayName}
                    className={isAvatar ? 'fg-upload-thumb fg-avatar-circle' : 'fg-upload-thumb'}
                  />
                ) : (
                  <span className="fg-upload-file-icon">
                    <FilagoIcon name="heroicon-o-paper-clip" size={18} />
                  </span>
                )}
                <div className="fg-upload-item-info">
                  <span className="fg-truncate">{displayName}</span>
                  {meta?.sizeBytes !== undefined && (
                    <small style={{ opacity: 0.7 }}>{formatBytes(meta.sizeBytes)}</small>
                  )}
                </div>
                <div className="fg-upload-item-actions">
                  {imageEditorEnabled && previewUrl && (
                    <button
                      type="button"
                      className="fg-ac-btn fg-btn-xs"
                      disabled={node.disabled}
                      onClick={() => setEditingToken(tok)}
                    >
                      Edit
                    </button>
                  )}
                  {(openable || downloadable) && previewUrl && (
                    <a
                      href={previewUrl}
                      target="_blank"
                      rel="noopener noreferrer"
                      download={downloadable || undefined}
                      className="fg-ac-btn fg-btn-xs"
                    >
                      {downloadable ? 'Download' : 'Open'}
                    </a>
                  )}
                  {canReorder && tokens.length > 1 && (
                    <>
                      <button
                        type="button"
                        className="fg-ac-btn fg-btn-xs"
                        aria-label="Move file up"
                        disabled={node.disabled || idx === 0}
                        onClick={() => moveToken(idx, -1)}
                      >
                        ↑
                      </button>
                      <button
                        type="button"
                        className="fg-ac-btn fg-btn-xs"
                        aria-label="Move file down"
                        disabled={node.disabled || idx === tokens.length - 1}
                        onClick={() => moveToken(idx, 1)}
                      >
                        ↓
                      </button>
                    </>
                  )}
                  {!node.disabled && (
                    <button
                      type="button"
                      className="fg-ac-btn fg-btn-xs"
                      data-color="danger"
                      aria-label={`Remove ${displayName}`}
                      onClick={() => void removeToken(tok)}
                    >
                      <FilagoIcon name="heroicon-o-trash" size={13} />
                    </button>
                  )}
                </div>
              </li>
            );
          })}
        </ul>
      )}

      {editingToken && editingSrc && (
        <ImageEditorModal
          src={editingSrc}
          aspectRatios={aspectRatios}
          onCancel={() => setEditingToken(null)}
          onSave={(blob) => void replaceEditedImage(editingToken, blob)}
        />
      )}
    </div>
  );
}

function ImageEditorModal({
  src,
  aspectRatios,
  onCancel,
  onSave,
}: {
  src: string;
  aspectRatios: string[];
  onCancel: () => void;
  onSave: (blob: Blob) => void;
}) {
  const [rotation, setRotation] = useState(0);
  const [ratio, setRatio] = useState<string>(aspectRatios[0] ?? 'free');
  const [zoom, setZoom] = useState(1);
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const imgRef = useRef<HTMLImageElement | null>(null);

  useEffect(() => {
    if (typeof Image === 'undefined') return;
    const img = new Image();
    img.crossOrigin = 'anonymous';
    img.onload = () => {
      imgRef.current = img;
      drawCanvas(img, rotation, zoom, ratio);
    };
    img.src = src;
  }, [src]);

  const drawCanvas = (img: HTMLImageElement, deg: number, scale: number, selectedRatio: string) => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext('2d');
    if (!ctx) return;

    const rad = (deg * Math.PI) / 180;
    const swap = Math.abs(deg % 180) === 90;
    let outW = swap ? img.height : img.width;
    let outH = swap ? img.width : img.height;

    const ratioMatch = /^(\d+):(\d+)$/.exec(selectedRatio);
    if (ratioMatch) {
      const target = Number(ratioMatch[1]) / Number(ratioMatch[2]);
      if (outW / outH > target) {
        outW = Math.round(outH * target);
      } else {
        outH = Math.round(outW / target);
      }
    }

    const maxDim = 640;
    const fit = Math.min(1, maxDim / Math.max(outW, outH));
    canvas.width = Math.max(1, Math.round(outW * fit));
    canvas.height = Math.max(1, Math.round(outH * fit));

    ctx.clearRect(0, 0, canvas.width, canvas.height);
    ctx.save();
    ctx.translate(canvas.width / 2, canvas.height / 2);
    ctx.rotate(rad);
    ctx.scale(scale * fit, scale * fit);
    ctx.drawImage(img, -img.width / 2, -img.height / 2);
    ctx.restore();
  };

  useEffect(() => {
    if (imgRef.current) {
      drawCanvas(imgRef.current, rotation, zoom, ratio);
    }
  }, [rotation, zoom, ratio]);

  const handleSave = () => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    canvas.toBlob((blob) => {
      if (blob) onSave(blob);
    }, 'image/png');
  };

  return (
    <div className="fg-ac-modal-backdrop" role="dialog" aria-modal="true" aria-label="Edit image">
      <div className="fg-ac-modal" data-width="lg">
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '0.75rem' }}>
          <h3 style={{ margin: 0, fontSize: '1rem' }}>Image Editor</h3>
          <button type="button" className="fg-ac-btn fg-icon-btn" aria-label="Close image editor" onClick={onCancel}>
            <FilagoIcon name="heroicon-o-x-mark" size={16} />
          </button>
        </div>

        <div style={{ display: 'flex', justifyContent: 'center', background: 'var(--fg-surface-muted)', padding: '0.75rem', borderRadius: '0.5rem' }}>
          <canvas ref={canvasRef} style={{ maxWidth: '100%', maxHeight: '20rem', borderRadius: '0.25rem' }} />
        </div>

        <div style={{ display: 'flex', gap: '0.5rem', flexWrap: 'wrap', alignItems: 'center', marginTop: '0.75rem' }}>
          <button type="button" className="fg-ac-btn fg-btn-xs" onClick={() => setRotation((r) => (r - 90 + 360) % 360)}>
            Rotate -90°
          </button>
          <button type="button" className="fg-ac-btn fg-btn-xs" onClick={() => setRotation((r) => (r + 90) % 360)}>
            Rotate +90°
          </button>
          <label style={{ display: 'inline-flex', alignItems: 'center', gap: '0.35rem', fontSize: '0.8125rem' }}>
            <span>Zoom</span>
            <input
              type="range"
              min={1}
              max={2.5}
              step={0.1}
              value={zoom}
              onChange={(e) => setZoom(Number(e.target.value))}
            />
          </label>
          {aspectRatios.length > 0 && (
            <select
              className="fg-fo-input fg-toolbar-select"
              aria-label="Aspect ratio"
              value={ratio}
              onChange={(e) => setRatio(e.target.value)}
            >
              <option value="free">Free</option>
              {aspectRatios.map((r) => (
                <option key={r} value={r}>
                  {r}
                </option>
              ))}
            </select>
          )}
        </div>

        <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '0.5rem', marginTop: '1rem' }}>
          <button type="button" className="fg-ac-btn" onClick={onCancel}>
            Cancel
          </button>
          <button type="button" className="fg-ac-btn" data-color="primary" onClick={handleSave}>
            Apply &amp; Save
          </button>
        </div>
      </div>
    </div>
  );
}
