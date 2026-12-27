import React from 'react';
import type { SchemaNode } from '@filago/core';
import { FilagoIcon } from '../../components/Icon.js';
import { semanticColorText } from '../../utils/helpers.js';
import { listProp, stringProp, useField } from '../context.js';
import { InlineActions, type InlineActionDescriptor } from '../InlineActions.js';

/** The label of a field, with a mark when the field is required. */
export function FieldLabelText({ node }: { node: SchemaNode }) {
  return (
    <>
      {node.label}
      {node.required && (
        <span aria-hidden="true" className="fg-required-mark">
          {' *'}
        </span>
      )}
    </>
  );
}

/**
 * The label, hint, helper text, and errors around the control of a field. Set group for a
 * field that has more than one control, and header to false when the control has the label.
 */
export function FieldFrame({
  node,
  group = false,
  header = true,
  children,
}: {
  node: SchemaNode;
  group?: boolean;
  header?: boolean;
  children: React.ReactNode;
}) {
  const { id, path, errors, control } = useField(node);
  const hint = stringProp(node, 'hint');
  const hintIcon = stringProp(node, 'hint_icon');
  const hintActions = listProp<InlineActionDescriptor>(node, 'hint_actions');
  const hasHint = Boolean(hint || hintIcon || hintActions.length > 0);
  const label = header && node.label;
  const Label = group ? 'span' : 'label';

  return (
    <div
      className="fg-fo-field"
      data-kind={node.kind}
      {...(group && {
        role: 'group',
        'aria-labelledby': label ? `${id}_label` : undefined,
        'aria-describedby': control['aria-describedby'],
      })}
    >
      {(label || hasHint) && (
        <div className="fg-fo-field-header">
          {label && (
            <Label
              id={`${id}_label`}
              className="fg-fo-label"
              {...(!group && { htmlFor: id })}
            >
              <FieldLabelText node={node} />
            </Label>
          )}
          {hasHint && (
            <div
              className="fg-fo-hint"
              style={{ color: semanticColorText(stringProp(node, 'hint_color')) }}
            >
              {hintIcon && <FilagoIcon name={hintIcon} size={14} />}
              {hint && <span>{hint}</span>}
              <InlineActions actions={hintActions} componentPath={path} />
            </div>
          )}
        </div>
      )}
      {children}
      {node.helper_text && (
        <small id={`${id}_hint`} className="fg-fo-helper">
          {node.helper_text}
        </small>
      )}
      {errors.length > 0 && (
        <div id={`${id}_error`} role="alert">
          {errors.map((message, index) => (
            <div key={index} className="fg-fo-error">
              {message}
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
