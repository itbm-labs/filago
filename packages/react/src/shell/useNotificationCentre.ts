import { useCallback, useEffect, useState } from 'react';
import {
  csrfHeaders,
  sendJson,
  type FilagoEndpoints,
  type Notification,
  type SharedProps,
} from '@filago/core';
import { usePolling } from '../utils/hooks.js';

/** The number of notifications that the server returns in one list. */
const LIST_SIZE = 25;

/** Keeps the first notification for each id. */
export function uniqueNotifications(notifications: Notification[]): Notification[] {
  const seen = new Set<string>();
  return notifications.filter(({ id }) => !seen.has(id) && seen.add(id));
}

const countUnread = (list: Notification[]) => list.filter((item) => !item.read_at).length;

/** The saved notifications of the user, with their unread count, for the notification drawer. */
export function useNotificationCentre({ panel }: SharedProps, endpoints: FilagoEndpoints) {
  const enabled = Boolean(panel.database_notifications);
  const [items, setItems] = useState<Notification[]>([]);
  const [unreadCount, setUnreadCount] = useState(panel.unread_notifications_count ?? 0);
  // Each visit sends the current count.
  useEffect(() => setUnreadCount(panel.unread_notifications_count ?? 0), [panel]);

  const refresh = useCallback(
    async (signal?: AbortSignal) => {
      try {
        const res = await fetch(endpoints.notifications, {
          headers: { Accept: 'application/json' },
          credentials: 'same-origin',
          signal,
        });
        const list: unknown = res.ok ? await res.json() : null;
        if (!Array.isArray(list) || signal?.aborted) return;
        const loaded = list as Notification[];
        setItems(loaded);
        // A full list can leave out unread notifications, so it can only raise the count.
        setUnreadCount((count) =>
          loaded.length < LIST_SIZE ? countUnread(loaded) : Math.max(count, countUnread(loaded)),
        );
      } catch {
        // The next poll or visit tries again.
      }
    },
    [endpoints.notifications],
  );

  useEffect(() => {
    if (!enabled) return;
    const controller = new AbortController();
    void refresh(controller.signal);
    return () => controller.abort();
  }, [enabled, refresh]);
  usePolling(panel.notifications_poll_interval, enabled ? () => void refresh() : undefined);

  /** Updates the list at once. If the request fails, the next refresh shows the saved state. */
  const send = (url: string, method: string, payload?: unknown) => {
    sendJson(globalThis.fetch, url, method, payload, { headers: csrfHeaders() }).catch(() => {});
  };
  const markRead = (id: string) => {
    const now = new Date().toISOString();
    setItems((prev) => prev.map((item) => (item.id === id ? { ...item, read_at: now } : item)));
    setUnreadCount((count) => Math.max(0, count - 1));
    send(endpoints.notificationsRead, 'POST', { id });
  };
  const markAllRead = () => {
    const now = new Date().toISOString();
    setItems((prev) => prev.map((item) => ({ ...item, read_at: item.read_at ?? now })));
    setUnreadCount(0);
    send(endpoints.notificationsRead, 'POST', {});
  };
  const clear = () => {
    setItems([]);
    setUnreadCount(0);
    send(endpoints.notifications, 'DELETE');
  };
  const receive = useCallback((notification: Notification) => {
    setItems((prev) => uniqueNotifications([notification, ...prev]));
    if (!notification.read_at) setUnreadCount((count) => count + 1);
  }, []);

  return { enabled, items, unreadCount, refresh, receive, markRead, markAllRead, clear };
}
