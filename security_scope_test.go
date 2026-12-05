package filago_test

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/itbm-labs/filago"
	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/wire"
)

func TestActionTokenRecordScopeCannotBeReplayedAcrossRecords(t *testing.T) {
	repo := data.NewMemoryRepository(data.MemoryConfig[orderModel]{
		KeyOf: func(o orderModel) string { return o.ID },
	},
		orderModel{ID: "ord_104", Number: "INV-104", Status: "pending", TotalCents: 1000},
		orderModel{ID: "ord_999", Number: "INV-999", Status: "pending", TotalCents: 2000},
	)

	panel := filago.NewPanel("admin").
		SetPath("/admin").
		Login().
		UserResolver(func(r *web.Request) (filago.PanelUser, bool) {
			return testUser{ID: "usr_7", Name: "Alex", Allow: true, CanEdit: true}, true
		}).
		Resources(filago.BindResource(&orderResource{repo: repo}))

	client := laraveltest.New(t, laravel.Options{
		Config:   laraveltest.Config(),
		Packages: []laravel.Package{filago.Package(panel).WithoutMigrations()},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(inertia.Middleware{})
		},
	})
	inertiaClient := client.WithHeader("X-Inertia", "true")
	edit := inertiaClient.Get("/admin/orders/ord_104/edit")
	edit.AssertOK()
	contextToken := edit.Prop[string]("schema.context_token")

	mounted := client.PostJSON("/admin/_action/mount", wire.ActionMountRequest{
		WireVersion:  wire.Version,
		ContextToken: contextToken,
		MountStack:   []wire.MountFrame{{Action: "refund", RecordKey: "ord_104"}},
	})
	mounted.AssertOK()
	mountedBody := mounted.JSON[wire.ActionMountResponse]()

	// Replaying the token with a different record key in the same operation
	// must fail before the action runs.
	client.PostJSON("/admin/_action/submit", wire.ActionSubmitRequest{
		WireVersion: wire.Version,
		ActionToken: mountedBody.ActionToken,
		MountStack:  []wire.MountFrame{{Action: "refund", RecordKey: "ord_999"}},
		State:       map[string]any{"reason": "cross-record replay"},
	}).AssertForbidden()
}
