/**
 * Filago Wire Protocol v1.0 TypeScript contract.
 * Kept strictly 1:1 with Go package `github.com/itbm-labs/filago/wire` (`wire/v1.go`).
 */

export const WIRE_VERSION = '1.0' as const;

export type SemanticColor = 'primary' | 'danger' | 'success' | 'warning' | 'info' | 'gray' | string;

export interface SharedProps {
  wire_version: string;
  panel: PanelConfig;
  auth: AuthProps;
  navigation: NavGroup[];
  sub_navigation?: NavItem[];
  user_menu?: UserMenuItem[];
  breadcrumbs?: Breadcrumb[];
  cluster?: ClusterNav;
  render_hooks?: Record<string, RenderHookEntry[]>;
  flash_notifications?: Notification[];
}

export interface AuthURLConfig {
  login?: string;
  logout?: string;
  register?: string;
  password_reset?: string;
  email_verify?: string;
  email_verify_resend?: string;
  profile?: string;
  mfa?: string;
}

export interface PanelConfig {
  id: string;
  path: string;
  brand_name: string;
  brand_logo?: string;
  dark_mode_brand_logo?: string;
  brand_logo_height?: string;
  favicon?: string;
  font?: string;
  max_content_width?: string;
  vite_theme?: string;
  locale: string;
  dir: 'ltr' | 'rtl';
  dark_mode: 'system' | 'light' | 'dark';
  colors: ColorPalette;
  layout: LayoutConfig;
  sub_navigation_position?: 'start' | 'end' | 'top';
  unsaved_changes_alerts?: boolean;
  database_notifications?: boolean;
  notifications_poll_interval?: string;
  unread_notifications_count?: number;
  global_search_url?: string;
  global_search_key_bindings?: string[];
  upload_stage_url?: string;
  auth_urls?: AuthURLConfig;
  translations?: Record<string, string>;
  reverb: ReverbConfig;
}

export interface ColorPalette {
  primary: string;
  danger: string;
  success: string;
  warning: string;
  info: string;
  gray: string;
}

export interface LayoutConfig {
  top_navigation: boolean;
  sidebar_collapsible: boolean;
  spa_prefetch: boolean;
  topbar?: boolean;
  navigation?: boolean;
}

export interface ReverbConfig {
  user_channel?: string;
  panel_channel?: string;
}

export interface AuthProps {
  user?: UserSummary;
  tenant?: TenantSummary;
  tenants?: TenantSummary[];
  tenant_registration_url?: string;
  tenant_profile_url?: string;
  tenant_billing_url?: string;
  tenant_menu?: UserMenuItem[];
  profile_url?: string;
  logout_url?: string;
}

export interface UserSummary {
  id: string;
  name: string;
  avatar_url: string | null;
}

export interface TenantSummary {
  id: string;
  slug: string;
  name: string;
  url: string;
}

export interface NavGroup {
  group?: string;
  icon?: string;
  collapsible: boolean;
  collapsed?: boolean;
  items: NavItem[];
}

export interface NavItem {
  label: string;
  url: string;
  icon?: string;
  active: boolean;
  external?: boolean;
  open_in_new_tab?: boolean;
  badge?: NavBadge;
}

export interface NavBadge {
  label: string;
  color?: string;
  live?: boolean;
}

export interface UserMenuItem {
  label: string;
  url: string;
  icon?: string;
  color?: string;
  method?: 'get' | 'post';
}

export interface Breadcrumb {
  label: string;
  url?: string;
}

export interface ClusterNav {
  slug: string;
  title: string;
  items: NavItem[];
}

export interface RenderHookEntry {
  component: string;
  props?: Record<string, unknown>;
}

export interface SearchResult {
  /** Slug of the resource. */
  resource: string;
  /** Name of the resource for the user. */
  resource_label?: string;
  title: string;
  url: string;
  details?: Record<string, string>;
  actions?: ActionDescriptor[];
}

export interface ResponsiveSpan {
  default?: number;
  sm?: number;
  md?: number;
  lg?: number;
  xl?: number;
}

// -----------------------------------------------------------------------------
// Unified Schema Payload & Reactive Evaluation Protocol
// -----------------------------------------------------------------------------

export interface SchemaPayload {
  context_token: string;
  revision: number;
  state: Record<string, unknown>;
  nodes: SchemaNode[];
}

export interface SchemaNode {
  id: string;
  kind: string;
  path?: string;
  label?: string;
  helper_text?: string;
  placeholder?: string;
  visible: boolean;
  disabled?: boolean;
  required?: boolean;
  collapsible?: boolean;
  columns?: ResponsiveSpan;
  column_span?: ResponsiveSpan;
  live?: LiveConfig;
  props?: Record<string, unknown>;
  a11y?: A11yMeta;
  children?: SchemaNode[];
}

export interface LiveConfig {
  mode: 'change' | 'blur';
  debounce_ms?: number;
}

export interface SelectOption {
  value: string;
  label: string;
  color?: string;
  icon?: string;
  description?: string;
  disabled?: boolean;
}

export interface A11yMeta {
  label?: string;
  described_by?: string;
  role?: string;
}

export interface SchemaEvalRequest {
  wire_version: string;
  context_token: string;
  revision: number;
  trigger_path: string;
  trigger_event: 'change' | 'blur';
  dirty_paths?: string[];
  prev_state?: Record<string, unknown>;
  state: Record<string, unknown>;
}

export interface SchemaEvalResponse {
  wire_version: string;
  revision: number;
  state_patch?: Record<string, unknown>;
  node_patches?: Record<string, NodePatch>;
  errors?: Record<string, string[]>;
  a11y_announcements?: string[];
}

export interface WizardValidateRequest {
  wire_version: string;
  context_token: string;
  wizard_id: string;
  step_index: number;
  state: Record<string, unknown>;
}

export interface WizardValidateResponse {
  wire_version: string;
  valid: boolean;
  errors?: Record<string, string[]>;
}

export interface SchemaOptionsRequest {
  wire_version: string;
  context_token: string;
  path: string;
  search: string;
  state?: Record<string, unknown>;
}

export interface SchemaOptionsResponse {
  wire_version: string;
  options: SelectOption[];
}

export interface NodePatch {
  visible?: boolean;
  disabled?: boolean;
  required?: boolean;
  label?: string;
  helper_text?: string;
  options?: SelectOption[];
  options_append?: SelectOption[];
  clear_options?: boolean;
  props_patch?: Record<string, unknown>;
  children?: SchemaNode[];
}

// -----------------------------------------------------------------------------
// Table Payload & Inline Cell Mutations
// -----------------------------------------------------------------------------

export interface TableEmptyState {
  heading: string;
  description?: string;
  icon?: string;
  actions?: ActionDescriptor[];
}

export interface TablePayload {
  table_id: string;
  context_token: string;
  persist_session: boolean;
  defer_loading?: boolean;
  defer_filters?: boolean;
  striped?: boolean;
  poll_interval?: string;
  select_all_across_pages?: boolean;
  deselect_after_bulk?: boolean;
  hidden_columns?: string[];
  empty_state?: TableEmptyState;
  card_grid?: ResponsiveSpan;
  reorderable: ReorderConfig;
  reorderable_columns?: boolean;
  tabs?: TableTab[];
  query: TableQueryState;
  active_indicators?: FilterIndicator[];
  columns: TableColumn[];
  filters_schema?: FiltersLayout;
  header_actions?: ActionDescriptor[];
  bulk_actions?: ActionDescriptor[];
  rows: TableRow[];
  groups?: TableGroup[];
  summaries?: Record<string, SummaryItem[]>;
  pagination: PaginationState;
}

export interface ReorderConfig {
  enabled: boolean;
  column?: string;
}

export interface TableTab {
  key: string;
  label: string;
  badge?: string;
  color?: string;
  icon?: string;
  active: boolean;
}

export interface TableQueryState {
  tab?: string;
  search?: string;
  sort?: SortState;
  filters?: Record<string, unknown>;
  group_by?: string;
}

export interface SortState {
  column: string;
  direction: 'asc' | 'desc';
}

export interface FilterIndicator {
  filter: string;
  label: string;
  remove_key: string;
}

export interface FiltersLayout {
  layout: 'dropdown' | 'above_content' | 'modal' | 'collapsible';
  nodes: SchemaNode[];
}

export interface TableColumn {
  key: string;
  kind: string;
  label: string;
  sortable: boolean;
  toggleable: boolean;
  visible: boolean;
  copyable?: boolean;
  align?: 'start' | 'center' | 'end';
  wrap?: boolean;
  props?: Record<string, unknown>;
  children?: TableColumn[];
}

export interface TableRow {
  key: string;
  group?: string;
  url?: string;
  record_action?: string;
  classes?: string;
  trashed?: boolean;
  cells: Record<string, CellValue>;
  actions?: ActionDescriptor[];
}

export interface TableGroup {
  key: string;
  label: string;
  description?: string;
  collapsible?: boolean;
}

export interface CellValue {
  value: unknown;
  /** Display text. Show an empty string as empty, not as the raw value. */
  formatted: string;
  badge_color?: string;
  icon?: string;
  url?: string;
  open_in_new_tab?: boolean;
  tooltip?: string;
  description?: string;
  description_above?: string;
  description_below?: string;
  extra?: Record<string, unknown>;
}

export interface SummaryItem {
  key: string;
  label: string;
  formatted: string;
}

export interface PaginationState {
  mode: 'offset' | 'cursor';
  page?: number;
  per_page: number;
  per_page_options?: number[];
  total?: number;
  next_cursor?: string;
}

export interface TableCellMutationRequest {
  wire_version: string;
  context_token: string;
  record_key: string;
  column: string;
  value: unknown;
}

export interface TableCellMutationResponse {
  wire_version: string;
  cell: CellValue;
  notifications?: Notification[];
}

export interface TableCellMutationError {
  wire_version: string;
  error: string;
  previous_cell: CellValue;
}

export interface TableReorderRequest {
  wire_version: string;
  context_token: string;
  ordered_keys: string[];
}

// -----------------------------------------------------------------------------
// Lazy Action Mounting & Stacked Modal Protocol
// -----------------------------------------------------------------------------

export interface ActionDescriptor {
  name: string;
  label: string;
  icon?: string;
  color?: string;
  url?: string;
  opens_modal: boolean;
  disabled?: boolean;
  badge?: string;
  badge_color?: string;
  key_bindings?: string[];
  a11y_label?: string;
  group?: ActionDescriptor[];
}

export interface MountFrame {
  action: string;
  record_key?: string;
  component_path?: string;
}

export interface ActionMountRequest {
  wire_version: string;
  context_token: string;
  mount_stack: MountFrame[];
  bulk_record_keys?: string[];
  select_all?: boolean;
  table_query?: TableQueryState;
}

export interface ActionMountResponse {
  wire_version: string;
  operation: string;
  action_token: string;
  /** When false, the client submits the action at once and shows no modal. */
  opens_modal: boolean;
  modal: ModalConfig;
  schema?: SchemaPayload;
}

export interface ModalConfig {
  heading: string;
  description?: string;
  icon?: string;
  icon_color?: string;
  width: 'sm' | 'md' | 'lg' | 'xl' | '2xl' | 'screen';
  slide_over: boolean;
  sticky_header?: boolean;
  sticky_footer?: boolean;
  /** Empty when there is nothing to submit. */
  submit_label: string;
  submit_color?: string;
  cancel_label: string;
  close_by_click: boolean;
  close_by_escape?: boolean;
  a11y_role: 'dialog' | 'alertdialog';
  extra_footer_actions?: ActionDescriptor[];
}

export interface ActionSubmitRequest {
  wire_version: string;
  action_token: string;
  mount_stack: MountFrame[];
  bulk_record_keys?: string[];
  select_all?: boolean;
  table_query?: TableQueryState;
  state?: Record<string, unknown>;
}

export interface ActionSubmitResponse {
  wire_version: string;
  outcome: ActionOutcome;
  errors?: Record<string, string[]>;
}

export interface ActionOutcome {
  type: 'close' | 'halt' | 'push_modal' | 'redirect' | 'reload' | 'download';
  redirect_url?: string;
  download_url?: string;
  reload_props?: string[];
  push_frame?: MountFrame;
  parent_state_patch?: Record<string, unknown>;
  parent_node_patches?: Record<string, NodePatch>;
  notifications?: Notification[];
}

// -----------------------------------------------------------------------------
// Uploads, Notifications, Widgets & Reverb Events
// -----------------------------------------------------------------------------

export interface UploadStageResponse {
  wire_version: string;
  token: string;
  meta: FileMeta;
}

export interface FileMeta {
  name: string;
  size_bytes: number;
  mime: string;
  preview_url?: string;
}

export interface Notification {
  id: string;
  status: 'success' | 'info' | 'warning' | 'danger';
  title: string;
  body?: string;
  icon?: string;
  duration_ms?: number;
  persistent?: boolean;
  read_at?: string | null;
  actions?: NotificationAction[];
}

export interface NotificationAction {
  name: string;
  label: string;
  color?: string;
  url?: string;
  close?: boolean;
  /** The browser opens the URL itself, for example to download a file. */
  external?: boolean;
}

export interface ResourceChangedEvent {
  wire_version: string;
  event: 'filago.resource.changed';
  resource: string;
  reload_targets: string[];
}

export interface JobProgressEvent {
  wire_version: string;
  event: 'filago.job.progress';
  job_id: string;
  kind: 'import' | 'export';
  label: string;
  status: 'queued' | 'running' | 'completed' | 'failed';
  processed_rows: number;
  successful_rows?: number;
  total_rows: number;
  failed_rows: number;
  download_url: string | null;
  failed_rows_url?: string | null;
}

export interface NotificationReceivedEvent {
  wire_version: string;
  event: 'filago.notification.received';
  notification: Notification;
}

export interface WidgetPayload {
  id: string;
  kind: 'stats_overview' | 'chart' | 'table' | 'custom';
  heading?: string;
  column_span: ResponsiveSpan;
  sort: number;
  /** The data is in the page prop `widget_<id>`. */
  defer?: boolean;
  /** The data comes after the page. */
  loading?: boolean;
  live_events?: string[];
  poll_interval?: string;
  component?: string;
  data?: unknown;
  /** The server could not load the data of this widget. */
  failed?: boolean;
}

export interface StatItem {
  label: string;
  value: string;
  description?: string;
  description_icon?: string;
  description_color?: string;
  color?: string;
  icon?: string;
  chart?: number[];
  url?: string;
}

export interface ChartPayload {
  type: 'line' | 'bar' | 'pie' | 'doughnut' | 'area';
  labels: string[];
  datasets: ChartDataset[];
  options?: Record<string, unknown>;
}

export interface ChartDataset {
  label: string;
  data: number[];
  color?: string;
  background_color?: string;
  border_color?: string;
}
