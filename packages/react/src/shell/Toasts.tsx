import React, { useEffect, useRef, useState } from 'react';
import type { Notification } from '@filago/core';
import { FilagoIcon } from '../components/Icon.js';
import { notificationIcon } from '../components/primitives.js';
import { useTranslate } from '../i18n.js';
import { semanticColorText } from '../utils/helpers.js';
import { useLatest } from '../utils/hooks.js';
import { NotificationActions } from './NotificationActions.js';
import { useShellNavigation } from './navigation.js';

const DEFAULT_DURATION_MS = 5000;

/** Shows each notification until its time ends or the user closes it. */
export function Toasts({ notifications }: { notifications: Notification[] }) {
  const t = useTranslate();
  const [dismissed, setDismissed] = useState<string[]>([]);
  return (
    <div
      className="fg-toast-viewport"
      role="region"
      aria-live="polite"
      aria-label={t('notifications', 'Notifications')}
    >
      {notifications
        .filter(({ id }) => !dismissed.includes(id))
        .map((toast) => (
          <Toast
            key={toast.id}
            toast={toast}
            onDismiss={() => setDismissed((prev) => [...prev, toast.id])}
          />
        ))}
    </div>
  );
}

function Toast({ toast, onDismiss }: { toast: Notification; onDismiss: () => void }) {
  const t = useTranslate();
  const { visit } = useShellNavigation();
  const [paused, setPaused] = useState(false);
  const remainingRef = useRef(toast.duration_ms || DEFAULT_DURATION_MS);
  const onDismissRef = useLatest(onDismiss);
  const isTimed = !toast.persistent && !paused;

  // The time stops while the pointer or the focus is on the toast.
  useEffect(() => {
    if (!isTimed) return;
    const startedAt = Date.now();
    const timer = setTimeout(() => onDismissRef.current(), remainingRef.current);
    return () => {
      clearTimeout(timer);
      remainingRef.current = Math.max(0, remainingRef.current - (Date.now() - startedAt));
    };
  }, [isTimed, onDismissRef]);

  return (
    <div
      className="fg-toast fg-fo-section"
      data-status={toast.status}
      role={toast.status === 'danger' ? 'alert' : undefined}
      onMouseEnter={() => setPaused(true)}
      onMouseLeave={() => setPaused(false)}
      onFocus={() => setPaused(true)}
      onBlur={() => setPaused(false)}
    >
      <span className="fg-toast-icon" style={{ color: semanticColorText(toast.status) }}>
        <FilagoIcon name={notificationIcon(toast)} size={18} />
      </span>
      <div className="fg-toast-body">
        <div className="fg-toast-title">{toast.title}</div>
        {toast.body && <p className="fg-toast-copy">{toast.body}</p>}
        {toast.actions && toast.actions.length > 0 && (
          <div className="fg-toast-actions">
            <NotificationActions actions={toast.actions} onNavigate={visit} onClose={onDismiss} />
          </div>
        )}
      </div>
      <button
        type="button"
        className="fg-ac-btn fg-icon-btn fg-btn-xs"
        aria-label={t('dismiss', 'Dismiss')}
        onClick={onDismiss}
      >
        <FilagoIcon name="heroicon-o-x-mark" size={14} />
      </button>
    </div>
  );
}
