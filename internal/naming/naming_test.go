package naming

import "testing"

func TestHumanize(t *testing.T) {
	for _, tc := range []struct{ got, want string }{
		{Humanize("order-items/archived_rows", "-_/"), "Order Items Archived Rows"},
		{Humanize("élan_vital", "_"), "Élan Vital"},
		{Humanize("", "_"), ""},
		{HumanizePath("customer.first_name"), "First Name"},
		{HumanizePath("status"), "Status"},
		{UpperFirst("ñame"), "Ñame"},
	} {
		if tc.got != tc.want {
			t.Errorf("got %q, want %q", tc.got, tc.want)
		}
	}
}

func TestSingular(t *testing.T) {
	for plural, want := range map[string]string{
		"Orders": "Order", "Companies": "Company", "Boxes": "Box", "Batches": "Batch", "Brushes": "Brush",
		"Expenses": "Expense", "Courses": "Course", "Warehouses": "Warehouse", "Purchases": "Purchase",
		"Statuses": "Status", "Status": "Status", "Addresses": "Address", "Address": "Address", "Prizes": "Prize",
		"Order Items": "Order Item", "People": "Person", "Sales people": "Sales person", "Movies": "Movie",
		"News": "News", "Staff": "Staff", "S": "S", "": "",
	} {
		if got := Singular(plural); got != want {
			t.Errorf("Singular(%q) = %q, want %q", plural, got, want)
		}
	}
}
