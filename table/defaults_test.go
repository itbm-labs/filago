package table_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/table"
	"github.com/itbm-labs/filago/wire"
)

type ticket struct {
	ID     string
	Status string
	Card   string
	Tags   []string
}

func ticketRepo(tickets ...ticket) *data.MemoryRepository[ticket] {
	return data.NewMemoryRepository(data.MemoryConfig[ticket]{
		KeyOf: func(r ticket) string { return r.ID },
		TabPredicates: map[string]func(ticket) bool{
			"open": func(r ticket) bool { return r.Status == "open" },
		},
	}, tickets...)
}

func TestFiltersKeepTheirDefaultsUntilTheRequestHasFilters(t *testing.T) {
	bp := table.NewBuilder[ticket]("tickets").PersistSession().
		Filters(table.SelectFilter("status").Default("open"), table.SelectFilter("card")).Build()
	store := table.NewMemorySessionStore()
	filters := func(params table.RequestParams) map[string]any {
		params.EvalContext = schema.NewEvalContext(context.Background())
		_, _, active, _ := bp.BuildQuerySpec(table.MergeSessionPreferences(bp, store, "u1", params))
		return active
	}
	sent := map[string]bool{"filters": true}

	if got := filters(table.RequestParams{}); got["status"] != "open" {
		t.Errorf("first visit: filters = %v, want the default", got)
	}
	got := filters(table.RequestParams{Filters: map[string]any{"card": "x"}, ExplicitKeys: sent})
	if _, active := got["status"]; active || got["card"] != "x" {
		t.Errorf("after the user removed the default: filters = %v", got)
	}
	if got := filters(table.RequestParams{Filters: map[string]any{}, ExplicitKeys: sent}); len(got) != 0 {
		t.Errorf("after the user cleared the filters: filters = %v", got)
	}
	if got := filters(table.RequestParams{}); len(got) != 0 {
		t.Errorf("next visit: filters = %v, want no filters", got)
	}
}

func TestTheFirstTabIsTheDefault(t *testing.T) {
	bp := table.NewBuilder[ticket]("tickets").Columns(table.TextColumn("status")).
		Tabs(table.Tab[ticket]{Key: "open"}, table.Tab[ticket]{Key: "all"}).Build()
	repo := ticketRepo(ticket{ID: "1", Status: "open"}, ticket{ID: "2", Status: "closed"})
	for tab, want := range map[string]int{"": 1, "unknown": 1, "open": 1, "all": 2} {
		payload, err := table.Execute(context.Background(), bp, repo, table.RequestParams{Tab: tab})
		if err != nil {
			t.Fatal(err)
		}
		if len(payload.Rows) != want {
			t.Errorf("tab %q has %d rows, want %d", tab, len(payload.Rows), want)
		}
		if active := payload.Tabs[0].Active; active != (want == 1) {
			t.Errorf("tab %q: the first tab is active = %v", tab, active)
		}
	}
}

func TestCellText(t *testing.T) {
	bp := table.NewBuilder[ticket]("tickets").Columns(
		table.TextColumn("card").FormatStateUsing(func(_, val any) string { return "**** " + val.(string)[12:] }),
		table.TextColumn("status").Options(wire.SelectOption{Value: "open", Label: "Open now", Color: "success", Icon: "bolt"}),
		table.TextColumn("tags").Prefix("[").Suffix("]"),
	).Build()
	payload, err := table.Execute(context.Background(), bp,
		ticketRepo(ticket{ID: "1", Status: "open", Card: "424242424242secret4242", Tags: []string{"a", "b"}}), table.RequestParams{})
	if err != nil {
		t.Fatal(err)
	}
	cells := payload.Rows[0].Cells
	if cell := cells["status"]; cell.Formatted != "Open now" || cell.BadgeColor != "success" || cell.Icon != "bolt" {
		t.Errorf("status = %+v, want the option", cell)
	}
	if got := cells["tags"].Formatted; got != "[a, b]" {
		t.Errorf("tags = %q", got)
	}
	encoded, _ := json.Marshal(cells["card"])
	if strings.Contains(string(encoded), "424242424242") {
		t.Errorf("the cell has the value that FormatStateUsing hides: %s", encoded)
	}
}

func TestTheChoiceOfHiddenColumns(t *testing.T) {
	bp := table.NewBuilder[ticket]("tickets").
		Columns(table.TextColumn("status"), table.TextColumn("card").HiddenByDefault()).Build()
	for _, tc := range []struct {
		hidden map[string]bool
		want   string
	}{{nil, "card"}, {map[string]bool{}, ""}, {map[string]bool{"status": true}, "status"}} {
		payload, err := table.Execute(context.Background(), bp, ticketRepo(), table.RequestParams{HiddenColumns: tc.hidden})
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(payload.HiddenColumns, ","); got != tc.want {
			t.Errorf("choice %v hides %q, want %q", tc.hidden, got, tc.want)
		}
	}
}

func TestThePageSizeIsAnOption(t *testing.T) {
	bp := table.NewBuilder[ticket]("tickets").PerPage(15).Build()
	payload, err := table.Execute(context.Background(), bp, ticketRepo(), table.RequestParams{})
	if err != nil {
		t.Fatal(err)
	}
	if got := payload.Pagination.PerPageOptions; len(got) != 5 || got[1] != 15 {
		t.Errorf("options = %v, want 15 among them", got)
	}
}
