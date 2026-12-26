import React, { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react';
import {
  createFilagoEndpoints,
  csrfHeaders,
  formatHttpError,
  safeParseJson,
  sendJson,
  subscribeFilagoReverb,
  type NavGroup,
  type NavItem,
  type Notification,
  type SearchResult,
  type SharedProps,
  type UserMenuItem,
} from '@filago/core';
import { RenderHookSlot, useFilagoRouter } from '../registry.js';
import { FilagoIcon } from '../components/Icon.js';
import { Badge, isPlainLeftClick, notificationIcon } from '../components/primitives.js';
import { useDetailsOutsideClose } from '../utils/a11y.js';
import { usePolling } from '../utils/hooks.js';
import { matchesKeyBinding } from '../utils/keyBindings.js';
import {
  buildThemeVariables,
  semanticColorText,
  translateUI,
} from '../utils/helpers.js';
import { GlobalSearch } from './GlobalSearch.js';
import { NotificationActions } from './NotificationActions.js';
import { NotificationDrawer } from './NotificationDrawer.js';

interface UnsavedChangesContextValue {
  registerDirty: (id: string, dirty: boolean) => void;
}

const UnsavedChangesContext = createContext<UnsavedChangesContextValue | null>(null);

export function useRegisterUnsavedChanges(dirty: boolean): void {
  const ctx = useContext(UnsavedChangesContext);
  const idRef = useRef(`fg_dirty_${Math.random().toString(36).slice(2, 9)}`);
  useEffect(() => {
    if (!ctx) return;
    ctx.registerDirty(idRef.current, dirty);
    return () => ctx.registerDirty(idRef.current, false);
  }, [ctx, dirty]);
}

export interface PanelLayoutProps {
  filago: SharedProps;
  title?: string;
  headerActions?: React.ReactNode;
  hasUnsavedChanges?: boolean;
  onNavigate?: (url: string) => void;
  onSearch?: (query: string) => Promise<SearchResult[]>;
  notifications?: Notification[];
  children: React.ReactNode;
}

const MAX_CONTENT_WIDTH_MAP: Record<string, string> = {
  sm: '24rem',
  md: '28rem',
  lg: '32rem',
  xl: '36rem',
  '2xl': '42rem',
  '3xl': '48rem',
  '4xl': '56rem',
  '5xl': '64rem',
  '6xl': '72rem',
  '7xl': '80rem',
  full: '100%',
  'screen-2xl': '96rem',
};

function resolveMaxContentWidth(raw?: string): string | undefined {
  if (!raw) return undefined;
  const trimmed = raw.trim();
  if (!trimmed) return undefined;
  return MAX_CONTENT_WIDTH_MAP[trimmed.toLowerCase()] ?? trimmed;
}

/** Keeps the first notification for each id. */
function uniqueNotifications(notifications: Notification[]): Notification[] {
  const seen = new Set<string>();
  return notifications.filter((item) => {
    if (!item || seen.has(item.id)) return false;
    seen.add(item.id);
    return true;
  });
}

/** Adds the built-in menu items that have a URL and are not in the configured menu. */
function withDefaultItems(
  configured: UserMenuItem[] | undefined,
  defaults: Array<Omit<UserMenuItem, 'url'> & { url?: string }>,
): UserMenuItem[] {
  const items = [...(configured ?? [])];
  for (const { url, ...item } of defaults) {
    if (url && !items.some((existing) => existing.url === url)) items.push({ ...item, url });
  }
  return items;
}

function buildInitialGroupState(navigation: NavGroup[]): Record<string, boolean> {
  const map: Record<string, boolean> = {};
  (navigation ?? []).forEach((g, idx) => {
    const key = g.group ?? `group-${idx}`;
    if (g.collapsed) {
      map[key] = true;
    }
  });
  return map;
}

export function PanelLayout({
  filago,
  title,
  headerActions,
  hasUnsavedChanges = false,
  onNavigate,
  onSearch,
  notifications = [],
  children,
}: PanelLayoutProps) {
  const router = useFilagoRouter();
  const safeNavigation = filago.navigation ?? [];
  const translations = filago.panel.translations;

  const [sidebarCollapsed, setSidebarCollapsed] = useState(false);
  const [mobileNavOpen, setMobileNavOpen] = useState(false);
  const [collapsedGroups, setCollapsedGroups] = useState<Record<string, boolean>>(() =>
    buildInitialGroupState(safeNavigation),
  );
  const [searchOpen, setSearchOpen] = useState(false);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [loadedNotifications, setLoadedNotifications] = useState<Notification[]>([]);
  const [dbLoaded, setDbLoaded] = useState(false);
  // Notifications that arrive or are created while the page is open
  const [liveNotifications, setLiveNotifications] = useState<Notification[]>([]);
  const [locallyReadIds, setLocallyReadIds] = useState<string[]>([]);
  const [dismissedToasts, setDismissedToasts] = useState<string[]>([]);
  const [theme, setTheme] = useState<'light' | 'dark'>(
    filago.panel.dark_mode === 'dark' ? 'dark' : 'light',
  );
  const userToggledThemeRef = useRef(false);
  const dirtyMapRef = useRef<Map<string, boolean>>(new Map());
  const toastTimersRef = useRef<Map<string, ReturnType<typeof setTimeout>>>(new Map());
  const tenantMenuRef = useRef<HTMLDetailsElement | null>(null);
  const userMenuRef = useRef<HTMLDetailsElement | null>(null);

  useDetailsOutsideClose(tenantMenuRef);
  useDetailsOutsideClose(userMenuRef);

  const registerDirty = useCallback((id: string, dirty: boolean) => {
    if (dirty) dirtyMapRef.current.set(id, true);
    else dirtyMapRef.current.delete(id);
  }, []);

  const unsavedCtx = useMemo(() => ({ registerDirty }), [registerDirty]);

  const isAnyDirty = useCallback(() => {
    if (hasUnsavedChanges) return true;
    for (const v of dirtyMapRef.current.values()) {
      if (v) return true;
    }
    return false;
  }, [hasUnsavedChanges]);

  const endpoints = useMemo(
    () => createFilagoEndpoints(filago.panel, filago.auth),
    [filago.panel, filago.auth],
  );

  const themeStyle = useMemo(() => {
    const base = { ...buildThemeVariables(filago.panel.colors) } as Record<string, string>;
    if (filago.panel.font) {
      base['--fg-font-family'] = `${filago.panel.font}, ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif`;
    }
    const maxWidth = resolveMaxContentWidth(filago.panel.max_content_width);
    if (maxWidth) {
      base['--fg-max-content-width'] = maxWidth;
    }
    return base as React.CSSProperties;
  }, [filago.panel.colors, filago.panel.font, filago.panel.max_content_width]);

  const themeStorageKey = `fg_theme_${filago.panel.id}`;

  // Dark mode: honor localStorage override or system matchMedia when dark_mode === 'system'
  useEffect(() => {
    if (typeof window === 'undefined') return;
    let stored: string | null = null;
    try {
      stored = window.localStorage.getItem(themeStorageKey);
    } catch {
      stored = null;
    }
    if (stored === 'dark' || stored === 'light') {
      userToggledThemeRef.current = true;
      setTheme(stored);
      return;
    }
    if (filago.panel.dark_mode === 'dark' || filago.panel.dark_mode === 'light') {
      setTheme(filago.panel.dark_mode);
      return;
    }
    if (filago.panel.dark_mode === 'system' && typeof window.matchMedia === 'function') {
      const mql = window.matchMedia('(prefers-color-scheme: dark)');
      setTheme(mql.matches ? 'dark' : 'light');
      const onChange = (evt: MediaQueryListEvent) => {
        if (!userToggledThemeRef.current) {
          setTheme(evt.matches ? 'dark' : 'light');
        }
      };
      mql.addEventListener?.('change', onChange);
      return () => mql.removeEventListener?.('change', onChange);
    }
  }, [filago.panel.dark_mode, themeStorageKey]);

  // Synchronize Tailwind `.dark` class on document root so consumer Tailwind utilities react to theme switches
  useEffect(() => {
    if (typeof document === 'undefined') return;
    document.documentElement.classList.toggle('dark', theme === 'dark');
  }, [theme]);

  const toggleTheme = () => {
    userToggledThemeRef.current = true;
    setTheme((prev) => {
      const next = prev === 'dark' ? 'light' : 'dark';
      try {
        if (typeof window !== 'undefined') {
          window.localStorage.setItem(themeStorageKey, next);
        }
      } catch {
        // Ignore storage quota / privacy mode errors
      }
      return next;
    });
  };

  // Apply panel.favicon in useEffect (SSR-safe)
  useEffect(() => {
    if (!filago.panel.favicon || typeof document === 'undefined') return;
    let link = document.querySelector<HTMLLinkElement>('link[rel~="icon"]');
    if (!link) {
      link = document.createElement('link');
      link.rel = 'icon';
      document.head.appendChild(link);
    }
    link.href = filago.panel.favicon;
  }, [filago.panel.favicon]);

  const fetchDbNotifications = useCallback(
    async (signal?: AbortSignal) => {
      try {
        const res = await fetch(endpoints.notifications, {
          headers: { Accept: 'application/json', ...csrfHeaders() },
          credentials: 'same-origin',
          signal,
        });
        if (!res.ok) return;
        const parsed: unknown = await res.json();
        if (Array.isArray(parsed)) {
          setLoadedNotifications(parsed as Notification[]);
          setDbLoaded(true);
        }
      } catch {
        // Best-effort notification fetch
      }
    },
    [endpoints.notifications],
  );

  // Refresh notifications when drawer opens
  useEffect(() => {
    if (!drawerOpen) return;
    const ctrl = new AbortController();
    void fetchDbNotifications(ctrl.signal);
    return () => ctrl.abort();
  }, [drawerOpen, fetchDbNotifications]);

  // Refresh on mount when database_notifications is enabled
  useEffect(() => {
    if (!filago.panel.database_notifications) return;
    const ctrl = new AbortController();
    void fetchDbNotifications(ctrl.signal);
    return () => ctrl.abort();
  }, [filago.panel.database_notifications, fetchDbNotifications]);

  usePolling(filago.panel.notifications_poll_interval, () => void fetchDbNotifications());

  const markNotificationsRead = async (ids: string[], payload: { id?: string }) => {
    setLocallyReadIds((prev) => Array.from(new Set([...prev, ...ids])));
    try {
      await sendJson(globalThis.fetch, endpoints.notificationsRead, 'POST', payload, {
        headers: csrfHeaders(),
      });
    } catch {
      // Best-effort
    }
  };

  const markAllRead = () => {
    // From here, the unread count comes from the list and not from the page props.
    setDbLoaded(true);
    void markNotificationsRead(
      allNotifications.map((n) => n.id),
      {},
    );
  };

  // Subscribe to Reverb panel & user channels
  const { user_channel, panel_channel } = filago.panel.reverb;
  useEffect(() => {
    const echo = (globalThis as { Echo?: unknown }).Echo;
    if (!echo) return;
    return subscribeFilagoReverb(
      echo as Parameters<typeof subscribeFilagoReverb>[0],
      { user_channel, panel_channel },
      {
        onResourceChanged: (evt) => {
          router.reload({ only: evt.reload_targets?.length ? evt.reload_targets : undefined });
        },
        onNotificationReceived: (evt) => {
          setLiveNotifications((prev) => [
            evt.notification,
            ...prev.filter((n) => n.id !== evt.notification.id),
          ]);
        },
      },
    );
  }, [user_channel, panel_channel, router]);

  // Global search keyboard shortcut(s) — defaults to Cmd/Ctrl + K or honors panel.global_search_key_bindings
  const searchKeyBindings = useMemo(() => {
    const configured = filago.panel.global_search_key_bindings;
    return configured && configured.length > 0 ? configured : ['mod+k'];
  }, [filago.panel.global_search_key_bindings]);

  useEffect(() => {
    if (typeof window === 'undefined') return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (!filago.panel.global_search_url && !onSearch) return;
      if (searchKeyBindings.some((b) => matchesKeyBinding(e, b))) {
        e.preventDefault();
        setSearchOpen((prev) => !prev);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [filago.panel.global_search_url, onSearch, searchKeyBindings]);

  const visitUrl = useCallback(
    (url: string) => {
      if (
        filago.panel.unsaved_changes_alerts &&
        isAnyDirty() &&
        typeof window !== 'undefined' &&
        !window.confirm(
          translateUI(
            translations,
            'unsaved_changes_confirm',
            'You have unsaved changes. Leave this page anyway?',
          ),
        )
      ) {
        return;
      }
      setMobileNavOpen(false);
      if (onNavigate) {
        onNavigate(url);
      } else {
        router.visit(url);
      }
    },
    [filago.panel.unsaved_changes_alerts, isAnyDirty, onNavigate, router, translations],
  );

  const handleAnchorClick = (
    e: React.MouseEvent<HTMLAnchorElement>,
    url: string,
    isExternal?: boolean,
  ) => {
    if (isExternal || !isPlainLeftClick(e)) return;
    e.preventDefault();
    visitUrl(url);
  };

  const handlePrefetch = (url: string, isExternal?: boolean) => {
    if (!isExternal && filago.panel.layout.spa_prefetch) {
      router.prefetch?.(url);
    }
  };

  const runPostMenuItem = async (item: UserMenuItem) => {
    try {
      const res = await fetch(item.url, {
        method: 'POST',
        credentials: 'same-origin',
        headers: { Accept: 'application/json', ...csrfHeaders() },
      });
      const body = await safeParseJson<{ redirect_url: string }>(res);
      if (res.redirected && res.url) visitUrl(res.url);
      else if (!res.ok) throw new Error(formatHttpError(`${item.label} failed`, body, res.status));
      else if (body.redirect_url) visitUrl(body.redirect_url);
      else router.reload();
    } catch (err) {
      const failure: Notification = {
        id: `fg_menu_error_${Date.now()}`,
        status: 'danger',
        title: (err as Error).message,
      };
      setLiveNotifications((prev) => [failure, ...prev]);
    }
  };

  const toastSources = useMemo(
    () =>
      uniqueNotifications([
        ...liveNotifications,
        ...(filago.flash_notifications ?? []),
        ...notifications,
      ]),
    [liveNotifications, filago.flash_notifications, notifications],
  );

  const allNotifications = useMemo(
    () =>
      uniqueNotifications([...toastSources, ...loadedNotifications]).map((item) =>
        !item.read_at && locallyReadIds.includes(item.id) ? { ...item, read_at: 'read' } : item,
      ),
    [toastSources, loadedNotifications, locallyReadIds],
  );

  // Active toast queue (flash + notifications prop + live)
  const activeToasts = useMemo(
    () => toastSources.filter((item) => !dismissedToasts.includes(item.id)),
    [toastSources, dismissedToasts],
  );

  const dismissToast = useCallback((id: string) => {
    setDismissedToasts((prev) => (prev.includes(id) ? prev : [...prev, id]));
  }, []);

  // Schedule auto-dismiss once per toast ID so new toasts never reset existing timers
  useEffect(() => {
    const activeIds = new Set(activeToasts.map((t) => t.id));
    for (const [id, timer] of toastTimersRef.current.entries()) {
      if (!activeIds.has(id)) {
        clearTimeout(timer);
        toastTimersRef.current.delete(id);
      }
    }
    for (const toast of activeToasts) {
      if (toast.persistent || toastTimersRef.current.has(toast.id)) continue;
      const ms = toast.duration_ms && toast.duration_ms > 0 ? toast.duration_ms : 5000;
      const timer = setTimeout(() => {
        toastTimersRef.current.delete(toast.id);
        dismissToast(toast.id);
      }, ms);
      toastTimersRef.current.set(toast.id, timer);
    }
  }, [activeToasts, dismissToast]);

  // Clean up all pending toast timers on unmount
  useEffect(() => {
    const timers = toastTimersRef.current;
    return () => {
      for (const timer of timers.values()) clearTimeout(timer);
      timers.clear();
    };
  }, []);

  // Unread count for bell badge
  const unreadCount = useMemo(() => {
    const serverCount = filago.panel.unread_notifications_count;
    if (dbLoaded || typeof serverCount !== 'number') {
      return allNotifications.filter((n) => !n.read_at).length;
    }
    const liveIds = liveNotifications.map((n) => n.id);
    const readOnServer = locallyReadIds.filter((id) => !liveIds.includes(id)).length;
    const unreadLive = liveNotifications.filter(
      (n) => !n.read_at && !locallyReadIds.includes(n.id),
    ).length;
    return Math.max(0, serverCount - readOnServer) + unreadLive;
  }, [
    dbLoaded,
    filago.panel.unread_notifications_count,
    allNotifications,
    locallyReadIds,
    liveNotifications,
  ]);

  const effectiveUserMenu = withDefaultItems(filago.user_menu, [
    {
      label: translateUI(translations, 'profile', 'Profile'),
      url: filago.auth.profile_url,
      icon: 'heroicon-o-user',
      method: 'get',
    },
    {
      label: translateUI(translations, 'sign_out', 'Sign out'),
      url: filago.auth.logout_url,
      icon: 'heroicon-o-arrow-right-on-rectangle',
      color: 'danger',
      method: 'post',
    },
  ]);

  const effectiveTenantMenu = withDefaultItems(filago.auth.tenant_menu, [
    {
      label: 'Workspace settings',
      url: filago.auth.tenant_profile_url,
      icon: 'heroicon-o-cog-6-tooth',
      method: 'get',
    },
    {
      label: 'Billing',
      url: filago.auth.tenant_billing_url,
      icon: 'heroicon-o-credit-card',
      method: 'get',
    },
    {
      label: 'Register workspace',
      url: filago.auth.tenant_registration_url,
      icon: 'heroicon-o-plus',
      method: 'get',
    },
  ]);

  const showNavigation = filago.panel.layout.navigation !== false;
  const showTopbar = filago.panel.layout.topbar !== false;
  const showSidebar = showNavigation && !filago.panel.layout.top_navigation;
  const effectiveBrandLogo =
    theme === 'dark' && filago.panel.dark_mode_brand_logo
      ? filago.panel.dark_mode_brand_logo
      : filago.panel.brand_logo;

  const renderBrand = (defaultLogoHeight: string) => (
    <a
      href={filago.panel.path}
      className="fg-brand-link"
      onClick={(e) => handleAnchorClick(e, filago.panel.path)}
      onMouseEnter={() => handlePrefetch(filago.panel.path)}
    >
      {effectiveBrandLogo ? (
        <img
          src={effectiveBrandLogo}
          alt={filago.panel.brand_name}
          style={{ height: filago.panel.brand_logo_height || defaultLogoHeight }}
        />
      ) : (
        <span>{filago.panel.brand_name}</span>
      )}
    </a>
  );

  const renderMenuItems = (
    items: UserMenuItem[],
    menuRef: React.RefObject<HTMLDetailsElement | null>,
  ) => {
    const closeMenu = () => {
      if (menuRef.current) menuRef.current.open = false;
    };
    return items.map((item) => {
      const content = (
        <>
          {item.icon && <FilagoIcon name={item.icon} size={15} />}
          <span>{item.label}</span>
        </>
      );
      return item.method === 'post' ? (
        <button
          key={`${item.label}-${item.url}`}
          type="button"
          className="fg-dropdown-item"
          data-color={item.color}
          onClick={() => {
            closeMenu();
            void runPostMenuItem(item);
          }}
        >
          {content}
        </button>
      ) : (
        <a
          key={`${item.label}-${item.url}`}
          href={item.url}
          className="fg-dropdown-item"
          data-color={item.color}
          onClick={(e) => {
            closeMenu();
            handleAnchorClick(e, item.url);
          }}
          onMouseEnter={() => handlePrefetch(item.url)}
        >
          {content}
        </a>
      );
    });
  };

  const renderNavLink = (item: NavItem, compact = false) => {
    const isExternal = Boolean(item.external || item.open_in_new_tab);
    return (
      <a
        href={item.url}
        className="fg-nav-link"
        data-active={String(item.active)}
        aria-current={item.active ? 'page' : undefined}
        target={item.open_in_new_tab ? '_blank' : undefined}
        rel={item.open_in_new_tab ? 'noopener noreferrer' : undefined}
        onClick={(e) => handleAnchorClick(e, item.url, isExternal)}
        onMouseEnter={() => handlePrefetch(item.url, isExternal)}
        title={compact ? item.label : undefined}
      >
        <span className="fg-nav-link-content">
          {item.icon && <FilagoIcon name={item.icon} size={18} />}
          {!compact && <span>{item.label}</span>}
          {!compact && isExternal && (
            <FilagoIcon name="heroicon-o-arrow-top-right-on-square" size={13} />
          )}
        </span>
        {!compact && item.badge && (
          <Badge color={item.badge.color}>{item.badge.label}</Badge>
        )}
      </a>
    );
  };

  const renderTenantSwitcher = () => {
    const hasTenantArea =
      Boolean(filago.auth.tenant) ||
      Boolean(filago.auth.tenants && filago.auth.tenants.length > 0) ||
      effectiveTenantMenu.length > 0;
    if (!hasTenantArea) return null;

    const activeName = filago.auth.tenant?.name ?? 'Workspace';
    const hasDropdownContent =
      (filago.auth.tenants && filago.auth.tenants.length > 0) || effectiveTenantMenu.length > 0;

    if (!hasDropdownContent) {
      return (
        <div className="fg-tenant-switcher" aria-label="Workspace">
          <FilagoIcon name="heroicon-o-building-office" size={16} />
          {!sidebarCollapsed && <strong style={{ fontSize: '0.875rem' }}>{activeName}</strong>}
        </div>
      );
    }

    return (
      <details ref={tenantMenuRef} className="fg-dropdown fg-tenant-switcher" aria-label="Workspace switcher">
        <summary className="fg-ac-btn fg-tenant-trigger">
          <span style={{ display: 'inline-flex', alignItems: 'center', gap: '0.45rem', minWidth: 0 }}>
            <FilagoIcon name="heroicon-o-building-office" size={16} />
            {!sidebarCollapsed && <span className="fg-truncate">{activeName}</span>}
          </span>
          {!sidebarCollapsed && <FilagoIcon name="heroicon-o-chevron-down" size={14} />}
        </summary>
        <div className="fg-dropdown-panel fg-fo-section">
          {filago.auth.tenants && filago.auth.tenants.length > 0 && (
            <div className="fg-dropdown-group">
              {filago.auth.tenants.map((t) => {
                const isCurrent = filago.auth.tenant?.slug === t.slug;
                const url = `${filago.panel.path.replace(/\/$/, '')}/${t.slug}`;
                return (
                  <a
                    key={t.id}
                    href={url}
                    className="fg-dropdown-item"
                    data-active={String(isCurrent)}
                    onClick={(e) => {
                      if (tenantMenuRef.current) tenantMenuRef.current.open = false;
                      handleAnchorClick(e, url);
                    }}
                    onMouseEnter={() => handlePrefetch(url)}
                  >
                    <FilagoIcon
                      name={isCurrent ? 'heroicon-o-check' : 'heroicon-o-building-office'}
                      size={15}
                    />
                    <span>{t.name}</span>
                  </a>
                );
              })}
            </div>
          )}

          {effectiveTenantMenu.length > 0 && (
            <div className="fg-dropdown-group fg-dropdown-divider">
              {renderMenuItems(effectiveTenantMenu, tenantMenuRef)}
            </div>
          )}
        </div>
      </details>
    );
  };

  const subNavItems = filago.sub_navigation ?? [];
  const subNavPosition = filago.panel.sub_navigation_position ?? 'start';

  const renderSubNav = () => {
    if (subNavItems.length === 0) return null;
    return (
      <nav
        className="fg-subnav"
        data-position={subNavPosition}
        aria-label="Page sub-navigation"
      >
        <ul className="fg-subnav-list">
          {subNavItems.map((item) => (
            <li key={item.url}>{renderNavLink(item)}</li>
          ))}
        </ul>
      </nav>
    );
  };

  return (
    <UnsavedChangesContext.Provider value={unsavedCtx}>
      <div
        className="fg-shell"
        dir={filago.panel.dir}
        lang={filago.panel.locale}
        data-fg-theme={theme}
        data-top-nav={String(filago.panel.layout.top_navigation)}
        style={themeStyle}
      >
        {showSidebar && mobileNavOpen && (
          <div
            className="fg-sidebar-backdrop"
            aria-hidden="true"
            onClick={() => setMobileNavOpen(false)}
          />
        )}

        {showSidebar && (
          <aside
            className="fg-sidebar"
            data-collapsed={String(sidebarCollapsed)}
            data-mobile-open={String(mobileNavOpen)}
            aria-label="Panel navigation"
          >
            <div className="fg-sidebar-header">
              {renderBrand('1.75rem')}
              {filago.panel.layout.sidebar_collapsible && (
                <button
                  type="button"
                  className="fg-ac-btn fg-icon-btn"
                  aria-label={sidebarCollapsed ? 'Expand sidebar' : 'Collapse sidebar'}
                  onClick={() => setSidebarCollapsed((c) => !c)}
                >
                  <FilagoIcon
                    name={sidebarCollapsed ? 'heroicon-o-chevron-right' : 'heroicon-o-chevron-left'}
                    size={16}
                  />
                </button>
              )}
            </div>

            {renderTenantSwitcher()}

            <RenderHookSlot
              slot="panels::sidebar.nav.start"
              entries={filago.render_hooks?.['panels::sidebar.nav.start']}
            />

            <nav className="fg-sidebar-nav" aria-label="Primary navigation">
              {safeNavigation.map((group, gIdx) => {
                const groupKey = group.group ?? `group-${gIdx}`;
                const isGroupCollapsed = Boolean(collapsedGroups[groupKey]);
                return (
                  <div key={groupKey} className="fg-nav-group">
                    {group.group && !sidebarCollapsed && (
                      group.collapsible ? (
                        <button
                          type="button"
                          className="fg-nav-group-btn"
                          aria-expanded={!isGroupCollapsed}
                          onClick={() =>
                            setCollapsedGroups((prev) => ({
                              ...prev,
                              [groupKey]: !prev[groupKey],
                            }))
                          }
                        >
                          <span className="fg-nav-group-label">
                            {group.icon && <FilagoIcon name={group.icon} size={15} />}
                            <span>{group.group}</span>
                          </span>
                          <FilagoIcon
                            name={
                              isGroupCollapsed
                                ? 'heroicon-o-chevron-right'
                                : 'heroicon-o-chevron-down'
                            }
                            size={14}
                          />
                        </button>
                      ) : (
                        <div className="fg-nav-group-heading">
                          {group.icon && <FilagoIcon name={group.icon} size={15} />}
                          <span>{group.group}</span>
                        </div>
                      )
                    )}

                    {(!isGroupCollapsed || sidebarCollapsed) && (
                      <ul className="fg-nav-list">
                        {(group.items ?? []).map((item) => (
                          <li key={item.url}>{renderNavLink(item, sidebarCollapsed)}</li>
                        ))}
                      </ul>
                    )}
                  </div>
                );
              })}
            </nav>

            <RenderHookSlot
              slot="panels::sidebar.nav.end"
              entries={filago.render_hooks?.['panels::sidebar.nav.end']}
            />
          </aside>
        )}

        <div className="fg-main">
          {showTopbar && (
            <header className="fg-topbar">
              <div className="fg-topbar-start">
                {showSidebar && (
                  <button
                    type="button"
                    className="fg-ac-btn fg-icon-btn fg-mobile-menu-btn"
                    aria-label="Toggle navigation menu"
                    aria-expanded={mobileNavOpen}
                    onClick={() => setMobileNavOpen((o) => !o)}
                  >
                    <FilagoIcon name="heroicon-o-bars-3" size={20} />
                  </button>
                )}
                <RenderHookSlot
                  slot="panels::topbar.start"
                  entries={filago.render_hooks?.['panels::topbar.start']}
                />
                {showNavigation && filago.panel.layout.top_navigation && (
                  <>
                    {renderBrand('1.5rem')}
                    {renderTenantSwitcher()}
                    <nav aria-label="Panel navigation" className="fg-topnav-links">
                      {safeNavigation.flatMap((group) =>
                        (group.items ?? []).map((item) => (
                          <React.Fragment key={item.url}>{renderNavLink(item)}</React.Fragment>
                        )),
                      )}
                    </nav>
                  </>
                )}
                {filago.breadcrumbs && filago.breadcrumbs.length > 0 && (
                  <nav aria-label="Breadcrumb">
                    <ol className="fg-breadcrumbs">
                      {filago.breadcrumbs.map((bc, idx) => (
                        <li key={`${bc.label}-${idx}`} className="fg-breadcrumb-item">
                          {idx > 0 && (
                            <FilagoIcon name="heroicon-o-chevron-right" size={13} />
                          )}
                          {bc.url ? (
                            <a
                              href={bc.url}
                              onClick={(e) => handleAnchorClick(e, bc.url!)}
                              onMouseEnter={() => handlePrefetch(bc.url!)}
                            >
                              {bc.label}
                            </a>
                          ) : (
                            <span aria-current="page">{bc.label}</span>
                          )}
                        </li>
                      ))}
                    </ol>
                  </nav>
                )}
              </div>

              <div className="fg-topbar-end">
                {(filago.panel.global_search_url || onSearch) && (
                  <button
                    type="button"
                    className="fg-ac-btn"
                    aria-label={translateUI(translations, 'global_search', 'Open global search')}
                    onClick={() => setSearchOpen(true)}
                  >
                    <FilagoIcon name="heroicon-o-magnifying-glass" size={16} />
                    <span className="fg-hide-sm">
                      {translateUI(translations, 'search', 'Search')} (
                      {searchKeyBindings[0].replace(/^mod\+/i, '⌘').toUpperCase()})
                    </span>
                  </button>
                )}
                <button
                  type="button"
                  className="fg-ac-btn fg-icon-btn"
                  aria-label="Toggle color mode"
                  title={theme === 'dark' ? 'Switch to light mode' : 'Switch to dark mode'}
                  onClick={toggleTheme}
                >
                  <FilagoIcon
                    name={theme === 'dark' ? 'heroicon-o-sun' : 'heroicon-o-moon'}
                    size={18}
                  />
                </button>
                <button
                  type="button"
                  className="fg-ac-btn fg-notif-btn"
                  aria-label={`Open notifications (${unreadCount} unread)`}
                  onClick={() => setDrawerOpen((o) => !o)}
                >
                  <FilagoIcon name="heroicon-o-bell" size={18} />
                  {unreadCount > 0 && (
                    <Badge>{unreadCount}</Badge>
                  )}
                </button>
                <RenderHookSlot
                  slot="panels::topbar.end"
                  entries={filago.render_hooks?.['panels::topbar.end']}
                />
                {filago.auth.user && (
                  <details ref={userMenuRef} className="fg-dropdown fg-user-menu">
                    <summary className="fg-user-trigger">
                      {filago.auth.user.avatar_url ? (
                        <img
                          src={filago.auth.user.avatar_url}
                          alt={filago.auth.user.name}
                          className="fg-avatar-sm"
                        />
                      ) : (
                        <span className="fg-avatar-fallback">
                          <FilagoIcon name="heroicon-o-user" size={15} />
                        </span>
                      )}
                      <span className="fg-hide-sm">{filago.auth.user.name}</span>
                      <FilagoIcon name="heroicon-o-chevron-down" size={14} />
                    </summary>
                    {effectiveUserMenu.length > 0 && (
                      <div className="fg-dropdown-panel fg-dropdown-end fg-fo-section">
                        {renderMenuItems(effectiveUserMenu, userMenuRef)}
                      </div>
                    )}
                  </details>
                )}
              </div>
            </header>
          )}

          {filago.cluster && (
            <nav
              aria-label={`${filago.cluster.title} navigation`}
              className="fg-cluster-bar"
            >
              <strong>{filago.cluster.title}</strong>
              <div className="fg-cluster-items">
                {(filago.cluster.items ?? []).map((item) => (
                  <React.Fragment key={item.url}>{renderNavLink(item)}</React.Fragment>
                ))}
              </div>
            </nav>
          )}

          <main className="fg-content">
            <RenderHookSlot
              slot="panels::content.start"
              entries={filago.render_hooks?.['panels::content.start']}
            />
            <RenderHookSlot
              slot="panels::page.start"
              entries={filago.render_hooks?.['panels::page.start']}
            />

            {(title || headerActions) && (
              <div className="fg-page-header">
                {title && <h1 className="fg-page-title">{title}</h1>}
                {headerActions && <div className="fg-page-actions">{headerActions}</div>}
              </div>
            )}

            {subNavItems.length > 0 && subNavPosition === 'top' && renderSubNav()}

            {subNavItems.length > 0 && subNavPosition !== 'top' ? (
              <div className="fg-content-with-subnav" data-position={subNavPosition}>
                {subNavPosition === 'start' && renderSubNav()}
                <div className="fg-subnav-body">{children}</div>
                {subNavPosition === 'end' && renderSubNav()}
              </div>
            ) : (
              children
            )}

            <RenderHookSlot
              slot="panels::page.end"
              entries={filago.render_hooks?.['panels::page.end']}
            />
            <RenderHookSlot
              slot="panels::content.end"
              entries={filago.render_hooks?.['panels::content.end']}
            />
            <RenderHookSlot
              slot="panels::footer"
              entries={filago.render_hooks?.['panels::footer']}
            />
          </main>
        </div>

        <GlobalSearch
          open={searchOpen}
          searchUrl={filago.panel.global_search_url}
          translations={translations}
          onSearch={onSearch}
          onClose={() => setSearchOpen(false)}
          onSelect={(res) => {
            setSearchOpen(false);
            visitUrl(res.url);
          }}
        />

        <NotificationDrawer
          open={drawerOpen}
          notifications={allNotifications}
          translations={translations}
          onClose={() => setDrawerOpen(false)}
          onMarkRead={(id) => void markNotificationsRead([id], { id })}
          onMarkAllRead={markAllRead}
          onNavigate={visitUrl}
        />

        {activeToasts.length > 0 && (
          <div className="fg-toast-viewport" aria-live="polite" aria-label="Notifications">
            {activeToasts.map((toast) => (
              <div
                key={toast.id}
                className="fg-toast fg-fo-section"
                data-status={toast.status}
                role="status"
              >
                <span
                  style={{
                    color: semanticColorText(toast.status),
                    display: 'inline-flex',
                    flexShrink: 0,
                    marginTop: '0.1rem',
                  }}
                >
                  <FilagoIcon name={notificationIcon(toast)} size={18} />
                </span>
                <div className="fg-toast-body">
                  <div className="fg-toast-title">{toast.title}</div>
                  {toast.body && <p className="fg-toast-copy">{toast.body}</p>}
                  {toast.actions && toast.actions.length > 0 && (
                    <div className="fg-toast-actions">
                      <NotificationActions
                        actions={toast.actions}
                        onNavigate={visitUrl}
                        onClose={() => dismissToast(toast.id)}
                      />
                    </div>
                  )}
                </div>
                <button
                  type="button"
                  className="fg-ac-btn fg-icon-btn fg-btn-xs"
                  aria-label="Dismiss notification"
                  onClick={() => dismissToast(toast.id)}
                >
                  <FilagoIcon name="heroicon-o-x-mark" size={14} />
                </button>
              </div>
            ))}
          </div>
        )}
      </div>
    </UnsavedChangesContext.Provider>
  );
}
