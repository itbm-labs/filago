import { useEffect, useState, type RefObject } from 'react';

/**
 * The value that the user edits in the element at ref. A new value from the server replaces
 * it, unless the focus is in the element: the server then answers an earlier input, and the
 * user would lose what they typed in the meantime.
 */
export function useDraft<T>(value: T, ref: RefObject<HTMLElement | null>): [T, (next: T) => void] {
  const [draft, setDraft] = useState(value);
  useEffect(() => {
    if (!ref.current?.contains(document.activeElement)) setDraft(value);
  }, [value, ref]);
  return [draft, setDraft];
}
