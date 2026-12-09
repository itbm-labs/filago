package filagotest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"go.laravel.com/webtest"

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
		if encoded, err := json.Marshal(filters); err == nil {
			q.Set("filters", string(encoded))
		}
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
	idx := h.VisitResource(slug)
	if idx.Status != http.StatusOK {
		return idx
	}
	tok := TableToken(h.t, idx)
	stack := []wire.MountFrame{{Action: actionName}}
	mounted := h.MountAction(wire.ActionMountRequest{
		ContextToken: tok,
		MountStack:   stack,
	})
	if mounted.Status != http.StatusOK {
		return mounted
	}
	mResp := mounted.JSON[wire.ActionMountResponse]()
	state := mergeStateMaps(mountedInitialState(mResp), formData)
	return h.SubmitAction(wire.ActionSubmitRequest{
		ActionToken: mResp.ActionToken,
		MountStack:  stack,
		State:       state,
	})
}

// CallTableAction mounts and submits a row Action on a Resource's Index table in one call.
func (h *Harness) CallTableAction(slug, actionName, recordKey string, formData map[string]any) *webtest.Response {
	h.t.Helper()
	idx := h.VisitResource(slug)
	if idx.Status != http.StatusOK {
		return idx
	}
	tok := TableToken(h.t, idx)
	stack := []wire.MountFrame{{Action: actionName, RecordKey: recordKey}}
	mounted := h.MountAction(wire.ActionMountRequest{
		ContextToken: tok,
		MountStack:   stack,
	})
	if mounted.Status != http.StatusOK {
		return mounted
	}
	mResp := mounted.JSON[wire.ActionMountResponse]()
	state := mergeStateMaps(mountedInitialState(mResp), formData)
	return h.SubmitAction(wire.ActionSubmitRequest{
		ActionToken: mResp.ActionToken,
		MountStack:  stack,
		State:       state,
	})
}

// CallBulkAction mounts and submits a bulk Action targeting keys on a Resource's Index table.
func (h *Harness) CallBulkAction(slug, actionName string, keys []string, formData map[string]any) *webtest.Response {
	h.t.Helper()
	idx := h.VisitResource(slug)
	if idx.Status != http.StatusOK {
		return idx
	}
	tok := TableToken(h.t, idx)
	stack := []wire.MountFrame{{Action: actionName}}
	mounted := h.MountAction(wire.ActionMountRequest{
		ContextToken: tok,
		MountStack:   stack,
	})
	if mounted.Status != http.StatusOK {
		return mounted
	}
	mResp := mounted.JSON[wire.ActionMountResponse]()
	state := mergeStateMaps(mountedInitialState(mResp), formData)
	return h.SubmitAction(wire.ActionSubmitRequest{
		ActionToken:    mResp.ActionToken,
		MountStack:     stack,
		State:          state,
		BulkRecordKeys: keys,
	})
}

func mountedInitialState(m wire.ActionMountResponse) map[string]any {
	if m.Schema != nil {
		return m.Schema.State
	}
	return nil
}

func mergeStateMaps(base, override map[string]any) map[string]any {
	out := make(map[string]any, len(base)+len(override))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range override {
		out[k] = v
	}
	return out
}

// --- Filament-Style Form & Table Assertions ---

// AssertFormSet asserts that a form page response's schema.state contains every key/value in expected.
func AssertFormSet(t testing.TB, res *webtest.Response, expected map[string]any) {
	t.Helper()
	res.AssertOK()
	payload := res.Prop[wire.SchemaPayload]("schema")
	for k, want := range expected {
		got, ok := lookupDotPath(payload.State, k)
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
	if res.Status != http.StatusUnprocessableEntity {
		t.Fatalf("filagotest: expected 422 Unprocessable Entity, got %d (%s)", res.Status, res.Body)
	}
	body := res.JSON[map[string]any]()
	errs, ok := body["errors"].(map[string]any)
	if !ok {
		t.Fatalf("filagotest: expected errors map in response: %s", res.Body)
	}
	for _, p := range paths {
		if _, has := errs[p]; !has {
			t.Fatalf("filagotest: expected validation error on %q, got %v", p, errs)
		}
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
	tbl := res.Prop[wire.TablePayload]("table")
	present := make(map[string]struct{}, len(tbl.Rows))
	for _, row := range tbl.Rows {
		present[row.Key] = struct{}{}
	}
	for _, k := range keys {
		if _, ok := present[k]; !ok {
			t.Fatalf("filagotest: expected to see table record %q, visible keys=%v", k, rowKeys(tbl.Rows))
		}
	}
}

// AssertCanNotSeeTableRecords asserts that none of keys appear in the table rows of res.
func AssertCanNotSeeTableRecords(t testing.TB, res *webtest.Response, keys ...string) {
	t.Helper()
	res.AssertOK()
	tbl := res.Prop[wire.TablePayload]("table")
	present := make(map[string]struct{}, len(tbl.Rows))
	for _, row := range tbl.Rows {
		present[row.Key] = struct{}{}
	}
	for _, k := range keys {
		if _, ok := present[k]; ok {
			t.Fatalf("filagotest: expected NOT to see table record %q, visible keys=%v", k, rowKeys(tbl.Rows))
		}
	}
}

// AssertTableColumnExists asserts that column key is present in the table's column definitions.
func AssertTableColumnExists(t testing.TB, res *webtest.Response, key string) {
	t.Helper()
	res.AssertOK()
	tbl := res.Prop[wire.TablePayload]("table")
	if _, ok := findWireColumn(tbl.Columns, key); !ok {
		t.Fatalf("filagotest: expected table column %q to exist", key)
	}
}

// AssertTableColumnVisible asserts that column key exists and is currently visible.
func AssertTableColumnVisible(t testing.TB, res *webtest.Response, key string) {
	t.Helper()
	res.AssertOK()
	tbl := res.Prop[wire.TablePayload]("table")
	col, ok := findWireColumn(tbl.Columns, key)
	if !ok {
		t.Fatalf("filagotest: expected table column %q to exist", key)
	}
	if !col.Visible {
		t.Fatalf("filagotest: expected table column %q to be visible, but it is hidden", key)
	}
}

// AssertTableColumnHidden asserts that column key exists and is currently hidden.
func AssertTableColumnHidden(t testing.TB, res *webtest.Response, key string) {
	t.Helper()
	res.AssertOK()
	tbl := res.Prop[wire.TablePayload]("table")
	col, ok := findWireColumn(tbl.Columns, key)
	if !ok {
		t.Fatalf("filagotest: expected table column %q to exist", key)
	}
	if col.Visible {
		t.Fatalf("filagotest: expected table column %q to be hidden, but it is visible", key)
	}
}

func findWireColumn(cols []wire.TableColumn, key string) (wire.TableColumn, bool) {
	for _, c := range cols {
		if c.Key == key {
			return c, true
		}
		if len(c.Children) > 0 {
			if found, ok := findWireColumn(c.Children, key); ok {
				return found, true
			}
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

func lookupDotPath(state map[string]any, path string) (any, bool) {
	if state == nil {
		return nil, false
	}
	if v, ok := state[path]; ok {
		return v, true
	}
	parts := strings.Split(path, ".")
	var cur any = state
	for _, p := range parts {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		v, exists := m[p]
		if !exists {
			return nil, false
		}
		cur = v
	}
	return cur, true
}
