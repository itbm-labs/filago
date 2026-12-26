import React from 'react';
import type { Notification } from '@filago/core';
import { isPlainLeftClick } from '../components/primitives.js';

/** Action links of a toast or a notification card. */
export function NotificationActions({
  actions,
  onNavigate,
  onClose,
}: {
  actions: NonNullable<Notification['actions']>;
  onNavigate?: (url: string) => void;
  onClose: () => void;
}) {
  return actions.map((action) => (
    <a
      key={action.name}
      href={action.url ?? '#'}
      className="fg-ac-btn fg-btn-xs"
      data-color={action.color}
      onClick={(event) => {
        const isExternal = /^https?:\/\//i.test(action.url ?? '');
        if (!action.url) {
          event.preventDefault();
        } else if (onNavigate && !isExternal && isPlainLeftClick(event)) {
          event.preventDefault();
          onNavigate(action.url);
        }
        if (action.close) onClose();
      }}
    >
      {action.label}
    </a>
  ));
}
