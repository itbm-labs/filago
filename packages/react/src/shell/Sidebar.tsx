import React from 'react';
import type { NavGroup, SharedProps } from '@filago/core';
import { FilagoIcon } from '../components/Icon.js';
import { useTranslate } from '../i18n.js';
import { RenderHookSlot } from '../registry.js';
import { useStoredState } from '../utils/hooks.js';
import {
  DropdownMenu,
  MenuItems,
  NavLink,
  ShellLink,
  withDefaultItems,
} from './navigation.js';

/** The logo or name of the panel, which links to the start page of the current tenant. */
export function Brand({
  filago: { panel, auth },
  dark,
  logoHeight,
}: {
  filago: SharedProps;
  dark: boolean;
  logoHeight: string;
}) {
  const logo = (dark && panel.dark_mode_brand_logo) || panel.brand_logo;
  return (
    <ShellLink href={auth.tenant?.url || panel.path} className="fg-brand-link">
      {logo ? (
        <img
          src={logo}
          alt={panel.brand_name}
          style={{ height: panel.brand_logo_height || logoHeight }}
        />
      ) : (
        <span>{panel.brand_name}</span>
      )}
    </ShellLink>
  );
}

export function TenantSwitcher({
  auth,
  compact = false,
}: {
  auth: SharedProps['auth'];
  compact?: boolean;
}) {
  const t = useTranslate();
  const tenants = auth.tenants ?? [];
  const menu = withDefaultItems(auth.tenant_menu, [
    {
      label: t('tenant_profile', 'Workspace settings'),
      url: auth.tenant_profile_url,
      icon: 'heroicon-o-cog-6-tooth',
      method: 'get',
    },
    {
      label: t('tenant_billing', 'Billing'),
      url: auth.tenant_billing_url,
      icon: 'heroicon-o-credit-card',
      method: 'get',
    },
    {
      label: t('register_tenant', 'Register workspace'),
      url: auth.tenant_registration_url,
      icon: 'heroicon-o-plus',
      method: 'get',
    },
  ]);
  if (!auth.tenant && tenants.length === 0 && menu.length === 0) return null;

  const activeName = auth.tenant?.name ?? t('tenant', 'Workspace');
  const icon = <FilagoIcon name="heroicon-o-building-office" size={16} />;
  if (tenants.length === 0 && menu.length === 0) {
    return (
      <div className="fg-tenant-switcher" title={activeName}>
        {icon}
        {!compact && <strong style={{ fontSize: '0.875rem' }}>{activeName}</strong>}
      </div>
    );
  }
  return (
    <DropdownMenu
      className="fg-tenant-switcher"
      label={t('switch_tenant', 'Switch workspace: :name', { name: activeName })}
      triggerClassName="fg-ac-btn fg-tenant-trigger"
      trigger={
        <>
          <span className="fg-tenant-name">
            {icon}
            {!compact && <span className="fg-truncate">{activeName}</span>}
          </span>
          {!compact && <FilagoIcon name="heroicon-o-chevron-down" size={14} />}
        </>
      }
    >
      {(close) => (
        <div className="fg-dropdown-panel fg-fo-section">
          {tenants.length > 0 && (
            <div className="fg-dropdown-group">
              {tenants.map((tenant) => {
                const isCurrent = auth.tenant?.id === tenant.id;
                return (
                  <ShellLink
                    key={tenant.id}
                    href={tenant.url}
                    className="fg-dropdown-item"
                    data-active={String(isCurrent)}
                    aria-current={isCurrent ? 'true' : undefined}
                    onVisit={close}
                  >
                    <FilagoIcon
                      name={isCurrent ? 'heroicon-o-check' : 'heroicon-o-building-office'}
                      size={15}
                    />
                    <span>{tenant.name}</span>
                  </ShellLink>
                );
              })}
            </div>
          )}
          {menu.length > 0 && (
            <div className="fg-dropdown-group fg-dropdown-divider">
              <MenuItems items={menu} close={close} />
            </div>
          )}
        </div>
      )}
    </DropdownMenu>
  );
}

export function UserMenu({ filago: { auth, user_menu } }: { filago: SharedProps }) {
  const t = useTranslate();
  const { user } = auth;
  if (!user) return null;
  const items = withDefaultItems(user_menu, [
    {
      label: t('profile', 'Profile'),
      url: auth.profile_url,
      icon: 'heroicon-o-user',
      method: 'get',
    },
    {
      label: t('sign_out', 'Sign out'),
      url: auth.logout_url,
      icon: 'heroicon-o-arrow-right-on-rectangle',
      color: 'danger',
      method: 'post',
    },
  ]);
  return (
    <DropdownMenu
      className="fg-user-menu"
      label={t('user_menu', 'User menu: :name', { name: user.name })}
      triggerClassName="fg-user-trigger"
      trigger={
        <>
          {user.avatar_url ? (
            <img src={user.avatar_url} alt="" className="fg-avatar-sm" />
          ) : (
            <span className="fg-avatar-fallback">
              <FilagoIcon name="heroicon-o-user" size={15} />
            </span>
          )}
          <span className="fg-hide-sm">{user.name}</span>
          <FilagoIcon name="heroicon-o-chevron-down" size={14} />
        </>
      }
    >
      {(close) =>
        items.length > 0 && (
          <div className="fg-dropdown-panel fg-dropdown-end fg-fo-section">
            <MenuItems items={items} close={close} />
          </div>
        )
      }
    </DropdownMenu>
  );
}

function NavSection({
  group,
  compact,
  collapsed,
  onToggle,
}: {
  group: NavGroup;
  compact: boolean;
  collapsed: boolean;
  onToggle: () => void;
}) {
  const heading = (
    <>
      {group.icon && <FilagoIcon name={group.icon} size={15} />}
      <span>{group.group}</span>
    </>
  );
  const isCollapsed = collapsed && !compact;
  return (
    <div className="fg-nav-group">
      {group.group &&
        !compact &&
        (group.collapsible ? (
          <button
            type="button"
            className="fg-nav-group-btn"
            aria-expanded={!isCollapsed}
            onClick={onToggle}
          >
            <span className="fg-nav-group-label">{heading}</span>
            <FilagoIcon
              name={isCollapsed ? 'heroicon-o-chevron-right' : 'heroicon-o-chevron-down'}
              size={14}
            />
          </button>
        ) : (
          <div className="fg-nav-group-heading">{heading}</div>
        ))}
      {!isCollapsed && (
        <ul className="fg-nav-list">
          {(group.items ?? []).map((item) => (
            <li key={item.url}>
              <NavLink item={item} compact={compact} />
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

export function Sidebar({
  filago,
  dark,
  mobileOpen,
}: {
  filago: SharedProps;
  dark: boolean;
  mobileOpen: boolean;
}) {
  const t = useTranslate();
  const { panel, auth, navigation, render_hooks } = filago;
  // The browser keeps these choices, because each visit renders a new layout.
  const [collapsed, setCollapsed] = useStoredState(`fg_sidebar_${panel.id}`, false);
  const [toggledGroups, setToggledGroups] = useStoredState<Record<string, boolean>>(
    `fg_nav_groups_${panel.id}`,
    {},
  );
  // On a small screen the sidebar opens over the page, with all its labels.
  const compact = Boolean(panel.layout.sidebar_collapsible) && collapsed && !mobileOpen;

  return (
    <aside
      className="fg-sidebar"
      data-collapsed={String(compact)}
      data-mobile-open={String(mobileOpen)}
      aria-label={t('panel_navigation', 'Panel navigation')}
    >
      <div className="fg-sidebar-header">
        <Brand filago={filago} dark={dark} logoHeight="1.75rem" />
        {panel.layout.sidebar_collapsible && (
          <button
            type="button"
            className="fg-ac-btn fg-icon-btn"
            aria-label={
              compact
                ? t('expand_sidebar', 'Expand sidebar')
                : t('collapse_sidebar', 'Collapse sidebar')
            }
            onClick={() => setCollapsed(!collapsed)}
          >
            <FilagoIcon
              name={compact ? 'heroicon-o-chevron-right' : 'heroicon-o-chevron-left'}
              size={16}
            />
          </button>
        )}
      </div>

      <TenantSwitcher auth={auth} compact={compact} />
      <RenderHookSlot
        slot="panels::sidebar.nav.start"
        entries={render_hooks?.['panels::sidebar.nav.start']}
      />
      <nav className="fg-sidebar-nav" aria-label={t('primary_navigation', 'Primary navigation')}>
        {(navigation ?? []).map((group, index) => {
          const key = group.group ?? `group-${index}`;
          const isCollapsed = toggledGroups[key] ?? Boolean(group.collapsed);
          return (
            <NavSection
              key={key}
              group={group}
              compact={compact}
              collapsed={isCollapsed}
              onToggle={() => setToggledGroups({ ...toggledGroups, [key]: !isCollapsed })}
            />
          );
        })}
      </nav>
      <RenderHookSlot
        slot="panels::sidebar.nav.end"
        entries={render_hooks?.['panels::sidebar.nav.end']}
      />
    </aside>
  );
}
