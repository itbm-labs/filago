import React, { useMemo, useRef, useState } from 'react';
import type { SchemaNode } from '@filago/core';
import { FilagoIcon } from '../../components/Icon.js';
import { Badge } from '../../components/primitives.js';
import { useTranslate } from '../../i18n.js';
import { highlightCode, isPlainText } from '../../utils/highlight.js';
import { numberProp, stringProp, useField } from '../context.js';
import { setTextAndSelection } from './textSelection.js';

const INDENT = '  ';

export function CodeEditorField({ node }: { node: SchemaNode }) {
  const t = useTranslate();
  const { control, value, readOnly, set, blur } = useField(node);
  const code = String(value ?? '');
  const language = stringProp(node, 'language') ?? 'plain';
  const lineCount = code.split('\n').length;
  const rows = Math.max(numberProp(node, 'rows') ?? 6, lineCount);
  const highlighted = useMemo(
    () => (isPlainText(language) ? '' : highlightCode(code, language)),
    [code, language],
  );
  const highlightRef = useRef<HTMLPreElement>(null);
  // After Escape, the Tab key moves the focus instead of the text.
  const [tabLeaves, setTabLeaves] = useState(false);

  const indent = (textarea: HTMLTextAreaElement, isOutdent: boolean) => {
    const { selectionStart: start, selectionEnd: end } = textarea;
    if (!isOutdent) {
      const next = code.slice(0, start) + INDENT + code.slice(end);
      setTextAndSelection(textarea, set, next, start + INDENT.length);
      return;
    }
    const lineStart = code.lastIndexOf('\n', start - 1) + 1;
    if (!code.startsWith(INDENT, lineStart)) return;
    setTextAndSelection(
      textarea,
      set,
      code.slice(0, lineStart) + code.slice(lineStart + INDENT.length),
      Math.max(lineStart, start - INDENT.length),
      Math.max(lineStart, end - INDENT.length),
    );
  };

  return (
    <div className="fg-code-editor">
      <div className="fg-code-editor-header">
        <Badge color="gray">
          <FilagoIcon name="heroicon-o-code-bracket" size={13} />
          <span>{language}</span>
        </Badge>
        <small className="fg-muted">
          {t('line_count', 'Lines: :count', { count: lineCount })}
          {' · '}
          {tabLeaves
            ? t('tab_leaves_editor', 'Press Tab to leave the editor')
            : t('escape_leaves_editor', 'Press Esc and then Tab to leave the editor')}
        </small>
      </div>
      <div className="fg-code-editor-body">
        <div className="fg-code-gutter" aria-hidden="true">
          {Array.from({ length: rows }, (_, index) => (
            <div key={index}>{index + 1}</div>
          ))}
        </div>
        <div className="fg-code-stage">
          {highlighted && (
            <pre
              ref={highlightRef}
              aria-hidden="true"
              className="fg-code-highlight"
              dangerouslySetInnerHTML={{ __html: highlighted }}
            />
          )}
          <textarea
            {...control}
            className={
              highlighted ? 'fg-code-textarea fg-code-textarea-overlay' : 'fg-code-textarea'
            }
            rows={rows}
            spellCheck={false}
            readOnly={readOnly}
            placeholder={node.placeholder}
            value={code}
            onScroll={({ currentTarget }) => {
              highlightRef.current?.scrollTo(currentTarget.scrollLeft, currentTarget.scrollTop);
            }}
            onChange={(event) => set(event.target.value)}
            onBlur={() => {
              setTabLeaves(false);
              blur();
            }}
            onKeyDown={(event) => {
              setTabLeaves(event.key === 'Escape');
              if (event.key !== 'Tab' || tabLeaves || readOnly) return;
              event.preventDefault();
              indent(event.currentTarget, event.shiftKey);
            }}
          />
        </div>
      </div>
    </div>
  );
}
