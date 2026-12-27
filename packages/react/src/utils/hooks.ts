import { useCallback, useEffect, useRef, useState, type RefObject } from 'react';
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

/** State that the browser keeps in localStorage. The first render always uses initial. */
export function useStoredState<T>(key: string, initial: T): [T, (value: T) => void] {
  const [value, setValue] = useState(initial);
  // The server cannot read the storage, so the stored value applies after the first render.
  useEffect(() => {
    try {
      const stored = window.localStorage.getItem(key);
      if (stored !== null) setValue(JSON.parse(stored) as T);
    } catch {
      // Storage is not available, for example in private mode.
    }
  }, [key]);
  const store = useCallback(
    (next: T) => {
      setValue(next);
      try {
        window.localStorage.setItem(key, JSON.stringify(next));
      } catch {
        // The choice then applies only to this page.
      }
    },
    [key],
  );
  return [value, store];
}
