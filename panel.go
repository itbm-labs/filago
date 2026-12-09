package filago

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/itbm-labs/filago/notify"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/security"
	"github.com/itbm-labs/filago/widget"
	"github.com/itbm-labs/filago/wire"
)

var (
	// ErrPanelAlreadyBooted is panicked if application code attempts to mutate a Panel after Boot().
	ErrPanelAlreadyBooted = errors.New("filago: cannot mutate panel after Boot()")
	// ErrDuplicateSlug is returned by Boot() if two resources or pages share the same slug.
	ErrDuplicateSlug = errors.New("filago: duplicate resource or page slug")
)

// Panel is an immutable-after-Boot() administration panel configuration and router host.
type Panel struct {
	id                        string
	path                      string
	domain                    string
	brandName                 string
	brandLogo                 string
	darkModeBrandLogo         string
	brandLogoHeight           string
	favicon                   string
	font                      string
	maxContentWidth           string
	viteTheme                 string
	locale                    string
	dir                       string
	darkMode                  string
	colors                    wire.ColorPalette
	layout                    wire.LayoutConfig
	subNavigationPosition     string
	unsavedChangesAlerts      bool
	databaseTransactions      bool
	databaseNotifications     bool
	notificationsPollInterval string
	strictAuthorization       bool
	globalSearchKeyBindings   []string
	loginOn                   bool
	registrationOn            bool
	passwordResetOn           bool
	emailVerificationOn       bool
	profileOn                 bool
	mfaOn                     bool
	searchOn                  bool

	userResolver UserResolver
	authProvider AuthProvider
	tenant       TenantProvider
	signer       ContextSigner
	uploadStager schema.TempUploadStager
	broadcaster  notify.Broadcaster
	translator   Translator
	middleware   []Middleware

	clusters         []Cluster
	clusterMap       map[string]Cluster
	resources        []RegisteredResource
	resourceMap      map[string]RegisteredResource
	pages            []Page
	pageMap          map[string]Page
	widgets          []widget.Widget
	userMenuItems    []wire.UserMenuItem
	tenantMenuItems  []wire.UserMenuItem
	navigationItems  []wire.NavItem
	navigationGroups map[string]NavGroupConfig
	plugins          []Plugin
	renderHooks      map[string][]RenderHookFunc

	rateLimitOnce sync.Once
	rateLimiter   *memoryRateLimiter

	booted atomic.Bool
}

// NewPanel creates a Panel builder with Filament-inspired defaults.
func NewPanel(id string) *Panel {
	return &Panel{
		id:        id,
		path:      "/" + strings.Trim(id, "/"),
		brandName: "Filago",
		locale:    "en",
		dir:       "ltr",
		darkMode:  "system",
		searchOn:  true,
		colors: wire.ColorPalette{
			Primary: "amber",
			Danger:  "rose",
			Success: "emerald",
			Warning: "amber",
			Info:    "sky",
			Gray:    "zinc",
		},
		layout: wire.LayoutConfig{
			SidebarCollapsible: true,
			SPAPrefetch:        true,
		},
		broadcaster:      notify.NewLaravelBroadcaster(),
		translator:       NewMapTranslator(),
		clusterMap:       make(map[string]Cluster),
		resourceMap:      make(map[string]RegisteredResource),
		pageMap:          make(map[string]Page),
		navigationGroups: make(map[string]NavGroupConfig),
		renderHooks:      make(map[string][]RenderHookFunc),
	}
}

func (p *Panel) assertMutable() {
	if p.booted.Load() {
		panic(ErrPanelAlreadyBooted)
	}
}

// Read-only accessors (safe after Boot()).
func (p *Panel) ID() string                            { return p.id }
func (p *Panel) Path() string                          { return p.path }
func (p *Panel) Domain() string                        { return p.domain }
func (p *Panel) DatabaseTransactionsEnabled() bool     { return p.databaseTransactions }
func (p *Panel) StrictAuthorizationEnabled() bool      { return p.strictAuthorization }
func (p *Panel) Signer() ContextSigner                 { return p.signer }
func (p *Panel) UploadStager() schema.TempUploadStager { return p.uploadStager }
func (p *Panel) Broadcaster() notify.Broadcaster       { return p.broadcaster }
func (p *Panel) TenantProvider() TenantProvider        { return p.tenant }
func (p *Panel) AuthProvider() AuthProvider            { return p.authProvider }
func (p *Panel) WidgetsList() []widget.Widget          { return p.widgets }
func (p *Panel) IsBooted() bool                        { return p.booted.Load() }

// ResourceBySlug looks up a registered resource after Boot().
func (p *Panel) ResourceBySlug(slug string) (RegisteredResource, bool) {
	r, ok := p.resourceMap[strings.Trim(slug, "/")]
	return r, ok
}

// Fluent configuration methods (must be called before Boot()).

func (p *Panel) SetPath(path string) *Panel {
	p.assertMutable()
	p.path = "/" + strings.Trim(path, "/")
	return p
}

func (p *Panel) SetDomain(domain string) *Panel {
	p.assertMutable()
	p.domain = domain
	return p
}

func (p *Panel) BrandName(name string) *Panel {
	p.assertMutable()
	p.brandName = name
	return p
}

func (p *Panel) BrandLogo(url string) *Panel {
	p.assertMutable()
	p.brandLogo = url
	return p
}

func (p *Panel) DarkModeBrandLogo(url string) *Panel {
	p.assertMutable()
	p.darkModeBrandLogo = url
	return p
}

func (p *Panel) BrandLogoHeight(height string) *Panel {
	p.assertMutable()
	p.brandLogoHeight = strings.TrimSpace(height)
	return p
}

func (p *Panel) Favicon(url string) *Panel {
	p.assertMutable()
	p.favicon = url
	return p
}

func (p *Panel) Font(family string) *Panel {
	p.assertMutable()
	p.font = strings.TrimSpace(family)
	return p
}

func (p *Panel) MaxContentWidth(width string) *Panel {
	p.assertMutable()
	p.maxContentWidth = strings.TrimSpace(width)
	return p
}

func (p *Panel) ViteTheme(entry string) *Panel {
	p.assertMutable()
	p.viteTheme = entry
	return p
}

func (p *Panel) DarkMode(mode string) *Panel {
	p.assertMutable()
	p.darkMode = mode
	return p
}

func (p *Panel) Colors(palette wire.ColorPalette) *Panel {
	p.assertMutable()
	p.colors = palette
	return p
}

func (p *Panel) Locale(locale, dir string) *Panel {
	p.assertMutable()
	p.locale = locale
	if dir != "rtl" {
		dir = "ltr"
	}
	p.dir = dir
	return p
}

// Translator configures a custom localization Translator for panel validation and UI strings.
func (p *Panel) Translator(t Translator) *Panel {
	p.assertMutable()
	p.translator = t
	return p
}

// Translations registers or overrides localized messages for locale on the panel's MapTranslator.
func (p *Panel) Translations(locale string, messages map[string]string) *Panel {
	p.assertMutable()
	mt, ok := p.translator.(*MapTranslator)
	if !ok || mt == nil {
		mt = NewMapTranslator()
		p.translator = mt
	}
	mt.Add(locale, messages)
	return p
}

// StrictAuthorization enforces default-deny when a Resource has no explicit Policy()
// (matching Filament's ->strictAuthorization()).
func (p *Panel) StrictAuthorization(enabled ...bool) *Panel {
	p.assertMutable()
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	p.strictAuthorization = v
	return p
}

// Topbar shows or hides the panel topbar chrome.
func (p *Panel) Topbar(enabled bool) *Panel {
	p.assertMutable()
	v := enabled
	p.layout.Topbar = &v
	return p
}

// Navigation shows or hides the primary navigation sidebar/menu.
func (p *Panel) Navigation(enabled bool) *Panel {
	p.assertMutable()
	v := enabled
	p.layout.Navigation = &v
	return p
}

// GlobalSearchKeyBindings customizes keyboard shortcuts that open Global Search (e.g., "mod+k", "/").
func (p *Panel) GlobalSearchKeyBindings(bindings ...string) *Panel {
	p.assertMutable()
	p.globalSearchKeyBindings = append([]string(nil), bindings...)
	return p
}

func (p *Panel) TopNavigation(enabled bool) *Panel {
	p.assertMutable()
	p.layout.TopNavigation = enabled
	return p
}

func (p *Panel) SidebarCollapsible(enabled bool) *Panel {
	p.assertMutable()
	p.layout.SidebarCollapsible = enabled
	return p
}

func (p *Panel) SPA(enabled ...bool) *Panel {
	p.assertMutable()
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	p.layout.SPAPrefetch = v
	return p
}

func (p *Panel) UnsavedChangesAlerts(enabled ...bool) *Panel {
	p.assertMutable()
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	p.unsavedChangesAlerts = v
	return p
}

func (p *Panel) DatabaseTransactions(enabled ...bool) *Panel {
	p.assertMutable()
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	p.databaseTransactions = v
	return p
}

func (p *Panel) GlobalSearch(enabled bool) *Panel {
	p.assertMutable()
	p.searchOn = enabled
	return p
}

func (p *Panel) Login() *Panel {
	p.assertMutable()
	p.loginOn = true
	return p
}

func (p *Panel) Registration() *Panel {
	p.assertMutable()
	p.registrationOn = true
	return p
}

func (p *Panel) PasswordReset() *Panel {
	p.assertMutable()
	p.passwordResetOn = true
	return p
}

func (p *Panel) EmailVerification() *Panel {
	p.assertMutable()
	p.emailVerificationOn = true
	return p
}

func (p *Panel) Profile() *Panel {
	p.assertMutable()
	p.profileOn = true
	return p
}

func (p *Panel) MFA() *Panel {
	p.assertMutable()
	p.mfaOn = true
	return p
}

func (p *Panel) UserResolver(fn UserResolver) *Panel {
	p.assertMutable()
	p.userResolver = fn
	return p
}

// WithAuthProvider attaches a native AuthProvider powering panel login, logout,
// registration, password reset, email verification, profile, and MFA routes.
func (p *Panel) WithAuthProvider(provider AuthProvider) *Panel {
	p.assertMutable()
	p.authProvider = provider
	return p
}

func (p *Panel) Tenant(provider TenantProvider) *Panel {
	p.assertMutable()
	p.tenant = provider
	return p
}

// SubNavigationPosition configures where record/cluster sub-navigation renders ("start" | "end" | "top").
func (p *Panel) SubNavigationPosition(pos string) *Panel {
	p.assertMutable()
	switch strings.ToLower(strings.TrimSpace(pos)) {
	case "start", "end", "top":
		p.subNavigationPosition = strings.ToLower(strings.TrimSpace(pos))
	}
	return p
}

// DatabaseNotifications enables the database notification bell drawer and optional polling interval (e.g. "30s").
func (p *Panel) DatabaseNotifications(enabled bool, pollInterval ...string) *Panel {
	p.assertMutable()
	p.databaseNotifications = enabled
	if len(pollInterval) > 0 {
		p.notificationsPollInterval = strings.TrimSpace(pollInterval[0])
	}
	return p
}

func (p *Panel) ContextSigner(signer ContextSigner) *Panel {
	p.assertMutable()
	p.signer = signer
	return p
}

func (p *Panel) WithUploadStager(stager schema.TempUploadStager) *Panel {
	p.assertMutable()
	p.uploadStager = stager
	return p
}

func (p *Panel) WithBroadcaster(b notify.Broadcaster) *Panel {
	p.assertMutable()
	p.broadcaster = b
	return p
}

func (p *Panel) Middleware(mw ...Middleware) *Panel {
	p.assertMutable()
	p.middleware = append(p.middleware, mw...)
	return p
}

func (p *Panel) Clusters(clusters ...Cluster) *Panel {
	p.assertMutable()
	p.clusters = append(p.clusters, clusters...)
	return p
}

func (p *Panel) Resources(res ...RegisteredResource) *Panel {
	p.assertMutable()
	p.resources = append(p.resources, res...)
	return p
}

func (p *Panel) Pages(pages ...Page) *Panel {
	p.assertMutable()
	p.pages = append(p.pages, pages...)
	return p
}

func (p *Panel) Widgets(widgets ...widget.Widget) *Panel {
	p.assertMutable()
	p.widgets = append(p.widgets, widgets...)
	return p
}

func (p *Panel) UserMenuItems(items ...wire.UserMenuItem) *Panel {
	p.assertMutable()
	p.userMenuItems = append(p.userMenuItems, items...)
	return p
}

// TenantMenuItems appends custom items to the multi-tenant workspace dropdown menu.
func (p *Panel) TenantMenuItems(items ...wire.UserMenuItem) *Panel {
	p.assertMutable()
	p.tenantMenuItems = append(p.tenantMenuItems, items...)
	return p
}

// NavigationItems appends static or external navigation links to the panel navigation.
func (p *Panel) NavigationItems(items ...wire.NavItem) *Panel {
	p.assertMutable()
	p.navigationItems = append(p.navigationItems, items...)
	return p
}

// NavigationGroups configures icons, collapsibility, collapsed defaults, and ordering for navigation groups.
func (p *Panel) NavigationGroups(groups ...NavGroupConfig) *Panel {
	p.assertMutable()
	for _, g := range groups {
		if g.Label != "" {
			p.navigationGroups[g.Label] = g
		}
	}
	return p
}

func (p *Panel) Plugins(plugins ...Plugin) *Panel {
	p.assertMutable()
	p.plugins = append(p.plugins, plugins...)
	return p
}

func (p *Panel) RenderHook(slot string, fn RenderHookFunc) *Panel {
	p.assertMutable()
	p.renderHooks[slot] = append(p.renderHooks[slot], fn)
	return p
}

// Boot runs all plugin Register hooks, validates slug uniqueness, ensures default
// HMAC ContextSigner, freezes Panel permanently, and invokes plugin Boot hooks.
func (p *Panel) Boot() error {
	if p.booted.Load() {
		return nil
	}

	for _, plugin := range p.plugins {
		if err := plugin.Register(p); err != nil {
			return fmt.Errorf("filago: plugin %q register failed: %w", plugin.ID(), err)
		}
	}

	if p.signer == nil {
		secret := []byte(strings.TrimSpace(os.Getenv("FILAGO_SIGNING_KEY")))
		if len(secret) == 0 {
			secret = make([]byte, 32)
			if _, err := rand.Read(secret); err != nil {
				return fmt.Errorf("filago: generate default signing key: %w", err)
			}
		}
		p.signer = security.MustHMACSigner(secret)
	}

	for _, c := range p.clusters {
		slug := strings.Trim(c.Slug, "/")
		p.clusterMap[slug] = c
	}

	for _, res := range p.resources {
		slug := strings.Trim(res.Slug(), "/")
		if _, exists := p.resourceMap[slug]; exists {
			return fmt.Errorf("%w: %s", ErrDuplicateSlug, slug)
		}
		p.resourceMap[slug] = res
	}

	for _, page := range p.pages {
		slug := strings.Trim(page.Slug(), "/")
		if _, exists := p.pageMap[slug]; exists {
			return fmt.Errorf("%w: %s", ErrDuplicateSlug, slug)
		}
		p.pageMap[slug] = page
	}

	for _, c := range p.clusters {
		slug := strings.Trim(c.Slug, "/")
		if slug == "" {
			continue
		}
		if _, exists := p.resourceMap[slug]; exists {
			return fmt.Errorf("%w: cluster %s conflicts with a resource", ErrDuplicateSlug, slug)
		}
		if _, exists := p.pageMap[slug]; exists {
			return fmt.Errorf("%w: cluster %s conflicts with a page", ErrDuplicateSlug, slug)
		}
	}

	p.booted.Store(true)

	for _, plugin := range p.plugins {
		if err := plugin.Boot(p); err != nil {
			return fmt.Errorf("filago: plugin %q boot failed: %w", plugin.ID(), err)
		}
	}

	return nil
}
