package filagotest

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/webtest"

	"github.com/itbm-labs/filago/internal/dotpath"
	"github.com/itbm-labs/filago/wire"
)

// FillForm submits a create form payload for a Resource (equivalent to StoreResource).
func (h *Harness) FillForm(slug string, state map[string]any) *webtest.Response {
	h.t.Helper()
	return h.StoreResource(slug, state)
}

// FillEditForm submits an update form payload for an existing Resource record.
func (h *Harness) FillEditForm(slug, recordKey string, state map[string]any) *webtest.Response {
	h.t.Helper()
	return h.UpdateResource(slug, recordKey, state)
}

// SearchTable visits a Resource's Index page with ?search=... applied.
func (h *Harness) SearchTable(slug, query string) *webtest.Response {
	h.t.Helper()
	q := url.Values{}
	if query != "" {
		q.Set("search", query)
	}
	return h.visitResourceWithQuery(slug, q)
}

// FilterTable visits a Resource's Index page with ?filters={...} JSON query parameter applied.
func (h *Harness) FilterTable(slug string, filters map[string]any) *webtest.Response {
	h.t.Helper()
	q := url.Values{}
	if len(filters) > 0 {
		encoded, err := json.Marshal(filters)
		if err != nil {
			h.t.Fatalf("filagotest: encode filters: %v", err)
		}
		q.Set("filters", string(encoded))
	}
	return h.visitResourceWithQuery(slug, q)
}

// SortTable visits a Resource's Index page sorted by column and direction ("asc" or "desc").
func (h *Harness) SortTable(slug, column, direction string) *webtest.Response {
	h.t.Helper()
	q := url.Values{}
	if column != "" {
		q.Set("sort", column)
	}
	if direction != "" {
		q.Set("dir", direction)
	}
	return h.visitResourceWithQuery(slug, q)
}

func (h *Harness) visitResourceWithQuery(slug string, q url.Values) *webtest.Response {
	h.t.Helper()
	rel := strings.Trim(slug, "/")
	if encoded := q.Encode(); encoded != "" {
		rel += "?" + encoded
	}
	return h.Visit(rel)
}

// CallAction mounts and submits a header Action on a Resource's Index page in one call.
func (h *Harness) CallAction(slug, actionName string, formData map[string]any) *webtest.Response {
	h.t.Helper()
	return h.callAction(slug, wire.MountFrame{Action: actionName}, nil, formData)
}

// CallTableAction mounts and submits a row Action on a Resource's Index table in one call.
func (h *Harness) CallTableAction(slug, actionName, recordKey string, formData map[string]any) *webtest.Response {
	h.t.Helper()
	return h.callAction(slug, wire.MountFrame{Action: actionName, RecordKey: recordKey}, nil, formData)
}

// CallBulkAction mounts and submits a bulk Action targeting keys on a Resource's Index table.
func (h *Harness) CallBulkAction(slug, actionName string, keys []string, formData map[string]any) *webtest.Response {
	h.t.Helper()
	return h.callAction(slug, wire.MountFrame{Action: actionName}, keys, formData)
}

// callAction visits the Index page for its table token, then mounts and submits frame.
// It returns the first response that is not 200 OK.
func (h *Harness) callAction(slug string, frame wire.MountFrame, bulkKeys []string, formData map[string]any) *webtest.Response {
	h.t.Helper()
	index := h.VisitResource(slug)
	if index.Status != http.StatusOK {
		return index
	}
	stack := []wire.MountFrame{frame}
	mounted := h.MountAction(wire.ActionMountRequest{
		ContextToken: TableToken(h.t, index),
		MountStack:   stack,
	})
	if mounted.Status != http.StatusOK {
		return mounted
	}
	resp := mounted.JSON[wire.ActionMountResponse]()
	state := make(map[string]any)
	if resp.Schema != nil {
		maps.Copy(state, resp.Schema.State)
	}
	maps.Copy(state, formData)
	return h.SubmitAction(wire.ActionSubmitRequest{
		ActionToken:    resp.ActionToken,
		MountStack:     stack,
		State:          state,
		BulkRecordKeys: bulkKeys,
	})
}

// --- Filament-Style Form & Table Assertions ---

// AssertFormSet asserts that a form page response's schema.state contains every key/value in expected.
func AssertFormSet(t testing.TB, res *webtest.Response, expected map[string]any) {
	t.Helper()
	res.AssertOK()
	payload := res.Prop[wire.SchemaPayload]("schema")
	for k, want := range expected {
		got, ok := dotpath.Lookup(payload.State, k)
		if !ok {
			t.Fatalf("filagotest: form state missing key %q (state=%v)", k, payload.State)
		}
		if !reflect.DeepEqual(got, want) && fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("filagotest: form state[%q] = %#v, want %#v", k, got, want)
		}
	}
}

// AssertFormHasErrors asserts that res is a 422 response containing validation errors for all paths.
func AssertFormHasErrors(t testing.TB, res *webtest.Response, paths ...string) {
	t.Helper()
	for _, p := range paths {
		AssertValidationError(t, res, p)
	}
	if len(paths) == 0 && res.Status != http.StatusUnprocessableEntity {
		t.Fatalf("filagotest: expected 422 Unprocessable Entity, got %d (%s)", res.Status, res.Body)
	}
}

// AssertFormHasNoErrors asserts that a form submission response did not fail with validation errors.
func AssertFormHasNoErrors(t testing.TB, res *webtest.Response) {
	t.Helper()
	if res.Status == http.StatusUnprocessableEntity {
		t.Fatalf("filagotest: expected no form validation errors, got 422: %s", res.Body)
	}
	if res.Status >= 400 {
		t.Fatalf("filagotest: expected successful form submission, got HTTP %d: %s", res.Status, res.Body)
	}
}

// AssertCanSeeTableRecords asserts that every record key in keys appears in the table rows of res.
func AssertCanSeeTableRecords(t testing.TB, res *webtest.Response, keys ...string) {
	t.Helper()
	res.AssertOK()
	visible := rowKeys(res.Prop[wire.TablePayload]("table").Rows)
	for _, k := range keys {
		if !slices.Contains(visible, k) {
			t.Fatalf("filagotest: expected to see table record %q, visible keys=%v", k, visible)
		}
	}
}

// AssertCanNotSeeTableRecords asserts that none of keys appear in the table rows of res.
func AssertCanNotSeeTableRecords(t testing.TB, res *webtest.Response, keys ...string) {
	t.Helper()
	res.AssertOK()
	visible := rowKeys(res.Prop[wire.TablePayload]("table").Rows)
	for _, k := range keys {
		if slices.Contains(visible, k) {
			t.Fatalf("filagotest: expected NOT to see table record %q, visible keys=%v", k, visible)
		}
	}
}

// AssertTableColumnExists asserts that column key is present in the table's column definitions.
func AssertTableColumnExists(t testing.TB, res *webtest.Response, key string) {
	t.Helper()
	tableColumn(t, res, key)
}

// AssertTableColumnVisible asserts that column key exists and is currently visible.
func AssertTableColumnVisible(t testing.TB, res *webtest.Response, key string) {
	t.Helper()
	if !tableColumn(t, res, key).Visible {
		t.Fatalf("filagotest: expected table column %q to be visible, but it is hidden", key)
	}
}

// AssertTableColumnHidden asserts that column key exists and is currently hidden.
func AssertTableColumnHidden(t testing.TB, res *webtest.Response, key string) {
	t.Helper()
	if tableColumn(t, res, key).Visible {
		t.Fatalf("filagotest: expected table column %q to be hidden, but it is visible", key)
	}
}

// tableColumn returns the column with key, and fails the test when the table does not have it.
func tableColumn(t testing.TB, res *webtest.Response, key string) wire.TableColumn {
	t.Helper()
	res.AssertOK()
	column, ok := findWireColumn(res.Prop[wire.TablePayload]("table").Columns, key)
	if !ok {
		t.Fatalf("filagotest: expected table column %q to exist", key)
	}
	return column
}

func findWireColumn(cols []wire.TableColumn, key string) (wire.TableColumn, bool) {
	for _, c := range cols {
		if c.Key == key {
			return c, true
		}
		if found, ok := findWireColumn(c.Children, key); ok {
			return found, true
		}
	}
	return wire.TableColumn{}, false
}

func rowKeys(rows []wire.TableRow) []string {
	keys := make([]string, len(rows))
	for i, r := range rows {
		keys[i] = r.Key
	}
	return keys
}
