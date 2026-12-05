import React from 'react';
import type { Notification } from '@filago/core';

export interface NotificationDrawerProps {
  open: boolean;
  notifications: Notification[];
  onClose: () => void;
  onMarkAllRead?: () => void;
}

export function NotificationDrawer({
  open,
  notifications,
  onClose,
  onMarkAllRead,
}: NotificationDrawerProps) {
  if (!open) return null;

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
      <div className="fg-ac-modal" style={{ maxWidth: '26rem', height: '100vh', maxHeight: '100vh', borderRadius: 0 }}>
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '1rem' }}>
          <h2 style={{ margin: 0, fontSize: '1.125rem' }}>Notifications</h2>
          <div style={{ display: 'flex', gap: '0.5rem' }}>
            {onMarkAllRead && (
              <button type="button" className="fg-ac-btn" onClick={onMarkAllRead}>
                Mark all read
              </button>
            )}
            <button type="button" className="fg-ac-btn" aria-label="Close notifications" onClick={onClose}>
              ×
            </button>
          </div>
        </div>

        {notifications.length === 0 ? (
          <p style={{ opacity: 0.7, fontSize: '0.875rem' }}>No notifications.</p>
        ) : (
          <ul style={{ listStyle: 'none', padding: 0, margin: 0, display: 'flex', flexDirection: 'column', gap: '0.75rem' }}>
            {notifications.map((n) => (
              <li
                key={n.id}
                className="fg-fo-section"
                data-status={n.status}
                aria-live="polite"
              >
                <div style={{ fontWeight: 600 }}>{n.title}</div>
                {n.body && <p style={{ margin: '0.25rem 0 0', fontSize: '0.875rem', opacity: 0.85 }}>{n.body}</p>}
                {n.actions && n.actions.length > 0 && (
                  <div style={{ display: 'flex', gap: '0.5rem', marginTop: '0.5rem' }}>
                    {n.actions.map((act) => (
                      <a key={act.name} href={act.url ?? '#'} className="fg-ac-btn" data-color={act.color}>
                        {act.label}
                      </a>
                    ))}
                  </div>
                )}
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}
