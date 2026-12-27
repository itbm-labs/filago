import { useEffect, useState } from 'react';
import type { ActionDescriptor } from '@filago/core';

const MODIFIER_ALIASES: Record<string, 'mod' | 'ctrl' | 'meta' | 'shift' | 'alt'> = {
  mod: 'mod',
  cmd: 'mod',
  command: 'mod',
  ctrl: 'ctrl',
  control: 'ctrl',
  meta: 'meta',
  shift: 'shift',
  alt: 'alt',
  option: 'alt',
};

const KEY_ALIASES: Record<string, string> = { esc: 'escape', space: ' ' };

function isTextEntryTarget(target: EventTarget | null | undefined): boolean {
  const el = target as HTMLElement | null | undefined;
  return Boolean(el && (/^(INPUT|TEXTAREA|SELECT)$/.test(el.tagName) || el.isContentEditable));
}

/**
 * Matches a browser KeyboardEvent against a Filament-style key binding string such as
 * "mod+s", "ctrl+enter", "shift+n", or "/". "mod", "cmd", and "command" accept Cmd or Ctrl.
 * A character without Ctrl, Cmd, or Alt does not match while the user types in a field.
 */
export function matchesKeyBinding(event: KeyboardEvent, binding: string): boolean {
  const mods = new Set<string>();
  let key = '';
  for (const part of binding.toLowerCase().split('+')) {
    const name = part.trim();
    if (!name) continue;
    if (MODIFIER_ALIASES[name]) mods.add(MODIFIER_ALIASES[name]);
    else key = KEY_ALIASES[name] ?? name;
  }
  if (!key || event.key.toLowerCase() !== key) return false;

  if (mods.has('mod')) {
    if (!event.metaKey && !event.ctrlKey) return false;
  } else if (mods.has('ctrl') !== event.ctrlKey || mods.has('meta') !== event.metaKey) {
    return false;
  }
  if (mods.has('alt') !== event.altKey) return false;
  // Shift can be a part of the character itself. For example, many keyboards need it for "?".
  const isSymbol = key.length === 1 && !/[a-z0-9 ]/.test(key);
  if (mods.has('shift') !== event.shiftKey && !(isSymbol && event.shiftKey)) return false;

  const typesCharacter = key.length === 1 && !event.ctrlKey && !event.metaKey && !event.altKey;
  return !(typesCharacter && isTextEntryTarget(event.target));
}

const APPLE_SYMBOLS: Record<string, string> = {
  mod: '⌘',
  meta: '⌘',
  ctrl: '⌃',
  shift: '⇧',
  alt: '⌥',
};

/** Returns a key binding as the keyboard of the user shows it, such as "⌘K" or "Ctrl+K". */
export function useBindingLabel(binding: string): string {
  const [isApple, setIsApple] = useState(false);
  useEffect(() => setIsApple(/Mac|iPhone|iPad/.test(navigator.userAgent)), []);
  const parts = binding.split('+').map((part) => {
    const name = part.trim().toLowerCase();
    const modifier = MODIFIER_ALIASES[name];
    if (isApple) return modifier ? APPLE_SYMBOLS[modifier] : name.toUpperCase();
    return modifier === 'mod' ? 'Ctrl' : name.charAt(0).toUpperCase() + name.slice(1);
  });
  return parts.join(isApple ? '' : '+');
}

export interface KeyBindingAction {
  action: ActionDescriptor;
  onTrigger: () => void;
}

/**
 * Binds ActionDescriptor.key_bindings globally in the browser (SSR-safe).
 */
export function useActionKeyBindings(bindings?: KeyBindingAction[], enabled = true): void {
  useEffect(() => {
    if (!enabled || !bindings || bindings.length === 0 || typeof window === 'undefined') return;
    const onKeyDown = (event: KeyboardEvent) => {
      const match = bindings.find(
        ({ action }) =>
          !action.disabled && action.key_bindings?.some((kb) => matchesKeyBinding(event, kb)),
      );
      if (!match) return;
      event.preventDefault();
      match.onTrigger();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [bindings, enabled]);
}
