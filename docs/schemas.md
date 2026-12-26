# Unified Schemas, Forms & Infolists

Filago's `schema` package models **Layouts**, **Primes**, **Form Fields**, and **Infolist Entries** as a single unified immutable AST (`schema.Node` / `schema.ReactiveNode`). Form fields and read-only Infolist entries can be mixed inside the same `schema.Blueprint`. Duplicate node/layout IDs are automatically deduplicated (`_2`, `_3`, …) when `schema.NewBlueprint(...)` freezes the AST.

## Layouts & Primes (`schema/layouts.go`)

- **Containers:**
  - `Grid(columns, children...)`
  - `Section(heading, children...)` — supports `Collapsible`, `Aside`, `Compact`, `Contained`, `Description`, `Icon`, `Columns`, `ColumnsCount`, `HeaderActions`, `FooterActions`, and `Relationship("shipping")` (automatically prefixes nested child field/entry paths as `shipping.<path>`).
  - `Tabs(id, tabs...)` (`ActiveTab`, `PersistTabInQueryString`, `Contained`) + `Tab(label, children...)` (`Icon`, `Badge`, `BadgeColor`, `BadgeFn`).
  - `Wizard(id, steps...)` (`StartOnStep`, `Skippable`, `PersistStepInQueryString`, `SubmitAction`) + `WizardStep(label, children...)`. Server-side per-step validation runs via `schema.ValidateWizardStep` / `schema.ValidateWizardStepByID` and `POST /{panel}/_schema/validate-step`.
  - `Fieldset`, `Split`, `Flex`, `Group` (also supports `Relationship`), and `FusedGroup(children...)` (seamlessly joins adjacent input borders with shared corner radii).
- **Primes:** `Callout`, `EmptyState`, `TextPrime`, `ImagePrime`, `IconPrime`, `UnorderedListPrime`, `EmbeddedActions`.

## Form Fields (`schema/fields.go`)

All fields support fluent metadata and lifecycle modifiers: `Label`, `LabelFn`, `HelperText`, `HelperTextFn`, `Hint`, `HintIcon`, `HintColor`, `HintAction`, `Placeholder`, `Default`, `DefaultFn`, `Visible`, `VisibleFn`, `Hidden`, `HiddenFn`, `Disabled`, `DisabledFn`, `ReadOnly`, `Required`, `RequiredFn`, `Dehydrated`, `DehydratedFn`, `Saved` (alias for `Dehydrated`), `FormatStateUsing` (transforms hydrated value on initial `Evaluate`), `DehydrateStateUsing` (transforms submitted value on `ValidateAndCollectDehydratable`), `AutoFocus`, `Autocomplete`, `Datalist`, `ExtraAttributes` (allow-listed via `safeExtraAttributes` in `@filago/react`), `Prefix`, `Suffix`, `PrefixIcon`, `SuffixIcon`, `PrefixAction`, `SuffixAction`, `ColumnSpan`, `ColumnSpanFull`, `A11y`, and `Prop`.

- **Text & Code:** `TextInput` (`Email`, `Password(revealable...)`, `Numeric`, `Tel`, `URL`, `Mask`, `MoneyMask(currency, decimals...)`, `MinLength`, `MaxLength`, `MinValue`, `MaxValue`, `Step`), `Textarea` (`Rows`, `Autosize`), `HiddenField`, `Slider` (`Range`, `Step`, `Pips`, `Tooltips`), `ColorPicker` (`RGB`, `RGBA`, `HSL`), `CodeEditor` (`Language` with client-side syntax highlighting overlay for JSON/Go/JS/TS/SQL/HTML/CSS).
- **Selections:** `Select` (`Options`, `OptionsMap`, `OptionsFn`, `Searchable`, `Preload`, `OptionsLimit`, `SelectablePlaceholder`, `Native`, `AllowHTML` sanitized via `SanitizeHTML`, `Relationship` auto-resolved against panel resources via `EvalContext.LoadRelationshipOptions`, `GetSearchResultsUsing`, `Multiple`, `CreateOptionAction`, `EditOptionAction`), `TableSelect` & `ModalTableSelect` (inline and modal searchable tabular record pickers), `Checkbox`, `CheckboxList` (`BulkToggleable`, `Searchable`, `ColumnsCount`, `GridColumns`), `Toggle`, `ToggleButtons` (`Inline`, `Grouped`, `Icons`, `Colors`, `Multiple`), `Radio` (`Inline`, `ColumnsCount`), `schema.OptionsFromEnums(...)`, `schema.OptionFromEnum(...)`. Static/server option sets are automatically allow-list validated during submission.
- **Dates & Times:** `DateTimePicker`, `DatePicker`, `TimePicker` (`Timezone`, `Format`, `DisplayFormat`, `MinDate`, `MaxDate`, `DisabledDates`, `Seconds`, `Native`). When `Native(false)` (or when `DisabledDates` / `DisplayFormat` are set), `@filago/react` renders an accessible custom calendar popover (`DateCalendarField`) honoring `MinDate`, `MaxDate`, and `DisabledDates`. `DisplayFormat` supports the tokens `YYYY`/`Y`, `MMMM`, `MMM`/`M`, `MM`/`m`, `DD`/`d`, `D`, `HH`/`H`, `mm`/`i`, and `ss`/`s`.
- **Rich Content & Uploads:** `RichEditor` (automatic `SanitizeHTML`, `ToolbarButtons`, `DisableToolbarButtons`, `CustomBlocks`, `MergeTags`), `MarkdownEditor` (`ToolbarButtons`, `DisableToolbarButtons`), `FileUpload` (`Disk`, `Directory`, `AcceptedFileTypes`, `MaxSizeKB`, `MinSizeKB`, `Multiple`, `MinFiles`, `MaxFiles`, `Reorderable`, `Image`, `Avatar`, `ImageEditor`, `ImageEditorAspectRatios`, `PreserveFilenames`, `Downloadable`, `Openable`, `Previewable`).
- **Structured, Nested & Custom:**
  - `Repeater(path, itemSchema...)`: time-ordered UUID-keyed `items.{uuid}.field` evaluation (key order is item order), validation, upload commit, and map-to-slice dehydration (`ItemSchema`, `ItemLabel`, `AddActionLabel`, `DeleteActionLabel`, `MinItems`, `MaxItems`, `DefaultItems`, `Cloneable`, `Collapsible`, `Collapsed`, `Reorderable`, `GridColumns`, `Simple`, `TableMode`).
  - `BuilderField(path, blocks...)` + `BuilderBlock`: selective per-block template rendering, nested validation, upload commit, and block add/remove/reorder.
  - `TagsInput` (`Separator`, `SplitKeys`, `Suggestions`) and `KeyValue` (`KeyLabel`, `ValueLabel`, `EditableKeys`, `EditableValues`, `AddActionLabel`, `DeleteActionLabel`, `Reorderable`).
  - `CustomField(path, component)` and `ViewField(path, component)` — delegates rendering to custom React components registered under `createFilagoReactApp({ fields })`.

## Reactive Forms (`Live()`) & Parent Relative Paths (`../`)

Attach `.Live()`, `.LiveOnBlur()`, or `.LiveDebounce(300)` along with `.AfterStateUpdated(...)` and dynamic closures (`VisibleFn`, `RequiredFn`, `DisabledFn`, `HelperTextFn`, `OptionsFn`):

```go
schema.Toggle("is_tax_exempt").Live().
	AfterStateUpdated(func(ec *schema.EvalContext, oldVal, newVal any) error {
		if b, ok := newVal.(bool); ok && b {
			ec.Set("vat_number", "GB999999973")
		}
		return nil
	})
```

- `EvalContext.Parent` links nested item contexts inside `Repeater`, `BuilderField`, and `RepeatableEntry` back to enclosing contexts, enabling relative `../` paths in `ec.Get("../currency")` and `ec.Set("../subtotal", total)`.
- `EvalContext.T(key, fallback, params)` resolves localized strings through `EvalContext.Translate` (wired automatically from `Panel.Translator(...)` / `Panel.Translations(...)`).
- `SchemaEvalRequest.PrevState` contains the last state that the client evaluated. The server passes the old value as `oldVal` to `AfterStateUpdated` and returns only the differences between the two states.
- On the frontend, `@filago/core`'s `SchemaEvaluatorClient` sends monotonic `revision` numbers, cancels stale in-flight requests via `AbortController` (a cancelled call resolves with `null`), and merges returned `state_patch`, `node_patches` (including `clear_options` and `children`), and `a11y_announcements`.

## Validation Rules (`schema/validation.go`)

All built-in validation rules format messages through `EvalContext.T(...)` so custom panel translations work automatically.

Built-in rules:
- **Core:** `Required()`, `MinLength(n)`, `MaxLength(n)`, `Email()`, `URL()`, `Regex(pat, msg...)`, `Numeric()`, `Min(n)`, `Max(n)`, `In(...)`, `NotIn(...)`, `Custom(fn)`.
- **Types & Strings:** `Integer()`, `Boolean()`, `Between(min, max)`, `Alpha()`, `AlphaNum()`, `UUID()`, `IP()`, `JSON()`, `StartsWith(...)`, `EndsWith(...)`, `Distinct()`.
- **Cross-Field & Conditional:** `Confirmed(otherPath...)`, `Same(otherPath)`, `Different(otherPath)`, `RequiredIf(otherPath, expected)`, `RequiredUnless(otherPath, expected)`, `RequiredWith(paths...)`, `RequiredWithout(paths...)`.
- **Dates:** `After(target)`, `AfterOrEqual(target)`, `Before(target)`, `BeforeOrEqual(target)` (where `target` is a date literal, `"now"`/`"today"`/`"tomorrow"`/`"yesterday"`, or another field path).
- **Database Checks:** `Unique(ignoreRecord, scopedToTenant, fn)` and `Exists(scopedToTenant, fn)` — pair directly with `laravelgo.UniqueCheck[T](column, keyColumn, tenantColumn)` and `laravelgo.ExistsCheck[T](column, tenantColumn)`.

## Infolist Entries (`schema/entries.go`)

- `TextEntry`: `Badge`, `Copyable`, `Money`, `Numeric`, `DateTime`, `Since`, `Limit`, `Words`, `Weight`, `HTML` (sanitized via `SanitizeHTML`), `Markdown`, `Bulleted`, `ListWithLineBreaks`, `FormatStateUsing`, `Color`, `ColorFn`, `Icon`, `IconFn`, `Tooltip`, `TooltipFn`, `URLFn`, `Hint`, `HintAction`, `SuffixAction`.
- `IconEntry`: `Boolean`, `Size`, `Color`, `ColorFn`, `Icon`, `IconFn`.
- `ImageEntry`: `Circular`, `Size`, `Ring`, `Stacked`, `LimitImages`, `DefaultImageURL`.
- `ColorEntry` (`Copyable`), `CodeEntry` (`Language`, `Copyable`), `KeyValueEntry`, `RepeatableEntry` (per-item child schema evaluation with `EvalContext.Parent`), `CustomEntry`, and `ViewEntry` (alias for `CustomEntry`).

## Two-Phase Temporary Uploads (`schema/upload.go`)

Configure `panel.WithUploadStager(schema.NewDiskUploadStager(disk, secret, opts...))` (options: `WithAllowedMIMEs`, `WithUploadMaxBytes`, `WithUploadTTL`, `WithDiskResolver`, `WithPreviewBaseURL`, `WithUploadClock`):

1. Client uploads multipart file to `POST /{panel}/_uploads/stage` → raw bytes are sniffed with `http.DetectContentType`, stored in `filago-tmp/`, and returned as an owner-bound HMAC token (`up_...`) + `wire.FileMeta`.
2. Preview (`GET /{panel}/_uploads/preview/{token}`) and delete (`DELETE /{panel}/_uploads/{token}`) verify `ownerID == currentUser.FilagoID()`, and preview responses send `Content-Security-Policy: sandbox` (forcing `Content-Disposition: attachment` for active MIME types).
3. Resource Store/Update, `CustomPageBuilder.OnSubmit`, and `ActionSubmit` invoke `schema.CommitUploadsWithExisting` recursively across sections, relationship prefixes, repeaters, and builder blocks—validating per-field `AcceptedFileTypes` and `MaxSizeKB` via `UploadInspector`, rejecting spoofed non-token storage paths that did not already exist on the record, and rolling back newly promoted files via `schema.CleanupCommittedUploads` (`CommittedUploadCleaner`) if database persistence fails.
4. Abandoned uploads are cleaned hourly by `filago:prune-tmp-uploads`.
