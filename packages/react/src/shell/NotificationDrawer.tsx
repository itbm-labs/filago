import React, { useRef } from 'react';
import type { Notification } from '@filago/core';
import { FilagoIcon } from '../components/Icon.js';
import { Badge, notificationIcon } from '../components/primitives.js';
import { NotificationActions } from './NotificationActions.js';
import { useTranslate } from '../i18n.js';
import { useEscapeKey, useFocusTrap } from '../utils/a11y.js';
import { semanticColorText } from '../utils/helpers.js';

export interface NotificationDrawerProps {
  open: boolean;
  notifications: Notification[];
  /** The default is the number of unread notifications in the list. */
  unreadCount?: number;
  onClose: () => void;
  onMarkRead?: (id: string) => void;
  onMarkAllRead?: () => void;
  onClear?: () => void;
  onNavigate?: (url: string) => void;
}

export function NotificationDrawer({
  open,
  notifications,
  unreadCount = notifications.filter((item) => !item.read_at).length,
  onClose,
  onMarkRead,
  onMarkAllRead,
  onClear,
  onNavigate,
}: NotificationDrawerProps) {
  const t = useTranslate();
  const drawerRef = useRef<HTMLDivElement | null>(null);
  useFocusTrap(drawerRef, open);
  useEscapeKey(open, onClose);

  if (!open) return null;

  return (
    <div
      className="fg-ac-modal-backdrop"
      data-slide-over="true"
      role="dialog"
      aria-modal="true"
      aria-label={t('notifications', 'Notifications')}
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div ref={drawerRef} className="fg-ac-modal fg-notification-drawer">
        <div className="fg-drawer-header">
          <div className="fg-notification-title">
            <FilagoIcon name="heroicon-o-bell" size={18} />
            <h2 className="fg-modal-heading">{t('notifications', 'Notifications')}</h2>
            {unreadCount > 0 && <Badge>{unreadCount}</Badge>}
          </div>
          <button
            type="button"
            className="fg-ac-btn fg-icon-btn"
            aria-label={t('close', 'Close')}
            onClick={onClose}
          >
            <FilagoIcon name="heroicon-o-x-mark" size={16} />
          </button>
        </div>
        {notifications.length > 0 && (
          <div className="fg-drawer-actions">
            {onMarkAllRead && unreadCount > 0 && (
              <button type="button" className="fg-ac-btn" onClick={onMarkAllRead}>
                <FilagoIcon name="heroicon-o-check" size={14} />
                <span>{t('mark_all_read', 'Mark all as read')}</span>
              </button>
            )}
            {onClear && (
              <button type="button" className="fg-ac-btn" onClick={onClear}>
                {t('clear_all', 'Clear all')}
              </button>
            )}
          </div>
        )}

        {notifications.length === 0 ? (
          <div className="fg-empty-state">
            <FilagoIcon name="heroicon-o-bell" size={28} />
            <p className="fg-muted">{t('no_notifications', 'No notifications yet.')}</p>
          </div>
        ) : (
          <ul className="fg-notification-list">
            {notifications.map((n) => {
              const unread = !n.read_at;
              return (
                <li
                  key={n.id}
                  className="fg-fo-section fg-notification-card"
                  data-status={n.status}
                  data-unread={String(unread)}
                >
                  <span className="fg-toast-icon" style={{ color: semanticColorText(n.status) }}>
                    <FilagoIcon name={notificationIcon(n)} size={18} />
                  </span>
                  <div className="fg-toast-body">
                    <div className="fg-notification-header">
                      <div className="fg-notification-title">
                        {unread && (
                          <span className="fg-unread-dot" role="img" aria-label={t('unread', 'Unread')} />
                        )}
                        <span>{n.title}</span>
                      </div>
                      {onMarkRead && unread && (
                        <button
                          type="button"
                          className="fg-ac-btn fg-btn-xs"
                          onClick={() => onMarkRead(n.id)}
                        >
                          {t('mark_read', 'Mark as read')}
                        </button>
                      )}
                    </div>
                    {n.body && <p className="fg-toast-copy">{n.body}</p>}
                    {n.actions && n.actions.length > 0 && (
                      <div className="fg-toast-actions">
                        <NotificationActions
                          actions={n.actions}
                          onNavigate={onNavigate}
                          onClose={onClose}
                        />
                      </div>
                    )}
                  </div>
                </li>
              );
            })}
          </ul>
        )}
      </div>
    </div>
  );
}
