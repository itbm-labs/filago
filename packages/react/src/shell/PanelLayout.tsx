import React, {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
} from 'react';
import {
  FilagoRequestError,
  createFilagoEndpoints,
  csrfHeaders,
  safeParseJson,
  subscribeFilagoReverb,
  type EchoLike,
  type Notification,
  type SearchResult,
  type SharedProps,
  type UserMenuItem,
} from '@filago/core';
import { FilagoIcon } from '../components/Icon.js';
import { Badge } from '../components/primitives.js';
import { TranslationsProvider, errorText, useTranslate } from '../i18n.js';
import { RenderHookSlot, useFilagoRouter } from '../registry.js';
import { buildThemeVariables } from '../utils/helpers.js';
import { useLatest } from '../utils/hooks.js';
import { matchesKeyBinding, useBindingLabel } from '../utils/keyBindings.js';
import { usePanelTheme, type Theme } from '../utils/theme.js';
import { GlobalSearch } from './GlobalSearch.js';
import { NotificationDrawer } from './NotificationDrawer.js';
import { Brand, Sidebar, TenantSwitcher, UserMenu } from './Sidebar.js';
import { Toasts } from './Toasts.js';
import { jobNotification, jobNotificationPrefix } from './jobNotification.js';
import {
  NavLink,
  ShellLink,
  ShellNavigationProvider,
  type ShellNavigation,
} from './navigation.js';
import { uniqueNotifications, useNotificationCentre } from './useNotificationCentre.js';

type RegisterUnsavedChanges = (id: string, dirty: boolean) => void;

const UnsavedChangesContext = createContext<RegisterUnsavedChanges | null>(null);

/** Tells the panel layout that this component has changes that are not saved. */
export function useRegisterUnsavedChanges(dirty: boolean): void {
  const register = useContext(UnsavedChangesContext);
  const id = useId();
  useEffect(() => {
    if (!register) return;
    register(id, dirty);
    return () => register(id, false);
  }, [register, id, dirty]);
}

export interface PanelLayoutProps {
  filago: SharedProps;
  title?: string;
  headerActions?: React.ReactNode;
  hasUnsavedChanges?: boolean;
  onNavigate?: (url: string) => void;
  onSearch?: (query: string) => Promise<SearchResult[]>;
  /** Notifications that show as toasts. */
  notifications?: Notification[];
  children: React.ReactNode;
}

const MAX_CONTENT_WIDTHS: Record<string, string> = {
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

function shellStyle({ colors, font, max_content_width }: SharedProps['panel']) {
  const style = { ...buildThemeVariables(colors) } as Record<string, string>;
  if (font) {
    style['--fg-font-family'] =
      `${font}, ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif`;
  }
  const width = max_content_width?.trim();
  if (width) style['--fg-max-content-width'] = MAX_CONTENT_WIDTHS[width.toLowerCase()] ?? width;
  return style as React.CSSProperties;
}

function useFavicon(url: string | undefined): void {
  useEffect(() => {
    if (!url) return;
    let link = document.querySelector<HTMLLinkElement>('link[rel~="icon"]');
    if (!link) {
      link = document.createElement('link');
      link.rel = 'icon';
      document.head.appendChild(link);
    }
    link.href = url;
  }, [url]);
}

/** The menus, search, notifications, and theme around a page of the panel. */
export function PanelLayout(props: PanelLayoutProps) {
  return (
    <TranslationsProvider
      translations={props.filago.panel.translations}
      locale={props.filago.panel.locale}
    >
      <Shell {...props} />
    </TranslationsProvider>
  );
}

function Shell({
  filago,
  title,
  headerActions,
  hasUnsavedChanges = false,
  onNavigate,
  onSearch,
  notifications = [],
  children,
}: PanelLayoutProps) {
  const { panel } = filago;
  const t = useTranslate();
  const router = useFilagoRouter();
  const [theme, toggleTheme] = usePanelTheme(panel.id, panel.dark_mode);
  const style = useMemo(() => shellStyle(panel), [panel]);
  useFavicon(panel.favicon);

  const [mobileNavOpen, setMobileNavOpen] = useState(false);
  const [searchOpen, setSearchOpen] = useState(false);
  const [drawerOpen, setDrawerOpen] = useState(false);
  // Notifications that arrive while the page is open
  const [received, setReceived] = useState<Notification[]>([]);
  const endpoints = useMemo(() => createFilagoEndpoints(panel, filago.auth), [panel, filago.auth]);
  const centre = useNotificationCentre(filago, endpoints);

  const dirtyIdsRef = useRef(new Set<string>());
  const registerUnsavedChanges = useCallback<RegisterUnsavedChanges>((id, dirty) => {
    if (dirty) dirtyIdsRef.current.add(id);
    else dirtyIdsRef.current.delete(id);
  }, []);

  const confirmLeaving = () => {
    const isDirty = hasUnsavedChanges || dirtyIdsRef.current.size > 0;
    return (
      !panel.unsaved_changes_alerts ||
      !isDirty ||
      window.confirm(
        t(
          'unsaved_changes_confirm',
          'You have unsaved changes. Are you sure you want to leave this page?',
        ),
      )
    );
  };
  const navigate = (url: string) => (onNavigate ? onNavigate(url) : router.visit(url));
  const visit = (url: string) => {
    if (!confirmLeaving()) return;
    setMobileNavOpen(false);
    navigate(url);
  };
  const post = async (item: UserMenuItem) => {
    if (!confirmLeaving()) return;
    try {
      const res = await fetch(item.url, {
        method: 'POST',
        credentials: 'same-origin',
        headers: { Accept: 'application/json', ...csrfHeaders() },
      });
      const body = await safeParseJson<{ redirect_url: string }>(res);
      if (!res.ok) throw new FilagoRequestError(item.label, body, res.status);
      if (res.redirected) navigate(res.url);
      else if (body.redirect_url) navigate(body.redirect_url);
      else router.reload();
    } catch (err) {
      const failure: Notification = {
        id: `fg_menu_error_${Date.now()}`,
        status: 'danger',
        title: errorText(t, err),
      };
      setReceived((prev) => [failure, ...prev]);
    }
  };
  const shellNavigation: ShellNavigation = {
    visit,
    prefetch: (url) => {
      if (panel.layout.spa_prefetch) router.prefetch?.(url);
    },
    post: (item) => void post(item),
  };

  const { receive } = centre;
  const translateRef = useLatest(t);
  const { user_channel, panel_channel } = panel.reverb;
  useEffect(() => {
    const echo = (globalThis as { Echo?: EchoLike }).Echo;
    if (!echo) return;
    return subscribeFilagoReverb(
      echo,
      { user_channel, panel_channel },
      {
        onResourceChanged: ({ reload_targets }) =>
          router.reload({ only: reload_targets?.length ? reload_targets : undefined }),
        onJobProgress: (job) => {
          const isOther = ({ id }: Notification) => !id.startsWith(jobNotificationPrefix(job));
          setReceived((prev) => [
            jobNotification(translateRef.current, job),
            ...prev.filter(isOther),
          ]);
        },
        onNotificationReceived: ({ notification }) => {
          setReceived((prev) => uniqueNotifications([notification, ...prev]));
          receive(notification);
        },
      },
    );
  }, [user_channel, panel_channel, router, receive, translateRef]);

  const canSearch = Boolean(panel.global_search_url || onSearch);
  const searchBindings = panel.global_search_key_bindings?.length
    ? panel.global_search_key_bindings
    : ['mod+k'];
  useSearchShortcut(canSearch ? searchBindings : [], () => setSearchOpen((open) => !open));

  const showNavigation = panel.layout.navigation !== false;
  const showSidebar = showNavigation && !panel.layout.top_navigation;
  const toasts = uniqueNotifications([
    ...received,
    ...(filago.flash_notifications ?? []),
    ...notifications,
  ]);
  const hook = (slot: string) => (
    <RenderHookSlot slot={slot} entries={filago.render_hooks?.[slot]} />
  );

  return (
    <UnsavedChangesContext.Provider value={registerUnsavedChanges}>
      <ShellNavigationProvider value={shellNavigation}>
        <div
          className="fg-shell"
          dir={panel.dir}
          lang={panel.locale}
          data-fg-theme={theme}
          data-top-nav={String(panel.layout.top_navigation)}
          style={style}
        >
          {showSidebar && mobileNavOpen && (
            <div
              className="fg-sidebar-backdrop"
              aria-hidden="true"
              onClick={() => setMobileNavOpen(false)}
            />
          )}
          {showSidebar && (
            <Sidebar filago={filago} dark={theme === 'dark'} mobileOpen={mobileNavOpen} />
          )}

          <div className="fg-main">
            {panel.layout.topbar !== false && (
              <header className="fg-topbar">
                <div className="fg-topbar-start">
                  {showSidebar && (
                    <button
                      type="button"
                      className="fg-ac-btn fg-icon-btn fg-mobile-menu-btn"
                      aria-label={t('toggle_navigation', 'Show or hide the navigation menu')}
                      aria-expanded={mobileNavOpen}
                      onClick={() => setMobileNavOpen((open) => !open)}
                    >
                      <FilagoIcon name="heroicon-o-bars-3" size={20} />
                    </button>
                  )}
                  {hook('panels::topbar.start')}
                  {showNavigation && panel.layout.top_navigation && (
                    <TopNavigation filago={filago} theme={theme} />
                  )}
                  <Breadcrumbs items={filago.breadcrumbs ?? []} />
                </div>
                <div className="fg-topbar-end">
                  {canSearch && (
                    <SearchButton binding={searchBindings[0]} onClick={() => setSearchOpen(true)} />
                  )}
                  <button
                    type="button"
                    className="fg-ac-btn fg-icon-btn"
                    aria-label={
                      theme === 'dark'
                        ? t('light_mode', 'Switch to light mode')
                        : t('dark_mode', 'Switch to dark mode')
                    }
                    onClick={toggleTheme}
                  >
                    <FilagoIcon
                      name={theme === 'dark' ? 'heroicon-o-sun' : 'heroicon-o-moon'}
                      size={18}
                    />
                  </button>
                  {centre.enabled && (
                    <button
                      type="button"
                      className="fg-ac-btn fg-notif-btn"
                      aria-label={t('open_notifications', 'Open notifications (:count unread)', {
                        count: centre.unreadCount,
                      })}
                      onClick={() => {
                        setDrawerOpen(true);
                        void centre.refresh();
                      }}
                    >
                      <FilagoIcon name="heroicon-o-bell" size={18} />
                      {centre.unreadCount > 0 && <Badge>{centre.unreadCount}</Badge>}
                    </button>
                  )}
                  {hook('panels::topbar.end')}
                  <UserMenu filago={filago} />
                </div>
              </header>
            )}

            {filago.cluster && (
              <nav aria-label={filago.cluster.title} className="fg-cluster-bar">
                <strong>{filago.cluster.title}</strong>
                <div className="fg-cluster-items">
                  {(filago.cluster.items ?? []).map((item) => (
                    <NavLink key={item.url} item={item} />
                  ))}
                </div>
              </nav>
            )}

            <main className="fg-content">
              {hook('panels::content.start')}
              {hook('panels::page.start')}
              {(title || headerActions) && (
                <div className="fg-page-header">
                  {title && <h1 className="fg-page-title">{title}</h1>}
                  {headerActions && <div className="fg-page-actions">{headerActions}</div>}
                </div>
              )}
              <WithSubNavigation filago={filago}>{children}</WithSubNavigation>
              {hook('panels::page.end')}
              {hook('panels::content.end')}
              {hook('panels::footer')}
            </main>
          </div>

          <GlobalSearch
            open={searchOpen}
            searchUrl={panel.global_search_url}
            onSearch={onSearch}
            onClose={() => setSearchOpen(false)}
            onSelect={(result) => {
              setSearchOpen(false);
              visit(result.url);
            }}
          />
          <NotificationDrawer
            open={drawerOpen}
            notifications={centre.items}
            unreadCount={centre.unreadCount}
            onClose={() => setDrawerOpen(false)}
            onMarkRead={centre.markRead}
            onMarkAllRead={centre.markAllRead}
            onClear={centre.clear}
            onNavigate={visit}
          />
          <Toasts notifications={toasts} />
        </div>
      </ShellNavigationProvider>
    </UnsavedChangesContext.Provider>
  );
}

function useSearchShortcut(bindings: string[], onPress: () => void): void {
  const onPressRef = useLatest(onPress);
  const key = bindings.join('\n');
  useEffect(() => {
    if (!key) return;
    const onKeyDown = (event: KeyboardEvent) => {
      if (!key.split('\n').some((binding) => matchesKeyBinding(event, binding))) return;
      event.preventDefault();
      onPressRef.current();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [key, onPressRef]);
}

function SearchButton({ binding, onClick }: { binding: string; onClick: () => void }) {
  const t = useTranslate();
  const bindingLabel = useBindingLabel(binding);
  return (
    <button
      type="button"
      className="fg-ac-btn"
      aria-label={t('open_search', 'Open global search')}
      onClick={onClick}
    >
      <FilagoIcon name="heroicon-o-magnifying-glass" size={16} />
      <span className="fg-hide-sm">
        {t('search', 'Search')} ({bindingLabel})
      </span>
    </button>
  );
}

function TopNavigation({ filago, theme }: { filago: SharedProps; theme: Theme }) {
  const t = useTranslate();
  return (
    <>
      <Brand filago={filago} dark={theme === 'dark'} logoHeight="1.5rem" />
      <TenantSwitcher auth={filago.auth} />
      <nav aria-label={t('panel_navigation', 'Panel navigation')} className="fg-topnav-links">
        {(filago.navigation ?? [])
          .flatMap((group) => group.items ?? [])
          .map((item) => (
            <NavLink key={item.url} item={item} />
          ))}
      </nav>
    </>
  );
}

function Breadcrumbs({ items }: { items: NonNullable<SharedProps['breadcrumbs']> }) {
  const t = useTranslate();
  if (items.length === 0) return null;
  return (
    <nav aria-label={t('breadcrumbs', 'Breadcrumbs')}>
      <ol className="fg-breadcrumbs">
        {items.map(({ label, url }, index) => (
          <li key={`${label}-${index}`} className="fg-breadcrumb-item">
            {index > 0 && <FilagoIcon name="heroicon-o-chevron-right" size={13} />}
            {url ? (
              <ShellLink href={url}>{label}</ShellLink>
            ) : (
              <span aria-current="page">{label}</span>
            )}
          </li>
        ))}
      </ol>
    </nav>
  );
}

function WithSubNavigation({
  filago,
  children,
}: {
  filago: SharedProps;
  children: React.ReactNode;
}) {
  const t = useTranslate();
  const items = filago.sub_navigation ?? [];
  const position = filago.panel.sub_navigation_position ?? 'start';
  if (items.length === 0) return children;
  const nav = (
    <nav
      className="fg-subnav"
      data-position={position}
      aria-label={t('record_navigation', 'Record navigation')}
    >
      <ul className="fg-subnav-list">
        {items.map((item) => (
          <li key={item.url}>
            <NavLink item={item} />
          </li>
        ))}
      </ul>
    </nav>
  );
  if (position === 'top') {
    return (
      <>
        {nav}
        {children}
      </>
    );
  }
  return (
    <div className="fg-content-with-subnav" data-position={position}>
      {position === 'start' && nav}
      <div className="fg-subnav-body">{children}</div>
      {position === 'end' && nav}
    </div>
  );
}
