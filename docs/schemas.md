# Unified Schemas, Forms & Infolists

Filago's `schema` package models **Layouts**, **Primes**, **Form Fields**, and **Infolist Entries** as a single unified immutable AST (`schema.Node` / `schema.ReactiveNode`). Form fields and read-only Infolist entries can even be mixed inside the same `schema.Blueprint`.

## Layouts & Primes (`schema/layouts.go`)

- Containers: `Grid`, `Section` (`Collapsible`, `Description`, `Icon`, `ColumnsCount`, `Relationship`), `Tabs` + `Tab`, `Wizard` + `WizardStep` (`ValidateWizardStep`), `Fieldset`, `Split`, `Flex`, `Group`.
- Primes: `Callout`, `EmptyState`, `TextPrime`, `ImagePrime`, `IconPrime`, `UnorderedListPrime`, `EmbeddedActions`.

## Form Fields (`schema/fields.go`)

- **Text & Code:** `TextInput` (`Email`, `Password`, `Numeric`, `Tel`, `URL`, `Mask`, `Prefix`, `Suffix`, `PrefixAction`, `SuffixAction`), `Textarea`, `HiddenField`, `Slider`, `ColorPicker`, `CodeEditor`.
- **Selections:** `Select` (`Options`, `OptionsMap`, `OptionsFn`, `Searchable`, `GetSearchResultsUsing`, `Multiple`, `CreateOptionAction`), `Checkbox`, `CheckboxList`, `Toggle`, `ToggleButtons`, `Radio`, `schema.OptionsFromEnums(...)`.
- **Dates & Times:** `DateTimePicker` (`Timezone`, `Format`), `DatePicker`, `TimePicker`.
- **Rich Content & Uploads:** `RichEditor` (automatic `SanitizeHTML`, `CustomBlocks`, `MergeTags`), `MarkdownEditor`, `FileUpload` (`Disk`, `Directory`, `AcceptedFileTypes`, `MaxSizeKB`, `Multiple`, `Reorderable`, `ImageEditor`). FileUpload stages via `/_uploads/stage` in React and resource Store/Update commit staged tokens automatically before dehydration.
- **Structured & Nested:** `Repeater` (UUID-keyed `items.{uuid}.field` evaluation, validation, and dehydration; add/remove/reorder UI), `BuilderField` + `BuilderBlock`, `TagsInput`, `KeyValue`.

## Reactive Forms (`Live()`)

Attach `.Live()`, `.LiveOnBlur()`, or `.LiveDebounce(300)` along with `.AfterStateUpdated(...)` and dynamic closures (`VisibleFn`, `RequiredFn`, `DisabledFn`, `HelperTextFn`, `OptionsFn`):

```go
schema.Toggle("is_tax_exempt").Live().
	AfterStateUpdated(func(ec *schema.EvalContext, _, newVal any) error {
		if b, ok := newVal.(bool); ok && b {
			ec.Set("vat_number", "GB999999973")
		}
		return nil
	})
```

On the frontend, `@filago/core`'s `SchemaEvaluatorClient` sends monotonic `revision` numbers, cancels stale in-flight requests via `AbortController`, and merges returned `state_patch`, `node_patches`, and `a11y_announcements`.

## Validation Rules (`schema/validation.go`)

Built-in rules: `Required()`, `MinLength(n)`, `MaxLength(n)`, `Email()`, `URL()`, `Regex(pat, msg...)`, `Numeric()`, `Min(n)`, `Max(n)`, `In(...)`, `Unique(ignoreRecord, scopedToTenant, fn)`, `Exists(scopedToTenant, fn)`, and `Custom(fn)`.

## Infolist Entries (`schema/entries.go`)

`TextEntry` (`Badge`, `Copyable`, `Money`, `DateTime`, `FormatStateUsing`), `IconEntry` (`Boolean`), `ImageEntry` (`Circular`, `Size`), `ColorEntry`, `CodeEntry`, `KeyValueEntry`, `RepeatableEntry`, and `CustomEntry`.

## Two-Phase Temporary Uploads (`schema/upload.go`)

Configure `panel.WithUploadStager(schema.NewDiskUploadStager(disk, secret, ...))`:
1. Client uploads multipart file to `POST /{panel}/_uploads/stage` → stored in `filago-tmp/` with an owner-bound HMAC token (`up_...`).
2. Preview requests (`GET /{panel}/_uploads/preview/{token}`) verify `ownerID == currentUser.FilagoID()`.
3. Resource Store/Update (and ActionSubmit for modal uploads) commits staged tokens automatically to the field's `Disk`/`Directory`; application code only calls `stager.Commit` manually for custom flows.
4. Abandoned uploads are cleaned hourly by `filago:prune-tmp-uploads`.
