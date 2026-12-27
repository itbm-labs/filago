package laravelgo_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/data/laravelgo"
)

// TestMemoryAndDatabaseRepositoriesAgree checks that a test with a MemoryRepository gets the
// same records and summaries as an application with a database.
func TestMemoryAndDatabaseRepositoriesAgree(t *testing.T) {
	day := func(n int) *time.Time {
		return new(time.Date(2026, 3, n, 9, 30, 0, 0, time.UTC))
	}
	seed := []Invoice{
		{Number: "A-1", Status: "paid", TotalCents: 300, Paid: true, Note: new("50% off"), IssuedAt: day(1)},
		{Number: "A-2", Status: "Draft", TotalCents: 100, IssuedAt: day(3)},
		{Number: "B-1", Status: "draft", TotalCents: 200, Note: new("urgent")},
	}
	ctx := newTestClient(t).Context()
	database := laravelgo.New(laravelgo.Config[Invoice]{})
	memory := data.NewMemoryRepository(data.MemoryConfig[Invoice]{KeyOf: func(i Invoice) string { return i.Number }})
	for _, invoice := range seed {
		if err := database.Create(ctx, &invoice); err != nil {
			t.Fatal(err)
		}
		if err := memory.Create(ctx, &invoice); err != nil {
			t.Fatal(err)
		}
	}

	numbers := func(repo data.Repository[Invoice], filter data.FilterClause) ([]string, error) {
		page, err := repo.Paginate(ctx, data.QuerySpec{Page: 1, PerPage: 10, Filters: []data.FilterClause{filter}, Sorts: []data.SortSpec{{Column: "number"}}}, nil)
		var found []string
		for _, item := range page.Items {
			found = append(found, item.Number)
		}
		return found, err
	}
	for _, filter := range []data.FilterClause{
		{Key: "status", Operator: "eq", Value: "draft"},
		{Key: "status", Operator: "contains", Value: "RAFT"},
		{Key: "status", Operator: "not_in", Value: []string{"paid"}},
		{Key: "note", Operator: "neq", Value: "urgent"},
		{Key: "note", Operator: "not_contains", Value: "urgent"},
		{Key: "note", Operator: "contains", Value: "50%"},
		{Key: "note", Operator: "null"},
		{Key: "note", Operator: "not_null"},
		{Key: "note", Operator: "eq", Value: nil},
		{Key: "total_cents", Operator: "between", Value: []any{100, 200}},
		{Key: "total_cents", Operator: "gte", Value: 200},
		{Key: "issued_at", Operator: "date_eq", Value: "2026-03-01"},
		{Key: "issued_at", Operator: "date_gt", Value: "2026-03-01"},
		{Key: "issued_at", Operator: "date_lt", Value: "2026-03-03"},
		{Key: "issued_at", Operator: "date_lt", Value: "not a date"},
		{Key: "paid", Operator: "is_true"},
		{Key: "paid", Operator: "is_false"},
		{Combiner: "or", Children: []data.FilterClause{
			{Key: "note", Operator: "null"},
			{Key: "paid", Operator: "is_true"},
		}},
	} {
		inDatabase, err := numbers(database, filter)
		if err != nil {
			t.Fatalf("%+v: %v", filter, err)
		}
		inMemory, err := numbers(memory, filter)
		if err != nil {
			t.Fatalf("%+v: %v", filter, err)
		}
		if !reflect.DeepEqual(inDatabase, inMemory) {
			t.Errorf("%+v: database finds %v, memory finds %v", filter, inDatabase, inMemory)
		}
	}
	for _, repo := range []data.Repository[Invoice]{database, memory} {
		for _, filter := range []data.FilterClause{{Key: "number", Operator: "unknown"}, {Key: "number", Operator: "between", Value: "1"}} {
			if _, err := numbers(repo, filter); !errors.Is(err, data.ErrInvalidColumn) {
				t.Errorf("%T: error of %+v = %v", repo, filter, err)
			}
		}
	}

	requests := []data.AggregateRequest{
		{Column: "total_cents", Func: "sum"}, {Column: "total_cents", Func: "avg"}, {Column: "total_cents", Func: "max"},
		{Column: "number", Func: "min"}, {Column: "number", Func: "max"}, {Column: "number", Func: "count"},
		{Column: "issued_at", Func: "min"}, {Column: "issued_at", Func: "max"},
	}
	for _, repo := range []data.Repository[Invoice]{database, memory} {
		page, err := repo.Paginate(ctx, data.QuerySpec{Page: 1, PerPage: 10}, requests)
		if err != nil {
			t.Fatalf("%T: %v", repo, err)
		}
		summaries := page.Summaries
		if summaries["total_cents"]["sum"] != 600.0 || summaries["total_cents"]["avg"] != 200.0 {
			t.Errorf("%T: total_cents = %v", repo, summaries["total_cents"])
		}
		if summaries["number"]["min"] != "A-1" || summaries["number"]["max"] != "B-1" || summaries["number"]["count"] != int64(3) {
			t.Errorf("%T: number = %v", repo, summaries["number"])
		}
		first, _ := summaries["issued_at"]["min"].(time.Time)
		last, _ := summaries["issued_at"]["max"].(time.Time)
		if !first.Equal(*day(1)) || !last.Equal(*day(3)) {
			t.Errorf("%T: issued_at = %v", repo, summaries["issued_at"])
		}

		// An aggregate of no records has no value. Only the count and the sum are zero.
		page, err = repo.Paginate(ctx, data.QuerySpec{Page: 1, PerPage: 10, Search: "none", SearchColumns: []string{"number"}}, requests)
		if err != nil {
			t.Fatalf("%T: %v", repo, err)
		}
		want := map[string]map[string]any{"total_cents": {"sum": 0.0}, "number": {"count": int64(0)}}
		if !reflect.DeepEqual(page.Summaries, want) {
			t.Errorf("%T: summaries of no records = %v, want %v", repo, page.Summaries, want)
		}

		page, err = repo.Paginate(ctx, data.QuerySpec{PerPage: 2, Pagination: "cursor", Cursor: "not a cursor"}, nil)
		if err != nil || len(page.Items) != 2 || page.NextCursor == "" {
			t.Errorf("%T: page for an invalid cursor = %d items, %v", repo, len(page.Items), err)
		}
	}
}
