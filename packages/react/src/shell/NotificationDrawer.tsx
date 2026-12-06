import React from 'react';
import type { Notification } from '@filago/core';
import { FilagoIcon } from '../components/Icon.js';
import { semanticColorText } from '../utils/helpers.js';

export interface NotificationDrawerProps {
  open: boolean;
  notifications: Notification[];
  onClose: () => void;
  onMarkRead?: (id: string) => void;
  onMarkAllRead?: () => void;
  onNavigate?: (url: string) => void;
}

function defaultNotificationIcon(status: Notification['status']): string {
  switch (status) {
    case 'success':
      return 'heroicon-o-check-circle';
    case 'warning':
      return 'heroicon-o-exclamation-triangle';
    case 'danger':
      return 'heroicon-o-x-circle';
    default:
      return 'heroicon-o-information-circle';
  }
}

export function NotificationDrawer({
  open,
  notifications,
  onClose,
  onMarkRead,
  onMarkAllRead,
  onNavigate,
}: NotificationDrawerProps) {
  if (!open) return null;

  const unreadCount = notifications.filter((n) => !n.read_at).length;

  return (
    <div
      className="fg-ac-modal-backdrop"
      data-slide-over="true"
      role="dialog"
      aria-modal="true"
      aria-label="Notifications"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div className="fg-ac-modal fg-notification-drawer">
        <div className="fg-drawer-header">
          <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem' }}>
            <FilagoIcon name="heroicon-o-bell" size={18} />
            <h2 style={{ margin: 0, fontSize: '1.125rem' }}>Notifications</h2>
            {unreadCount > 0 && (
              <span className="fg-ta-badge" data-color="primary">
                {unreadCount}
              </span>
            )}
          </div>
          <div style={{ display: 'flex', gap: '0.5rem', alignItems: 'center' }}>
            {onMarkAllRead && (
              <button type="button" className="fg-ac-btn" onClick={onMarkAllRead}>
                <FilagoIcon name="heroicon-o-check" size={14} />
                <span>Mark all read</span>
              </button>
            )}
            <button
              type="button"
              className="fg-ac-btn fg-icon-btn"
              aria-label="Close notifications"
              onClick={onClose}
            >
              <FilagoIcon name="heroicon-o-x-mark" size={16} />
            </button>
          </div>
        </div>

        {notifications.length === 0 ? (
          <div className="fg-empty-state" style={{ padding: '2rem 1rem' }}>
            <FilagoIcon name="heroicon-o-bell" size={28} />
            <p style={{ margin: '0.5rem 0 0', opacity: 0.75, fontSize: '0.875rem' }}>
              No notifications yet.
            </p>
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
                  aria-live="polite"
                >
                  <div className="fg-notification-row">
                    <span
                      style={{
                        color: semanticColorText(n.status),
                        display: 'inline-flex',
                        marginTop: '0.1rem',
                      }}
                    >
                      <FilagoIcon name={n.icon || defaultNotificationIcon(n.status)} size={18} />
                    </span>
                    <div style={{ flex: 1, minWidth: 0 }}>
                      <div
                        style={{
                          display: 'flex',
                          alignItems: 'center',
                          justifyContent: 'space-between',
                          gap: '0.5rem',
                        }}
                      >
                        <div style={{ fontWeight: 600, display: 'flex', alignItems: 'center', gap: '0.4rem' }}>
                          {unread && <span className="fg-unread-dot" aria-label="Unread" />}
                          <span>{n.title}</span>
                        </div>
                        {onMarkRead && unread && (
                          <button
                            type="button"
                            className="fg-ac-btn fg-btn-xs"
                            onClick={() => onMarkRead(n.id)}
                          >
                            Mark read
                          </button>
                        )}
                      </div>
                      {n.body && (
                        <p style={{ margin: '0.25rem 0 0', fontSize: '0.875rem', opacity: 0.85 }}>
                          {n.body}
                        </p>
                      )}
                      {n.actions && n.actions.length > 0 && (
                        <div style={{ display: 'flex', gap: '0.5rem', marginTop: '0.5rem', flexWrap: 'wrap' }}>
                          {n.actions.map((act) => (
                            <a
                              key={act.name}
                              href={act.url ?? '#'}
                              className="fg-ac-btn fg-btn-xs"
                              data-color={act.color}
                              onClick={(e) => {
                                if (act.url && onNavigate && !/^https?:\/\//i.test(act.url)) {
                                  e.preventDefault();
                                  onNavigate(act.url);
                                }
                                if (act.close) onClose();
                              }}
                            >
                              {act.label}
                            </a>
                          ))}
                        </div>
                      )}
                    </div>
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
