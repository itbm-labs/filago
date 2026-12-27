// Package notify implements Filago's Flash, Database (filago_notifications),
// and Reverb real-time Broadcast notification system.
package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/broadcast"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/itbm-labs/filago/internal/report"
	"github.com/itbm-labs/filago/wire"
)

const notificationsTable = "filago_notifications"

// Broadcaster delivers Filago notifications over Inertia Flash, Database, and Reverb WebSockets.
type Broadcaster interface {
	SendFlash(r *web.Request, n wire.Notification)
	SendDatabase(ctx context.Context, userID string, tenantID string, n wire.Notification) error
	SendBroadcast(ctx context.Context, panelID string, tenantID string, userID string, n wire.Notification) error
}

func newID() string { return "ntf_" + uuid.NewString() }

// Builder fluently constructs a wire.Notification.
type Builder struct {
	n wire.Notification
}

// New creates a notification builder with a fresh UUID and 5s default toast duration.
func New() *Builder {
	return &Builder{
		n: wire.Notification{
			ID:         newID(),
			Status:     "info",
			DurationMS: 5000,
		},
	}
}

func Success(title string) *Builder { return New().Status("success").Title(title) }
func Info(title string) *Builder    { return New().Status("info").Title(title) }
func Warning(title string) *Builder { return New().Status("warning").Title(title) }
func Danger(title string) *Builder  { return New().Status("danger").Title(title) }

func (b *Builder) ID(id string) *Builder       { b.n.ID = id; return b }
func (b *Builder) Status(s string) *Builder    { b.n.Status = s; return b }
func (b *Builder) Title(title string) *Builder { b.n.Title = title; return b }
func (b *Builder) Body(body string) *Builder   { b.n.Body = body; return b }
func (b *Builder) Icon(icon string) *Builder   { b.n.Icon = icon; return b }
func (b *Builder) Duration(d time.Duration) *Builder {
	b.n.DurationMS = int(d.Milliseconds())
	return b
}
func (b *Builder) Persistent() *Builder {
	b.n.Persistent = true
	b.n.DurationMS = 0
	return b
}
func (b *Builder) Action(act wire.NotificationAction) *Builder {
	b.n.Actions = append(b.n.Actions, act)
	return b
}
func (b *Builder) Build() wire.Notification { return b.n }

// LaravelBroadcaster implements Broadcaster using go.laravel.com/inertia,
// go.laravel.com/db (filago_notifications), and go.laravel.com/broadcast (Reverb).
type LaravelBroadcaster struct{}

// inertiaFlashKey is the session key Laravel Go's inertia package uses for
// one-time flash data. The package does not export it.
const (
	inertiaFlashKey       = "inertia.flash_data"
	flashNotificationsKey = "filago_notifications"
)

// FlashNotifications returns the notifications that SendFlash queued for the next page.
func FlashNotifications(r *web.Request) []wire.Notification {
	if r == nil || !r.HasSession() {
		return nil
	}
	flashed, _ := r.Session().Value[map[string]string](inertiaFlashKey)
	encoded := flashed[flashNotificationsKey]
	if encoded == "" {
		return nil
	}
	var notifications []wire.Notification
	if err := json.Unmarshal([]byte(encoded), &notifications); err != nil {
		report.Error(r.Context(), fmt.Errorf("filago/notify: decode flash notifications: %w", err))
		return nil
	}
	return notifications
}

// NewLaravelBroadcaster returns the default Laravel Go Broadcaster.
func NewLaravelBroadcaster() *LaravelBroadcaster {
	return &LaravelBroadcaster{}
}

// SendFlash appends a one-time notification to Inertia's session flash payload so
// multiple SendFlash calls in the same request are all delivered in order.
func (b *LaravelBroadcaster) SendFlash(r *web.Request, n wire.Notification) {
	if r == nil || !r.HasSession() {
		return
	}
	if n.ID == "" {
		n.ID = newID()
	}
	inertia.Flash(r, flashNotificationsKey, append(FlashNotifications(r), n))
}

// SendDatabase persists n into the filago_notifications table for the notification bell drawer.
func (b *LaravelBroadcaster) SendDatabase(ctx context.Context, userID string, tenantID string, n wire.Notification) error {
	if n.ID == "" {
		n.ID = newID()
	}
	actionsJSON, err := json.Marshal(n.Actions)
	if err != nil {
		return fmt.Errorf("filago/notify: marshal actions: %w", err)
	}
	now := date.Now(ctx)
	return db.Table(notificationsTable).Insert(ctx, db.Values{
		"id":         n.ID,
		"user_id":    userID,
		"tenant_id":  tenantID,
		"status":     n.Status,
		"title":      n.Title,
		"body":       n.Body,
		"icon":       n.Icon,
		"persistent": n.Persistent,
		"actions":    string(actionsJSON),
		"read_at":    n.ReadAt,
		"created_at": now,
		"updated_at": now,
	})
}

// SendBroadcast pushes a real-time NotificationReceivedEvent over the user's private Reverb channel.
func (b *LaravelBroadcaster) SendBroadcast(ctx context.Context, panelID string, tenantID string, userID string, n wire.Notification) error {
	if n.ID == "" {
		n.ID = newID()
	}
	channelName := UserChannel(panelID, tenantID, userID)
	evt := wire.NotificationReceivedEvent{
		WireVersion:  wire.Version,
		Event:        "filago.notification.received",
		Notification: n,
	}
	return broadcast.SendNow(ctx, broadcast.Private(channelName), "filago.notification.received", evt)
}

// BroadcastResourceChanged emits a thin invalidation event on the shared panel/tenant Reverb channel.
func BroadcastResourceChanged(ctx context.Context, panelID string, tenantID string, resource string, reloadTargets ...string) error {
	if reloadTargets == nil {
		reloadTargets = []string{}
	}
	channelName := PanelChannel(panelID, tenantID)
	evt := wire.ResourceChangedEvent{
		WireVersion:   wire.Version,
		Event:         "filago.resource.changed",
		Resource:      resource,
		ReloadTargets: reloadTargets,
	}
	return broadcast.SendNow(ctx, broadcast.Private(channelName), "filago.resource.changed", evt)
}

// UserChannel formats the canonical Filago private user Reverb channel name.
func UserChannel(panelID, tenantID, userID string) string {
	if tenantID != "" {
		return fmt.Sprintf("filago.%s.tenant.%s.user.%s", panelID, tenantID, userID)
	}
	return fmt.Sprintf("filago.%s.user.%s", panelID, userID)
}

// PanelChannel formats the canonical Filago shared panel/tenant broadcast channel name.
func PanelChannel(panelID, tenantID string) string {
	if tenantID != "" {
		return fmt.Sprintf("filago.%s.tenant.%s.broadcast", panelID, tenantID)
	}
	return fmt.Sprintf("filago.%s.broadcast", panelID)
}

type notificationRow struct {
	ID         string     `db:"id"`
	Status     string     `db:"status"`
	Title      string     `db:"title"`
	Body       string     `db:"body"`
	Icon       string     `db:"icon"`
	Persistent bool       `db:"persistent"`
	Actions    string     `db:"actions"`
	ReadAt     *time.Time `db:"read_at"`
}

func (row notificationRow) notification() (wire.Notification, error) {
	n := wire.Notification{
		ID:         row.ID,
		Status:     row.Status,
		Title:      row.Title,
		Body:       row.Body,
		Icon:       row.Icon,
		Persistent: row.Persistent,
		ReadAt:     row.ReadAt,
	}
	if row.Actions == "" {
		return n, nil
	}
	if err := json.Unmarshal([]byte(row.Actions), &n.Actions); err != nil {
		return n, fmt.Errorf("filago/notify: decode actions of notification %s: %w", row.ID, err)
	}
	return n, nil
}

// notificationsOf returns the query for the notifications of a user. An empty tenantID selects
// the notifications of every tenant.
func notificationsOf(userID, tenantID string) *db.Query {
	query := db.Table(notificationsTable).WhereEq("user_id", userID)
	if tenantID != "" {
		query = query.WhereEq("tenant_id", tenantID)
	}
	return query
}

// ListDatabase returns the newest notifications of a user, 25 when limit is zero.
func ListDatabase(ctx context.Context, userID string, tenantID string, limit int) ([]wire.Notification, error) {
	if limit <= 0 {
		limit = 25
	}
	rows, err := notificationsOf(userID, tenantID).OrderByDesc("created_at").Limit(limit).Get[notificationRow](ctx)
	if err != nil {
		return nil, fmt.Errorf("filago/notify: list notifications: %w", err)
	}
	notifications := make([]wire.Notification, len(rows))
	for i, row := range rows {
		n, err := row.notification()
		report.Error(ctx, err)
		notifications[i] = n
	}
	return notifications, nil
}

// CountUnread returns the number of unread notifications of a user.
func CountUnread(ctx context.Context, userID string, tenantID string) (int, error) {
	count, err := notificationsOf(userID, tenantID).WhereNull("read_at").Count(ctx)
	if err != nil {
		return 0, fmt.Errorf("filago/notify: count unread notifications: %w", err)
	}
	return count, nil
}

// MarkRead marks one notification of a user as read.
func MarkRead(ctx context.Context, userID string, id string) error {
	return markRead(ctx, notificationsOf(userID, "").WhereEq("id", id))
}

// MarkAllRead marks all notifications of a user as read.
func MarkAllRead(ctx context.Context, userID string, tenantID string) error {
	return markRead(ctx, notificationsOf(userID, tenantID))
}

func markRead(ctx context.Context, query *db.Query) error {
	now := date.Now(ctx)
	if _, err := query.WhereNull("read_at").Update(ctx, db.Values{"read_at": now, "updated_at": now}); err != nil {
		return fmt.Errorf("filago/notify: mark notifications as read: %w", err)
	}
	return nil
}

// DeleteDatabase deletes one notification of a user.
func DeleteDatabase(ctx context.Context, userID string, id string) error {
	return deleteAll(ctx, notificationsOf(userID, "").WhereEq("id", id))
}

// ClearDatabase deletes all notifications of a user.
func ClearDatabase(ctx context.Context, userID string, tenantID string) error {
	return deleteAll(ctx, notificationsOf(userID, tenantID))
}

func deleteAll(ctx context.Context, query *db.Query) error {
	if _, err := query.Delete(ctx); err != nil {
		return fmt.Errorf("filago/notify: delete notifications: %w", err)
	}
	return nil
}
