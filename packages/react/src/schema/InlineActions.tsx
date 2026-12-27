import React from 'react';
import { FilagoIcon } from '../components/Icon.js';
import { useSchema } from './context.js';

export interface InlineActionDescriptor {
  name: string;
  label?: string;
  icon?: string;
  color?: string;
  a11y_label?: string;
}

/** The action buttons of a field, an entry, or a layout, when the page can run actions. */
export function InlineActions({
  actions,
  componentPath,
}: {
  actions: InlineActionDescriptor[];
  componentPath?: string;
}) {
  const { onTriggerAction } = useSchema();
  if (!onTriggerAction) return null;
  return actions.map((action) => (
    <button
      key={action.name}
      type="button"
      className="fg-ac-btn fg-btn-xs"
      data-color={action.color}
      aria-label={action.a11y_label ?? action.label ?? action.name}
      onClick={() => onTriggerAction({ action: action.name, component_path: componentPath })}
    >
      {action.icon && <FilagoIcon name={action.icon} size={14} />}
      {(action.label || !action.icon) && <span>{action.label || action.name}</span>}
    </button>
  ));
}
