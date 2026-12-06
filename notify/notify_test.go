package notify_test

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/broadcasttest"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/inertia"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/itbm-labs/filago/notify"
	"github.com/itbm-labs/filago/wire"
)

func TestDatabaseAndBroadcastNotifications(t *testing.T) {
	cfg := laraveltest.Config()
	cfg.Database.URL = "sqlite::memory:"

	client := laraveltest.New(t, laravel.Options{
		Config:     cfg,
		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: notify.Migrations(),
	}, laraveltest.RefreshDatabase)

	fakeBC := broadcasttest.New(client)
	ctx := client.Context()

	b := notify.NewLaravelBroadcaster()
	n := notify.Success("Export ready").
		Body("10,000 order rows exported.").
		Persistent().
		Action(wire.NotificationAction{
			Name:  "download",
			Label: "Download CSV",
			URL:   "/admin/acme/_exports/exp_1/download",
		}).
		Build()

	if err := b.SendDatabase(ctx, "usr_7", "org_42", n); err != nil {
		t.Fatalf("SendDatabase: %v", err)
	}

	items, err := notify.ListDatabase(ctx, "usr_7", "org_42", 10)
	if err != nil {
		t.Fatalf("ListDatabase: %v", err)
	}
	if len(items) != 1 || items[0].Title != "Export ready" || len(items[0].Actions) != 1 {
		t.Fatalf("unexpected database notifications: %+v", items)
	}
	if items[0].ReadAt != nil {
		t.Fatalf("expected notification initially unread")
	}

	unread, err := notify.CountUnread(ctx, "usr_7", "org_42")
	if err != nil || unread != 1 {
		t.Fatalf("expected CountUnread=1, got %d err=%v", unread, err)
	}

	if err := notify.MarkRead(ctx, "usr_7", items[0].ID); err != nil {
		t.Fatalf("MarkRead: %v", err)
	}
	afterRead, _ := notify.ListDatabase(ctx, "usr_7", "org_42", 10)
	if afterRead[0].ReadAt == nil {
		t.Fatalf("expected ReadAt to be set after MarkRead")
	}
	unreadAfter, err := notify.CountUnread(ctx, "usr_7", "org_42")
	if err != nil || unreadAfter != 0 {
		t.Fatalf("expected CountUnread=0 after MarkRead, got %d err=%v", unreadAfter, err)
	}

	// Broadcast private user notification + shared tenant invalidation.
	if err := b.SendBroadcast(ctx, "admin", "org_42", "usr_7", n); err != nil {
		t.Fatalf("SendBroadcast: %v", err)
	}
	if err := notify.BroadcastResourceChanged(ctx, "admin", "org_42", "orders", "table:orders_index"); err != nil {
		t.Fatalf("BroadcastResourceChanged: %v", err)
	}

	if got := fakeBC.Named("filago.notification.received"); len(got) != 1 {
		t.Fatalf("expected 1 filago.notification.received broadcast, got %d", len(got))
	}
	if got := fakeBC.Named("filago.resource.changed"); len(got) != 1 {
		t.Fatalf("expected 1 filago.resource.changed broadcast, got %d", len(got))
	}
}

func TestCountUnreadDeleteAndClearDatabaseIsolation(t *testing.T) {
	cfg := laraveltest.Config()
	cfg.Database.URL = "sqlite::memory:"

	client := laraveltest.New(t, laravel.Options{
		Config:     cfg,
		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: notify.Migrations(),
	}, laraveltest.RefreshDatabase)

	ctx := client.Context()
	b := notify.NewLaravelBroadcaster()

	n1 := notify.Info("First").ID("ntf_1").Build()
	n2 := notify.Warning("Second").ID("ntf_2").Build()
	n3 := notify.Success("Other Tenant").ID("ntf_3").Build()
	n4 := notify.Danger("Other User").ID("ntf_4").Build()

	for _, entry := range []struct {
		user, tenant string
		n            wire.Notification
	}{
		{"usr_1", "org_a", n1},
		{"usr_1", "org_a", n2},
		{"usr_1", "org_b", n3},
		{"usr_2", "org_a", n4},
	} {
		if err := b.SendDatabase(ctx, entry.user, entry.tenant, entry.n); err != nil {
			t.Fatalf("SendDatabase: %v", err)
		}
	}

	if c, err := notify.CountUnread(ctx, "usr_1", "org_a"); err != nil || c != 2 {
		t.Fatalf("expected 2 unread for usr_1/org_a, got %d err=%v", c, err)
	}
	if c, err := notify.CountUnread(ctx, "usr_1", "org_b"); err != nil || c != 1 {
		t.Fatalf("expected 1 unread for usr_1/org_b, got %d err=%v", c, err)
	}

	// DeleteDatabase enforces user ownership: usr_2 cannot delete usr_1's notification.
	if err := notify.DeleteDatabase(ctx, "usr_2", "ntf_1"); err != nil {
		t.Fatalf("DeleteDatabase wrong owner: %v", err)
	}
	if c, _ := notify.CountUnread(ctx, "usr_1", "org_a"); c != 2 {
		t.Fatalf("expected ntf_1 untouched when wrong user calls DeleteDatabase, got %d", c)
	}

	// Owner can delete single notification.
	if err := notify.DeleteDatabase(ctx, "usr_1", "ntf_1"); err != nil {
		t.Fatalf("DeleteDatabase owner: %v", err)
	}
	if c, _ := notify.CountUnread(ctx, "usr_1", "org_a"); c != 1 {
		t.Fatalf("expected 1 unread remaining after DeleteDatabase, got %d", c)
	}

	// ClearDatabase only removes notifications for the target (userID, tenantID).
	if err := notify.ClearDatabase(ctx, "usr_1", "org_a"); err != nil {
		t.Fatalf("ClearDatabase: %v", err)
	}
	if list, _ := notify.ListDatabase(ctx, "usr_1", "org_a", 10); len(list) != 0 {
		t.Fatalf("expected 0 notifications for usr_1/org_a after ClearDatabase, got %+v", list)
	}
	if c, _ := notify.CountUnread(ctx, "usr_1", "org_b"); c != 1 {
		t.Fatalf("expected usr_1/org_b unaffected by ClearDatabase, got %d", c)
	}
	if c, _ := notify.CountUnread(ctx, "usr_2", "org_a"); c != 1 {
		t.Fatalf("expected usr_2/org_a unaffected by ClearDatabase, got %d", c)
	}
}

func TestMultipleFlashNotificationsAndLegacyBackwardsCompatibility(t *testing.T) {
	b := notify.NewLaravelBroadcaster()

	client := laraveltest.New(t, laravel.Options{
		Config: laraveltest.Config(),
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(inertia.Middleware{})
		},
		Routes: laravel.Routes{
			Web: func(r *routing.Router, _ *config.Config) {
				r.Post("/multi-flash", func(req *web.Request) *web.Response {
					b.SendFlash(req, notify.Success("First toast").ID("f1").Build())
					b.SendFlash(req, notify.Warning("Second toast").ID("f2").Build())
					b.SendFlash(req, notify.Info("Third toast").ID("f3").Build())
					return web.Redirect("/read-flash")
				})
				r.Post("/legacy-only", func(req *web.Request) *web.Response {
					inertia.Flash(req, "filago_notification", notify.Info("Legacy single").ID("leg_1").Build())
					return web.Redirect("/read-flash")
				})
				r.Post("/legacy-then-send", func(req *web.Request) *web.Response {
					inertia.Flash(req, "filago_notification", notify.Info("Legacy first").ID("mix_1").Build())
					b.SendFlash(req, notify.Success("Appended second").ID("mix_2").Build())
					return web.Redirect("/read-flash")
				})
				r.Get("/read-flash", func(req *web.Request) *web.Response {
					return web.JSON(notify.FlashNotifications(req))
				})
			},
		},
	})

	// 1. Multiple SendFlash calls in one request accumulate in order across redirect.
	res := client.Post("/multi-flash", nil)
	res.AssertRedirect("/read-flash").AssertOK()
	got := res.JSON[[]wire.Notification]()
	if len(got) != 3 || got[0].Title != "First toast" || got[1].Title != "Second toast" || got[2].Title != "Third toast" {
		t.Fatalf("expected 3 ordered flash notifications, got %+v", got)
	}

	// 2. Legacy single filago_notification key remains readable.
	legRes := client.Post("/legacy-only", nil)
	legRes.AssertRedirect("/read-flash").AssertOK()
	legGot := legRes.JSON[[]wire.Notification]()
	if len(legGot) != 1 || legGot[0].ID != "leg_1" || legGot[0].Title != "Legacy single" {
		t.Fatalf("expected legacy single flash notification, got %+v", legGot)
	}

	// 3. Mixing legacy filago_notification followed by SendFlash preserves both without duplication.
	mixRes := client.Post("/legacy-then-send", nil)
	mixRes.AssertRedirect("/read-flash").AssertOK()
	mixGot := mixRes.JSON[[]wire.Notification]()
	if len(mixGot) != 2 || mixGot[0].ID != "mix_1" || mixGot[1].ID != "mix_2" {
		t.Fatalf("expected 2 non-duplicated flash notifications, got %+v", mixGot)
	}
}
