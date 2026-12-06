import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  createFilagoEndpoints,
  csrfHeaders,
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
import {
  buildThemeVariables,
  parsePollIntervalMs,
  semanticColorText,
} from '../utils/helpers.js';
import { GlobalSearch } from './GlobalSearch.js';
import { NotificationDrawer } from './NotificationDrawer.js';

export interface PanelLayoutProps {
  filago: SharedProps;
  title?: string;
  headerActions?: React.ReactNode;
  onNavigate?: (url: string) => void;
  onSearch?: (query: string) => Promise<SearchResult[]>;
  notifications?: Notification[];
  children: React.ReactNode;
}

function toastDefaultIcon(status: Notification['status']): string {
  switch (status) {
    case 'success':
      return 'heroicon-o-check-circle';
    case 'warning':
      return 'heroicon-o-exclamation-triangle';
    case 'danger':
      return 'heroicon-o-x-circle';
    default:
      return 'heroicon-o-information-circle';
  }
}

function buildInitialGroupState(navigation: NavGroup[]): Record<string, boolean> {
  const map: Record<string, boolean> = {};
  navigation.forEach((g, idx) => {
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
  onNavigate,
  onSearch,
  notifications = [],
  children,
}: PanelLayoutProps) {
  const router = useFilagoRouter();
  const [sidebarCollapsed, setSidebarCollapsed] = useState(false);
  const [mobileNavOpen, setMobileNavOpen] = useState(false);
  const [collapsedGroups, setCollapsedGroups] = useState<Record<string, boolean>>(() =>
    buildInitialGroupState(filago.navigation),
  );
  const [searchOpen, setSearchOpen] = useState(false);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [loadedNotifications, setLoadedNotifications] = useState<Notification[]>([]);
  const [dbLoaded, setDbLoaded] = useState(false);
  const [reverbNotifications, setReverbNotifications] = useState<Notification[]>([]);
  const [locallyReadIds, setLocallyReadIds] = useState<string[]>([]);
  const [allMarkedRead, setAllMarkedRead] = useState(false);
  const [dismissedToasts, setDismissedToasts] = useState<string[]>([]);
  const [theme, setTheme] = useState<'light' | 'dark'>(
    filago.panel.dark_mode === 'dark' ? 'dark' : 'light',
  );
  const userToggledThemeRef = useRef(false);

  const endpoints = useMemo(
    () => createFilagoEndpoints(filago.panel, filago.auth),
    [filago.panel, filago.auth],
  );

  const themeStyle = useMemo(
    () => buildThemeVariables(filago.panel.colors),
    [filago.panel.colors],
  );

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

  // Refresh on mount when database_notifications is enabled, and poll on notifications_poll_interval
  useEffect(() => {
    const shouldLoadOnMount = Boolean(filago.panel.database_notifications);
    const pollMs = parsePollIntervalMs(filago.panel.notifications_poll_interval);
    if (!shouldLoadOnMount && !pollMs) return;

    const ctrl = new AbortController();
    if (shouldLoadOnMount) {
      void fetchDbNotifications(ctrl.signal);
    }
    const timer = pollMs
      ? setInterval(() => {
          void fetchDbNotifications();
        }, pollMs)
      : null;

    return () => {
      ctrl.abort();
      if (timer) clearInterval(timer);
    };
  }, [
    filago.panel.database_notifications,
    filago.panel.notifications_poll_interval,
    fetchDbNotifications,
  ]);

  const markRead = async (id: string) => {
    const now = new Date().toISOString();
    setLocallyReadIds((prev) => (prev.includes(id) ? prev : [...prev, id]));
    setLoadedNotifications((prev) =>
      prev.map((n) => (n.id === id ? { ...n, read_at: n.read_at ?? now } : n)),
    );
    setReverbNotifications((prev) =>
      prev.map((n) => (n.id === id ? { ...n, read_at: n.read_at ?? now } : n)),
    );
    try {
      await fetch(endpoints.notificationsRead, {
        method: 'POST',
        credentials: 'same-origin',
        headers: {
          'Content-Type': 'application/json',
          Accept: 'application/json',
          ...csrfHeaders(),
        },
        body: JSON.stringify({ id }),
      });
    } catch {
      // Best-effort
    }
  };

  const markAllRead = async () => {
    const now = new Date().toISOString();
    setAllMarkedRead(true);
    setLoadedNotifications((prev) => prev.map((n) => ({ ...n, read_at: n.read_at ?? now })));
    setReverbNotifications((prev) => prev.map((n) => ({ ...n, read_at: n.read_at ?? now })));
    try {
      await fetch(endpoints.notificationsRead, {
        method: 'POST',
        credentials: 'same-origin',
        headers: {
          'Content-Type': 'application/json',
          Accept: 'application/json',
          ...csrfHeaders(),
        },
        body: JSON.stringify({}),
      });
    } catch {
      // Best-effort
    }
  };

  // Subscribe to Reverb panel & user channels
  useEffect(() => {
    const echo = (globalThis as { Echo?: unknown }).Echo;
    if (!echo) return;
    return subscribeFilagoReverb(
      echo as Parameters<typeof subscribeFilagoReverb>[0],
      filago.panel.reverb,
      {
        onResourceChanged: (evt) => {
          router.reload({
            only:
              evt.reload_targets && evt.reload_targets.length > 0
                ? evt.reload_targets
                : undefined,
          });
        },
        onNotificationReceived: (evt) => {
          setAllMarkedRead(false);
          setReverbNotifications((prev) => [
            evt.notification,
            ...prev.filter((n) => n.id !== evt.notification.id),
          ]);
        },
      },
    );
  }, [filago.panel.reverb, router]);

  // Global search keyboard shortcut (Cmd/Ctrl + K)
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        if (filago.panel.global_search_url || onSearch) {
          e.preventDefault();
          setSearchOpen((prev) => !prev);
        }
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [filago.panel.global_search_url, onSearch]);

  const visitUrl = useCallback(
    (url: string) => {
      setMobileNavOpen(false);
      if (onNavigate) {
        onNavigate(url);
      } else {
        router.visit(url);
      }
    },
    [onNavigate, router],
  );

  const handleAnchorClick = (
    e: React.MouseEvent<HTMLAnchorElement>,
    url: string,
    isExternal?: boolean,
  ) => {
    if (isExternal || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) {
      return;
    }
    e.preventDefault();
    visitUrl(url);
  };

  const handlePrefetch = (url: string, isExternal?: boolean) => {
    if (!isExternal && filago.panel.layout.spa_prefetch) {
      router.prefetch?.(url);
    }
  };

  const runPostMenuItem = async (item: UserMenuItem) => {
    const res = await fetch(item.url, {
      method: 'POST',
      credentials: 'same-origin',
      headers: { Accept: 'application/json', ...csrfHeaders() },
    });
    if (res.redirected && res.url) {
      visitUrl(res.url);
      return;
    }
    try {
      const data = (await res.json()) as { redirect_url?: string };
      if (data.redirect_url) {
        visitUrl(data.redirect_url);
        return;
      }
    } catch {
      // Non-JSON response
    }
    router.reload();
  };

  // Deduplicated notifications list
  const allNotifications = useMemo(() => {
    const seen = new Set<string>();
    const combined: Notification[] = [];
    const readSet = new Set(locallyReadIds);
    const sources = [
      ...reverbNotifications,
      ...(filago.flash_notifications ?? []),
      ...notifications,
      ...loadedNotifications,
    ];
    for (const item of sources) {
      if (!item || seen.has(item.id)) continue;
      seen.add(item.id);
      const isRead = allMarkedRead || Boolean(item.read_at) || readSet.has(item.id);
      combined.push(isRead && !item.read_at ? { ...item, read_at: 'read' } : item);
    }
    return combined;
  }, [
    reverbNotifications,
    filago.flash_notifications,
    notifications,
    loadedNotifications,
    locallyReadIds,
    allMarkedRead,
  ]);

  // Active toast queue (flash + notifications prop + Reverb)
  const activeToasts = useMemo(() => {
    const dismissed = new Set(dismissedToasts);
    const seen = new Set<string>();
    const list: Notification[] = [];
    for (const item of [
      ...reverbNotifications,
      ...(filago.flash_notifications ?? []),
      ...notifications,
    ]) {
      if (!item || seen.has(item.id) || dismissed.has(item.id)) continue;
      seen.add(item.id);
      list.push(item);
    }
    return list;
  }, [reverbNotifications, filago.flash_notifications, notifications, dismissedToasts]);

  // Auto-dismiss non-persistent toasts
  useEffect(() => {
    if (activeToasts.length === 0) return;
    const timers: Array<ReturnType<typeof setTimeout>> = [];
    for (const toast of activeToasts) {
      if (toast.persistent) continue;
      const ms = toast.duration_ms && toast.duration_ms > 0 ? toast.duration_ms : 5000;
      const timer = setTimeout(() => {
        setDismissedToasts((prev) => (prev.includes(toast.id) ? prev : [...prev, toast.id]));
      }, ms);
      timers.push(timer);
    }
    return () => {
      for (const t of timers) clearTimeout(t);
    };
  }, [activeToasts]);

  // Unread count for bell badge
  const unreadCount = useMemo(() => {
    if (allMarkedRead) return 0;
    if (dbLoaded || typeof filago.panel.unread_notifications_count !== 'number') {
      return allNotifications.filter((n) => !n.read_at).length;
    }
    const readSet = new Set(locallyReadIds);
    const base = Math.max(0, filago.panel.unread_notifications_count - readSet.size);
    const extraReverb = reverbNotifications.filter(
      (n) => !n.read_at && !readSet.has(n.id),
    ).length;
    return base + extraReverb;
  }, [
    allMarkedRead,
    dbLoaded,
    filago.panel.unread_notifications_count,
    allNotifications,
    locallyReadIds,
    reverbNotifications,
  ]);

  // Effective user menu items (auto-surfacing auth.profile_url and auth.logout_url)
  const effectiveUserMenu = useMemo(() => {
    const items: UserMenuItem[] = [...(filago.user_menu ?? [])];
    const hasUrl = (url: string) => items.some((it) => it.url === url);
    if (filago.auth.profile_url && !hasUrl(filago.auth.profile_url)) {
      items.push({
        label: 'Profile',
        url: filago.auth.profile_url,
        icon: 'heroicon-o-user',
        method: 'get',
      });
    }
    if (filago.auth.logout_url && !hasUrl(filago.auth.logout_url)) {
      items.push({
        label: 'Sign out',
        url: filago.auth.logout_url,
        icon: 'heroicon-o-arrow-right-on-rectangle',
        color: 'danger',
        method: 'post',
      });
    }
    return items;
  }, [filago.user_menu, filago.auth.profile_url, filago.auth.logout_url]);

  // Effective tenant menu items
  const effectiveTenantMenu = useMemo(() => {
    const items: UserMenuItem[] = [...(filago.auth.tenant_menu ?? [])];
    const hasUrl = (url: string) => items.some((it) => it.url === url);
    if (filago.auth.tenant_profile_url && !hasUrl(filago.auth.tenant_profile_url)) {
      items.push({
        label: 'Workspace settings',
        url: filago.auth.tenant_profile_url,
        icon: 'heroicon-o-cog-6-tooth',
        method: 'get',
      });
    }
    if (filago.auth.tenant_billing_url && !hasUrl(filago.auth.tenant_billing_url)) {
      items.push({
        label: 'Billing',
        url: filago.auth.tenant_billing_url,
        icon: 'heroicon-o-credit-card',
        method: 'get',
      });
    }
    if (filago.auth.tenant_registration_url && !hasUrl(filago.auth.tenant_registration_url)) {
      items.push({
        label: 'Register workspace',
        url: filago.auth.tenant_registration_url,
        icon: 'heroicon-o-plus',
        method: 'get',
      });
    }
    return items;
  }, [
    filago.auth.tenant_menu,
    filago.auth.tenant_profile_url,
    filago.auth.tenant_billing_url,
    filago.auth.tenant_registration_url,
  ]);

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
          <span className="fg-ta-badge" data-color={item.badge.color ?? 'primary'}>
            {item.badge.label}
          </span>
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
      <details className="fg-dropdown fg-tenant-switcher" aria-label="Workspace switcher">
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
                    onClick={(e) => handleAnchorClick(e, url)}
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
              {effectiveTenantMenu.map((item) =>
                item.method === 'post' ? (
                  <button
                    key={`${item.label}-${item.url}`}
                    type="button"
                    className="fg-dropdown-item"
                    data-color={item.color}
                    onClick={() => void runPostMenuItem(item)}
                  >
                    {item.icon && <FilagoIcon name={item.icon} size={15} />}
                    <span>{item.label}</span>
                  </button>
                ) : (
                  <a
                    key={`${item.label}-${item.url}`}
                    href={item.url}
                    className="fg-dropdown-item"
                    data-color={item.color}
                    onClick={(e) => handleAnchorClick(e, item.url)}
                    onMouseEnter={() => handlePrefetch(item.url)}
                  >
                    {item.icon && <FilagoIcon name={item.icon} size={15} />}
                    <span>{item.label}</span>
                  </a>
                ),
              )}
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
    <div
      className="fg-shell"
      dir={filago.panel.dir}
      lang={filago.panel.locale}
      data-fg-theme={theme}
      data-top-nav={String(filago.panel.layout.top_navigation)}
      style={themeStyle}
    >
      {!filago.panel.layout.top_navigation && mobileNavOpen && (
        <div
          className="fg-sidebar-backdrop"
          aria-hidden="true"
          onClick={() => setMobileNavOpen(false)}
        />
      )}

      {!filago.panel.layout.top_navigation && (
        <aside
          className="fg-sidebar"
          data-collapsed={String(sidebarCollapsed)}
          data-mobile-open={String(mobileNavOpen)}
          aria-label="Panel navigation"
        >
          <div className="fg-sidebar-header">
            <a
              href={filago.panel.path}
              className="fg-brand-link"
              onClick={(e) => handleAnchorClick(e, filago.panel.path)}
              onMouseEnter={() => handlePrefetch(filago.panel.path)}
            >
              {filago.panel.brand_logo ? (
                <img
                  src={filago.panel.brand_logo}
                  alt={filago.panel.brand_name}
                  style={{ height: '1.75rem' }}
                />
              ) : (
                <span>{filago.panel.brand_name}</span>
              )}
            </a>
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
            {filago.navigation.map((group, gIdx) => {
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
                      {group.items.map((item) => (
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
        <header className="fg-topbar">
          <div className="fg-topbar-start">
            {!filago.panel.layout.top_navigation && (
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
            {filago.panel.layout.top_navigation && (
              <>
                <a
                  href={filago.panel.path}
                  className="fg-brand-link"
                  onClick={(e) => handleAnchorClick(e, filago.panel.path)}
                >
                  {filago.panel.brand_logo ? (
                    <img
                      src={filago.panel.brand_logo}
                      alt={filago.panel.brand_name}
                      style={{ height: '1.5rem' }}
                    />
                  ) : (
                    <strong>{filago.panel.brand_name}</strong>
                  )}
                </a>
                {renderTenantSwitcher()}
                <nav aria-label="Panel navigation" className="fg-topnav-links">
                  {filago.navigation.flatMap((group) =>
                    group.items.map((item) => (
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
                aria-label="Open global search"
                onClick={() => setSearchOpen(true)}
              >
                <FilagoIcon name="heroicon-o-magnifying-glass" size={16} />
                <span className="fg-hide-sm">Search (⌘K)</span>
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
                <span className="fg-ta-badge" data-color="primary">
                  {unreadCount}
                </span>
              )}
            </button>
            <RenderHookSlot
              slot="panels::topbar.end"
              entries={filago.render_hooks?.['panels::topbar.end']}
            />
            {filago.auth.user && (
              <details className="fg-dropdown fg-user-menu">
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
                    {effectiveUserMenu.map((item) =>
                      item.method === 'post' ? (
                        <button
                          key={`${item.label}-${item.url}`}
                          type="button"
                          className="fg-dropdown-item"
                          data-color={item.color}
                          onClick={() => void runPostMenuItem(item)}
                        >
                          {item.icon && <FilagoIcon name={item.icon} size={15} />}
                          <span>{item.label}</span>
                        </button>
                      ) : (
                        <a
                          key={`${item.label}-${item.url}`}
                          href={item.url}
                          className="fg-dropdown-item"
                          data-color={item.color}
                          onClick={(e) => handleAnchorClick(e, item.url)}
                          onMouseEnter={() => handlePrefetch(item.url)}
                        >
                          {item.icon && <FilagoIcon name={item.icon} size={15} />}
                          <span>{item.label}</span>
                        </a>
                      ),
                    )}
                  </div>
                )}
              </details>
            )}
          </div>
        </header>

        {filago.cluster && (
          <nav
            aria-label={`${filago.cluster.title} navigation`}
            className="fg-cluster-bar"
          >
            <strong>{filago.cluster.title}</strong>
            <div className="fg-cluster-items">
              {filago.cluster.items.map((item) => (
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
            slot="panels::content.end"
            entries={filago.render_hooks?.['panels::content.end']}
          />
        </main>
      </div>

      <GlobalSearch
        open={searchOpen}
        searchUrl={filago.panel.global_search_url}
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
        onClose={() => setDrawerOpen(false)}
        onMarkRead={(id) => void markRead(id)}
        onMarkAllRead={() => void markAllRead()}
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
                <FilagoIcon name={toast.icon || toastDefaultIcon(toast.status)} size={18} />
              </span>
              <div className="fg-toast-body">
                <div className="fg-toast-title">{toast.title}</div>
                {toast.body && <p className="fg-toast-copy">{toast.body}</p>}
                {toast.actions && toast.actions.length > 0 && (
                  <div className="fg-toast-actions">
                    {toast.actions.map((act) => (
                      <a
                        key={act.name}
                        href={act.url ?? '#'}
                        className="fg-ac-btn fg-btn-xs"
                        data-color={act.color}
                        onClick={(e) => {
                          if (act.url && !/^https?:\/\//i.test(act.url)) {
                            e.preventDefault();
                            visitUrl(act.url);
                          }
                          if (act.close) {
                            setDismissedToasts((prev) =>
                              prev.includes(toast.id) ? prev : [...prev, toast.id],
                            );
                          }
                        }}
                      >
                        {act.label}
                      </a>
                    ))}
                  </div>
                )}
              </div>
              <button
                type="button"
                className="fg-ac-btn fg-icon-btn fg-btn-xs"
                aria-label="Dismiss notification"
                onClick={() =>
                  setDismissedToasts((prev) =>
                    prev.includes(toast.id) ? prev : [...prev, toast.id],
                  )
                }
              >
                <FilagoIcon name="heroicon-o-x-mark" size={14} />
              </button>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
