import React, { createContext, useContext, useRef } from 'react';
import type { NavItem, UserMenuItem } from '@filago/core';
import { FilagoIcon } from '../components/Icon.js';
import { Badge, SpaLink } from '../components/primitives.js';
import { useDetailsOutsideClose } from '../utils/a11y.js';

export interface ShellNavigation {
  /** Opens a page, after the user confirms that unsaved changes can be lost. */
  visit: (url: string) => void;
  prefetch: (url: string) => void;
  /** Sends the POST request of a menu item, for example to sign out. */
  post: (item: UserMenuItem) => void;
}

const ShellNavigationContext = createContext<ShellNavigation>({
  visit: () => {},
  prefetch: () => {},
  post: () => {},
});

export const ShellNavigationProvider = ShellNavigationContext.Provider;

export function useShellNavigation(): ShellNavigation {
  return useContext(ShellNavigationContext);
}

/** A link to a page of the panel. */
export function ShellLink({
  onVisit,
  ...props
}: React.AnchorHTMLAttributes<HTMLAnchorElement> & { href: string; onVisit?: () => void }) {
  const { visit, prefetch } = useShellNavigation();
  return (
    <SpaLink
      {...props}
      onVisit={(url) => {
        onVisit?.();
        visit(url);
      }}
      onMouseEnter={() => prefetch(props.href)}
    />
  );
}

export function NavLink({ item, compact = false }: { item: NavItem; compact?: boolean }) {
  const isExternal = Boolean(item.external || item.open_in_new_tab);
  const props = {
    href: item.url,
    className: 'fg-nav-link',
    'data-active': String(item.active),
    'aria-current': item.active ? ('page' as const) : undefined,
    title: compact ? item.label : undefined,
    'aria-label': compact ? item.label : undefined,
  };
  const content = (
    <>
      <span className="fg-nav-link-content">
        {item.icon && <FilagoIcon name={item.icon} size={18} />}
        {!compact && <span>{item.label}</span>}
        {!compact && isExternal && (
          <FilagoIcon name="heroicon-o-arrow-top-right-on-square" size={13} />
        )}
      </span>
      {!compact && item.badge && <Badge color={item.badge.color}>{item.badge.label}</Badge>}
    </>
  );
  if (!isExternal) return <ShellLink {...props}>{content}</ShellLink>;
  return (
    <a
      {...props}
      target={item.open_in_new_tab ? '_blank' : undefined}
      rel={item.open_in_new_tab ? 'noopener noreferrer' : undefined}
    >
      {content}
    </a>
  );
}

/** A menu that closes after a click outside it, after Escape, and after close(). */
export function DropdownMenu({
  className,
  label,
  trigger,
  triggerClassName,
  children,
}: {
  className: string;
  label: string;
  trigger: React.ReactNode;
  triggerClassName: string;
  children: (close: () => void) => React.ReactNode;
}) {
  const ref = useRef<HTMLDetailsElement | null>(null);
  useDetailsOutsideClose(ref);
  const close = () => {
    if (ref.current) ref.current.open = false;
  };
  return (
    <details ref={ref} className={`fg-dropdown ${className}`}>
      <summary className={triggerClassName} aria-label={label}>
        {trigger}
      </summary>
      {children(close)}
    </details>
  );
}

export function MenuItems({ items, close }: { items: UserMenuItem[]; close: () => void }) {
  const { post } = useShellNavigation();
  return items.map((item) => {
    const key = `${item.label}-${item.url}`;
    const content = (
      <>
        {item.icon && <FilagoIcon name={item.icon} size={15} />}
        <span>{item.label}</span>
      </>
    );
    return item.method === 'post' ? (
      <button
        key={key}
        type="button"
        className="fg-dropdown-item"
        data-color={item.color}
        onClick={() => {
          close();
          post(item);
        }}
      >
        {content}
      </button>
    ) : (
      <ShellLink
        key={key}
        href={item.url}
        className="fg-dropdown-item"
        data-color={item.color}
        onVisit={close}
      >
        {content}
      </ShellLink>
    );
  });
}

/** Adds the built-in menu items that have a URL and are not in the configured menu. */
export function withDefaultItems(
  configured: UserMenuItem[] | undefined,
  defaults: Array<Omit<UserMenuItem, 'url'> & { url?: string }>,
): UserMenuItem[] {
  const items = [...(configured ?? [])];
  for (const { url, ...item } of defaults) {
    if (url && !items.some((existing) => existing.url === url)) items.push({ ...item, url });
  }
  return items;
}
