// Package filagotest provides an ergonomic in-memory testing DSL built on
// go.laravel.com/laraveltest for verifying Filago Panels, Resources, Schemas,
// Tables, Actions, Widgets, Uploads, and Notifications under `go test -race`.
package filagotest

import (
	"cmp"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/inertia"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/itbm-labs/filago"
	"github.com/itbm-labs/filago/wire"
)

// Harness drives a booted Filago Panel inside an isolated in-memory Laravel Go app.
type Harness struct {
	t      testing.TB
	panel  *filago.Panel
	client *laraveltest.Client

	mu       sync.RWMutex
	user     filago.PanelUser
	tenant   string
	basePath string
}

// Option customizes a filagotest Harness.
type Option func(*harnessConfig)

type harnessConfig struct {
	laravelOpts []laraveltest.Option
	migrations  bool
	useSQLite   bool
}

// WithLaravelOptions forwards options such as laraveltest.RefreshDatabase or laraveltest.FakeDisk.
func WithLaravelOptions(opts ...laraveltest.Option) Option {
	return func(c *harnessConfig) {
		c.laravelOpts = append(c.laravelOpts, opts...)
	}
}

// WithMigrations enables Filago's built-in database migrations inside the test app.
func WithMigrations() Option {
	return func(c *harnessConfig) {
		c.migrations = true
	}
}

// WithSQLite configures an isolated in-memory SQLite database with laraveltest.RefreshDatabase.
func WithSQLite() Option {
	return func(c *harnessConfig) {
		c.useSQLite = true
	}
}

// New boots panel inside an isolated in-memory Laravel Go test application.
// Unless panel is already booted, New replaces its UserResolver with one that returns the
// ActingAs user first and then falls back to the panel's AuthProvider.
func New(t testing.TB, panel *filago.Panel, opts ...Option) *Harness {
	t.Helper()

	cfg := &harnessConfig{}
	for _, opt := range opts {
		opt(cfg)
	}

	h := &Harness{
		t:        t,
		panel:    panel,
		basePath: strings.TrimSuffix(panel.Path(), "/"),
	}

	if !panel.IsBooted() {
		ap := panel.AuthProvider()
		panel.UserResolver(func(r *web.Request) (filago.PanelUser, bool) {
			h.mu.RLock()
			u := h.user
			h.mu.RUnlock()
			if u != nil {
				return u, true
			}
			if ap != nil {
				return ap.ResolveUser(r)
			}
			return nil, false
		})
	}

	pkg := filago.Package(panel)
	if !cfg.migrations {
		pkg = pkg.WithoutMigrations()
	}

	appCfg := laraveltest.Config()
	appOpts := laravel.Options{
		Config:   appCfg,
		Packages: []laravel.Package{pkg},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(inertia.Middleware{})
		},
	}
	if cfg.useSQLite {
		appCfg.Database.URL = "sqlite::memory:"
		appOpts.Drivers = []db.Driver{sqlite.Driver}
		cfg.laravelOpts = append(cfg.laravelOpts, laraveltest.RefreshDatabase)
	}

	h.client = laraveltest.New(t, appOpts, cfg.laravelOpts...)
	return h
}

// Client exposes the underlying *laraveltest.Client for custom assertions or clock travel.
func (h *Harness) Client() *laraveltest.Client { return h.client }

// ActingAs authenticates subsequent test requests as user.
func (h *Harness) ActingAs(user filago.PanelUser) *Harness {
	h.mu.Lock()
	h.user = user
	h.mu.Unlock()
	return h
}

// Guest clears the authenticated user for subsequent requests.
func (h *Harness) Guest() *Harness {
	h.mu.Lock()
	h.user = nil
	h.mu.Unlock()
	return h
}

// Tenant sets the active tenant URL slug prefix for multi-tenant panels.
func (h *Harness) Tenant(slug string) *Harness {
	h.mu.Lock()
	h.tenant = strings.Trim(slug, "/")
	h.mu.Unlock()
	return h
}

func (h *Harness) prefix() string {
	h.mu.RLock()
	tenant := h.tenant
	h.mu.RUnlock()
	if tenant != "" {
		return h.basePath + "/" + tenant
	}
	return h.basePath
}

// recordPath returns the path of a record, relative to the panel. A key can contain a slash.
func recordPath(slug, recordKey string) string {
	return strings.Trim(slug, "/") + "/" + url.PathEscape(recordKey)
}

func (h *Harness) inertiaClient() *laraveltest.Client {
	return h.client.WithHeader("X-Inertia", "true")
}

// Visit performs an Inertia GET request to a path relative to the panel (+ tenant) root.
func (h *Harness) Visit(relPath string) *webtest.Response {
	h.t.Helper()
	p := h.prefix()
	if relPath != "" {
		p += "/" + strings.TrimPrefix(relPath, "/")
	}
	return h.inertiaClient().Get(p)
}

// VisitResource visits a Resource's Index page.
func (h *Harness) VisitResource(slug string) *webtest.Response {
	h.t.Helper()
	return h.Visit(slug)
}

// VisitCreate visits a Resource's Create page.
func (h *Harness) VisitCreate(slug string) *webtest.Response {
	h.t.Helper()
	return h.Visit(slug + "/create")
}

// VisitView visits a Resource's View (Infolist) page.
func (h *Harness) VisitView(slug, recordKey string) *webtest.Response {
	h.t.Helper()
	return h.Visit(recordPath(slug, recordKey))
}

// VisitEdit visits a Resource's Edit page.
func (h *Harness) VisitEdit(slug, recordKey string) *webtest.Response {
	h.t.Helper()
	return h.Visit(recordPath(slug, recordKey) + "/edit")
}

// VisitProfile visits the authenticated user's Profile page (`GET {base}/profile`).
func (h *Harness) VisitProfile() *webtest.Response {
	h.t.Helper()
	return h.Visit("profile")
}

// Login posts JSON credentials to `POST {panel}/login`.
func (h *Harness) Login(email, password string) *webtest.Response {
	h.t.Helper()
	return h.client.PostJSON(h.basePath+"/login", filago.LoginInput{
		Email:    email,
		Password: password,
	})
}

// Logout posts to `POST {panel}/logout` and clears any ActingAs override.
func (h *Harness) Logout() *webtest.Response {
	h.t.Helper()
	h.Guest()
	return h.client.PostJSON(h.basePath+"/logout", map[string]any{})
}

// StoreResource submits a JSON state payload to POST /{panel}/{slug}.
func (h *Harness) StoreResource(slug string, state map[string]any) *webtest.Response {
	h.t.Helper()
	return h.client.PostJSON(h.prefix()+"/"+strings.Trim(slug, "/"), map[string]any{"state": state})
}

// UpdateResource submits a JSON state payload to PUT /{panel}/{slug}/{recordKey}.
func (h *Harness) UpdateResource(slug, recordKey string, state map[string]any) *webtest.Response {
	h.t.Helper()
	return h.client.PutJSON(h.prefix()+"/"+recordPath(slug, recordKey), map[string]any{"state": state})
}

// DeleteResource sends DELETE /{panel}/{slug}/{recordKey}.
func (h *Harness) DeleteResource(slug, recordKey string) *webtest.Response {
	h.t.Helper()
	return h.client.DeleteJSON(h.prefix() + "/" + recordPath(slug, recordKey))
}

// GlobalSearch calls GET /{panel}/_search?q=...
func (h *Harness) GlobalSearch(query string) *webtest.Response {
	h.t.Helper()
	return h.client.GetJSON(h.prefix() + "/_search?q=" + url.QueryEscape(query))
}

// EvaluateSchema dispatches POST /{panel}/_schema/evaluate.
func (h *Harness) EvaluateSchema(req wire.SchemaEvalRequest) *webtest.Response {
	h.t.Helper()
	req.WireVersion = cmp.Or(req.WireVersion, wire.Version)
	return h.client.PostJSON(h.prefix()+"/_schema/evaluate", req)
}

// SearchOptions sends POST {base}/_schema/options with an auto-filled wire version.
func (h *Harness) SearchOptions(req wire.SchemaOptionsRequest) *webtest.Response {
	h.t.Helper()
	req.WireVersion = cmp.Or(req.WireVersion, wire.Version)
	return h.client.PostJSON(h.prefix()+"/_schema/options", req)
}

// ValidateWizardStep dispatches POST /{panel}/_schema/validate-step.
func (h *Harness) ValidateWizardStep(req wire.WizardValidateRequest) *webtest.Response {
	h.t.Helper()
	req.WireVersion = cmp.Or(req.WireVersion, wire.Version)
	return h.client.PostJSON(h.prefix()+"/_schema/validate-step", req)
}

// MutateCell dispatches PATCH /{panel}/_table/cell.
func (h *Harness) MutateCell(req wire.TableCellMutationRequest) *webtest.Response {
	h.t.Helper()
	req.WireVersion = cmp.Or(req.WireVersion, wire.Version)
	return h.client.PatchJSON(h.prefix()+"/_table/cell", req)
}

// FetchRelationTable fetches GET /{panel}/_relation/table for a parent resource's relation manager
// using a valid HMAC-signed context_token extracted from the parent record's View/Edit page.
func (h *Harness) FetchRelationTable(resourceSlug, recordKey, relationKey string, extraQuery ...string) *webtest.Response {
	h.t.Helper()
	tok := h.relationContextToken(resourceSlug, recordKey, relationKey)
	if tok == "" {
		return h.FetchRelationTableRaw(resourceSlug, recordKey, relationKey, extraQuery...)
	}
	return h.FetchRelationTableWithToken(tok, extraQuery...)
}

// FetchRelationTableWithToken fetches GET /{panel}/_relation/table with an explicit signed context_token.
func (h *Harness) FetchRelationTableWithToken(contextToken string, extraQuery ...string) *webtest.Response {
	h.t.Helper()
	return h.getRelationTable(url.Values{"context_token": {contextToken}}, extraQuery)
}

// FetchRelationTableRaw fetches GET /{panel}/_relation/table without a context_token (useful for
// verifying that unsigned requests are rejected with 403 Forbidden).
func (h *Harness) FetchRelationTableRaw(resourceSlug, recordKey, relationKey string, extraQuery ...string) *webtest.Response {
	h.t.Helper()
	return h.getRelationTable(url.Values{
		"resource": {strings.Trim(resourceSlug, "/")},
		"record":   {recordKey},
		"relation": {relationKey},
	}, extraQuery)
}

func (h *Harness) getRelationTable(query url.Values, extraQuery []string) *webtest.Response {
	h.t.Helper()
	u := h.prefix() + "/_relation/table?" + query.Encode()
	for _, extra := range extraQuery {
		if extra != "" {
			u += "&" + strings.TrimPrefix(extra, "?")
		}
	}
	return h.client.GetJSON(u)
}

func (h *Harness) relationContextToken(resourceSlug, recordKey, relationKey string) string {
	type relTab struct {
		Key   string            `json:"key"`
		Table wire.TablePayload `json:"table"`
	}
	for _, resp := range []*webtest.Response{
		h.VisitView(resourceSlug, recordKey),
		h.VisitEdit(resourceSlug, recordKey),
	} {
		if resp == nil || resp.Status != http.StatusOK {
			continue
		}
		var page struct {
			Props struct {
				RelationManagers []relTab `json:"relation_managers"`
			} `json:"props"`
		}
		if err := json.Unmarshal([]byte(resp.Body), &page); err != nil {
			continue
		}
		for _, tab := range page.Props.RelationManagers {
			if tab.Key == relationKey && tab.Table.ContextToken != "" {
				return tab.Table.ContextToken
			}
		}
	}
	return ""
}

// MountAction dispatches POST /{panel}/_action/mount.
func (h *Harness) MountAction(req wire.ActionMountRequest) *webtest.Response {
	h.t.Helper()
	req.WireVersion = cmp.Or(req.WireVersion, wire.Version)
	return h.client.PostJSON(h.prefix()+"/_action/mount", req)
}

// SubmitAction dispatches POST /{panel}/_action/submit.
func (h *Harness) SubmitAction(req wire.ActionSubmitRequest) *webtest.Response {
	h.t.Helper()
	req.WireVersion = cmp.Or(req.WireVersion, wire.Version)
	return h.client.PostJSON(h.prefix()+"/_action/submit", req)
}

// StageUpload uploads a file to POST /{panel}/_uploads/stage.
func (h *Harness) StageUpload(filename string, content []byte) *webtest.Response {
	h.t.Helper()
	return h.client.Upload(h.prefix()+"/_uploads/stage", nil, webtest.File{
		Field:   "file",
		Name:    filename,
		Content: content,
	})
}

// DeleteUpload sends DELETE /{panel}/_uploads/{token} to remove a staged temporary upload.
func (h *Harness) DeleteUpload(token string) *webtest.Response {
	h.t.Helper()
	return h.client.DeleteJSON(h.prefix() + "/_uploads/" + url.PathEscape(token))
}

// --- Domain Assertion Helpers ---

// AssertTableTotal asserts the TablePayload pagination total on a ResourceIndex response.
func AssertTableTotal(t testing.TB, res *webtest.Response, want int64) {
	t.Helper()
	res.AssertOK()
	tbl := res.Prop[wire.TablePayload]("table")
	if tbl.Pagination.Total != want {
		t.Fatalf("filagotest: table total = %d, want %d", tbl.Pagination.Total, want)
	}
}

// AssertValidationError asserts a 422 response containing an error message for fieldPath.
func AssertValidationError(t testing.TB, res *webtest.Response, fieldPath string) {
	t.Helper()
	if res.Status != http.StatusUnprocessableEntity {
		t.Fatalf("filagotest: expected 422 Unprocessable Entity, got %d (%s)", res.Status, res.Body)
	}
	body := res.JSON[map[string]any]()
	errs, ok := body["errors"].(map[string]any)
	if !ok {
		t.Fatalf("filagotest: expected errors map in response: %s", res.Body)
	}
	if _, has := errs[fieldPath]; !has {
		t.Fatalf("filagotest: expected validation error on %q, got %v", fieldPath, errs)
	}
}

// AssertActionOutcome asserts a 200 ActionSubmitResponse with the expected outcome type.
func AssertActionOutcome(t testing.TB, res *webtest.Response, wantType string) wire.ActionSubmitResponse {
	t.Helper()
	res.AssertOK()
	out := res.JSON[wire.ActionSubmitResponse]()
	if out.Outcome.Type != wantType {
		t.Fatalf("filagotest: action outcome = %q, want %q", out.Outcome.Type, wantType)
	}
	return out
}

// AssertNotificationTitle asserts that an ActionSubmitResponse emitted a notification with title.
func AssertNotificationTitle(t testing.TB, resp wire.ActionSubmitResponse, wantTitle string) {
	t.Helper()
	for _, n := range resp.Outcome.Notifications {
		if n.Title == wantTitle {
			return
		}
	}
	t.Fatalf("filagotest: expected notification title %q, got %+v", wantTitle, resp.Outcome.Notifications)
}

// TableToken extracts table.context_token from an Inertia ResourceIndex response.
func TableToken(t testing.TB, res *webtest.Response) string {
	t.Helper()
	return res.Prop[string]("table.context_token")
}

// SchemaToken extracts schema.context_token from an Inertia ResourceForm response.
func SchemaToken(t testing.TB, res *webtest.Response) string {
	t.Helper()
	return res.Prop[string]("schema.context_token")
}
