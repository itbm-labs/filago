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
