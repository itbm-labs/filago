package notify_test

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/broadcasttest"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"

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

	if err := notify.MarkRead(ctx, "usr_7", items[0].ID); err != nil {
		t.Fatalf("MarkRead: %v", err)
	}
	afterRead, _ := notify.ListDatabase(ctx, "usr_7", "org_42", 10)
	if afterRead[0].ReadAt == nil {
		t.Fatalf("expected ReadAt to be set after MarkRead")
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
