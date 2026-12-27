import React, { useState } from 'react';
import type { SchemaNode } from '@filago/core';
import { useTranslate } from '../../i18n.js';
import { listProp, stringProp, useField } from '../context.js';
import { SelectedChip } from './SelectedChip.js';

export function TagsInputField({ node }: { node: SchemaNode }) {
  const t = useTranslate();
  const { id, control, value, readOnly, set, blur } = useField(node);
  const [draft, setDraft] = useState('');
  const isLocked = Boolean(node.disabled) || readOnly;
  const values = Array.isArray(value)
    ? value.map(String)
    : String(value ?? '').split(stringProp(node, 'separator') || ',');
  const tags = values.map((tag) => tag.trim()).filter(Boolean);
  const suggestions = listProp<string>(node, 'suggestions').filter((tag) => !tags.includes(tag));
  const splitKeys = ['Enter', ',', ...listProp<string>(node, 'split_keys')];
  const listId = suggestions.length > 0 ? `${id}_suggestions` : undefined;

  const add = (added: string[]) => {
    const next = [...new Set([...tags, ...added.map((tag) => tag.trim()).filter(Boolean)])];
    if (next.length > tags.length) set(next);
  };
  const commitDraft = () => {
    add([draft]);
    setDraft('');
  };

  return (
    <div className="fg-tags-input fg-fo-input" data-disabled={String(Boolean(node.disabled))}>
      {tags.map((tag) => (
        <SelectedChip
          key={tag}
          option={{ label: tag, icon: 'heroicon-o-tag' }}
          onRemove={isLocked ? undefined : () => set(tags.filter((other) => other !== tag))}
        />
      ))}
      <input
        {...control}
        // The input is empty when the field has tags, so it cannot be required itself.
        required={undefined}
        aria-required={node.required}
        type="text"
        list={listId}
        className="fg-tags-text"
        readOnly={readOnly}
        placeholder={tags.length === 0 ? (node.placeholder ?? t('add_tag', 'Add a tag')) : ''}
        value={draft}
        onChange={(event) => {
          // Pasted text can have more than one tag.
          const parts = event.target.value.split(',');
          setDraft(parts.pop() ?? '');
          if (parts.length > 0) add(parts);
        }}
        onKeyDown={(event) => {
          if (event.nativeEvent.isComposing) return;
          if (splitKeys.includes(event.key) && (draft.trim() || event.key === 'Enter')) {
            event.preventDefault();
            commitDraft();
          } else if (event.key === 'Backspace' && !draft && tags.length > 0 && !isLocked) {
            set(tags.slice(0, -1));
          }
        }}
        onBlur={() => {
          commitDraft();
          blur();
        }}
      />
      {listId && (
        <datalist id={listId}>
          {suggestions.map((tag) => (
            <option key={tag} value={tag} />
          ))}
        </datalist>
      )}
    </div>
  );
}
