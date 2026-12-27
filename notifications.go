package filago

import (
	"net/http"

	"go.laravel.com/web"

	"github.com/itbm-labs/filago/notify"
	"github.com/itbm-labs/filago/wire"
)

// maxListedNotifications limits the list that the notification bell opens.
const maxListedNotifications = 25

func (p *Panel) handleNotificationsIndex(r *web.Request) *web.Response {
	if !hasDatabase(r.Context()) {
		return web.JSON([]wire.Notification{})
	}
	user, _ := CurrentUser(r.Context())
	items, err := notify.ListDatabase(r.Context(), user.FilagoID(), CurrentTenantID(r.Context()), maxListedNotifications)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(items)
}

// handleNotificationsRead marks one notification as read, or all of them when the body has
// no ID.
func (p *Panel) handleNotificationsRead(r *web.Request) *web.Response {
	var body struct {
		ID string `json:"id"`
	}
	if err := r.JSONInto(&body); err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	return changeNotifications(r, func(userID, tenantID string) error {
		if body.ID != "" {
			return notify.MarkRead(r.Context(), userID, body.ID)
		}
		return notify.MarkAllRead(r.Context(), userID, tenantID)
	})
}

func (p *Panel) handleNotificationDelete(r *web.Request) *web.Response {
	return changeNotifications(r, func(userID, _ string) error {
		return notify.DeleteDatabase(r.Context(), userID, r.PathValue("id"))
	})
}

func (p *Panel) handleNotificationsClear(r *web.Request) *web.Response {
	return changeNotifications(r, func(userID, tenantID string) error {
		return notify.ClearDatabase(r.Context(), userID, tenantID)
	})
}

// changeNotifications runs change for the user and tenant of r. An application without a
// database has no stored notifications to change.
func changeNotifications(r *web.Request, change func(userID, tenantID string) error) *web.Response {
	if !hasDatabase(r.Context()) {
		return web.NoContent()
	}
	user, _ := CurrentUser(r.Context())
	if err := change(user.FilagoID(), CurrentTenantID(r.Context())); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}
