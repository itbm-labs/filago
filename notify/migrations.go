package notify

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// Migrations returns the canonical Filago database migrations for notifications,
// imports, and exports tables (`filago_notifications`, `filago_imports`, `filago_exports`).
func Migrations() []db.Migration {
	return []db.Migration{
		{
			Name: "2026_12_04_000001_create_filago_notifications_table",
			Run: func(ctx context.Context) error {
				return schema.Create(ctx, "filago_notifications", func(t *schema.Blueprint) {
					t.String("id").Primary()
					t.String("user_id").Index()
					t.String("tenant_id").Default("").Index()
					t.String("status").Default("info")
					t.String("title")
					t.Text("body").Default("")
					t.String("icon").Default("")
					t.Boolean("persistent").Default(false)
					t.Text("actions").Default("[]")
					t.Timestamp("read_at").Nullable().Index()
					t.Timestamps()
				})
			},
		},
		{
			Name: "2026_12_04_000002_create_filago_imports_table",
			Run: func(ctx context.Context) error {
				return schema.Create(ctx, "filago_imports", func(t *schema.Blueprint) {
					t.String("id").Primary()
					t.String("user_id").Index()
					t.String("tenant_id").Default("").Index()
					t.String("importer")
					t.String("file_name")
					t.String("file_path")
					t.String("status").Default("queued")
					t.BigInteger("total_rows").Default(0)
					t.BigInteger("processed_rows").Default(0)
					t.BigInteger("successful_rows").Default(0)
					t.BigInteger("failed_rows").Default(0)
					t.Timestamp("completed_at").Nullable()
					t.Timestamps()
				})
			},
		},
		{
			Name: "2026_12_04_000003_create_filago_exports_table",
			Run: func(ctx context.Context) error {
				return schema.Create(ctx, "filago_exports", func(t *schema.Blueprint) {
					t.String("id").Primary()
					t.String("user_id").Index()
					t.String("tenant_id").Default("").Index()
					t.String("exporter")
					t.String("file_disk").Default("local")
					t.String("file_name").Default("")
					t.String("status").Default("queued")
					t.BigInteger("total_rows").Default(0)
					t.BigInteger("processed_rows").Default(0)
					t.BigInteger("successful_rows").Default(0)
					t.Timestamp("completed_at").Nullable()
					t.Timestamps()
				})
			},
		},
	}
}
