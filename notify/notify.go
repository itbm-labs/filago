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

	"github.com/itbm-labs/filago/wire"
)

// Broadcaster delivers Filago notifications over Inertia Flash, Database, and Reverb WebSockets.
type Broadcaster interface {
	SendFlash(r *web.Request, n wire.Notification)
	SendDatabase(ctx context.Context, userID string, tenantID string, n wire.Notification) error
	SendBroadcast(ctx context.Context, panelID string, tenantID string, userID string, n wire.Notification) error
}

// Builder fluently constructs a wire.Notification.
type Builder struct {
	n wire.Notification
}

// New creates a notification builder with a fresh UUID and 5s default toast duration.
func New() *Builder {
	return &Builder{
		n: wire.Notification{
			ID:         "ntf_" + uuid.NewString()[:8],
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
// one-time flash data. It is intentionally duplicated here so notify can read
// flash notifications into the shared "filago" prop without importing
// unexported Inertia internals.
const (
	inertiaFlashKey       = "inertia.flash_data"
	flashNotificationsKey = "filago_notifications"
	legacyFlashKey        = "filago_notification"
)

// FlashNotifications reads any Filago flash notifications queued for the next
// rendered Inertia page. Multiple SendFlash calls in one request accumulate in
// a list under filago_notifications; legacy single-notification payloads stored
// under filago_notification are also read for backwards compatibility.
func FlashNotifications(r *web.Request) []wire.Notification {
	if r == nil || !r.HasSession() {
		return nil
	}
	flashed, ok := r.Session().Value[map[string]string](inertiaFlashKey)
	if !ok || len(flashed) == 0 {
		return nil
	}

	var out []wire.Notification
	if rawList := flashed[flashNotificationsKey]; rawList != "" {
		var list []wire.Notification
		if err := json.Unmarshal([]byte(rawList), &list); err == nil {
			out = append(out, list...)
		}
	}
	if rawSingle := flashed[legacyFlashKey]; rawSingle != "" {
		var single wire.Notification
		if err := json.Unmarshal([]byte(rawSingle), &single); err == nil {
			duplicate := false
			if single.ID != "" {
				for _, existing := range out {
					if existing.ID == single.ID {
						duplicate = true
						break
					}
				}
			}
			if !duplicate {
				out = append(out, single)
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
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
		n.ID = "ntf_" + uuid.NewString()[:8]
	}
	list := append(FlashNotifications(r), n)
	if flashed, ok := r.Session().Value[map[string]string](inertiaFlashKey); ok {
		if _, hasLegacy := flashed[legacyFlashKey]; hasLegacy {
			delete(flashed, legacyFlashKey)
			r.Session().Flash(inertiaFlashKey, flashed)
		}
	}
	inertia.Flash(r, flashNotificationsKey, list)
}

// SendDatabase persists n into the filago_notifications table for the notification bell drawer.
func (b *LaravelBroadcaster) SendDatabase(ctx context.Context, userID string, tenantID string, n wire.Notification) error {
	if n.ID == "" {
		n.ID = "ntf_" + uuid.NewString()[:8]
	}
	actionsJSON, err := json.Marshal(n.Actions)
	if err != nil {
		return fmt.Errorf("filago/notify: marshal actions: %w", err)
	}
	now := date.Now(ctx)
	return db.Table("filago_notifications").Insert(ctx, db.Values{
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
		n.ID = "ntf_" + uuid.NewString()[:8]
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

// ListDatabase fetches recent database notifications for a user (scoped to tenantID).
func ListDatabase(ctx context.Context, userID string, tenantID string, limit int) ([]wire.Notification, error) {
	if limit <= 0 {
		limit = 25
	}
	q := db.Table("filago_notifications").WhereEq("user_id", userID)
	if tenantID != "" {
		q = q.WhereEq("tenant_id", tenantID)
	}
	rows, err := q.OrderByDesc("created_at").Limit(limit).Get[notificationRow](ctx)
	if err != nil {
		return nil, fmt.Errorf("filago/notify: list notifications: %w", err)
	}

	out := make([]wire.Notification, 0, len(rows))
	for _, r := range rows {
		var acts []wire.NotificationAction
		if r.Actions != "" && r.Actions != "null" {
			_ = json.Unmarshal([]byte(r.Actions), &acts)
		}
		out = append(out, wire.Notification{
			ID:         r.ID,
			Status:     r.Status,
			Title:      r.Title,
			Body:       r.Body,
			Icon:       r.Icon,
			Persistent: r.Persistent,
			ReadAt:     r.ReadAt,
			Actions:    acts,
		})
	}
	return out, nil
}

// CountUnread returns the number of unread database notifications for userID (scoped to tenantID).
func CountUnread(ctx context.Context, userID string, tenantID string) (int, error) {
	q := db.Table("filago_notifications").WhereEq("user_id", userID).WhereNull("read_at")
	if tenantID != "" {
		q = q.WhereEq("tenant_id", tenantID)
	}
	count, err := q.Count(ctx)
	if err != nil {
		return 0, fmt.Errorf("filago/notify: count unread notifications: %w", err)
	}
	return count, nil
}

// MarkRead marks a single database notification as read for userID.
func MarkRead(ctx context.Context, userID string, id string) error {
	now := date.Now(ctx)
	_, err := db.Table("filago_notifications").
		WhereEq("id", id).
		WhereEq("user_id", userID).
		Update(ctx, db.Values{"read_at": now, "updated_at": now})
	return err
}

// MarkAllRead marks all unread database notifications for userID (+ tenantID) as read.
func MarkAllRead(ctx context.Context, userID string, tenantID string) error {
	now := date.Now(ctx)
	q := db.Table("filago_notifications").WhereEq("user_id", userID).WhereNull("read_at")
	if tenantID != "" {
		q = q.WhereEq("tenant_id", tenantID)
	}
	_, err := q.Update(ctx, db.Values{"read_at": now, "updated_at": now})
	return err
}

// DeleteDatabase deletes a single database notification owned by userID.
func DeleteDatabase(ctx context.Context, userID string, id string) error {
	_, err := db.Table("filago_notifications").
		WhereEq("id", id).
		WhereEq("user_id", userID).
		Delete(ctx)
	if err != nil {
		return fmt.Errorf("filago/notify: delete notification: %w", err)
	}
	return nil
}

// ClearDatabase deletes all database notifications for userID (scoped to tenantID).
func ClearDatabase(ctx context.Context, userID string, tenantID string) error {
	q := db.Table("filago_notifications").WhereEq("user_id", userID)
	if tenantID != "" {
		q = q.WhereEq("tenant_id", tenantID)
	}
	_, err := q.Delete(ctx)
	if err != nil {
		return fmt.Errorf("filago/notify: clear notifications: %w", err)
	}
	return nil
}
