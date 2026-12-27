// Package wire defines the canonical Filago Wire Protocol v1.0 JSON structs
// shared between Go server handlers and the @filago/core / @filago/react runtime.
package wire

import "time"

// Version identifies the Filago Wire Protocol contract version.
const Version = "1.0"

// -----------------------------------------------------------------------------
// 1. Inertia Shared Root Props
// -----------------------------------------------------------------------------

// SharedProps is attached to Inertia responses under the shared "filago" key.
type SharedProps struct {
	WireVersion        string                       `json:"wire_version"`
	Panel              PanelConfig                  `json:"panel"`
	Auth               AuthProps                    `json:"auth"`
	Navigation         []NavGroup                   `json:"navigation"`
	SubNavigation      []NavItem                    `json:"sub_navigation,omitempty"`
	UserMenu           []UserMenuItem               `json:"user_menu,omitempty"`
	Breadcrumbs        []Breadcrumb                 `json:"breadcrumbs,omitempty"`
	Cluster            *ClusterNav                  `json:"cluster,omitempty"`
	RenderHooks        map[string][]RenderHookEntry `json:"render_hooks,omitempty"`
	FlashNotifications []Notification               `json:"flash_notifications,omitempty"`
}

// AuthURLConfig exposes enabled panel authentication, profile, and MFA route URLs.
type AuthURLConfig struct {
	Login             string `json:"login,omitempty"`
	Logout            string `json:"logout,omitempty"`
	Register          string `json:"register,omitempty"`
	PasswordReset     string `json:"password_reset,omitempty"`
	EmailVerify       string `json:"email_verify,omitempty"`
	EmailVerifyResend string `json:"email_verify_resend,omitempty"`
	Profile           string `json:"profile,omitempty"`
	MFA               string `json:"mfa,omitempty"`
}

// PanelConfig carries immutable panel styling, locale, layout, and endpoint metadata.
type PanelConfig struct {
	ID                        string            `json:"id"`
	Path                      string            `json:"path"`
	BrandName                 string            `json:"brand_name"`
	BrandLogo                 string            `json:"brand_logo,omitempty"`
	DarkModeBrandLogo         string            `json:"dark_mode_brand_logo,omitempty"`
	BrandLogoHeight           string            `json:"brand_logo_height,omitempty"`
	Favicon                   string            `json:"favicon,omitempty"`
	Font                      string            `json:"font,omitempty"`
	MaxContentWidth           string            `json:"max_content_width,omitempty"`
	ViteTheme                 string            `json:"vite_theme,omitempty"`
	Locale                    string            `json:"locale"`
	Dir                       string            `json:"dir"`       // "ltr" | "rtl"
	DarkMode                  string            `json:"dark_mode"` // "system" | "light" | "dark"
	Colors                    ColorPalette      `json:"colors"`
	Layout                    LayoutConfig      `json:"layout"`
	SubNavigationPosition     string            `json:"sub_navigation_position,omitempty"` // "start" | "end" | "top"
	UnsavedChangesAlerts      bool              `json:"unsaved_changes_alerts,omitempty"`
	DatabaseNotifications     bool              `json:"database_notifications,omitempty"`
	NotificationsPollInterval string            `json:"notifications_poll_interval,omitempty"`
	UnreadNotificationsCount  int               `json:"unread_notifications_count,omitempty"`
	GlobalSearchURL           string            `json:"global_search_url,omitempty"`
	GlobalSearchKeyBindings   []string          `json:"global_search_key_bindings,omitempty"`
	UploadStageURL            string            `json:"upload_stage_url,omitempty"`
	AuthURLs                  *AuthURLConfig    `json:"auth_urls,omitempty"`
	Translations              map[string]string `json:"translations,omitempty"`
	Reverb                    ReverbConfig      `json:"reverb"`
}

// ColorPalette maps semantic roles to Tailwind v4 palette names or CSS color tokens.
type ColorPalette struct {
	Primary string `json:"primary"`
	Danger  string `json:"danger"`
	Success string `json:"success"`
	Warning string `json:"warning"`
	Info    string `json:"info"`
	Gray    string `json:"gray"`
}

// LayoutConfig controls panel shell chrome behavior.
type LayoutConfig struct {
	TopNavigation      bool  `json:"top_navigation"`
	SidebarCollapsible bool  `json:"sidebar_collapsible"`
	SPAPrefetch        bool  `json:"spa_prefetch"`
	Topbar             *bool `json:"topbar,omitempty"`
	Navigation         *bool `json:"navigation,omitempty"`
}

// ReverbConfig lists the authorized private Reverb channels for the active session.
type ReverbConfig struct {
	UserChannel  string `json:"user_channel,omitempty"`
	PanelChannel string `json:"panel_channel,omitempty"`
}

// AuthProps carries the authenticated user and optional active/available tenants.
type AuthProps struct {
	User                  *UserSummary    `json:"user,omitempty"`
	Tenant                *TenantSummary  `json:"tenant,omitempty"`
	Tenants               []TenantSummary `json:"tenants,omitempty"`
	TenantRegistrationURL string          `json:"tenant_registration_url,omitempty"`
	TenantProfileURL      string          `json:"tenant_profile_url,omitempty"`
	TenantBillingURL      string          `json:"tenant_billing_url,omitempty"`
	TenantMenu            []UserMenuItem  `json:"tenant_menu,omitempty"`
	ProfileURL            string          `json:"profile_url,omitempty"`
	LogoutURL             string          `json:"logout_url,omitempty"`
}

// UserSummary is the public representation of the authenticated PanelUser.
type UserSummary struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	AvatarURL *string `json:"avatar_url"`
}

// TenantSummary represents a tenant workspace in multi-tenant panels.
type TenantSummary struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

// NavGroup groups related navigation items in the panel sidebar or top bar.
type NavGroup struct {
	Group       string    `json:"group,omitempty"`
	Icon        string    `json:"icon,omitempty"`
	Collapsible bool      `json:"collapsible"`
	Collapsed   bool      `json:"collapsed,omitempty"`
	Items       []NavItem `json:"items"`
}

// NavItem represents a single navigation link with optional live badge metadata.
type NavItem struct {
	Label        string    `json:"label"`
	URL          string    `json:"url"`
	Icon         string    `json:"icon,omitempty"`
	Active       bool      `json:"active"`
	External     bool      `json:"external,omitempty"`
	OpenInNewTab bool      `json:"open_in_new_tab,omitempty"`
	Sort         int       `json:"-"`
	Group        string    `json:"-"`
	Badge        *NavBadge `json:"badge,omitempty"`
}

// NavBadge displays a dynamic pill count/status on a navigation item.
type NavBadge struct {
	Label string `json:"label"`
	Color string `json:"color,omitempty"`
	Live  bool   `json:"live,omitempty"`
}

// UserMenuItem represents an item in the topbar user dropdown menu.
type UserMenuItem struct {
	Label  string `json:"label"`
	URL    string `json:"url"`
	Icon   string `json:"icon,omitempty"`
	Color  string `json:"color,omitempty"`
	Method string `json:"method,omitempty"` // "get" | "post"
}

// Breadcrumb represents a single navigation breadcrumb entry.
type Breadcrumb struct {
	Label string `json:"label"`
	URL   string `json:"url,omitempty"`
}

// ClusterNav describes the secondary sub-navigation bar for a Cluster.
type ClusterNav struct {
	Slug  string    `json:"slug"`
	Title string    `json:"title"`
	Items []NavItem `json:"items"`
}

// RenderHookEntry describes a frontend component registered into a named Render Hook slot.
type RenderHookEntry struct {
	Component string         `json:"component"`
	Props     map[string]any `json:"props,omitempty"`
}

// SearchResult is a single Global Search (Cmd+K) hit returned by GET /{panel}/_search.
type SearchResult struct {
	Resource      string             `json:"resource"`                 // Slug of the resource
	ResourceLabel string             `json:"resource_label,omitempty"` // Name of the resource for the user
	Title         string             `json:"title"`
	URL           string             `json:"url"`
	Details       map[string]string  `json:"details,omitempty"`
	Actions       []ActionDescriptor `json:"actions,omitempty"`
}

// ResponsiveSpan specifies responsive grid column counts or spans (1-12).
type ResponsiveSpan struct {
	Default int `json:"default,omitempty"`
	SM      int `json:"sm,omitempty"`
	MD      int `json:"md,omitempty"`
	LG      int `json:"lg,omitempty"`
	XL      int `json:"xl,omitempty"`
}

// -----------------------------------------------------------------------------
// 2. Unified Schema Payload & Reactive Evaluation Protocol
// -----------------------------------------------------------------------------

// SchemaPayload is the evaluated representation of a Form, Infolist, or hybrid Schema.
type SchemaPayload struct {
	ContextToken string         `json:"context_token"`
	Revision     int64          `json:"revision"`
	State        map[string]any `json:"state"`
	Nodes        []SchemaNode   `json:"nodes"`
}

// SchemaNode is a serialized AST element representing any Layout, Field, Entry, or Prime component.
type SchemaNode struct {
	ID          string          `json:"id"`
	Kind        string          `json:"kind"`
	Path        string          `json:"path,omitempty"`
	Label       string          `json:"label,omitempty"`
	HelperText  string          `json:"helper_text,omitempty"`
	Placeholder string          `json:"placeholder,omitempty"`
	Visible     bool            `json:"visible"`
	Disabled    bool            `json:"disabled,omitempty"`
	Required    bool            `json:"required,omitempty"`
	Collapsible bool            `json:"collapsible,omitempty"`
	Columns     *ResponsiveSpan `json:"columns,omitempty"`
	ColumnSpan  *ResponsiveSpan `json:"column_span,omitempty"`
	Live        *LiveConfig     `json:"live,omitempty"`
	Props       map[string]any  `json:"props,omitempty"`
	A11y        *A11yMeta       `json:"a11y,omitempty"`
	Children    []SchemaNode    `json:"children,omitempty"`
}

// LiveConfig configures reactive client-to-server evaluation dispatch for a field.
type LiveConfig struct {
	Mode       string `json:"mode"` // "change" | "blur"
	DebounceMS int    `json:"debounce_ms,omitempty"`
}

// SelectOption represents a selectable value with optional visual metadata.
type SelectOption struct {
	Value       string `json:"value"`
	Label       string `json:"label"`
	Color       string `json:"color,omitempty"`
	Icon        string `json:"icon,omitempty"`
	Description string `json:"description,omitempty"`
	Disabled    bool   `json:"disabled,omitempty"`
}

// A11yMeta attaches ARIA accessibility hints to rendered schema nodes.
type A11yMeta struct {
	Label       string `json:"label,omitempty"`
	DescribedBy string `json:"described_by,omitempty"`
	Role        string `json:"role,omitempty"`
}

// SchemaEvalRequest is dispatched to POST /{panel}/_schema/evaluate for Live() fields.
type SchemaEvalRequest struct {
	WireVersion  string         `json:"wire_version"`
	ContextToken string         `json:"context_token"`
	Revision     int64          `json:"revision"`
	TriggerPath  string         `json:"trigger_path"`
	TriggerEvent string         `json:"trigger_event"` // "change" | "blur"
	DirtyPaths   []string       `json:"dirty_paths,omitempty"`
	PrevState    map[string]any `json:"prev_state,omitempty"`
	State        map[string]any `json:"state"`
}

// SchemaEvalResponse carries revision-guarded delta patches back to the client.
type SchemaEvalResponse struct {
	WireVersion       string               `json:"wire_version"`
	Revision          int64                `json:"revision"`
	StatePatch        map[string]any       `json:"state_patch,omitempty"`
	NodePatches       map[string]NodePatch `json:"node_patches,omitempty"`
	Errors            map[string][]string  `json:"errors,omitempty"`
	A11yAnnouncements []string             `json:"a11y_announcements,omitempty"`
}

// WizardValidateRequest is dispatched to POST /{panel}/_schema/validate-step.
type WizardValidateRequest struct {
	WireVersion  string         `json:"wire_version"`
	ContextToken string         `json:"context_token"`
	WizardID     string         `json:"wizard_id"`
	StepIndex    int            `json:"step_index"`
	State        map[string]any `json:"state"`
}

// WizardValidateResponse reports whether a wizard step passed server validation.
type WizardValidateResponse struct {
	WireVersion string              `json:"wire_version"`
	Valid       bool                `json:"valid"`
	Errors      map[string][]string `json:"errors,omitempty"`
}

// SchemaOptionsRequest is sent to POST /{panel}/_schema/options.
type SchemaOptionsRequest struct {
	WireVersion  string         `json:"wire_version"`
	ContextToken string         `json:"context_token"`
	Path         string         `json:"path"`
	Search       string         `json:"search"`
	State        map[string]any `json:"state,omitempty"`
}

// SchemaOptionsResponse is returned by POST /{panel}/_schema/options.
type SchemaOptionsResponse struct {
	WireVersion string         `json:"wire_version"`
	Options     []SelectOption `json:"options"`
}

// NodePatch describes targeted incremental updates to a rendered SchemaNode.
type NodePatch struct {
	Visible       *bool          `json:"visible,omitempty"`
	Disabled      *bool          `json:"disabled,omitempty"`
	Required      *bool          `json:"required,omitempty"`
	Label         *string        `json:"label,omitempty"`
	HelperText    *string        `json:"helper_text,omitempty"`
	Options       []SelectOption `json:"options,omitempty"`
	OptionsAppend []SelectOption `json:"options_append,omitempty"`
	ClearOptions  bool           `json:"clear_options,omitempty"`
	PropsPatch    map[string]any `json:"props_patch,omitempty"`
	Children      []SchemaNode   `json:"children,omitempty"`
}

// -----------------------------------------------------------------------------
// 3. Table Payload & Inline Cell Mutations
// -----------------------------------------------------------------------------

// TableEmptyState customizes the empty state shown when a table has zero matching rows.
type TableEmptyState struct {
	Heading     string             `json:"heading"`
	Description string             `json:"description,omitempty"`
	Icon        string             `json:"icon,omitempty"`
	Actions     []ActionDescriptor `json:"actions,omitempty"`
}

// TablePayload is the complete serialized state for a Filago Table view.
type TablePayload struct {
	TableID              string                   `json:"table_id"`
	ContextToken         string                   `json:"context_token"`
	PersistSession       bool                     `json:"persist_session"`
	DeferLoading         bool                     `json:"defer_loading,omitempty"`
	DeferFilters         bool                     `json:"defer_filters,omitempty"`
	Striped              bool                     `json:"striped,omitempty"`
	PollInterval         string                   `json:"poll_interval,omitempty"`
	SelectAllAcrossPages bool                     `json:"select_all_across_pages,omitempty"`
	DeselectAfterBulk    bool                     `json:"deselect_after_bulk,omitempty"`
	HiddenColumns        []string                 `json:"hidden_columns,omitempty"`
	EmptyState           *TableEmptyState         `json:"empty_state,omitempty"`
	CardGrid             *ResponsiveSpan          `json:"card_grid,omitempty"`
	Reorderable          ReorderConfig            `json:"reorderable"`
	ReorderableColumns   bool                     `json:"reorderable_columns,omitempty"`
	Tabs                 []TableTab               `json:"tabs,omitempty"`
	Query                TableQueryState          `json:"query"`
	ActiveIndicators     []FilterIndicator        `json:"active_indicators,omitempty"`
	Columns              []TableColumn            `json:"columns"`
	FiltersSchema        *FiltersLayout           `json:"filters_schema,omitempty"`
	HeaderActions        []ActionDescriptor       `json:"header_actions,omitempty"`
	BulkActions          []ActionDescriptor       `json:"bulk_actions,omitempty"`
	Rows                 []TableRow               `json:"rows"`
	Groups               []TableGroup             `json:"groups,omitempty"`
	Summaries            map[string][]SummaryItem `json:"summaries,omitempty"`
	Pagination           PaginationState          `json:"pagination"`
}

// ReorderConfig indicates whether drag-and-drop row reordering is active.
type ReorderConfig struct {
	Enabled bool   `json:"enabled"`
	Column  string `json:"column,omitempty"`
}

// TableTab represents a ListRecords tab synced via the ?tab= query parameter.
type TableTab struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Badge  string `json:"badge,omitempty"`
	Color  string `json:"color,omitempty"`
	Icon   string `json:"icon,omitempty"`
	Active bool   `json:"active"`
}

// TableQueryState mirrors active table search, sort, filters, tab, and grouping.
type TableQueryState struct {
	Tab     string         `json:"tab,omitempty"`
	Search  string         `json:"search,omitempty"`
	Sort    *SortState     `json:"sort,omitempty"`
	Filters map[string]any `json:"filters,omitempty"`
	GroupBy string         `json:"group_by,omitempty"`
}

// SortState represents an active table sort directive.
type SortState struct {
	Column    string `json:"column"`
	Direction string `json:"direction"` // "asc" | "desc"
}

// FilterIndicator is a removable active-filter chip shown above the table.
type FilterIndicator struct {
	Filter    string `json:"filter"`
	Label     string `json:"label"`
	RemoveKey string `json:"remove_key"`
}

// FiltersLayout carries the schema and presentation layout for table filters.
type FiltersLayout struct {
	Layout string       `json:"layout"` // "dropdown" | "above_content" | "modal" | "collapsible"
	Nodes  []SchemaNode `json:"nodes"`
}

// TableColumn describes a table column's rendering kind and capabilities.
type TableColumn struct {
	Key        string         `json:"key"`
	Kind       string         `json:"kind"` // "text" | "icon" | "image" | "color" | "split" | "stack" | "panel" | "custom" | "select_inline" | "toggle_inline" | "text_input_inline" | "checkbox_inline"
	Label      string         `json:"label"`
	Sortable   bool           `json:"sortable"`
	Toggleable bool           `json:"toggleable"`
	Visible    bool           `json:"visible"`
	Copyable   bool           `json:"copyable,omitempty"`
	Align      string         `json:"align,omitempty"` // "start" | "center" | "end"
	Wrap       bool           `json:"wrap,omitempty"`
	Props      map[string]any `json:"props,omitempty"`
	Children   []TableColumn  `json:"children,omitempty"`
}

// TableRow represents a single serialized record row.
type TableRow struct {
	Key          string               `json:"key"`
	Group        string               `json:"group,omitempty"`
	URL          string               `json:"url,omitempty"`
	RecordAction string               `json:"record_action,omitempty"`
	Classes      string               `json:"classes,omitempty"`
	Trashed      bool                 `json:"trashed,omitempty"`
	Cells        map[string]CellValue `json:"cells"`
	Actions      []ActionDescriptor   `json:"actions,omitempty"`
}

// TableGroup describes an available grouping option and optional group header metadata.
type TableGroup struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	Collapsible bool   `json:"collapsible,omitempty"`
}

// CellValue holds the raw and display-formatted representation of a single table cell.
type CellValue struct {
	Value            any            `json:"value"`
	Formatted        string         `json:"formatted"` // Display text. Clients show an empty string as empty
	BadgeColor       string         `json:"badge_color,omitempty"`
	Icon             string         `json:"icon,omitempty"`
	URL              string         `json:"url,omitempty"`
	OpenInNewTab     bool           `json:"open_in_new_tab,omitempty"`
	Tooltip          string         `json:"tooltip,omitempty"`
	Description      string         `json:"description,omitempty"`
	DescriptionAbove string         `json:"description_above,omitempty"`
	DescriptionBelow string         `json:"description_below,omitempty"`
	Extra            map[string]any `json:"extra,omitempty"`
}

// SummaryItem represents an aggregated footer metric for a table column.
type SummaryItem struct {
	Key       string `json:"key"`
	Label     string `json:"label"`
	Formatted string `json:"formatted"`
}

// PaginationState conveys offset or cursor pagination metadata.
type PaginationState struct {
	Mode           string `json:"mode"` // "offset" | "cursor"
	Page           int    `json:"page,omitempty"`
	PerPage        int    `json:"per_page"`
	PerPageOptions []int  `json:"per_page_options,omitempty"`
	Total          int64  `json:"total,omitempty"`
	NextCursor     string `json:"next_cursor,omitempty"`
}

// TableCellMutationRequest is sent to PATCH /{panel}/_table/cell for inline editable columns.
type TableCellMutationRequest struct {
	WireVersion  string `json:"wire_version"`
	ContextToken string `json:"context_token"`
	RecordKey    string `json:"record_key"`
	Column       string `json:"column"`
	Value        any    `json:"value"`
}

// TableCellMutationResponse returns the authoritative updated cell value on 200 OK.
type TableCellMutationResponse struct {
	WireVersion   string         `json:"wire_version"`
	Cell          CellValue      `json:"cell"`
	Notifications []Notification `json:"notifications,omitempty"`
}

// TableCellMutationError returns an error and authoritative previous cell for optimistic rollback.
type TableCellMutationError struct {
	WireVersion  string    `json:"wire_version"`
	Error        string    `json:"error"`
	PreviousCell CellValue `json:"previous_cell"`
}

// TableReorderRequest is sent when rows are reordered via drag-and-drop.
type TableReorderRequest struct {
	WireVersion  string   `json:"wire_version"`
	ContextToken string   `json:"context_token"`
	OrderedKeys  []string `json:"ordered_keys"`
}

// -----------------------------------------------------------------------------
// 4. Lazy Action Mounting & Stacked Modal Protocol
// -----------------------------------------------------------------------------

// ActionDescriptor is the lightweight button/menu descriptor embedded in pages and table rows.
type ActionDescriptor struct {
	Name        string             `json:"name"`
	Label       string             `json:"label"`
	Icon        string             `json:"icon,omitempty"`
	Color       string             `json:"color,omitempty"`
	URL         string             `json:"url,omitempty"`
	OpensModal  bool               `json:"opens_modal"`
	Disabled    bool               `json:"disabled,omitempty"`
	Badge       string             `json:"badge,omitempty"`
	BadgeColor  string             `json:"badge_color,omitempty"`
	KeyBindings []string           `json:"key_bindings,omitempty"`
	A11yLabel   string             `json:"a11y_label,omitempty"`
	Group       []ActionDescriptor `json:"group,omitempty"`
}

// MountFrame identifies one layer of a lazy action or nested modal stack.
type MountFrame struct {
	Action        string `json:"action"`
	RecordKey     string `json:"record_key,omitempty"`
	ComponentPath string `json:"component_path,omitempty"`
}

// ActionMountRequest requests lazy hydration of an Action modal from POST /{panel}/_action/mount.
type ActionMountRequest struct {
	WireVersion    string           `json:"wire_version"`
	ContextToken   string           `json:"context_token"`
	MountStack     []MountFrame     `json:"mount_stack"`
	BulkRecordKeys []string         `json:"bulk_record_keys,omitempty"`
	SelectAll      bool             `json:"select_all,omitempty"`
	TableQuery     *TableQueryState `json:"table_query,omitempty"`
}

// ActionMountResponse delivers the hydrated modal configuration, action token, and schema.
type ActionMountResponse struct {
	WireVersion string         `json:"wire_version"`
	Operation   string         `json:"operation"`
	ActionToken string         `json:"action_token"`
	OpensModal  bool           `json:"opens_modal"` // false: submit the action at once
	Modal       ModalConfig    `json:"modal"`
	Schema      *SchemaPayload `json:"schema,omitempty"`
}

// ModalConfig defines accessible modal and slide-over chrome.
type ModalConfig struct {
	Heading            string             `json:"heading"`
	Description        string             `json:"description,omitempty"`
	Icon               string             `json:"icon,omitempty"`
	IconColor          string             `json:"icon_color,omitempty"`
	Width              string             `json:"width"` // "sm" | "md" | "lg" | "xl" | "2xl" | "screen"
	SlideOver          bool               `json:"slide_over"`
	StickyHeader       bool               `json:"sticky_header,omitempty"`
	StickyFooter       bool               `json:"sticky_footer,omitempty"`
	SubmitLabel        string             `json:"submit_label"` // Empty when there is nothing to submit
	SubmitColor        string             `json:"submit_color,omitempty"`
	CancelLabel        string             `json:"cancel_label"`
	CloseByClick       bool               `json:"close_by_click"`
	CloseByEscape      *bool              `json:"close_by_escape,omitempty"`
	A11yRole           string             `json:"a11y_role"` // "dialog" | "alertdialog"
	ExtraFooterActions []ActionDescriptor `json:"extra_footer_actions,omitempty"`
}

// ActionSubmitRequest executes a mounted action via POST /{panel}/_action/submit.
type ActionSubmitRequest struct {
	WireVersion    string           `json:"wire_version"`
	ActionToken    string           `json:"action_token"`
	MountStack     []MountFrame     `json:"mount_stack"`
	BulkRecordKeys []string         `json:"bulk_record_keys,omitempty"`
	SelectAll      bool             `json:"select_all,omitempty"`
	TableQuery     *TableQueryState `json:"table_query,omitempty"`
	State          map[string]any   `json:"state,omitempty"`
}

// ActionSubmitResponse carries the execution outcome or validation errors.
type ActionSubmitResponse struct {
	WireVersion string              `json:"wire_version"`
	Outcome     ActionOutcome       `json:"outcome"`
	Errors      map[string][]string `json:"errors,omitempty"`
}

// ActionOutcome instructs the frontend how to transition the modal stack and page state.
type ActionOutcome struct {
	Type              string               `json:"type"` // "close" | "halt" | "push_modal" | "redirect" | "reload" | "download"
	RedirectURL       string               `json:"redirect_url,omitempty"`
	DownloadURL       string               `json:"download_url,omitempty"`
	ReloadProps       []string             `json:"reload_props,omitempty"`
	PushFrame         *MountFrame          `json:"push_frame,omitempty"`
	ParentStatePatch  map[string]any       `json:"parent_state_patch,omitempty"`
	ParentNodePatches map[string]NodePatch `json:"parent_node_patches,omitempty"`
	Notifications     []Notification       `json:"notifications,omitempty"`
}

// -----------------------------------------------------------------------------
// 5. Temp Uploads, Notifications, Widgets & Reverb Events
// -----------------------------------------------------------------------------

// UploadStageResponse is returned by POST /{panel}/_uploads/stage (201 Created).
type UploadStageResponse struct {
	WireVersion string   `json:"wire_version"`
	Token       string   `json:"token"`
	Meta        FileMeta `json:"meta"`
}

// FileMeta describes a staged or committed uploaded file.
type FileMeta struct {
	Name       string `json:"name"`
	SizeBytes  int64  `json:"size_bytes"`
	MIME       string `json:"mime"`
	PreviewURL string `json:"preview_url,omitempty"`
}

// Notification represents a toast, database bell notification, or broadcast notification.
type Notification struct {
	ID         string               `json:"id"`
	Status     string               `json:"status"` // "success" | "info" | "warning" | "danger"
	Title      string               `json:"title"`
	Body       string               `json:"body,omitempty"`
	Icon       string               `json:"icon,omitempty"`
	DurationMS int                  `json:"duration_ms,omitempty"`
	Persistent bool                 `json:"persistent,omitempty"`
	ReadAt     *time.Time           `json:"read_at,omitempty"`
	Actions    []NotificationAction `json:"actions,omitempty"`
}

// NotificationAction defines a clickable button rendered inside a notification.
type NotificationAction struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Color string `json:"color,omitempty"`
	URL   string `json:"url,omitempty"`
	Close bool   `json:"close,omitempty"`
	// External makes the browser open the URL itself, for example to download a file.
	External bool `json:"external,omitempty"`
}

// ResourceChangedEvent is published on the shared tenant Reverb channel for thin invalidation.
type ResourceChangedEvent struct {
	WireVersion   string   `json:"wire_version"`
	Event         string   `json:"event"` // "filago.resource.changed"
	Resource      string   `json:"resource"`
	ReloadTargets []string `json:"reload_targets"`
}

// JobProgressEvent is published on the private user Reverb channel during Import/Export jobs.
type JobProgressEvent struct {
	WireVersion    string  `json:"wire_version"`
	Event          string  `json:"event"` // "filago.job.progress"
	JobID          string  `json:"job_id"`
	Kind           string  `json:"kind"` // "import" | "export"
	Label          string  `json:"label"`
	Status         string  `json:"status"` // "queued" | "running" | "completed" | "failed"
	ProcessedRows  int64   `json:"processed_rows"`
	SuccessfulRows int64   `json:"successful_rows,omitempty"`
	TotalRows      int64   `json:"total_rows"`
	FailedRows     int64   `json:"failed_rows"`
	DownloadURL    *string `json:"download_url"`
	FailedRowsURL  *string `json:"failed_rows_url,omitempty"`
}

// NotificationReceivedEvent is published on the private user Reverb channel for live notifications.
type NotificationReceivedEvent struct {
	WireVersion  string       `json:"wire_version"`
	Event        string       `json:"event"` // "filago.notification.received"
	Notification Notification `json:"notification"`
}

// WidgetPayload is the serialized envelope for Dashboard and Resource page widgets.
type WidgetPayload struct {
	ID           string         `json:"id"`
	Kind         string         `json:"kind"` // "stats_overview" | "chart" | "table" | "custom"
	Heading      string         `json:"heading,omitempty"`
	ColumnSpan   ResponsiveSpan `json:"column_span"`
	Sort         int            `json:"sort"`
	Defer        bool           `json:"defer,omitempty"`   // The data is in the page prop "widget_<id>"
	Loading      bool           `json:"loading,omitempty"` // The data comes after the page
	LiveEvents   []string       `json:"live_events,omitempty"`
	PollInterval string         `json:"poll_interval,omitempty"`
	Component    string         `json:"component,omitempty"`
	Data         any            `json:"data,omitempty"`
	Failed       bool           `json:"failed,omitempty"` // The data could not be loaded
}

// StatItem represents one KPI card in a StatsOverviewWidget.
type StatItem struct {
	Label            string    `json:"label"`
	Value            string    `json:"value"`
	Description      string    `json:"description,omitempty"`
	DescriptionIcon  string    `json:"description_icon,omitempty"`
	DescriptionColor string    `json:"description_color,omitempty"`
	Color            string    `json:"color,omitempty"`
	Icon             string    `json:"icon,omitempty"`
	Chart            []float64 `json:"chart,omitempty"`
	URL              string    `json:"url,omitempty"`
}

// ChartPayload is the serialized data payload for ChartWidget.
type ChartPayload struct {
	Type     string         `json:"type"` // "line" | "bar" | "pie" | "doughnut" | "area"
	Labels   []string       `json:"labels"`
	Datasets []ChartDataset `json:"datasets"`
	Options  map[string]any `json:"options,omitempty"`
}

// ChartDataset is one data series within a ChartPayload.
type ChartDataset struct {
	Label           string    `json:"label"`
	Data            []float64 `json:"data"`
	Color           string    `json:"color,omitempty"`
	BackgroundColor string    `json:"background_color,omitempty"`
	BorderColor     string    `json:"border_color,omitempty"`
}
