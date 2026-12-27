import { useEffect, type RefObject } from 'react';
import { useLatest } from './hooks.js';

const FOCUSABLE_SELECTOR = [
  'a[href]',
  'area[href]',
  'button:not([disabled])',
  'input:not([disabled]):not([type="hidden"])',
  'select:not([disabled])',
  'textarea:not([disabled])',
  'summary',
  '[tabindex]:not([tabindex="-1"])',
  '[contenteditable="true"]',
].join(', ');

function getFocusableElements(container: HTMLElement): HTMLElement[] {
  return [...container.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR)].filter((element) => {
    if (element.getAttribute('aria-hidden') === 'true') return false;
    // This also finds the content of a closed <details> element, which has no other sign.
    if (typeof element.checkVisibility === 'function') {
      return element.checkVisibility({ visibilityProperty: true });
    }
    const { display, visibility } = window.getComputedStyle(element);
    return display !== 'none' && visibility !== 'hidden';
  });
}

/**
 * Invokes onEscape before other Escape handlers while active. Use it for the
 * topmost overlay, because it stops the event from reaching the layers below.
 */
export function useEscapeKey(active: boolean, onEscape: () => void): void {
  const onEscapeRef = useLatest(onEscape);
  useEffect(() => {
    if (!active) return;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key !== 'Escape') return;
      event.preventDefault();
      event.stopPropagation();
      onEscapeRef.current();
    };
    window.addEventListener('keydown', onKeyDown, true);
    return () => window.removeEventListener('keydown', onKeyDown, true);
  }, [active, onEscapeRef]);
}

/**
 * Invokes onClose when the user clicks or touches outside ref.current.
 */
export function useOutsideClick<T extends HTMLElement>(
  ref: RefObject<T | null>,
  onClose: () => void,
  active = true,
): void {
  const onCloseRef = useLatest(onClose);
  useEffect(() => {
    if (!active) return;
    const handlePointerDown = (event: MouseEvent | TouchEvent) => {
      if (ref.current && !ref.current.contains(event.target as Node)) onCloseRef.current();
    };
    document.addEventListener('mousedown', handlePointerDown);
    document.addEventListener('touchstart', handlePointerDown, { passive: true });
    return () => {
      document.removeEventListener('mousedown', handlePointerDown);
      document.removeEventListener('touchstart', handlePointerDown);
    };
  }, [ref, onCloseRef, active]);
}

/**
 * Closes a native <details> dropdown when clicking outside it or pressing Escape.
 */
export function useDetailsOutsideClose(
  ref: RefObject<HTMLDetailsElement | null>,
): void {
  useEffect(() => {
    const handlePointerDown = (event: MouseEvent | TouchEvent) => {
      const el = ref.current;
      if (!el || !el.open) return;
      const target = event.target as Node | null;
      if (target && !el.contains(target)) {
        el.open = false;
      }
    };
    const handleKeyDown = (event: KeyboardEvent) => {
      const el = ref.current;
      if (!el || !el.open) return;
      if (event.key === 'Escape') {
        event.preventDefault();
        event.stopPropagation();
        el.open = false;
        const summary = el.querySelector<HTMLElement>('summary');
        summary?.focus();
      }
    };
    document.addEventListener('mousedown', handlePointerDown);
    document.addEventListener('touchstart', handlePointerDown, { passive: true });
    document.addEventListener('keydown', handleKeyDown);
    return () => {
      document.removeEventListener('mousedown', handlePointerDown);
      document.removeEventListener('touchstart', handlePointerDown);
      document.removeEventListener('keydown', handleKeyDown);
    };
  }, [ref]);
}

/**
 * Moves the focus into ref.current while active, keeps Tab inside it, and gives the focus
 * back on close. Set isTopmost to false for a dialog that has another dialog on top of it.
 */
export function useFocusTrap<T extends HTMLElement>(
  ref: RefObject<T | null>,
  active = true,
  isTopmost = true,
): void {
  useEffect(() => {
    const container = ref.current;
    if (!active || !container) return;
    const previous = document.activeElement;
    if (!container.contains(previous)) {
      const [first] = getFocusableElements(container);
      if (!first) container.tabIndex = -1;
      (first ?? container).focus();
    }
    return () => {
      if (previous instanceof HTMLElement && document.contains(previous)) previous.focus();
    };
  }, [ref, active]);

  useEffect(() => {
    if (!active || !isTopmost) return;
    const onKeyDown = (event: KeyboardEvent) => {
      const container = ref.current;
      if (event.key !== 'Tab' || !container) return;
      const focusable = getFocusableElements(container);
      const first = focusable[0] ?? container;
      const last = focusable[focusable.length - 1] ?? container;
      const current = document.activeElement;
      const isOutside = !current || !container.contains(current);
      if (isOutside || current === (event.shiftKey ? first : last)) {
        event.preventDefault();
        (event.shiftKey ? last : first).focus();
      }
    };
    document.addEventListener('keydown', onKeyDown);
    return () => document.removeEventListener('keydown', onKeyDown);
  }, [ref, active, isTopmost]);
}

/** A ref for a popover: shows all of it when it opens in a container that scrolls. */
export function scrollIntoView(element: HTMLElement | null): void {
  element?.scrollIntoView?.({ block: 'nearest' });
}
