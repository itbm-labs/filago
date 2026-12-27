import React from 'react';
import { isSafeLink, type Notification } from '@filago/core';
import { isPlainLeftClick } from '../components/primitives.js';

/** The links and buttons of a toast or a notification card. */
export function NotificationActions({
  actions,
  onNavigate,
  onClose,
}: {
  actions: NonNullable<Notification['actions']>;
  onNavigate?: (url: string) => void;
  onClose: () => void;
}) {
  return actions.map(({ name, label, color, url, external, close }) =>
    isSafeLink(url) ? (
      <a
        key={name}
        href={url}
        className="fg-ac-btn fg-btn-xs"
        data-color={color}
        onClick={(event) => {
          const isPage = !external && !/^[a-z]+:/i.test(url);
          if (onNavigate && isPage && isPlainLeftClick(event)) {
            event.preventDefault();
            onNavigate(url);
          }
          if (close) onClose();
        }}
      >
        {label}
      </a>
    ) : (
      <button
        key={name}
        type="button"
        className="fg-ac-btn fg-btn-xs"
        data-color={color}
        onClick={() => {
          if (close) onClose();
        }}
      >
        {label}
      </button>
    ),
  );
}
