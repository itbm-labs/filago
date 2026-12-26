package filago

import "testing"

func TestPathWithinMatchesWholeSegments(t *testing.T) {
	t.Parallel()
	cases := []struct {
		path, base string
		want       bool
	}{
		{"/admin/orders", "/admin/orders", true},
		{"/admin/orders/7/edit", "/admin/orders", true},
		{"/admin/orders/7", "/admin/orders/", true},
		{"/admin/orders-archive", "/admin/orders", false},
		{"/admin", "/admin/orders", false},
	}
	for _, tc := range cases {
		if got := pathWithin(tc.path, tc.base); got != tc.want {
			t.Errorf("pathWithin(%q, %q) = %v, want %v", tc.path, tc.base, got, tc.want)
		}
	}
}
