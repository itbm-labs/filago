import React, { useEffect, useMemo, useState } from 'react';
import {
  createFilagoEndpoints,
  csrfHeaders,
  subscribeFilagoReverb,
  type Notification,
  type SearchResult,
  type SharedProps,
} from '@filago/core';
import { RenderHookSlot } from '../registry.js';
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

export function PanelLayout({
  filago,
  title,
  headerActions,
  onNavigate,
  onSearch,
  notifications = [],
  children,
}: PanelLayoutProps) {
  const [sidebarCollapsed, setSidebarCollapsed] = useState(false);
  const [searchOpen, setSearchOpen] = useState(false);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [loadedNotifications, setLoadedNotifications] = useState<Notification[]>([]);
  const [theme, setTheme] = useState<'light' | 'dark'>(
    filago.panel.dark_mode === 'dark' ? 'dark' : 'light',
  );
  const endpoints = useMemo(
    () => createFilagoEndpoints(filago.panel, filago.auth),
    [filago.panel, filago.auth],
  );

  useEffect(() => {
    if (!drawerOpen) return;
    let cancelled = false;
    fetch(endpoints.notifications, { headers: { Accept: 'application/json', ...csrfHeaders() } })
      .then((res) => (res.ok ? res.json() : []))
      .then((items: Notification[]) => {
        if (!cancelled) setLoadedNotifications(items);
      })
      .catch(() => {
        /* notification drawer is best-effort; keep flash notifications visible */
      });
    return () => {
      cancelled = true;
    };
  }, [drawerOpen, endpoints.notifications]);

  const markAllRead = async () => {
    const res = await fetch(endpoints.notificationsRead, {
      method: 'POST',
      credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json', ...csrfHeaders() },
      body: JSON.stringify({}),
    });
    if (res.ok) {
      setLoadedNotifications((prev) => prev.map((n) => ({ ...n, read_at: new Date().toISOString() })));
    }
  };

  useEffect(() => {
    const echo = (globalThis as { Echo?: unknown }).Echo;
    if (!echo) return;
    return subscribeFilagoReverb(
      echo as Parameters<typeof subscribeFilagoReverb>[0],
      filago.panel.reverb,
      {
        onResourceChanged: () => window.location.reload(),
        onNotificationReceived: (evt) => {
          setLoadedNotifications((prev) => [evt.notification, ...prev.filter((n) => n.id !== evt.notification.id)]);
        },
      },
    );
  }, [filago.panel.reverb]);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        if (filago.panel.global_search_url) {
          e.preventDefault();
          setSearchOpen((prev) => !prev);
        }
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [filago.panel.global_search_url]);

  const navigate = (e: React.MouseEvent<HTMLAnchorElement>, url: string) => {
    if (onNavigate) {
      e.preventDefault();
      onNavigate(url);
    }
  };

  const allNotifications = [
    ...(filago.flash_notifications ?? []),
    ...notifications,
    ...loadedNotifications,
  ];

  return (
    <div
      className="fg-shell"
      dir={filago.panel.dir}
      lang={filago.panel.locale}
      data-fg-theme={theme}
      data-top-nav={String(filago.panel.layout.top_navigation)}
    >
      {!filago.panel.layout.top_navigation && (
        <aside className="fg-sidebar" data-collapsed={String(sidebarCollapsed)} aria-label="Panel navigation">
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '0.5rem' }}>
            <a href={filago.panel.path} onClick={(e) => navigate(e, filago.panel.path)} style={{ fontWeight: 700, textDecoration: 'none', color: 'inherit' }}>
              {filago.panel.brand_logo ? (
                <img src={filago.panel.brand_logo} alt={filago.panel.brand_name} style={{ height: '1.75rem' }} />
              ) : (
                filago.panel.brand_name
              )}
            </a>
            {filago.panel.layout.sidebar_collapsible && (
              <button
                type="button"
                className="fg-ac-btn"
                aria-label={sidebarCollapsed ? 'Expand sidebar' : 'Collapse sidebar'}
                onClick={() => setSidebarCollapsed((c) => !c)}
              >
                {sidebarCollapsed ? '»' : '«'}
              </button>
            )}
          </div>

          {filago.auth.tenant && (
            <div className="fg-tenant-switcher" aria-label="Workspace switcher">
              <strong style={{ fontSize: '0.875rem' }}>{filago.auth.tenant.name}</strong>
              {filago.auth.tenants && filago.auth.tenants.length > 1 && (
                <select
                  aria-label="Switch tenant"
                  className="fg-fo-input"
                  value={filago.auth.tenant.slug}
                  onChange={(e) => {
                    const url = `${filago.panel.path}/${e.target.value}`;
                    if (onNavigate) onNavigate(url);
                    else window.location.assign(url);
                  }}
                >
                  {filago.auth.tenants.map((t) => (
                    <option key={t.id} value={t.slug}>
                      {t.name}
                    </option>
                  ))}
                </select>
              )}
            </div>
          )}

          <RenderHookSlot
            slot="panels::sidebar.nav.start"
            entries={filago.render_hooks?.['panels::sidebar.nav.start']}
          />

          <nav style={{ display: 'flex', flexDirection: 'column', gap: '1rem', flex: 1 }}>
            {filago.navigation.map((group, gIdx) => (
              <div key={group.group ?? `group-${gIdx}`}>
                {group.group && !sidebarCollapsed && (
                  <div style={{ fontSize: '0.75rem', fontWeight: 600, opacity: 0.7, marginBottom: '0.35rem' }}>
                    {group.group}
                  </div>
                )}
                <ul style={{ listStyle: 'none', padding: 0, margin: 0, display: 'flex', flexDirection: 'column', gap: '0.25rem' }}>
                  {group.items.map((item) => (
                    <li key={item.url}>
                      <a
                        href={item.url}
                        aria-current={item.active ? 'page' : undefined}
                        onClick={(e) => navigate(e, item.url)}
                        style={{
                          display: 'flex',
                          alignItems: 'center',
                          justifyContent: 'space-between',
                          padding: '0.5rem 0.75rem',
                          borderRadius: '0.5rem',
                          textDecoration: 'none',
                          color: 'inherit',
                          fontWeight: item.active ? 600 : 400,
                          backgroundColor: item.active ? 'var(--fg-surface-muted)' : 'transparent',
                        }}
                      >
                        <span>{item.label}</span>
                        {item.badge && (
                          <span className="fg-ta-badge" data-color={item.badge.color ?? 'primary'}>
                            {item.badge.label}
                          </span>
                        )}
                      </a>
                    </li>
                  ))}
                </ul>
              </div>
            ))}
          </nav>

          <RenderHookSlot
            slot="panels::sidebar.nav.end"
            entries={filago.render_hooks?.['panels::sidebar.nav.end']}
          />
        </aside>
      )}

      <div className="fg-main">
        <header className="fg-topbar">
          <div style={{ display: 'flex', alignItems: 'center', gap: '0.75rem' }}>
            <RenderHookSlot
              slot="panels::topbar.start"
              entries={filago.render_hooks?.['panels::topbar.start']}
            />
            {filago.panel.layout.top_navigation && (
              <strong>{filago.panel.brand_name}</strong>
            )}
            {filago.panel.layout.top_navigation && (
              <nav aria-label="Panel navigation" style={{ display: 'flex', gap: '1rem', flexWrap: 'wrap' }}>
                {filago.navigation.flatMap((group) =>
                  group.items.map((item) => (
                    <a
                      key={item.url}
                      href={item.url}
                      aria-current={item.active ? 'page' : undefined}
                      onClick={(e) => navigate(e, item.url)}
                      style={{ fontWeight: item.active ? 600 : 400 }}
                    >
                      {item.label}
                    </a>
                  )),
                )}
              </nav>
            )}
            {filago.breadcrumbs && filago.breadcrumbs.length > 0 && (
              <nav aria-label="Breadcrumb">
                <ol style={{ display: 'flex', gap: '0.5rem', listStyle: 'none', padding: 0, margin: 0, fontSize: '0.875rem' }}>
                  {filago.breadcrumbs.map((bc, idx) => (
                    <li key={`${bc.label}-${idx}`}>
                      {bc.url ? (
                        <a href={bc.url} onClick={(e) => navigate(e, bc.url!)}>
                          {bc.label}
                        </a>
                      ) : (
                        <span>{bc.label}</span>
                      )}
                    </li>
                  ))}
                </ol>
              </nav>
            )}
          </div>

          <div style={{ display: 'flex', alignItems: 'center', gap: '0.75rem' }}>
            {filago.panel.global_search_url && (
              <button
                type="button"
                className="fg-ac-btn"
                aria-label="Open global search"
                onClick={() => setSearchOpen(true)}
              >
                Search (⌘K)
              </button>
            )}
            <button
              type="button"
              className="fg-ac-btn"
              aria-label="Toggle color mode"
              onClick={() => setTheme((t) => (t === 'dark' ? 'light' : 'dark'))}
            >
              {theme === 'dark' ? 'Light' : 'Dark'}
            </button>
            <button
              type="button"
              className="fg-ac-btn"
              aria-label="Open notifications"
              onClick={() => setDrawerOpen((o) => !o)}
            >
              Notifications ({allNotifications.length})
            </button>
            <RenderHookSlot
              slot="panels::topbar.end"
              entries={filago.render_hooks?.['panels::topbar.end']}
            />
            {filago.auth.user && (
              <details style={{ position: 'relative' }}>
                <summary style={{ cursor: 'pointer', fontSize: '0.875rem', fontWeight: 500 }}>
                  {filago.auth.user.name}
                </summary>
                {filago.user_menu && filago.user_menu.length > 0 && (
                  <div className="fg-fo-section" style={{ position: 'absolute', right: 0, marginTop: '0.35rem', minWidth: '12rem', zIndex: 25 }}>
                    {filago.user_menu.map((item) =>
                      item.method === 'post' ? (
                        <button
                          key={item.label}
                          type="button"
                          className="fg-ac-btn"
                          style={{ width: '100%', justifyContent: 'flex-start', marginBottom: '0.25rem' }}
                          onClick={async () => {
                            await fetch(item.url, {
                              method: 'POST',
                              credentials: 'same-origin',
                              headers: { Accept: 'application/json', ...csrfHeaders() },
                            });
                            window.location.reload();
                          }}
                        >
                          {item.label}
                        </button>
                      ) : (
                        <a
                          key={item.label}
                          href={item.url}
                          className="fg-ac-btn"
                          style={{ width: '100%', justifyContent: 'flex-start', marginBottom: '0.25rem' }}
                          onClick={(e) => navigate(e, item.url)}
                        >
                          {item.label}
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
          <nav aria-label={`${filago.cluster.title} navigation`} style={{ padding: '0.75rem 1.5rem', borderBottom: '1px solid var(--fg-border)', display: 'flex', gap: '1rem' }}>
            <strong>{filago.cluster.title}</strong>
            {filago.cluster.items.map((item) => (
              <a
                key={item.url}
                href={item.url}
                aria-current={item.active ? 'page' : undefined}
                onClick={(e) => navigate(e, item.url)}
              >
                {item.label}
              </a>
            ))}
          </nav>
        )}

        <main className="fg-content">
          <RenderHookSlot
            slot="panels::content.start"
            entries={filago.render_hooks?.['panels::content.start']}
          />

          {(title || headerActions) && (
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: '1.5rem', gap: '1rem' }}>
              {title && <h1 style={{ margin: 0, fontSize: '1.5rem', fontWeight: 700 }}>{title}</h1>}
              {headerActions && <div style={{ display: 'flex', gap: '0.5rem' }}>{headerActions}</div>}
            </div>
          )}

          {children}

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
          if (onNavigate) onNavigate(res.url);
          else window.location.assign(res.url);
        }}
      />

      <NotificationDrawer
        open={drawerOpen}
        notifications={allNotifications}
        onClose={() => setDrawerOpen(false)}
        onMarkAllRead={markAllRead}
      />
    </div>
  );
}
