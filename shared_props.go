package filago

import (
	"fmt"
	"slices"

	"go.laravel.com/web"

	"github.com/itbm-labs/filago/internal/report"
	"github.com/itbm-labs/filago/notify"
	"github.com/itbm-labs/filago/wire"
)

// buildSharedProps returns the props that every page of the panel gets.
func (p *Panel) buildSharedProps(r *web.Request, user PanelUser, tenant Tenant) wire.SharedProps {
	baseURL := p.activeBaseURL(tenant)
	// A page without a tenant in a multi-tenant panel, which is the page that registers a
	// tenant, cannot link to the pages and endpoints of a tenant.
	hasPages := p.tenant == nil || tenant != nil
	tenantID := ""
	var tenantSummary *wire.TenantSummary
	var userTenants []wire.TenantSummary

	if tenant != nil {
		tenantID = tenant.TenantID()
		summary := p.tenantSummary(r, tenant)
		tenantSummary = &summary
		tenants, err := p.tenant.UserTenants(r.Context(), user)
		if err != nil {
			report.Error(r.Context(), fmt.Errorf("filago: list tenants: %w", err))
		}
		for _, t := range tenants {
			userTenants = append(userTenants, p.tenantSummary(r, t))
		}
	}

	reverbCfg := wire.ReverbConfig{
		UserChannel:  notify.UserChannel(p.id, tenantID, user.FilagoID()),
		PanelChannel: notify.PanelChannel(p.id, tenantID),
	}

	hooks := make(map[string][]wire.RenderHookEntry, len(p.renderHooks))
	for slot, fns := range p.renderHooks {
		for _, fn := range fns {
			if entry, ok := fn(r.Context()); ok {
				hooks[slot] = append(hooks[slot], entry)
			}
		}
	}

	searchURL := ""
	if p.searchOn && hasPages {
		searchURL = baseURL + "/_search"
	}

	unreadCount := 0
	if p.databaseNotifications && hasPages && hasDatabase(r.Context()) {
		count, err := notify.CountUnread(r.Context(), user.FilagoID(), tenantID)
		if err != nil {
			report.Error(r.Context(), err)
		}
		unreadCount = count
	}

	authProps := wire.AuthProps{
		User: &wire.UserSummary{
			ID:        user.FilagoID(),
			Name:      user.FilagoName(),
			AvatarURL: user.FilagoAvatarURL(),
		},
		Tenant:     tenantSummary,
		Tenants:    userTenants,
		TenantMenu: p.translatedMenu(p.tenantMenuItems),
	}
	if _, ok := p.tenant.(TenantRegistrar); ok {
		authProps.TenantRegistrationURL = p.tenantRegistrationURL()
	}
	if tenant != nil {
		if _, ok := p.tenant.(TenantProfileProvider); ok {
			authProps.TenantProfileURL = baseURL + "/tenant-profile"
		}
		if bp, ok := p.tenant.(TenantBillingProvider); ok {
			authProps.TenantBillingURL = bp.BillingURL(r.Context(), tenant)
		}
	}
	if p.profileOn && hasPages {
		authProps.ProfileURL = baseURL + "/profile"
	}
	if p.canSignOut() {
		authProps.LogoutURL = p.path + "/logout"
	}

	nav := []wire.NavGroup{}
	var subNav []wire.NavItem
	var breadcrumbs []wire.Breadcrumb
	var cluster *wire.ClusterNav
	formBaseURL := p.tenantRegistrationURL()
	if hasPages {
		nav = append(nav, p.buildNavigation(r, user, baseURL)...)
		subNav = p.buildSubNavigation(r, user)
		breadcrumbs = p.buildBreadcrumbs(r, baseURL)
		cluster = p.buildActiveCluster(r, user, baseURL)
		formBaseURL = baseURL
	}

	return wire.SharedProps{
		WireVersion: wire.Version,
		Panel: wire.PanelConfig{
			ID:                        p.id,
			Path:                      p.path,
			BrandName:                 p.brandName,
			BrandLogo:                 p.brandLogo,
			DarkModeBrandLogo:         p.darkModeBrandLogo,
			BrandLogoHeight:           p.brandLogoHeight,
			Favicon:                   p.favicon,
			Font:                      p.font,
			MaxContentWidth:           p.maxContentWidth,
			ViteTheme:                 p.viteTheme,
			Locale:                    p.locale,
			Dir:                       p.dir,
			DarkMode:                  p.darkMode,
			Colors:                    p.colors,
			Layout:                    p.layout,
			SubNavigationPosition:     p.subNavigationPosition,
			UnsavedChangesAlerts:      p.unsavedChangesAlerts,
			DatabaseNotifications:     p.databaseNotifications && hasPages,
			NotificationsPollInterval: p.notificationsPollInterval,
			UnreadNotificationsCount:  unreadCount,
			GlobalSearchURL:           searchURL,
			GlobalSearchKeyBindings:   p.globalSearchKeyBindings,
			UploadStageURL:            formBaseURL + "/_uploads/stage",
			AuthURLs:                  p.authURLConfig(baseURL),
			Translations:              p.uiTranslations(),
			Reverb:                    reverbCfg,
		},
		Auth:               authProps,
		Navigation:         nav,
		SubNavigation:      subNav,
		UserMenu:           p.translatedMenu(p.userMenuItems),
		Breadcrumbs:        breadcrumbs,
		Cluster:            cluster,
		RenderHooks:        hooks,
		FlashNotifications: notify.FlashNotifications(r),
	}
}

func (p *Panel) translatedMenu(items []wire.UserMenuItem) []wire.UserMenuItem {
	items = slices.Clone(items)
	for i := range items {
		items[i].Label = p.text(items[i].Label)
	}
	return items
}
