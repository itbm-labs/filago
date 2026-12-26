import React, { useRef } from 'react';
import type { ActionDescriptor } from '@filago/core';
import { FilagoIcon } from './Icon.js';
import { Badge, SpaLink } from './primitives.js';
import { useDetailsOutsideClose } from '../utils/a11y.js';

/** Icon, label, and badge of an action button or link. */
export function ActionContent({
  action,
  label = action.label,
  iconSize = 15,
}: {
  action: Pick<ActionDescriptor, 'label' | 'icon' | 'badge' | 'badge_color'>;
  label?: string;
  iconSize?: number;
}) {
  return (
    <>
      {action.icon && <FilagoIcon name={action.icon} size={iconSize} />}
      <span>{label}</span>
      {action.badge && <Badge color={action.badge_color}>{action.badge}</Badge>}
    </>
  );
}

function ActionMenu({
  action,
  onTrigger,
  onNavigate,
}: {
  action: ActionDescriptor;
  onTrigger: (action: ActionDescriptor) => void;
  onNavigate: (url: string) => void;
}) {
  const detailsRef = useRef<HTMLDetailsElement>(null);
  useDetailsOutsideClose(detailsRef);

  const closeMenu = () => {
    if (detailsRef.current) detailsRef.current.open = false;
  };

  return (
    <details ref={detailsRef} className="fg-dropdown">
      <summary
        className="fg-ac-btn fg-btn-xs"
        data-color={action.color}
        aria-label={action.a11y_label ?? action.label}
      >
        <FilagoIcon name={action.icon || 'heroicon-m-ellipsis-vertical'} size={15} />
        {action.label && <span>{action.label}</span>}
        {action.badge && <Badge color={action.badge_color}>{action.badge}</Badge>}
      </summary>
      <div className="fg-dropdown-panel fg-dropdown-end fg-fo-section">
        {action.group?.map((sub) =>
          sub.url && !sub.opens_modal && !sub.disabled ? (
            <SpaLink
              key={sub.name}
              href={sub.url}
              className="fg-dropdown-item"
              data-color={sub.color}
              onVisit={(url) => {
                closeMenu();
                onNavigate(url);
              }}
            >
              <ActionContent action={sub} />
            </SpaLink>
          ) : (
            <button
              key={sub.name}
              type="button"
              className="fg-dropdown-item"
              data-color={sub.color}
              disabled={sub.disabled}
              onClick={() => {
                closeMenu();
                onTrigger(sub);
              }}
            >
              <ActionContent action={sub} />
            </button>
          ),
        )}
      </div>
    </details>
  );
}

/** A menu for an action group, a link for an action with a URL, or else a button. */
export function ActionButton({
  action,
  label,
  onTrigger,
  onNavigate,
}: {
  action: ActionDescriptor;
  label?: string;
  onTrigger: (action: ActionDescriptor) => void;
  onNavigate: (url: string) => void;
}) {
  if (action.group && action.group.length > 0) {
    return <ActionMenu action={action} onTrigger={onTrigger} onNavigate={onNavigate} />;
  }
  if (action.url && !action.opens_modal && !action.disabled) {
    return (
      <SpaLink
        href={action.url}
        className="fg-ac-btn"
        data-color={action.color}
        aria-label={action.a11y_label}
        onVisit={onNavigate}
      >
        <ActionContent action={action} label={label} />
      </SpaLink>
    );
  }
  return (
    <button
      type="button"
      className="fg-ac-btn"
      data-color={action.color}
      disabled={action.disabled}
      aria-label={action.a11y_label}
      onClick={() => onTrigger(action)}
    >
      <ActionContent action={action} label={label} />
    </button>
  );
}
