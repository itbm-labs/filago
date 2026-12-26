import { useEffect, useRef, type RefObject } from 'react';
import { parsePollIntervalMs } from './helpers.js';

/** Returns a ref that always holds the value of the last render. */
export function useLatest<T>(value: T): RefObject<T> {
  const ref = useRef(value);
  useEffect(() => {
    ref.current = value;
  });
  return ref;
}

/**
 * Calls onPoll at a wire poll interval such as "10s". A new onPoll function does not
 * restart the timer.
 */
export function usePolling(interval: string | undefined, onPoll: (() => void) | undefined): void {
  const onPollRef = useLatest(onPoll);
  const ms = onPoll ? parsePollIntervalMs(interval) : null;
  useEffect(() => {
    if (!ms) return;
    const timer = setInterval(() => onPollRef.current?.(), ms);
    return () => clearInterval(timer);
  }, [ms, onPollRef]);
}
