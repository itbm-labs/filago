package commands

import (
	"bytes"
	"cmp"
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"text/template"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/str"

	"github.com/itbm-labs/filago/internal/naming"
)

//go:embed templates
var templateFiles embed.FS

var templates = template.Must(template.ParseFS(templateFiles, "templates/*.tmpl"))

// generator describes one make:filago-* command.
type generator struct {
	kind        string // The name after "make:filago-"
	description string
	argument    laravel.Argument
	defaultName string // For an optional argument
	plainName   bool   // The names in the file do not end with the kind
	dir         string
	flags       func(cmd *makeCommand, fs *flag.FlagSet)
	// prepare sets the data that is specific to the generator.
	prepare func(cmd *makeCommand, file *generatedFile) error
}

// generatedFile is the data for the template of a generator.
type generatedFile struct {
	Package string
	Imports []string // Import paths of the model types

	// The name in the forms that the templates use, for example for "order items":
	Name       string // OrderItems
	TypeName   string // OrderItemsTable
	Title      string // Order Items
	Slug       string // order-items
	PluralSlug string // order-items
	Key        string // order_items

	ModelName  string
	NewModel   bool // The file declares the model
	ParentName string
	ChildName  string
	TypeParams string
	Cluster    string
	UserName   string
	UserEmail  string

	template string
	path     string
}

// makeCommand runs a generator. Laravel runs each call on a copy of it, so that it can hold the
// values of the flags.
type makeCommand struct {
	generator

	targetDir string
	pkg       string
	module    string
	model     string
	parent    string
	child     string
	cluster   string
	widget    string
	userName  string
	userEmail string
	force     bool
}

func (cmd *makeCommand) Name() string                  { return "make:filago-" + cmd.kind }
func (cmd *makeCommand) Description() string           { return cmd.description }
func (cmd *makeCommand) Arguments() []laravel.Argument { return []laravel.Argument{cmd.argument} }

func (cmd *makeCommand) Flags(fs *flag.FlagSet) {
	fs.StringVar(&cmd.targetDir, "dir", cmd.dir, "Directory for the new file")
	fs.BoolVar(&cmd.force, "force", false, "Overwrite the file if it exists")
	if cmd.kind != "theme" {
		fs.StringVar(&cmd.pkg, "package", cmd.dir, "Go package name")
	}
	if cmd.flags != nil {
		cmd.flags(cmd, fs)
	}
}

func (cmd *makeCommand) Run(_ context.Context, c *console.Console) error {
	argument := cmd.defaultName
	if len(c.Args) > 0 && strings.TrimSpace(c.Args[0]) != "" {
		argument = c.Args[0]
	}
	file := cmd.newFile(toPascal(argument))
	if file.Name == "" {
		return fmt.Errorf("%q is not a name", argument)
	}
	if cmd.prepare != nil {
		if err := cmd.prepare(cmd, file); err != nil {
			return err
		}
	}
	if err := file.write(cmd.force); err != nil {
		return err
	}
	c.Successf("Created %s", file.path)
	return nil
}

// newFile returns the file for a PascalCase name. The name can end with the kind of the
// generator, so "Order" and "OrderResource" make the same resource.
func (cmd *makeCommand) newFile(name string) *generatedFile {
	typeName, fileSuffix := name, ""
	if !cmd.plainName {
		suffix := naming.UpperFirst(cmd.kind)
		name = cmp.Or(strings.TrimSuffix(name, suffix), name)
		typeName, fileSuffix = name+suffix, "_"+cmd.kind
	}
	key := naming.SnakeCase(name)
	slug := strings.ReplaceAll(key, "_", "-")
	return &generatedFile{
		Package:    cmd.pkg,
		Name:       name,
		TypeName:   typeName,
		Title:      naming.Humanize(key, "_"),
		Slug:       slug,
		PluralSlug: str.Plural(slug),
		Key:        key,
		Cluster:    cmd.cluster,
		template:   cmd.kind + ".go.tmpl",
		path:       filepath.Join(cmd.targetDir, key+fileSuffix+".go"),
	}
}

// write renders the template and saves the file.
func (f *generatedFile) write(overwrite bool) error {
	var content bytes.Buffer
	if err := templates.ExecuteTemplate(&content, f.template, f); err != nil {
		return err
	}
	source := content.Bytes()
	if filepath.Ext(f.path) == ".go" {
		var err error
		if source, err = format.Source(source); err != nil {
			return fmt.Errorf("the names do not make valid Go code: %w", err)
		}
	}

	if err := os.MkdirAll(filepath.Dir(f.path), 0o755); err != nil {
		return err
	}
	mode := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if overwrite {
		mode = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	out, err := os.OpenFile(f.path, mode, 0o644)
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("file already exists: %s (pass --force to overwrite)", f.path)
	}
	if err != nil {
		return err
	}
	_, err = out.Write(source)
	return errors.Join(err, out.Close())
}

func toPascal(name string) string {
	var b strings.Builder
	for part := range strings.FieldsFuncSeq(name, func(r rune) bool { return strings.ContainsRune("_- /", r) }) {
		b.WriteString(naming.UpperFirst(part))
	}
	return b.String()
}

// A type in another package of the application, such as "models.Order" or
// "domain/orders.Order".
var qualifiedType = regexp.MustCompile(`^((?:[\w-]+/)*[a-z]\w*)\.([A-Z]\w*)$`)

// resolveModel returns the Go type for spec, and adds the import of its package. A type
// without a package is a type in the generated package.
func (cmd *makeCommand) resolveModel(file *generatedFile, spec string) (string, error) {
	parts := qualifiedType.FindStringSubmatch(spec)
	if parts == nil {
		return spec, nil
	}
	if cmd.module == "" {
		var err error
		if cmd.module, err = currentModule(); err != nil {
			return "", err
		}
	}
	if importPath := cmd.module + "/" + parts[1]; !slices.Contains(file.Imports, importPath) {
		file.Imports = append(file.Imports, importPath)
		slices.Sort(file.Imports)
	}
	return path.Base(parts[1]) + "." + parts[2], nil
}

func currentModule() (string, error) {
	content, err := os.ReadFile("go.mod")
	if err != nil {
		return "", fmt.Errorf("find the module path: %w (pass --module)", err)
	}
	for line := range strings.Lines(string(content)) {
		if name, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return strings.Trim(strings.TrimSpace(name), `"`), nil
		}
	}
	return "", errors.New("go.mod has no module line (pass --module)")
}

func moduleFlag(cmd *makeCommand, fs *flag.FlagSet) {
	fs.StringVar(&cmd.module, "module", "", "Go module path for the import of a type such as models.Order (defaults to the module in go.mod)")
}

func clusterFlag(cmd *makeCommand, fs *flag.FlagSet) {
	fs.StringVar(&cmd.cluster, "cluster", "", "Slug of the cluster that it belongs to")
}

func recordFlags(cmd *makeCommand, fs *flag.FlagSet) {
	moduleFlag(cmd, fs)
	fs.StringVar(&cmd.model, "model", "map[string]any", "Record type, for example models.Order")
}

func prepareRecord(cmd *makeCommand, file *generatedFile) (err error) {
	file.ModelName, err = cmd.resolveModel(file, cmd.model)
	return err
}

func requiredName(description string) laravel.Argument {
	return laravel.Argument{Name: "name", Description: description, Required: true}
}

var generators = []generator{
	{
		kind:        "panel",
		description: "Create a Filago panel",
		argument:    laravel.Argument{Name: "id", Description: "Panel identifier (e.g. admin)", Required: true},
		plainName:   true,
		dir:         "panels",
		flags: func(cmd *makeCommand, fs *flag.FlagSet) {
			moduleFlag(cmd, fs)
			fs.StringVar(&cmd.model, "user", "", "User model for the sign-in pages, for example models.User")
		},
		prepare: prepareRecord,
	},
	{
		kind:        "resource",
		description: "Create a Filago resource for a model",
		argument:    requiredName("Resource name (e.g. Order)"),
		dir:         "resources",
		flags: func(cmd *makeCommand, fs *flag.FlagSet) {
			moduleFlag(cmd, fs)
			clusterFlag(cmd, fs)
			fs.StringVar(&cmd.model, "model", "", "Model type, for example models.Order (without it, the file has a new model)")
		},
		prepare: func(cmd *makeCommand, file *generatedFile) error {
			file.NewModel = cmd.model == ""
			cmd.model = cmp.Or(cmd.model, file.Name)
			return prepareRecord(cmd, file)
		},
	},
	{
		kind:        "page",
		description: "Create a custom Filago page",
		argument:    requiredName("Page name (e.g. Settings)"),
		dir:         "pages",
		flags:       clusterFlag,
	},
	{
		kind:        "widget",
		description: "Create a Filago widget",
		argument:    requiredName("Widget name (e.g. RevenueStats)"),
		dir:         "widgets",
		flags: func(cmd *makeCommand, fs *flag.FlagSet) {
			fs.StringVar(&cmd.widget, "type", "stats", "Widget type: stats, chart, or custom")
		},
		prepare: func(cmd *makeCommand, file *generatedFile) error {
			if !slices.Contains([]string{"stats", "chart", "custom"}, cmd.widget) {
				return fmt.Errorf("unknown widget type %q (use stats, chart, or custom)", cmd.widget)
			}
			file.template = "widget_" + cmd.widget + ".go.tmpl"
			return nil
		},
	},
	{
		kind:        "relation",
		description: "Create a Filago relation manager",
		argument:    requiredName("Relation name (e.g. OrderItems)"),
		dir:         "relations",
		flags: func(cmd *makeCommand, fs *flag.FlagSet) {
			moduleFlag(cmd, fs)
			fs.StringVar(&cmd.parent, "parent", "", "Parent type, for example models.Order (without it, a type parameter)")
			fs.StringVar(&cmd.child, "child", "", "Child type, for example models.Item (without it, a type parameter)")
		},
		prepare: func(cmd *makeCommand, file *generatedFile) (err error) {
			file.TypeName = file.Name + "RelationManager"
			var typeParams []string
			if cmd.parent == "" {
				cmd.parent = "Parent"
				typeParams = append(typeParams, cmd.parent)
			}
			if cmd.child == "" {
				cmd.child = "Child"
				typeParams = append(typeParams, cmd.child)
			}
			file.TypeParams = strings.Join(typeParams, ", ")
			if file.ParentName, err = cmd.resolveModel(file, cmd.parent); err != nil {
				return err
			}
			file.ChildName, err = cmd.resolveModel(file, cmd.child)
			return err
		},
	},
	{
		kind:        "cluster",
		description: "Create a Filago cluster",
		argument:    requiredName("Cluster name (e.g. Settings)"),
		dir:         "clusters",
	},
	{
		kind:        "exporter",
		description: "Create a Filago CSV exporter",
		argument:    requiredName("Exporter name (e.g. OrderExporter)"),
		dir:         "exporters",
	},
	{
		kind:        "importer",
		description: "Create a Filago CSV importer",
		argument:    requiredName("Importer name (e.g. OrderImporter)"),
		dir:         "importers",
	},
	{
		kind:        "plugin",
		description: "Create a Filago plugin",
		argument:    requiredName("Plugin name (e.g. AuditLog)"),
		dir:         "plugins",
	},
	{
		kind:        "user",
		description: "Create a user model that can sign in to a Filago panel, and a function that saves a first user",
		argument:    laravel.Argument{Name: "name", Description: "User type name (defaults to AdminUser)"},
		defaultName: "AdminUser",
		plainName:   true,
		dir:         "users",
		flags: func(cmd *makeCommand, fs *flag.FlagSet) {
			fs.StringVar(&cmd.userName, "name", "Admin", "Name of the first user")
			fs.StringVar(&cmd.userEmail, "email", "admin@example.com", "Email address of the first user")
		},
		prepare: func(cmd *makeCommand, file *generatedFile) error {
			file.UserName, file.UserEmail = cmd.userName, cmd.userEmail
			return nil
		},
	},
	{
		kind:        "theme",
		description: "Create a stylesheet with a custom Filago theme",
		argument:    laravel.Argument{Name: "panel", Description: "Panel identifier (e.g. admin)", Required: true},
		plainName:   true,
		dir:         "resources/css/filago",
		prepare: func(cmd *makeCommand, file *generatedFile) error {
			file.template = "theme.css.tmpl"
			file.path = filepath.Join(cmd.targetDir, file.Slug+".css")
			return nil
		},
	},
	{
		kind:        "form",
		description: "Create a Filago form schema",
		argument:    requiredName("Form name (e.g. OrderForm)"),
		dir:         "schemas",
		flags:       recordFlags,
		prepare:     prepareRecord,
	},
	{
		kind:        "table",
		description: "Create a Filago table",
		argument:    requiredName("Table name (e.g. OrdersTable)"),
		dir:         "tables",
		flags:       recordFlags,
		prepare:     prepareRecord,
	},
	{
		kind:        "infolist",
		description: "Create a Filago infolist schema",
		argument:    requiredName("Infolist name (e.g. OrderInfolist)"),
		dir:         "schemas",
		flags:       recordFlags,
		prepare:     prepareRecord,
	},
}
