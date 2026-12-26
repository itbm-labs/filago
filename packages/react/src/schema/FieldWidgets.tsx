import React, { useEffect, useMemo, useRef, useState } from 'react';
import type { FileMeta, SchemaNode, SelectOption } from '@filago/core';
import { FilagoIcon } from '../components/Icon.js';
import { Badge } from '../components/primitives.js';
import { useEscapeKey, useFocusTrap, useOutsideClick } from '../utils/a11y.js';
import {
  escapeHtml,
  formatBytes,
  isImageUrl,
  renderSafeMarkdown,
  semanticColorText,
} from '../utils/helpers.js';
import { sanitizeHtml } from '../utils/sanitize.js';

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

function mergeOptions(current: SelectOption[], incoming: SelectOption[]): SelectOption[] {
  const byValue = new Map(current.map((o) => [o.value, o]));
  for (const o of incoming) byValue.set(o.value, o);
  return Array.from(byValue.values());
}

function filterOptions(options: SelectOption[], search: string): SelectOption[] {
  const q = search.trim().toLowerCase();
  if (!q) return options;
  return options.filter((o) =>
    [o.label, o.value, o.description].some((text) => text?.toLowerCase().includes(q)),
  );
}

/** Normalises a single or multiple select value to a list of strings. */
export function toSelectedValues(value: unknown): string[] {
  if (Array.isArray(value)) return value.map(String);
  return value === undefined || value === null || value === '' ? [] : [String(value)];
}

function restoreSelection(el: HTMLTextAreaElement, start: number, end: number): void {
  if (typeof requestAnimationFrame === 'undefined') return;
  requestAnimationFrame(() => {
    el.focus();
    el.setSelectionRange(start, end);
  });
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
  const allowHtml = Boolean(node.props?.allow_html);
  const selectablePlaceholder = node.props?.selectable_placeholder !== false;
  const hasRichMeta = options.some((o) => o.icon || o.color || o.description);
  const useNative =
    !isMultiple &&
    !isSearchable &&
    !hasRichMeta &&
    !allowHtml &&
    node.props?.native !== false;

  const [open, setOpen] = useState(false);
  const [search, setSearch] = useState('');
  const [activeIndex, setActiveIndex] = useState(-1);
  const [asyncOptions, setAsyncOptions] = useState<SelectOption[] | null>(null);
  const [searching, setSearching] = useState(false);
  const [knownOptions, setKnownOptions] = useState<SelectOption[]>(options);
  const containerRef = useRef<HTMLDivElement | null>(null);

  useOutsideClick(
    containerRef,
    () => {
      setOpen(false);
      setActiveIndex(-1);
      onBlur?.();
    },
    open,
  );

  useEffect(() => {
    setKnownOptions((prev) => mergeOptions(prev, options));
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
          setKnownOptions((prev) => mergeOptions(prev, fetched));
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
      setSearching(false);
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
        <option value="" disabled={!selectablePlaceholder}>
          {node.placeholder ?? 'Select an option'}
        </option>
        {options.map((opt) => (
          <option key={opt.value} value={opt.value} disabled={opt.disabled}>
            {opt.label}
          </option>
        ))}
      </select>
    );
  }

  const selectedValues = toSelectedValues(value);

  const optionByValue = new Map(knownOptions.map((o) => [o.value, o]));
  const baseList = asyncOptions ?? options;
  const filteredOptions = isAsync ? baseList : filterOptions(baseList, search);

  const toggleValue = (val: string) => {
    if (isMultiple) {
      const next = selectedValues.includes(val)
        ? selectedValues.filter((v) => v !== val)
        : [...selectedValues, val];
      onChange(next);
    } else {
      onChange(val);
      setOpen(false);
      setActiveIndex(-1);
      onBlur?.();
    }
  };

  const clearSelection = (e: React.MouseEvent) => {
    e.stopPropagation();
    onChange(isMultiple ? [] : '');
    onBlur?.();
  };

  const renderOptionLabel = (label: string) =>
    allowHtml ? (
      <span dangerouslySetInnerHTML={{ __html: sanitizeHtml(label) }} />
    ) : (
      <span>{label}</span>
    );

  const handleKeyboardNav = (e: React.KeyboardEvent) => {
    if (node.disabled) return;
    if (e.key === 'Escape') {
      if (open) {
        e.preventDefault();
        e.stopPropagation();
        setOpen(false);
        setActiveIndex(-1);
        onBlur?.();
      }
      return;
    }
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      if (!open) {
        setOpen(true);
        setActiveIndex(filteredOptions.length > 0 ? 0 : -1);
      } else if (filteredOptions.length > 0) {
        setActiveIndex((prev) => (prev + 1) % filteredOptions.length);
      }
      return;
    }
    if (e.key === 'ArrowUp') {
      e.preventDefault();
      if (!open) {
        setOpen(true);
        setActiveIndex(filteredOptions.length > 0 ? filteredOptions.length - 1 : -1);
      } else if (filteredOptions.length > 0) {
        setActiveIndex((prev) => (prev <= 0 ? filteredOptions.length - 1 : prev - 1));
      }
      return;
    }
    if (open && e.key === 'Home' && filteredOptions.length > 0) {
      e.preventDefault();
      setActiveIndex(0);
      return;
    }
    if (open && e.key === 'End' && filteredOptions.length > 0) {
      e.preventDefault();
      setActiveIndex(filteredOptions.length - 1);
      return;
    }
    if (open && e.key === 'Enter' && activeIndex >= 0 && activeIndex < filteredOptions.length) {
      const opt = filteredOptions[activeIndex];
      if (opt && !opt.disabled) {
        e.preventDefault();
        toggleValue(opt.value);
      }
    }
  };

  const activeOptionId =
    open && activeIndex >= 0 && activeIndex < filteredOptions.length
      ? `${node.id}_opt_${activeIndex}`
      : undefined;
  const selectedOption = isMultiple ? undefined : optionByValue.get(selectedValues[0]);
  const triggerProps = {
    id: node.id,
    type: 'button',
    role: 'combobox',
    'aria-expanded': open,
    'aria-haspopup': 'listbox',
    'aria-controls': `${node.id}_listbox`,
    'aria-activedescendant': activeOptionId,
    'aria-describedby': node.a11y?.described_by,
    disabled: node.disabled,
    onClick: () => {
      setOpen((prev) => !prev);
      setActiveIndex(-1);
    },
  } as const;

  return (
    <div
      ref={containerRef}
      className="fg-select"
      data-open={String(open)}
      onKeyDown={handleKeyboardNav}
    >
      <div className="fg-fo-input fg-select-trigger" data-disabled={String(Boolean(node.disabled))}>
        <div className="fg-select-values">
          {selectedValues.length === 0 ? (
            <button {...triggerProps} className="fg-select-trigger-btn fg-select-placeholder">
              {node.placeholder ?? 'Select an option'}
            </button>
          ) : isMultiple ? (
            <>
              {selectedValues.map((val) => {
                const opt = optionByValue.get(val);
                return (
                  <span
                    key={val}
                    className="fg-ta-badge fg-select-chip"
                    data-color={opt?.color ?? 'primary'}
                  >
                    {opt?.icon && <FilagoIcon name={opt.icon} size={13} />}
                    {renderOptionLabel(opt?.label ?? val)}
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
                        <FilagoIcon name="heroicon-o-x-mark" size={12} />
                      </button>
                    )}
                  </span>
                );
              })}
              <button
                {...triggerProps}
                aria-label={node.label ?? 'Toggle options'}
                className="fg-select-trigger-btn"
              />
            </>
          ) : (
            <button {...triggerProps} className="fg-select-trigger-btn fg-select-single">
              {selectedOption?.icon && (
                <span style={{ color: semanticColorText(selectedOption.color), display: 'inline-flex' }}>
                  <FilagoIcon name={selectedOption.icon} size={15} />
                </span>
              )}
              {renderOptionLabel(selectedOption?.label ?? selectedValues[0])}
            </button>
          )}
        </div>

        <div className="fg-select-controls">
          {selectedValues.length > 0 && !node.disabled && selectablePlaceholder && (
            <button
              type="button"
              className="fg-chip-remove"
              aria-label="Clear selection"
              onClick={clearSelection}
            >
              <FilagoIcon name="heroicon-o-x-mark" size={14} />
            </button>
          )}
          <button
            type="button"
            tabIndex={-1}
            className="fg-chip-remove"
            aria-label="Toggle options"
            disabled={node.disabled}
            onClick={() => {
              if (!node.disabled) setOpen((prev) => !prev);
            }}
          >
            <FilagoIcon name="heroicon-o-chevron-down" size={15} />
          </button>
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
                onChange={(e) => {
                  setSearch(e.target.value);
                  setActiveIndex(0);
                }}
              />
            </div>
          )}

          {searching && (
            <div style={{ padding: '0.5rem', fontSize: '0.8125rem', opacity: 0.7 }}>
              Searching…
            </div>
          )}

          <ul id={`${node.id}_listbox`} role="listbox" aria-multiselectable={isMultiple} className="fg-select-list">
            {!isMultiple && selectablePlaceholder && selectedValues.length > 0 && !search.trim() && (
              <li role="option" aria-selected={false}>
                <button
                  type="button"
                  className="fg-select-option"
                  style={{ opacity: 0.75 }}
                  onClick={() => toggleValue('')}
                >
                  <span className="fg-select-option-main">
                    <span>{node.placeholder ?? 'Select an option'}</span>
                  </span>
                </button>
              </li>
            )}
            {filteredOptions.length === 0 ? (
              <li style={{ padding: '0.5rem 0.65rem', fontSize: '0.8125rem', opacity: 0.7 }}>
                No options found.
              </li>
            ) : (
              filteredOptions.map((opt, idx) => {
                const isSelected = selectedValues.includes(opt.value);
                const isActive = idx === activeIndex;
                return (
                  <li
                    key={opt.value}
                    id={`${node.id}_opt_${idx}`}
                    role="option"
                    aria-selected={isSelected}
                  >
                    <button
                      type="button"
                      className="fg-select-option"
                      data-selected={String(isSelected)}
                      data-active={String(isActive)}
                      disabled={opt.disabled}
                      onMouseEnter={() => setActiveIndex(idx)}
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
                          {renderOptionLabel(opt.label)}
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
  { key: 'bulletList', label: 'List', title: 'Bullet list', run: (exec) => exec('insertUnorderedList') },
  { key: 'orderedList', label: '1. List', title: 'Numbered list', run: (exec) => exec('insertOrderedList') },
  { key: 'blockquote', label: 'Quote', title: 'Blockquote', run: (exec) => exec('formatBlock', '<blockquote>') },
  { key: 'codeBlock', label: 'Code', title: 'Code block', run: (exec) => exec('formatBlock', '<pre>') },
  { key: 'link', label: 'Link', title: 'Insert link', run: () => {} },
  { key: 'undo', label: 'Undo', title: 'Undo', run: (exec) => exec('undo') },
  { key: 'redo', label: 'Redo', title: 'Redo', run: (exec) => exec('redo') },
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
  const [linkOpen, setLinkOpen] = useState(false);
  const [linkUrl, setLinkUrl] = useState('');
  const [linkError, setLinkError] = useState('');
  const editorRef = useRef<HTMLDivElement | null>(null);
  const savedRangeRef = useRef<Range | null>(null);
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
    const safe = sanitizeHtml(value);
    if (el.innerHTML !== safe && (value !== lastHtmlRef.current || el.innerHTML === '')) {
      el.innerHTML = safe;
      lastHtmlRef.current = safe;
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
      const next = sanitizeHtml(editorRef.current.innerHTML);
      lastHtmlRef.current = next;
      onChange(next);
    }
  };

  const openLinkPopover = () => {
    if (node.disabled || sourceMode) return;
    if (typeof window !== 'undefined' && window.getSelection) {
      const sel = window.getSelection();
      if (sel && sel.rangeCount > 0) {
        savedRangeRef.current = sel.getRangeAt(0).cloneRange();
      }
    }
    setLinkUrl('https://');
    setLinkError('');
    setLinkOpen(true);
  };

  const applyLink = () => {
    const trimmed = linkUrl.trim();
    if (!trimmed || !/^(https?:|mailto:|\/|#)/i.test(trimmed)) {
      setLinkError('Enter a valid https://, http://, mailto:, /, or # URL.');
      return;
    }
    if (typeof window !== 'undefined' && window.getSelection && savedRangeRef.current) {
      const sel = window.getSelection();
      if (sel) {
        sel.removeAllRanges();
        sel.addRange(savedRangeRef.current);
      }
    }
    execCommand('createLink', trimmed);
    setLinkOpen(false);
    setLinkUrl('');
    setLinkError('');
    savedRangeRef.current = null;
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
            onClick={() => {
              if (btn.key === 'link') {
                openLinkPopover();
              } else {
                btn.run(execCommand);
              }
            }}
          >
            {btn.key === 'link' ? (
              <FilagoIcon name="heroicon-o-link" size={13} />
            ) : btn.key === 'undo' ? (
              <FilagoIcon name="heroicon-o-arrow-uturn-left" size={13} />
            ) : btn.key === 'redo' ? (
              <FilagoIcon name="heroicon-o-arrow-uturn-right" size={13} />
            ) : (
              btn.label
            )}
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
              insertSnippet(`{{${escapeHtml(e.target.value)}}}`);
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
              const safeBlk = escapeHtml(e.target.value);
              insertSnippet(`<div data-block="${safeBlk}"><p>${safeBlk}</p></div>`);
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
          disabled={node.disabled}
          onClick={() => {
            setLinkOpen(false);
            if (sourceMode) {
              const cleaned = sanitizeHtml(value);
              lastHtmlRef.current = cleaned;
              if (cleaned !== value) onChange(cleaned);
            }
            setSourceMode((prev) => !prev);
          }}
        >
          &lt;/&gt;
        </button>
      </div>

      {linkOpen && !sourceMode && !node.disabled && (
        <div
          className="fg-editor-link-bar"
          onKeyDown={(e) => {
            if (e.key === 'Escape') {
              e.preventDefault();
              e.stopPropagation();
              setLinkOpen(false);
            }
          }}
        >
          <input
            type="url"
            className="fg-fo-input"
            aria-label="Link URL"
            placeholder="https://example.com"
            autoFocus
            value={linkUrl}
            onChange={(e) => {
              setLinkUrl(e.target.value);
              setLinkError('');
            }}
            onKeyDown={(e) => {
              if (e.key === 'Enter') {
                e.preventDefault();
                applyLink();
              }
            }}
          />
          <button type="button" className="fg-ac-btn fg-btn-xs" data-color="primary" onClick={applyLink}>
            Apply
          </button>
          <button
            type="button"
            className="fg-ac-btn fg-btn-xs"
            onClick={() => {
              setLinkOpen(false);
              setLinkError('');
            }}
          >
            Cancel
          </button>
          {linkError && (
            <span className="fg-fo-error" role="alert" style={{ flexBasis: '100%' }}>
              {linkError}
            </span>
          )}
        </div>
      )}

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
          onPaste={(e) => {
            if (node.disabled) return;
            const html = e.clipboardData?.getData('text/html');
            if (html) {
              e.preventDefault();
              execCommand('insertHTML', sanitizeHtml(html));
            }
          }}
          onInput={(e) => {
            const next = sanitizeHtml(e.currentTarget.innerHTML);
            lastHtmlRef.current = next;
            onChange(next);
          }}
          onBlur={onBlur}
          {...(!mounted ? { dangerouslySetInnerHTML: { __html: sanitizeHtml(value) } } : {})}
        />
      )}
    </div>
  );
}

// -----------------------------------------------------------------------------
// Markdown Editor (Write / Preview Tabs + Toolbar + Safe Markdown Preview)
// -----------------------------------------------------------------------------

const MARKDOWN_TOOLBAR_ACTIONS = [
  { label: 'B', title: 'Bold', before: '**', after: '**', placeholder: 'bold' },
  { label: 'I', title: 'Italic', before: '*', after: '*', placeholder: 'italic' },
  { label: 'H2', title: 'Heading', before: '## ', after: '', placeholder: 'Heading' },
  { label: 'Code', title: 'Code', before: '`', after: '`', placeholder: 'code' },
  { label: 'Link', title: 'Link', before: '[', after: '](https://example.com)', placeholder: 'link' },
  { label: 'List', title: 'Bullet list', before: '- ', after: '', placeholder: 'item' },
  { label: 'Quote', title: 'Quote', before: '> ', after: '', placeholder: 'quote' },
];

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

  const wrapSelection = (before: string, after: string, fallback: string) => {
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
    const selStart = start + before.length;
    restoreSelection(el, selStart, selStart + selected.length);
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
            {MARKDOWN_TOOLBAR_ACTIONS.map((btn) => (
              <button
                key={btn.title}
                type="button"
                className="fg-ac-btn fg-btn-xs"
                disabled={node.disabled}
                title={btn.title}
                onClick={() => wrapSelection(btn.before, btn.after, btn.placeholder)}
              >
                {btn.label}
              </button>
            ))}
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
// Code Editor (Line-numbered Monospace + Syntax Highlighting + Tab Indentation + Esc-to-untrap)
// -----------------------------------------------------------------------------

function highlightCodeHtml(code: string, language: string): string {
  const escaped = escapeHtml(code);
  const lang = language.toLowerCase();
  if (!escaped || lang === 'plain' || lang === 'text') {
    return escaped + '\n';
  }
  if (lang === 'json') {
    return (
      escaped.replace(
        /(&quot;(?:\\.|[^&]|&(?!quot;))*&quot;)(\s*:)?|\b(true|false|null)\b|(-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)/g,
        (match, str?: string, colon?: string, bool?: string, num?: string) => {
          if (str) {
            return colon
              ? `<span class="fg-tok-key">${str}</span>${colon}`
              : `<span class="fg-tok-string">${str}</span>`;
          }
          if (bool) return `<span class="fg-tok-keyword">${bool}</span>`;
          if (num) return `<span class="fg-tok-number">${num}</span>`;
          return match;
        },
      ) + '\n'
    );
  }
  if (lang === 'html' || lang === 'xml') {
    return (
      escaped.replace(
        /(&lt;!--[\s\S]*?--&gt;)|(&lt;\/?[a-zA-Z0-9_-]+)|(\/?&gt;)|(&quot;[^&]*&quot;)/g,
        (match, comment?: string, tag?: string, close?: string, attr?: string) => {
          if (comment) return `<span class="fg-tok-comment">${comment}</span>`;
          if (tag) return `<span class="fg-tok-keyword">${tag}</span>`;
          if (close) return `<span class="fg-tok-keyword">${close}</span>`;
          if (attr) return `<span class="fg-tok-string">${attr}</span>`;
          return match;
        },
      ) + '\n'
    );
  }
  const kwPattern =
    lang === 'sql'
      ? /\b(SELECT|FROM|WHERE|INSERT|INTO|VALUES|UPDATE|SET|DELETE|CREATE|TABLE|ALTER|DROP|JOIN|LEFT|RIGHT|INNER|OUTER|ON|GROUP|BY|ORDER|LIMIT|OFFSET|AS|AND|OR|NOT|NULL|IN|IS|LIKE|ASC|DESC|DISTINCT|COUNT|SUM|AVG|MIN|MAX)\b/gi
      : lang === 'go' || lang === 'golang'
        ? /\b(package|import|func|return|type|struct|interface|var|const|if|else|for|range|switch|case|default|go|defer|chan|select|map|nil|true|false|err|error|string|int|int64|bool|any)\b/g
        : lang === 'css'
          ? /\b(display|color|background|border|margin|padding|grid|flex|position|width|height|font|var|calc|none|auto|solid|important)\b/g
          : /\b(import|export|from|const|let|var|function|return|if|else|for|while|switch|case|break|continue|class|interface|type|extends|implements|new|async|await|try|catch|finally|throw|true|false|null|undefined)\b/g;

  const tokenRegex =
    /(\/\/[^\n]*|\/\*[\s\S]*?\*\/|--[^\n]*)|(&quot;(?:\\.|[^&]|&(?!quot;))*&quot;|&#39;(?:\\.|[^&]|&(?!#39;))*&#39;|`[^`]*`)|\b(\d+(?:\.\d+)?)\b/g;

  const placeholders: string[] = [];
  const masked = escaped.replace(tokenRegex, (match, comment?: string, str?: string, num?: string) => {
    const cls = comment ? 'fg-tok-comment' : str ? 'fg-tok-string' : 'fg-tok-number';
    const idx = placeholders.length;
    placeholders.push(`<span class="${cls}">${match}</span>`);
    return `\u0000${idx}\u0000`;
  });

  const withKw = masked.replace(kwPattern, '<span class="fg-tok-keyword">$&</span>');
  return withKw.replace(/\u0000(\d+)\u0000/g, (_m, i) => placeholders[Number(i)] ?? '') + '\n';
}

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
  const [escapeTab, setEscapeTab] = useState(false);
  const textareaRef = useRef<HTMLTextAreaElement | null>(null);
  const highlightRef = useRef<HTMLPreElement | null>(null);
  const showHighlight = language !== 'plain' && language !== 'text';

  const highlighted = useMemo(
    () => (showHighlight ? highlightCodeHtml(value, language) : ''),
    [value, language, showHighlight],
  );

  const syncScroll = () => {
    const ta = textareaRef.current;
    const pre = highlightRef.current;
    if (ta && pre) {
      pre.scrollTop = ta.scrollTop;
      pre.scrollLeft = ta.scrollLeft;
    }
  };

  return (
    <div className="fg-code-editor">
      <div className="fg-code-editor-header">
        <Badge color="gray">
          <FilagoIcon name="heroicon-o-code-bracket" size={13} />
          <span style={{ marginInlineStart: '0.25rem' }}>{language}</span>
        </Badge>
        <small style={{ opacity: 0.7 }}>
          {lines.length} line(s) · {escapeTab ? 'Tab will leave editor' : 'Esc then Tab to leave'}
        </small>
      </div>
      <div className="fg-code-editor-body">
        <div className="fg-code-gutter" aria-hidden="true">
          {Array.from({ length: minRows }, (_, i) => (
            <div key={i}>{i + 1}</div>
          ))}
        </div>
        <div className="fg-code-stage">
          {showHighlight && (
            <pre
              ref={highlightRef}
              aria-hidden="true"
              className="fg-code-highlight"
              dangerouslySetInnerHTML={{ __html: highlighted }}
            />
          )}
          <textarea
            ref={textareaRef}
            id={node.id}
            name={path}
            className={showHighlight ? 'fg-code-textarea fg-code-textarea-overlay' : 'fg-code-textarea'}
            rows={minRows}
            spellCheck={false}
            disabled={node.disabled}
            required={node.required}
            placeholder={node.placeholder}
            aria-describedby={node.a11y?.described_by}
            value={value}
            onScroll={syncScroll}
            onChange={(e) => {
              setEscapeTab(false);
              onChange(e.target.value);
            }}
            onBlur={() => {
              setEscapeTab(false);
              onBlur?.();
            }}
            onKeyDown={(e) => {
              if (e.key === 'Escape') {
                setEscapeTab(true);
                return;
              }
              if (e.key === 'Tab' && !node.disabled) {
                if (escapeTab) {
                  setEscapeTab(false);
                  return;
                }
                e.preventDefault();
                const el = e.currentTarget;
                const start = el.selectionStart;
                const end = el.selectionEnd;
                if (e.shiftKey) {
                  const lineStart = value.lastIndexOf('\n', start - 1) + 1;
                  if (value.slice(lineStart, lineStart + 2) === '  ') {
                    const next = value.slice(0, lineStart) + value.slice(lineStart + 2);
                    onChange(next);
                    const nextStart = Math.max(lineStart, start - 2);
                    const nextEnd = Math.max(lineStart, end - 2);
                    restoreSelection(el, nextStart, nextEnd);
                  }
                } else {
                  const next = `${value.slice(0, start)}  ${value.slice(end)}`;
                  onChange(next);
                  restoreSelection(el, start + 2, start + 2);
                }
              } else if (escapeTab) {
                setEscapeTab(false);
              }
            }}
          />
        </div>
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
              <FilagoIcon name="heroicon-o-x-mark" size={12} />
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
  const selected = toSelectedValues(value);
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

function fileMatchesAccepted(file: File, acceptedTypes: string[]): boolean {
  if (acceptedTypes.length === 0) return true;
  const fileName = file.name.toLowerCase();
  const fileType = (file.type || '').toLowerCase();
  return acceptedTypes.some((raw) => {
    const rule = raw.trim().toLowerCase();
    if (!rule || rule === '*/*') return true;
    if (rule.startsWith('.')) return fileName.endsWith(rule);
    if (rule.endsWith('/*')) {
      const prefix = rule.slice(0, -1);
      return fileType.startsWith(prefix);
    }
    return fileType === rule;
  });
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

  const tokens = toSelectedValues(value).filter(Boolean);

  const [dragging, setDragging] = useState(false);
  const [progress, setProgress] = useState<number | null>(null);
  const [uploadErr, setUploadErr] = useState('');
  const [metaMap, setMetaMap] = useState<Record<string, StagedMeta>>({});
  const [editingToken, setEditingToken] = useState<string | null>(null);
  const inputRef = useRef<HTMLInputElement | null>(null);
  const blobUrlsRef = useRef<Set<string>>(new Set());

  const revokeBlobUrl = (url?: string) => {
    if (url && url.startsWith('blob:') && blobUrlsRef.current.has(url)) {
      if (typeof URL !== 'undefined' && URL.revokeObjectURL) {
        URL.revokeObjectURL(url);
      }
      blobUrlsRef.current.delete(url);
    }
  };

  useEffect(() => {
    const urls = blobUrlsRef.current;
    return () => {
      if (typeof URL !== 'undefined' && URL.revokeObjectURL) {
        for (const u of urls) URL.revokeObjectURL(u);
      }
      urls.clear();
    };
  }, []);

  const stageFile = async (file: File, reportProgress?: (percent: number) => void) => {
    const res = await onUpload!(file, reportProgress);
    const { token, meta } = typeof res === 'string' ? { token: res, meta: undefined } : res;
    const localUrl =
      file.type.startsWith('image/') && typeof URL !== 'undefined' && URL.createObjectURL
        ? URL.createObjectURL(file)
        : undefined;
    if (localUrl) blobUrlsRef.current.add(localUrl);
    setMetaMap((prev) => ({
      ...prev,
      [token]: {
        name: meta?.name ?? file.name,
        sizeBytes: meta?.size_bytes ?? file.size,
        previewUrl: meta?.preview_url || localUrl,
      },
    }));
    return token;
  };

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

    let toProcess: File[];
    if (isMultiple) {
      if (maxFiles !== undefined) {
        const remaining = Math.max(0, maxFiles - tokens.length);
        if (remaining === 0) {
          setUploadErr(`Maximum of ${maxFiles} file(s) allowed.`);
          return;
        }
        toProcess = fileList.slice(0, remaining);
      } else {
        toProcess = fileList;
      }
    } else {
      toProcess = [fileList[0]];
    }

    const validFiles: File[] = [];
    for (const file of toProcess) {
      if (maxSizeKb !== undefined && file.size > maxSizeKb * 1024) {
        setUploadErr(`"${file.name}" exceeds the maximum size of ${formatBytes(maxSizeKb * 1024)}.`);
        return;
      }
      if (!fileMatchesAccepted(file, acceptedTypes)) {
        setUploadErr(`"${file.name}" is not an accepted file type (${acceptedTypes.join(', ')}).`);
        return;
      }
      validFiles.push(file);
    }

    const added: string[] = [];
    setProgress(5);
    try {
      for (const file of validFiles) {
        added.push(await stageFile(file, setProgress));
      }
    } catch (err) {
      setUploadErr((err as Error).message || 'Upload failed.');
    } finally {
      setProgress(null);
    }
    // Keep the files that uploaded before a later file in the batch failed.
    if (added.length > 0) onChange(isMultiple ? [...tokens, ...added] : added[0]);
  };

  const removeToken = async (tok: string) => {
    revokeBlobUrl(metaMap[tok]?.previewUrl);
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
    [next[idx], next[target]] = [next[target], next[idx]];
    onChange(next);
  };

  const replaceEditedImage = async (originalTok: string, blob: Blob) => {
    if (!onUpload) return;
    setUploadErr('');
    try {
      const filename = metaMap[originalTok]?.name || 'edited-image.png';
      const editedFile = new File([blob], filename, { type: blob.type || 'image/png' });
      const nextTok = await stageFile(editedFile);
      revokeBlobUrl(metaMap[originalTok]?.previewUrl);
      if (isMultiple) {
        onChange(tokens.map((t) => (t === originalTok ? nextTok : t)));
      } else {
        onChange(nextTok);
      }
      if (originalTok.startsWith('up_') && originalTok !== nextTok && onDeleteUpload) {
        try {
          await onDeleteUpload(originalTok);
        } catch {
          // Non-fatal cleanup error
        }
      }
    } catch (err) {
      setUploadErr((err as Error).message || 'Failed to save edited image.');
    } finally {
      setEditingToken(null);
    }
  };

  const editingSrc = editingToken ? resolvePreviewUrl(editingToken) : undefined;

  return (
    <div className="fg-upload" data-avatar={String(isAvatar)}>
      <div
        role="button"
        tabIndex={node.disabled ? -1 : 0}
        aria-disabled={node.disabled}
        aria-label={isAvatar ? 'Upload avatar' : 'Drop files here or click to browse'}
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
        onKeyDown={(e) => {
          if ((e.key === 'Enter' || e.key === ' ') && !node.disabled) {
            e.preventDefault();
            inputRef.current?.click();
          }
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
          onClick={(e) => e.stopPropagation()}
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
                        <FilagoIcon name="heroicon-o-chevron-up" size={13} />
                      </button>
                      <button
                        type="button"
                        className="fg-ac-btn fg-btn-xs"
                        aria-label="Move file down"
                        disabled={node.disabled || idx === tokens.length - 1}
                        onClick={() => moveToken(idx, 1)}
                      >
                        <FilagoIcon name="heroicon-o-chevron-down" size={13} />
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
          mimeType={imageMimeType(metaMap[editingToken]?.name ?? editingToken)}
          aspectRatios={aspectRatios}
          onCancel={() => setEditingToken(null)}
          onSave={(blob) => void replaceEditedImage(editingToken, blob)}
        />
      )}
    </div>
  );
}

const IMAGE_PREVIEW_MAX_PX = 640;

/** Returns the export type for an edited image, so that a JPEG or WebP keeps its format. */
export function imageMimeType(filename: string): string {
  const ext = /\.(\w+)$/.exec(filename)?.[1].toLowerCase();
  if (ext === 'jpg' || ext === 'jpeg') return 'image/jpeg';
  return ext === 'webp' ? 'image/webp' : 'image/png';
}

function drawEditedImage(
  canvas: HTMLCanvasElement,
  img: HTMLImageElement,
  edit: { rotation: number; zoom: number; ratio: string },
  maxDimension = Infinity,
): void {
  const ctx = canvas.getContext('2d');
  if (!ctx) return;

  const swap = Math.abs(edit.rotation % 180) === 90;
  let outW = swap ? img.height : img.width;
  let outH = swap ? img.width : img.height;

  const ratioMatch = /^(\d+):(\d+)$/.exec(edit.ratio);
  if (ratioMatch) {
    const target = Number(ratioMatch[1]) / Number(ratioMatch[2]);
    if (outW / outH > target) {
      outW = Math.round(outH * target);
    } else {
      outH = Math.round(outW / target);
    }
  }

  const fit = Math.min(1, maxDimension / Math.max(outW, outH));
  canvas.width = Math.max(1, Math.round(outW * fit));
  canvas.height = Math.max(1, Math.round(outH * fit));

  ctx.translate(canvas.width / 2, canvas.height / 2);
  ctx.rotate((edit.rotation * Math.PI) / 180);
  ctx.scale(edit.zoom * fit, edit.zoom * fit);
  ctx.drawImage(img, -img.width / 2, -img.height / 2);
}

function ImageEditorModal({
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
  const [rotation, setRotation] = useState(0);
  const [ratio, setRatio] = useState<string>(aspectRatios[0] ?? 'free');
  const [zoom, setZoom] = useState(1);
  const [canvasError, setCanvasError] = useState('');
  const [image, setImage] = useState<HTMLImageElement | null>(null);
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const dialogRef = useRef<HTMLDivElement | null>(null);

  useFocusTrap(dialogRef, true);

  useEscapeKey(true, onCancel);

  useEffect(() => {
    if (typeof Image === 'undefined') return;
    const img = new Image();
    img.crossOrigin = 'anonymous';
    img.onload = () => {
      setCanvasError('');
      setImage(img);
    };
    img.onerror = () => {
      setCanvasError('Could not load image for editing.');
    };
    img.src = src;
    return () => {
      img.onload = null;
      img.onerror = null;
    };
  }, [src]);

  useEffect(() => {
    if (image && canvasRef.current) {
      drawEditedImage(canvasRef.current, image, { rotation, zoom, ratio }, IMAGE_PREVIEW_MAX_PX);
    }
  }, [image, rotation, zoom, ratio]);

  const handleSave = () => {
    if (!image) return;
    setCanvasError('');
    // The on-screen canvas is a reduced preview, so export from a full-size canvas.
    const canvas = document.createElement('canvas');
    drawEditedImage(canvas, image, { rotation, zoom, ratio });
    try {
      canvas.toBlob((blob) => {
        if (blob) {
          onSave(blob);
        } else {
          setCanvasError('Unable to export edited image.');
        }
      }, mimeType);
    } catch {
      setCanvasError(
        'This image cannot be exported due to cross-origin restrictions (CORS). Re-upload the image locally to edit it.',
      );
    }
  };

  return (
    <div className="fg-ac-modal-backdrop" role="dialog" aria-modal="true" aria-label="Edit image">
      <div ref={dialogRef} className="fg-ac-modal" data-width="lg">
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '0.75rem' }}>
          <h3 style={{ margin: 0, fontSize: '1rem' }}>Image Editor</h3>
          <button type="button" className="fg-ac-btn fg-icon-btn" aria-label="Close image editor" onClick={onCancel}>
            <FilagoIcon name="heroicon-o-x-mark" size={16} />
          </button>
        </div>

        <div style={{ display: 'flex', justifyContent: 'center', background: 'var(--fg-surface-muted)', padding: '0.75rem', borderRadius: '0.5rem' }}>
          <canvas ref={canvasRef} style={{ maxWidth: '100%', maxHeight: '20rem', borderRadius: '0.25rem' }} />
        </div>

        {canvasError && (
          <div className="fg-fo-error" role="alert" style={{ marginTop: '0.5rem' }}>
            {canvasError}
          </div>
        )}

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
          <button type="button" className="fg-ac-btn" data-color="primary" disabled={!image} onClick={handleSave}>
            Apply &amp; Save
          </button>
        </div>
      </div>
    </div>
  );
}

// -----------------------------------------------------------------------------
// Custom Date / DateTime Calendar Popover (Disabled Dates, Display Format, Timezone)
// -----------------------------------------------------------------------------

const MONTH_NAMES = [
  'January', 'February', 'March', 'April', 'May', 'June',
  'July', 'August', 'September', 'October', 'November', 'December',
];
const WEEKDAY_SHORT = ['Su', 'Mo', 'Tu', 'We', 'Th', 'Fr', 'Sa'];

function pad2(n: number): string {
  return String(n).padStart(2, '0');
}

/**
 * Formats an ISO date for display. Supported tokens: YYYY or Y, MMMM, MMM or M, MM or m,
 * DD or d, D, HH or H, mm or i, ss or s.
 */
export function formatDateDisplay(iso: string, displayFormat?: string, includeTime = false): string {
  if (!iso) return '';
  const [datePart, timePart] = iso.split(/[T ]/);
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(datePart ?? '');
  if (!m) return iso;
  const [, yyyy, mm, dd] = m;
  const monthName = MONTH_NAMES[Math.max(0, Math.min(11, Number(mm) - 1))];
  const [hours = '00', minutes = '00', secs = '00'] = (timePart ?? '').slice(0, 8).split(':');
  const tokens: Record<string, string> = {
    YYYY: yyyy,
    Y: yyyy,
    MMMM: monthName,
    MMM: monthName.slice(0, 3),
    M: monthName.slice(0, 3),
    MM: mm,
    m: mm,
    DD: dd,
    d: dd,
    HH: hours,
    H: hours,
    mm: minutes,
    i: minutes,
    ss: secs,
    s: secs,
  };
  const format = displayFormat || 'MMM D, YYYY';
  // Replace every token in one pass so that inserted text, such as "Mar", is not parsed again.
  const formatted = format.replace(/([A-Za-z])\1*/g, (run) =>
    run === 'D' ? String(Number(dd)) : (tokens[run] ?? run),
  );
  return includeTime && timePart && !/H/.test(format) ? `${formatted} ${timePart}` : formatted;
}

export function DateCalendarField({
  node,
  path,
  value,
  readOnly,
  onChange,
  onBlur,
}: {
  node: SchemaNode;
  path: string;
  value: string;
  readOnly?: boolean;
  onChange: (next: string) => void;
  onBlur?: () => void;
}) {
  const isDateTime = node.kind === 'datetime_picker';
  const minDate = typeof node.props?.min_date === 'string' ? node.props.min_date.slice(0, 10) : undefined;
  const maxDate = typeof node.props?.max_date === 'string' ? node.props.max_date.slice(0, 10) : undefined;
  const disabledDates = new Set(
    ((node.props?.disabled_dates as string[] | undefined) ?? []).map((d) => d.slice(0, 10)),
  );
  const displayFormat =
    typeof node.props?.display_format === 'string' ? node.props.display_format : undefined;
  const seconds = Boolean(node.props?.seconds);
  const useNative =
    node.props?.native === true && disabledDates.size === 0 && !displayFormat;

  const containerRef = useRef<HTMLDivElement | null>(null);
  const [open, setOpen] = useState(false);

  const selectedDatePart = value.split(/[T ]/)[0];
  const midnight = seconds ? '00:00:00' : '00:00';
  const selectedTimePart = value.split(/[T ]/)[1]?.slice(0, midnight.length) || midnight;

  const initialAnchor = (() => {
    const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(selectedDatePart);
    if (m) return { year: Number(m[1]), month: Number(m[2]) - 1 };
    const now = new Date();
    return { year: now.getFullYear(), month: now.getMonth() };
  })();

  const [viewYear, setViewYear] = useState(initialAnchor.year);
  const [viewMonth, setViewMonth] = useState(initialAnchor.month);

  useOutsideClick(
    containerRef,
    () => {
      setOpen(false);
      onBlur?.();
    },
    open,
  );

  if (useNative) {
    return (
      <div style={{ display: 'flex', gap: '0.4rem', alignItems: 'center' }}>
        <input
          id={node.id}
          name={path}
          type={isDateTime ? 'datetime-local' : 'date'}
          className="fg-fo-input"
          disabled={node.disabled}
          readOnly={readOnly}
          required={node.required}
          min={typeof node.props?.min_date === 'string' ? node.props.min_date : undefined}
          max={typeof node.props?.max_date === 'string' ? node.props.max_date : undefined}
          step={seconds ? 1 : undefined}
          aria-describedby={node.a11y?.described_by}
          value={value}
          onChange={(e) => onChange(e.target.value)}
          onBlur={onBlur}
        />
        {value && !node.disabled && !readOnly && (
          <button
            type="button"
            className="fg-ac-btn fg-icon-btn fg-btn-xs"
            aria-label="Clear date"
            onClick={() => onChange('')}
          >
            <FilagoIcon name="heroicon-o-x-mark" size={14} />
          </button>
        )}
      </div>
    );
  }

  const daysInMonth = new Date(viewYear, viewMonth + 1, 0).getDate();
  const firstWeekday = new Date(viewYear, viewMonth, 1).getDay();
  const cells: Array<{ iso: string; day: number } | null> = [];
  for (let i = 0; i < firstWeekday; i++) cells.push(null);
  for (let d = 1; d <= daysInMonth; d++) {
    cells.push({
      iso: `${viewYear}-${pad2(viewMonth + 1)}-${pad2(d)}`,
      day: d,
    });
  }

  const isDayDisabled = (iso: string): boolean => {
    if (disabledDates.has(iso)) return true;
    if (minDate && iso < minDate) return true;
    if (maxDate && iso > maxDate) return true;
    return false;
  };

  const selectDay = (iso: string) => {
    if (isDayDisabled(iso)) return;
    if (isDateTime) {
      onChange(`${iso}T${selectedTimePart}`);
    } else {
      onChange(iso);
      setOpen(false);
      onBlur?.();
    }
  };

  const shiftMonth = (delta: number) => {
    const next = new Date(viewYear, viewMonth + delta, 1);
    setViewYear(next.getFullYear());
    setViewMonth(next.getMonth());
  };

  const selectToday = () => {
    const now = new Date();
    const iso = `${now.getFullYear()}-${pad2(now.getMonth() + 1)}-${pad2(now.getDate())}`;
    setViewYear(now.getFullYear());
    setViewMonth(now.getMonth());
    if (!isDayDisabled(iso)) {
      selectDay(iso);
    }
  };

  return (
    <div
      ref={containerRef}
      className="fg-datepicker"
      data-open={String(open)}
      onKeyDown={(e) => {
        if (e.key === 'Escape' && open) {
          e.preventDefault();
          e.stopPropagation();
          setOpen(false);
          onBlur?.();
        }
      }}
    >
      <div style={{ display: 'flex', gap: '0.4rem', alignItems: 'center' }}>
        <button
          id={node.id}
          type="button"
          className="fg-fo-input fg-datepicker-trigger"
          disabled={node.disabled}
          aria-expanded={open}
          aria-haspopup="dialog"
          aria-describedby={node.a11y?.described_by}
          onClick={() => {
            if (!node.disabled && !readOnly) setOpen((prev) => !prev);
          }}
        >
          <span className={value ? '' : 'fg-select-placeholder'}>
            {value
              ? formatDateDisplay(value, displayFormat, isDateTime)
              : (node.placeholder ?? (isDateTime ? 'Select date & time' : 'Select date'))}
          </span>
          <FilagoIcon name="heroicon-o-calendar" size={16} />
        </button>
        {value && !node.disabled && !readOnly && (
          <button
            type="button"
            className="fg-ac-btn fg-icon-btn fg-btn-xs"
            aria-label="Clear date"
            onClick={() => onChange('')}
          >
            <FilagoIcon name="heroicon-o-x-mark" size={14} />
          </button>
        )}
      </div>

      {open && !node.disabled && !readOnly && (
        <div className="fg-calendar-popover fg-fo-section" role="dialog" aria-label={node.label ?? 'Choose date'}>
          <div className="fg-calendar-header">
            <button
              type="button"
              className="fg-ac-btn fg-icon-btn fg-btn-xs"
              aria-label="Previous month"
              onClick={() => shiftMonth(-1)}
            >
              <FilagoIcon name="heroicon-o-chevron-left" size={14} />
            </button>
            <strong className="fg-calendar-month">
              {MONTH_NAMES[viewMonth]} {viewYear}
            </strong>
            <button
              type="button"
              className="fg-ac-btn fg-icon-btn fg-btn-xs"
              aria-label="Next month"
              onClick={() => shiftMonth(1)}
            >
              <FilagoIcon name="heroicon-o-chevron-right" size={14} />
            </button>
          </div>

          <div className="fg-calendar-grid" role="grid">
            {WEEKDAY_SHORT.map((wd) => (
              <span key={wd} className="fg-calendar-weekday" aria-hidden="true">
                {wd}
              </span>
            ))}
            {cells.map((cell, idx) =>
              cell === null ? (
                <span key={`empty-${idx}`} />
              ) : (
                <button
                  key={cell.iso}
                  type="button"
                  className="fg-calendar-day"
                  data-selected={String(cell.iso === selectedDatePart)}
                  disabled={isDayDisabled(cell.iso)}
                  aria-label={cell.iso}
                  aria-pressed={cell.iso === selectedDatePart}
                  onClick={() => selectDay(cell.iso)}
                >
                  {cell.day}
                </button>
              ),
            )}
          </div>

          {isDateTime && (
            <div className="fg-calendar-time">
              <label htmlFor={`${node.id}_time`} style={{ fontSize: '0.75rem', fontWeight: 500 }}>
                Time
              </label>
              <input
                id={`${node.id}_time`}
                type="time"
                step={seconds ? 1 : undefined}
                className="fg-fo-input"
                value={selectedTimePart}
                onChange={(e) => {
                  const datePart =
                    selectedDatePart ||
                    `${viewYear}-${pad2(viewMonth + 1)}-${pad2(Math.min(new Date().getDate(), daysInMonth))}`;
                  onChange(`${datePart}T${e.target.value}`);
                }}
              />
            </div>
          )}

          <div className="fg-calendar-footer">
            <button type="button" className="fg-ac-btn fg-btn-xs" onClick={selectToday}>
              Today
            </button>
            <button
              type="button"
              className="fg-ac-btn fg-btn-xs"
              onClick={() => {
                setOpen(false);
                onBlur?.();
              }}
            >
              Done
            </button>
          </div>
        </div>
      )}
    </div>
  );
}

// -----------------------------------------------------------------------------
// TableSelect & ModalTableSelect (Tabular Record Picker)
// -----------------------------------------------------------------------------

export function TableSelectField({
  node,
  path,
  value,
  options,
  modal = false,
  onChange,
  onBlur,
  onSearchOptions,
}: {
  node: SchemaNode;
  path: string;
  value: unknown;
  options: SelectOption[];
  modal?: boolean;
  onChange: (next: unknown) => void;
  onBlur?: () => void;
  onSearchOptions?: (path: string, search: string) => Promise<SelectOption[]>;
}) {
  const isMultiple = Boolean(node.props?.multiple);
  const [search, setSearch] = useState('');
  const [modalOpen, setModalOpen] = useState(false);
  const [asyncOpts, setAsyncOpts] = useState<SelectOption[] | null>(null);
  const [searching, setSearching] = useState(false);
  const dialogRef = useRef<HTMLDivElement | null>(null);

  useFocusTrap(dialogRef, modal && modalOpen);

  const closeModal = () => {
    setModalOpen(false);
    onBlur?.();
  };
  useEscapeKey(modal && modalOpen, closeModal);

  useEffect(() => {
    if (!onSearchOptions || (!modal && !search.trim()) || (modal && !modalOpen)) return;
    if (!search.trim() && !node.props?.async_options) {
      setAsyncOpts(null);
      return;
    }
    let cancelled = false;
    setSearching(true);
    const timer = setTimeout(() => {
      onSearchOptions(path, search)
        .then((fetched) => {
          if (!cancelled) setAsyncOpts(fetched);
        })
        .catch(() => {
          if (!cancelled) setAsyncOpts([]);
        })
        .finally(() => {
          if (!cancelled) setSearching(false);
        });
    }, 200);
    return () => {
      cancelled = true;
      clearTimeout(timer);
      setSearching(false);
    };
  }, [search, modal, modalOpen, onSearchOptions, path, node.props?.async_options]);

  const selectedValues = toSelectedValues(value);

  const sourceList = asyncOpts ?? options;
  const visibleRows = filterOptions(sourceList, search);

  const toggleVal = (val: string) => {
    if (isMultiple) {
      const next = selectedValues.includes(val)
        ? selectedValues.filter((v) => v !== val)
        : [...selectedValues, val];
      onChange(next);
    } else {
      onChange(val);
      if (modal) setModalOpen(false);
      onBlur?.();
    }
  };

  const optionLabelMap = new Map(
    [...options, ...(asyncOpts ?? [])].map((o) => [o.value, o.label]),
  );

  const tableBody = (
    <div className="fg-table-select">
      <div className="fg-table-select-search">
        <FilagoIcon name="heroicon-o-magnifying-glass" size={15} />
        <input
          type="search"
          className="fg-fo-input"
          placeholder={node.placeholder ?? 'Search records…'}
          aria-label={`Search ${node.label ?? 'records'}`}
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
      </div>

      {searching && (
        <div style={{ padding: '0.4rem 0.6rem', fontSize: '0.8125rem', opacity: 0.7 }}>
          Searching…
        </div>
      )}

      <div className="fg-ta-card" style={{ maxHeight: '16rem', overflow: 'auto' }}>
        <table className="fg-ta-table">
          <thead>
            <tr>
              <th style={{ width: '2.5rem' }} />
              <th>Name</th>
              <th>Details</th>
            </tr>
          </thead>
          <tbody>
            {visibleRows.length === 0 ? (
              <tr>
                <td colSpan={3} style={{ textAlign: 'center', opacity: 0.7 }}>
                  No matching records.
                </td>
              </tr>
            ) : (
              visibleRows.map((opt) => {
                const isSelected = selectedValues.includes(opt.value);
                return (
                  <tr
                    key={opt.value}
                    data-selected={String(isSelected)}
                    style={{ cursor: node.disabled || opt.disabled ? 'not-allowed' : 'pointer' }}
                    onClick={() => {
                      if (!node.disabled && !opt.disabled) toggleVal(opt.value);
                    }}
                  >
                    <td>
                      <input
                        type={isMultiple ? 'checkbox' : 'radio'}
                        name={isMultiple ? undefined : `${node.id}_table_select`}
                        checked={isSelected}
                        disabled={node.disabled || opt.disabled}
                        aria-label={`Select ${opt.label}`}
                        onChange={() => toggleVal(opt.value)}
                        onClick={(e) => e.stopPropagation()}
                      />
                    </td>
                    <td style={{ fontWeight: 500 }}>
                      <span style={{ display: 'inline-flex', alignItems: 'center', gap: '0.4rem' }}>
                        {opt.icon && <FilagoIcon name={opt.icon} size={14} />}
                        <span>{opt.label}</span>
                      </span>
                    </td>
                    <td style={{ opacity: 0.75 }}>{opt.description ?? opt.value}</td>
                  </tr>
                );
              })
            )}
          </tbody>
        </table>
      </div>
    </div>
  );

  if (!modal) {
    return tableBody;
  }

  return (
    <div className="fg-modal-table-select">
      <div style={{ display: 'flex', gap: '0.5rem', alignItems: 'center', flexWrap: 'wrap' }}>
        {selectedValues.length === 0 ? (
          <span style={{ opacity: 0.7, fontSize: '0.875rem' }}>
            {node.placeholder ?? 'No record selected'}
          </span>
        ) : (
          selectedValues.map((v) => (
            <span key={v} className="fg-ta-badge fg-select-chip" data-color="primary">
              <span>{optionLabelMap.get(v) ?? v}</span>
              {!node.disabled && (
                <button
                  type="button"
                  className="fg-chip-remove"
                  aria-label={`Remove ${optionLabelMap.get(v) ?? v}`}
                  onClick={() => toggleVal(v)}
                >
                  <FilagoIcon name="heroicon-o-x-mark" size={12} />
                </button>
              )}
            </span>
          ))
        )}
        <button
          id={node.id}
          type="button"
          className="fg-ac-btn fg-btn-xs"
          disabled={node.disabled}
          onClick={() => setModalOpen(true)}
        >
          <FilagoIcon name="heroicon-o-magnifying-glass" size={14} />
          <span>{typeof node.props?.select_action_label === 'string' ? node.props.select_action_label : 'Select'}</span>
        </button>
      </div>

      {modalOpen && (
        <div className="fg-ac-modal-backdrop" role="dialog" aria-modal="true" aria-label={node.label ?? 'Select record'}>
          <div ref={dialogRef} className="fg-ac-modal" data-width="lg">
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '0.75rem' }}>
              <h3 style={{ margin: 0, fontSize: '1rem' }}>{node.label ?? 'Select record'}</h3>
              <button
                type="button"
                className="fg-ac-btn fg-icon-btn"
                aria-label="Close"
                onClick={closeModal}
              >
                <FilagoIcon name="heroicon-o-x-mark" size={16} />
              </button>
            </div>
            {tableBody}
            <div style={{ display: 'flex', justifyContent: 'flex-end', marginTop: '0.85rem' }}>
              <button
                type="button"
                className="fg-ac-btn"
                data-color="primary"
                onClick={closeModal}
              >
                Done
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

