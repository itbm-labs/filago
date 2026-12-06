import type {
  JobProgressEvent,
  NotificationReceivedEvent,
  ResourceChangedEvent,
  ReverbConfig,
} from './wire.js';

export interface EchoChannelLike {
  listen(event: string, callback: (payload: unknown) => void): EchoChannelLike;
  stopListening?(event: string, callback?: (payload: unknown) => void): EchoChannelLike;
}

export interface EchoLike {
  private(channel: string): EchoChannelLike;
  leave?(channel: string): void;
}

export interface FilagoReverbHandlers {
  onResourceChanged?: (evt: ResourceChangedEvent) => void;
  onJobProgress?: (evt: JobProgressEvent) => void;
  onNotificationReceived?: (evt: NotificationReceivedEvent) => void;
}

/**
 * Subscribes to Filago's authorized private panel/tenant and user Reverb channels.
 * Returns a cleanup function suitable for React useEffect teardown.
 */
export function subscribeFilagoReverb(
  echo: EchoLike | null | undefined,
  reverb: ReverbConfig,
  handlers: FilagoReverbHandlers,
): () => void {
  if (!echo) return () => {};

  const channels: string[] = [];

  if (reverb.panel_channel && handlers.onResourceChanged) {
    channels.push(reverb.panel_channel);
    echo
      .private(reverb.panel_channel)
      .listen('.filago.resource.changed', (payload) => {
        handlers.onResourceChanged?.(payload as ResourceChangedEvent);
      });
  }

  if (reverb.user_channel && (handlers.onJobProgress || handlers.onNotificationReceived)) {
    channels.push(reverb.user_channel);
    const ch = echo.private(reverb.user_channel);
    if (handlers.onJobProgress) {
      ch.listen('.filago.job.progress', (payload) => {
        handlers.onJobProgress?.(payload as JobProgressEvent);
      });
    }
    if (handlers.onNotificationReceived) {
      ch.listen('.filago.notification.received', (payload) => {
        handlers.onNotificationReceived?.(payload as NotificationReceivedEvent);
      });
    }
  }

  return () => {
    for (const name of channels) {
      echo.leave?.(name);
    }
  };
}

/**
 * Subscribes to arbitrary custom Reverb events (such as widget `live_events`)
 * on an authorized private channel. Automatically normalizes Laravel Echo
 * broadcast event names with a leading `.` and cleans up via `stopListening`
 * (or `echo.leave` if `stopListening` is unavailable).
 */
export function subscribeChannelEvents(
  echo: EchoLike | null | undefined,
  channel: string | null | undefined,
  events: readonly string[] | null | undefined,
  onEvent: (event: string, payload: unknown) => void,
): () => void {
  if (!echo || !channel || !events || events.length === 0) {
    return () => {};
  }

  const normalized: Array<{ raw: string; echoEvent: string }> = [];
  const seen = new Set<string>();
  for (const item of events) {
    const trimmed = item.trim();
    if (!trimmed) continue;
    const echoEvent = trimmed.startsWith('.') ? trimmed : `.${trimmed}`;
    if (seen.has(echoEvent)) continue;
    seen.add(echoEvent);
    normalized.push({ raw: trimmed, echoEvent });
  }

  if (normalized.length === 0) {
    return () => {};
  }

  const ch = echo.private(channel);
  const registrations: Array<{ echoEvent: string; listener: (payload: unknown) => void }> = [];

  for (const { raw, echoEvent } of normalized) {
    const listener = (payload: unknown) => {
      onEvent(raw, payload);
    };
    ch.listen(echoEvent, listener);
    registrations.push({ echoEvent, listener });
  }

  return () => {
    if (typeof ch.stopListening === 'function') {
      for (const { echoEvent, listener } of registrations) {
        ch.stopListening(echoEvent, listener);
      }
      return;
    }
    echo.leave?.(channel);
  };
}
