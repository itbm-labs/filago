package commands

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"github.com/itbm-labs/filago/data"
)

type generatorFlags struct {
	dir    string
	pkg    string
	module string
	force  bool
}

func (g *generatorFlags) bind(fs *flag.FlagSet, defaultDir, defaultPkg string) {
	fs.StringVar(&g.dir, "dir", defaultDir, "Target directory for generated Go file")
	fs.StringVar(&g.pkg, "package", defaultPkg, "Go package name")
	fs.StringVar(&g.module, "module", "app", "Host application Go module path")
	fs.BoolVar(&g.force, "force", false, "Overwrite existing file if present")
}

type templateData struct {
	Package    string
	Module     string
	TypeName   string
	Slug       string
	FileBase   string
	ModelName  string
	ParentName string
	ChildName  string
	Cluster    string
}

func writeGeneratedFile(c *console.Console, targetPath string, force bool, tmplText string, td templateData) error {
	if !force {
		if _, err := os.Stat(targetPath); err == nil {
			return fmt.Errorf("file already exists: %s (pass --force to overwrite)", targetPath)
		}
	}

	tmpl, err := template.New("gen").Parse(tmplText)
	if err != nil {
		return fmt.Errorf("parse template: %w", err)
	}
	var raw bytes.Buffer
	if err := tmpl.Execute(&raw, td); err != nil {
		return fmt.Errorf("execute template: %w", err)
	}

	formatted, err := format.Source(raw.Bytes())
	if err != nil {
		return fmt.Errorf("gofmt generated source: %w\n%s", err, raw.String())
	}

	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", filepath.Dir(targetPath), err)
	}
	if err := os.WriteFile(targetPath, formatted, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", targetPath, err)
	}
	c.Successf("Created %s", targetPath)
	return nil
}

func toPascal(name string) string {
	parts := strings.FieldsFunc(name, func(r rune) bool { return r == '_' || r == '-' || r == ' ' || r == '/' })
	var b strings.Builder
	for _, p := range parts {
		if len(p) > 0 {
			b.WriteString(strings.ToUpper(p[:1]) + p[1:])
		}
	}
	return b.String()
}

func toSlug(name string) string {
	return strings.ReplaceAll(data.ToSnakeCase(toPascal(name)), "_", "-")
}

// -----------------------------------------------------------------------------
// 1. make:filago-panel
// -----------------------------------------------------------------------------

type MakePanelCommand struct {
	generatorFlags
}

func (*MakePanelCommand) Name() string        { return "make:filago-panel" }
func (*MakePanelCommand) Description() string { return "Scaffold a new Filago Panel configuration" }
func (*MakePanelCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "id", Description: "Panel identifier (e.g. admin)", Required: true}}
}
func (cmd *MakePanelCommand) Flags(fs *flag.FlagSet) { cmd.bind(fs, "panels", "panels") }
func (cmd *MakePanelCommand) Run(_ context.Context, c *console.Console) error {
	name := c.Args[0]
	td := templateData{
		Package:  cmd.pkg,
		TypeName: toPascal(name),
		Slug:     toSlug(name),
		FileBase: data.ToSnakeCase(toPascal(name)),
	}
	return writeGeneratedFile(c, filepath.Join(cmd.dir, td.FileBase+".go"), cmd.force, panelTemplate, td)
}

const panelTemplate = `package {{.Package}}

import (
	"github.com/itbm-labs/filago"
	"github.com/itbm-labs/filago/wire"
)

// {{.TypeName}} constructs the {{.Slug}} Filago Panel.
func {{.TypeName}}() *filago.Panel {
	return filago.NewPanel("{{.Slug}}").
		SetPath("/{{.Slug}}").
		BrandName("{{.TypeName}}").
		Colors(wire.ColorPalette{
			Primary: "amber",
			Danger:  "rose",
			Success: "emerald",
			Warning: "amber",
			Info:    "sky",
			Gray:    "zinc",
		}).
		DatabaseTransactions().
		Login().
		MFA()
}
`

// -----------------------------------------------------------------------------
// 2. make:filago-resource
// -----------------------------------------------------------------------------

type MakeResourceCommand struct {
	generatorFlags
	model   string
	cluster string
}

func (*MakeResourceCommand) Name() string        { return "make:filago-resource" }
func (*MakeResourceCommand) Description() string { return "Scaffold a new generic Filago Resource[T]" }
func (*MakeResourceCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "name", Description: "Resource name (e.g. Order)", Required: true}}
}
func (cmd *MakeResourceCommand) Flags(fs *flag.FlagSet) {
	cmd.bind(fs, "resources", "resources")
	fs.StringVar(&cmd.model, "model", "", "Model struct name (defaults to resource name)")
	fs.StringVar(&cmd.cluster, "cluster", "", "Optional Cluster slug")
}
func (cmd *MakeResourceCommand) Run(_ context.Context, c *console.Console) error {
	name := strings.TrimSuffix(toPascal(c.Args[0]), "Resource")
	modelName := cmd.model
	if modelName == "" {
		modelName = name
	}
	td := templateData{
		Package:   cmd.pkg,
		Module:    cmd.module,
		TypeName:  name + "Resource",
		ModelName: modelName,
		Slug:      toSlug(name) + "s",
		FileBase:  data.ToSnakeCase(name) + "_resource",
		Cluster:   cmd.cluster,
	}
	return writeGeneratedFile(c, filepath.Join(cmd.dir, td.FileBase+".go"), cmd.force, resourceTemplate, td)
}

const resourceTemplate = `package {{.Package}}

import (
	"github.com/itbm-labs/filago"
	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/table"
)

// {{.ModelName}} represents the record managed by {{.TypeName}}.
type {{.ModelName}} struct {
	ID   string ` + "`json:\"id\" db:\"id\"`" + `
	Name string ` + "`json:\"name\" db:\"name\"`" + `
}

// {{.TypeName}} defines the Form, Infolist, and Table blueprints for {{.ModelName}}.
type {{.TypeName}} struct {
	filago.BaseResource[{{.ModelName}}]
	Repo data.Repository[{{.ModelName}}]
}

func (r *{{.TypeName}}) Slug() string                         { return "{{.Slug}}" }
func (r *{{.TypeName}}) Repository() data.Repository[{{.ModelName}}] { return r.Repo }
{{if .Cluster}}func (r *{{.TypeName}}) ClusterSlug() string                  { return "{{.Cluster}}" }{{end}}

func (r *{{.TypeName}}) Form(b *schema.Builder[{{.ModelName}}]) *schema.Blueprint {
	return b.Components(
		schema.Section("Details",
			schema.TextInput("name").Label("Name").Required(),
		),
	).Build()
}

func (r *{{.TypeName}}) Infolist(b *schema.Builder[{{.ModelName}}]) *schema.Blueprint {
	return b.Components(
		schema.TextEntry("id").Copyable(),
		schema.TextEntry("name"),
	).Build()
}

func (r *{{.TypeName}}) Table(b *table.Builder[{{.ModelName}}]) *table.Blueprint {
	return b.Columns(
		table.TextColumn("name").Sortable().Searchable(),
	).Build()
}
`

// -----------------------------------------------------------------------------
// 3. make:filago-page
// -----------------------------------------------------------------------------

type MakePageCommand struct {
	generatorFlags
	cluster string
}

func (*MakePageCommand) Name() string        { return "make:filago-page" }
func (*MakePageCommand) Description() string { return "Scaffold a new custom Filago Page" }
func (*MakePageCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "name", Description: "Page name (e.g. Settings)", Required: true}}
}
func (cmd *MakePageCommand) Flags(fs *flag.FlagSet) {
	cmd.bind(fs, "pages", "pages")
	fs.StringVar(&cmd.cluster, "cluster", "", "Optional Cluster slug")
}
func (cmd *MakePageCommand) Run(_ context.Context, c *console.Console) error {
	name := strings.TrimSuffix(toPascal(c.Args[0]), "Page")
	td := templateData{
		Package:  cmd.pkg,
		TypeName: name + "Page",
		Slug:     toSlug(name),
		FileBase: data.ToSnakeCase(name) + "_page",
		Cluster:  cmd.cluster,
	}
	return writeGeneratedFile(c, filepath.Join(cmd.dir, td.FileBase+".go"), cmd.force, pageTemplate, td)
}

const pageTemplate = `package {{.Package}}

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/itbm-labs/filago"
)

// New{{.TypeName}} constructs the {{.Slug}} custom Filago Page.
func New{{.TypeName}}() *filago.CustomPageBuilder {
	return filago.NewPage("{{.Slug}}", "{{.TypeName}}").
		{{if .Cluster}}ClusterSlug("{{.Cluster}}").{{end}}
		Props(func(_ *web.Request) (inertia.Props, error) {
			return inertia.Props{}, nil
		})
}
`

// -----------------------------------------------------------------------------
// 4. make:filago-widget
// -----------------------------------------------------------------------------

type MakeWidgetCommand struct {
	generatorFlags
	kind string
}

func (*MakeWidgetCommand) Name() string { return "make:filago-widget" }
func (*MakeWidgetCommand) Description() string {
	return "Scaffold a new Filago Widget (stats, chart, or custom)"
}
func (*MakeWidgetCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "name", Description: "Widget name (e.g. RevenueStats)", Required: true}}
}
func (cmd *MakeWidgetCommand) Flags(fs *flag.FlagSet) {
	cmd.bind(fs, "widgets", "widgets")
	fs.StringVar(&cmd.kind, "type", "stats", "Widget kind: stats | chart | custom")
}
func (cmd *MakeWidgetCommand) Run(_ context.Context, c *console.Console) error {
	name := strings.TrimSuffix(toPascal(c.Args[0]), "Widget")
	td := templateData{
		Package:  cmd.pkg,
		TypeName: name + "Widget",
		Slug:     data.ToSnakeCase(name),
		FileBase: data.ToSnakeCase(name) + "_widget",
	}
	tmpl := widgetTemplate
	switch strings.ToLower(strings.TrimSpace(cmd.kind)) {
	case "chart":
		tmpl = widgetChartTemplate
	case "custom":
		tmpl = widgetCustomTemplate
	}
	return writeGeneratedFile(c, filepath.Join(cmd.dir, td.FileBase+".go"), cmd.force, tmpl, td)
}

const widgetTemplate = `package {{.Package}}

import (
	"context"

	"github.com/itbm-labs/filago/widget"
	"github.com/itbm-labs/filago/wire"
)

// New{{.TypeName}} builds the {{.Slug}} dashboard widget.
func New{{.TypeName}}() *widget.StatsOverviewWidget {
	return widget.NewStatsOverview("{{.Slug}}", func(_ context.Context, _ map[string]any) ([]wire.StatItem, error) {
		return []wire.StatItem{
			widget.Stat("Total", "0"),
		}, nil
	})
}
`

const widgetChartTemplate = `package {{.Package}}

import (
	"context"

	"github.com/itbm-labs/filago/widget"
	"github.com/itbm-labs/filago/wire"
)

// New{{.TypeName}} builds the {{.Slug}} chart widget.
func New{{.TypeName}}() *widget.ChartWidget {
	return widget.NewChart("{{.Slug}}", "{{.TypeName}}", func(_ context.Context, _ map[string]any) (wire.ChartPayload, error) {
		return wire.ChartPayload{
			Type:   "bar",
			Labels: []string{},
			Datasets: []wire.ChartDataset{
				{Label: "Series", Data: []float64{}},
			},
		}, nil
	})
}
`

const widgetCustomTemplate = `package {{.Package}}

import (
	"context"

	"github.com/itbm-labs/filago/widget"
)

// New{{.TypeName}} builds the {{.Slug}} custom widget.
func New{{.TypeName}}() *widget.CustomWidget {
	return widget.NewCustom("{{.Slug}}", "{{.TypeName}}", func(_ context.Context, _ map[string]any) (any, error) {
		return map[string]any{}, nil
	})
}
`

// -----------------------------------------------------------------------------
// 5. make:filago-relation
// -----------------------------------------------------------------------------

type MakeRelationCommand struct {
	generatorFlags
	parent string
	child  string
}

func (*MakeRelationCommand) Name() string { return "make:filago-relation" }
func (*MakeRelationCommand) Description() string {
	return "Scaffold a new Filago RelationManager[Parent, Child]"
}
func (*MakeRelationCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "name", Description: "Relation name (e.g. OrderItems)", Required: true}}
}
func (cmd *MakeRelationCommand) Flags(fs *flag.FlagSet) {
	cmd.bind(fs, "relations", "relations")
	fs.StringVar(&cmd.parent, "parent", "ParentRecord", "Parent Go struct type")
	fs.StringVar(&cmd.child, "child", "ChildRecord", "Child Go struct type")
}
func (cmd *MakeRelationCommand) Run(_ context.Context, c *console.Console) error {
	name := toPascal(c.Args[0])
	td := templateData{
		Package:    cmd.pkg,
		TypeName:   name + "RelationManager",
		Slug:       data.ToSnakeCase(name),
		FileBase:   data.ToSnakeCase(name) + "_relation",
		ParentName: cmd.parent,
		ChildName:  cmd.child,
	}
	return writeGeneratedFile(c, filepath.Join(cmd.dir, td.FileBase+".go"), cmd.force, relationTemplate, td)
}

const relationTemplate = `package {{.Package}}

import (
	"github.com/itbm-labs/filago"
	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/table"
)

// New{{.TypeName}} builds a RelationManager bound to a parent Resource.
func New{{.TypeName}}[Parent, Child any](repo data.Repository[Child], foreignKey string) filago.RegisteredRelationManager {
	return filago.BindRelationManager(filago.RelationManager[Parent, Child]{
		RelationKey: "{{.Slug}}",
		Label:       "{{.TypeName}}",
		Kind:        "has_many",
		ForeignKey:  foreignKey,
		Repo:        repo,
		BuildTable: func(b *table.Builder[Child]) *table.Blueprint {
			return b.Columns(
				table.TextColumn("id").Sortable(),
			).Build()
		},
	})
}
`

// -----------------------------------------------------------------------------
// 6. make:filago-cluster
// -----------------------------------------------------------------------------

type MakeClusterCommand struct {
	generatorFlags
}

func (*MakeClusterCommand) Name() string        { return "make:filago-cluster" }
func (*MakeClusterCommand) Description() string { return "Scaffold a new Filago Cluster definition" }
func (*MakeClusterCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "name", Description: "Cluster name (e.g. Settings)", Required: true}}
}
func (cmd *MakeClusterCommand) Flags(fs *flag.FlagSet) { cmd.bind(fs, "clusters", "clusters") }
func (cmd *MakeClusterCommand) Run(_ context.Context, c *console.Console) error {
	name := toPascal(c.Args[0])
	td := templateData{
		Package:  cmd.pkg,
		TypeName: name + "Cluster",
		Slug:     toSlug(name),
		FileBase: data.ToSnakeCase(name) + "_cluster",
	}
	return writeGeneratedFile(c, filepath.Join(cmd.dir, td.FileBase+".go"), cmd.force, clusterTemplate, td)
}

const clusterTemplate = `package {{.Package}}

import "github.com/itbm-labs/filago"

// {{.TypeName}} groups related Resources and Pages under /{{.Slug}}.
func {{.TypeName}}() filago.Cluster {
	return filago.Cluster{
		Slug:  "{{.Slug}}",
		Title: "{{.TypeName}}",
		Icon:  "heroicon-o-squares-2x2",
	}
}
`

// -----------------------------------------------------------------------------
// 7. make:filago-exporter
// -----------------------------------------------------------------------------

type MakeExporterCommand struct {
	generatorFlags
}

func (*MakeExporterCommand) Name() string { return "make:filago-exporter" }
func (*MakeExporterCommand) Description() string {
	return "Scaffold a new streaming Filago CSV Exporter"
}
func (*MakeExporterCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "name", Description: "Exporter name (e.g. OrderExporter)", Required: true}}
}
func (cmd *MakeExporterCommand) Flags(fs *flag.FlagSet) { cmd.bind(fs, "exporters", "exporters") }
func (cmd *MakeExporterCommand) Run(_ context.Context, c *console.Console) error {
	name := strings.TrimSuffix(toPascal(c.Args[0]), "Exporter")
	td := templateData{
		Package:  cmd.pkg,
		TypeName: name + "Exporter",
		Slug:     data.ToSnakeCase(name),
		FileBase: data.ToSnakeCase(name) + "_exporter",
	}
	return writeGeneratedFile(c, filepath.Join(cmd.dir, td.FileBase+".go"), cmd.force, exporterTemplate, td)
}

const exporterTemplate = `package {{.Package}}

import (
	"context"
	"io"

	"github.com/itbm-labs/filago/action"
	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/wire"
)

// Export{{.TypeName}} streams records from repo into w as CSV.
func Export{{.TypeName}}[T any](ctx context.Context, repo data.Repository[T], spec data.QuerySpec, w io.Writer, reporter action.ProgressReporter) (wire.JobProgressEvent, error) {
	cols := []action.ExportColumn[T]{
		{Key: "id", Label: "ID"},
	}
	return action.ExportCSV(ctx, "", "{{.TypeName}}", repo, spec, cols, w, reporter)
}
`

// -----------------------------------------------------------------------------
// 8. make:filago-importer
// -----------------------------------------------------------------------------

type MakeImporterCommand struct {
	generatorFlags
}

func (*MakeImporterCommand) Name() string { return "make:filago-importer" }
func (*MakeImporterCommand) Description() string {
	return "Scaffold a new streaming Filago CSV Importer"
}
func (*MakeImporterCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "name", Description: "Importer name (e.g. OrderImporter)", Required: true}}
}
func (cmd *MakeImporterCommand) Flags(fs *flag.FlagSet) { cmd.bind(fs, "importers", "importers") }
func (cmd *MakeImporterCommand) Run(_ context.Context, c *console.Console) error {
	name := strings.TrimSuffix(toPascal(c.Args[0]), "Importer")
	td := templateData{
		Package:  cmd.pkg,
		TypeName: name + "Importer",
		Slug:     data.ToSnakeCase(name),
		FileBase: data.ToSnakeCase(name) + "_importer",
	}
	return writeGeneratedFile(c, filepath.Join(cmd.dir, td.FileBase+".go"), cmd.force, importerTemplate, td)
}

const importerTemplate = `package {{.Package}}

import (
	"context"
	"io"

	"github.com/itbm-labs/filago/action"
)

// Import{{.TypeName}} streams and validates CSV rows from r.
func Import{{.TypeName}}(ctx context.Context, r io.Reader, handleRow func(ctx context.Context, row map[string]string) error, reporter action.ProgressReporter) (action.ImportResult, error) {
	cols := []action.ImportColumn{
		{Key: "name", Label: "Name", Required: true},
	}
	return action.ImportCSV(ctx, "", "{{.TypeName}}", r, cols, handleRow, reporter)
}
`

// -----------------------------------------------------------------------------
// 9. make:filago-plugin
// -----------------------------------------------------------------------------

type MakePluginCommand struct {
	generatorFlags
}

func (*MakePluginCommand) Name() string        { return "make:filago-plugin" }
func (*MakePluginCommand) Description() string { return "Scaffold a new reusable Filago Plugin" }
func (*MakePluginCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "name", Description: "Plugin name (e.g. AuditLog)", Required: true}}
}
func (cmd *MakePluginCommand) Flags(fs *flag.FlagSet) { cmd.bind(fs, "plugins", "plugins") }
func (cmd *MakePluginCommand) Run(_ context.Context, c *console.Console) error {
	name := strings.TrimSuffix(toPascal(c.Args[0]), "Plugin")
	td := templateData{
		Package:  cmd.pkg,
		TypeName: name + "Plugin",
		Slug:     toSlug(name),
		FileBase: data.ToSnakeCase(name) + "_plugin",
	}
	return writeGeneratedFile(c, filepath.Join(cmd.dir, td.FileBase+".go"), cmd.force, pluginTemplate, td)
}

const pluginTemplate = `package {{.Package}}

import "github.com/itbm-labs/filago"

// {{.TypeName}} extends any Filago Panel without modifying core packages.
type {{.TypeName}} struct{}

func (*{{.TypeName}}) ID() string { return "{{.Slug}}" }

func (*{{.TypeName}}) Register(_ *filago.Panel) error {
	return nil
}

func (*{{.TypeName}}) Boot(_ *filago.Panel) error {
	return nil
}
`
