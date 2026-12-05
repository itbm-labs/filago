import type {
  JobProgressEvent,
  NotificationReceivedEvent,
  ResourceChangedEvent,
  ReverbConfig,
} from './wire.js';

export interface EchoChannelLike {
  listen(event: string, callback: (payload: unknown) => void): EchoChannelLike;
  stopListening?(event: string): EchoChannelLike;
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
