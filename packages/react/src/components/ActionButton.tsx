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
  const panelRef = useRef<HTMLDivElement>(null);
  useDetailsOutsideClose(detailsRef);

  const closeMenu = () => {
    if (detailsRef.current) detailsRef.current.open = false;
  };

  // A table can scroll, and then it hides the parts of a menu that are outside of it. A menu with
  // a fixed position is always visible, but does not follow its button.
  const showInWindow = () => {
    const menu = detailsRef.current;
    const panel = panelRef.current;
    if (!menu?.open || !panel) return;
    Object.assign(panel.style, { position: 'fixed', insetInline: 'auto', top: '0' });
    const button = menu.getBoundingClientRect();
    const { offsetHeight, offsetWidth } = panel;
    const gap = parseFloat(getComputedStyle(panel).marginTop) || 0;
    const fitsBelow = button.bottom + gap + offsetHeight <= window.innerHeight;
    panel.style.top = `${fitsBelow ? button.bottom : Math.max(0, button.top - 2 * gap - offsetHeight)}px`;
    panel.style.left = `${Math.max(gap, button.right - offsetWidth)}px`;
    window.addEventListener('scroll', closeMenu, { capture: true, once: true });
  };

  return (
    <details ref={detailsRef} className="fg-dropdown" onToggle={showInWindow}>
      <summary
        className="fg-ac-btn fg-btn-xs"
        data-color={action.color}
        aria-label={action.a11y_label ?? action.label}
      >
        <FilagoIcon name={action.icon || 'heroicon-m-ellipsis-vertical'} size={15} />
        {action.label && <span>{action.label}</span>}
        {action.badge && <Badge color={action.badge_color}>{action.badge}</Badge>}
      </summary>
      <div ref={panelRef} className="fg-dropdown-panel fg-dropdown-end fg-fo-section">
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
