package commands_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"

	"github.com/itbm-labs/filago/commands"
	"github.com/itbm-labs/filago/schema"
)

func TestAllFilagoGeneratorsAndPruneCommand(t *testing.T) {
	tmpDir := t.TempDir()

	baseClient := laraveltest.New(t, laravel.Options{
		Config: laraveltest.Config(),
	}, laraveltest.FakeDisk("local"))

	disk := baseClient.Disk("local")
	pastStager := schema.NewDiskUploadStager(disk.Disk, []byte("secret-key"))
	if _, _, err := pastStager.Stage(baseClient.Context(), "usr_1", "abandoned.pdf", "application/pdf", strings.NewReader("%PDF-1.4\n%test\n")); err != nil {
		t.Fatalf("Stage: %v", err)
	}
	futurePruner := schema.NewDiskUploadStager(
		disk.Disk,
		[]byte("secret-key"),
		schema.WithUploadClock(func() time.Time { return time.Now().UTC().Add(48 * time.Hour) }),
	)

	client := laraveltest.New(t, laravel.Options{
		Config:   laraveltest.Config(),
		Commands: commands.All(futurePruner),
	})

	cases := []struct {
		line     string
		expected string
	}{
		{"make:filago-panel --dir=" + tmpDir + " admin", filepath.Join(tmpDir, "admin.go")},
		{"make:filago-resource --dir=" + tmpDir + " Order", filepath.Join(tmpDir, "order_resource.go")},
		{"make:filago-page --dir=" + tmpDir + " Billing", filepath.Join(tmpDir, "billing_page.go")},
		{"make:filago-widget --dir=" + tmpDir + " RevenueStats", filepath.Join(tmpDir, "revenue_stats_widget.go")},
		{"make:filago-relation --dir=" + tmpDir + " OrderItems", filepath.Join(tmpDir, "order_items_relation.go")},
		{"make:filago-cluster --dir=" + tmpDir + " Settings", filepath.Join(tmpDir, "settings_cluster.go")},
		{"make:filago-exporter --dir=" + tmpDir + " Order", filepath.Join(tmpDir, "order_exporter.go")},
		{"make:filago-importer --dir=" + tmpDir + " Order", filepath.Join(tmpDir, "order_importer.go")},
		{"make:filago-plugin --dir=" + tmpDir + " AuditLog", filepath.Join(tmpDir, "audit_log_plugin.go")},
		{"make:filago-user --dir=" + tmpDir + " --name=Alice --email=alice@example.com AdminUser", filepath.Join(tmpDir, "admin_user.go")},
		{"make:filago-theme --dir=" + tmpDir + " admin", filepath.Join(tmpDir, "admin.css")},
		{"make:filago-form --dir=" + tmpDir + " OrderForm", filepath.Join(tmpDir, "order_form.go")},
		{"make:filago-table --dir=" + tmpDir + " OrdersTable", filepath.Join(tmpDir, "orders_table.go")},
		{"make:filago-infolist --dir=" + tmpDir + " OrderInfolist", filepath.Join(tmpDir, "order_infolist.go")},
	}

	for _, tc := range cases {
		res := client.Command(tc.line)
		res.AssertSuccessful()
		content, err := os.ReadFile(tc.expected)
		if err != nil {
			t.Fatalf("expected generated file %s: %v", tc.expected, err)
		}
		if len(content) == 0 {
			t.Fatalf("generated file %s is empty", tc.expected)
		}
	}

	pruneRes := client.Command("filago:prune-tmp-uploads --older-than=24h")
	pruneRes.AssertSuccessful()
	pruneRes.AssertErrorOutputContains("Pruned 1 abandoned temporary upload(s).")
}

func TestGeneratorsUseFlagsAndNames(t *testing.T) {
	dir := t.TempDir()
	client := laraveltest.New(t, laravel.Options{
		Config:   laraveltest.Config(),
		Commands: commands.All(nil),
	})

	cases := []struct {
		line string
		file string
		want []string
	}{
		{"make:filago-resource Category", "category_resource.go", []string{`return "categories"`}},
		{"make:filago-page BillingPlans", "billing_plans_page.go", []string{`"billing-plans", "Billing Plans"`}},
		{
			"make:filago-relation --parent=Order --child=LineItem OrderItems", "order_items_relation.go",
			[]string{"NewOrderItemsRelationManager(repo data.Repository[LineItem]", "RelationManager[Order, LineItem]", `"Order Items"`},
		},
		{
			"make:filago-relation --child=Tag OrderTags", "order_tags_relation.go",
			[]string{"NewOrderTagsRelationManager[Parent any](repo data.Repository[Tag]"},
		},
		{`make:filago-user --name='Sam "Q" Lee' Owner`, "owner.go", []string{`"Sam \"Q\" Lee"`}},
	}
	for _, tc := range cases {
		command, rest, _ := strings.Cut(tc.line, " ")
		client.Command(command + " --dir=" + dir + " " + rest).AssertSuccessful()
		content, err := os.ReadFile(filepath.Join(dir, tc.file))
		if err != nil {
			t.Fatalf("%s: %v", tc.line, err)
		}
		for _, want := range tc.want {
			if !strings.Contains(string(content), want) {
				t.Errorf("%s: expected %q in:\n%s", tc.line, want, content)
			}
		}
	}

	client.Command("make:filago-widget --dir=" + dir + " --type=chrat Revenue").AssertFailed()
}
