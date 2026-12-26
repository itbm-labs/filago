import { useEffect } from 'react';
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
  if (mods.has('shift') !== event.shiftKey || mods.has('alt') !== event.altKey) return false;

  const typesCharacter = key.length === 1 && !event.ctrlKey && !event.metaKey && !event.altKey;
  return !(typesCharacter && isTextEntryTarget(event.target));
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
