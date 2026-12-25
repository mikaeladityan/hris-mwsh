package notify

import (
	"reflect"
	"testing"
)

// D09: InsertMany keeps the rule of Insert for each notice. An account that one notice lists twice gets one row for that
// notice. The same account in two notices gets a row for each. The arrays line up, one element per row.
func TestFlattenNoticesKeepsOneRowPerAccountAndNotice(t *testing.T) {
	got := flattenNotices([]Notice{
		{AccountIDs: []string{"a", "b", "a"}, Title: "T1", Message: "M1", Link: "/one"},
		{AccountIDs: []string{"a"}, Title: "T2", Message: "M2"},
		{AccountIDs: nil, Title: "T3", Message: "M3"},
	})

	if want := []string{"a", "b", "a"}; !reflect.DeepEqual(got.AccountIds, want) {
		t.Fatalf("accounts = %v, want %v", got.AccountIds, want)
	}
	if want := []string{"T1", "T1", "T2"}; !reflect.DeepEqual(got.Titles, want) {
		t.Fatalf("titles = %v, want %v", got.Titles, want)
	}
	if want := []string{"M1", "M1", "M2"}; !reflect.DeepEqual(got.Messages, want) {
		t.Fatalf("messages = %v, want %v", got.Messages, want)
	}
	if want := []string{"/one", "/one", ""}; !reflect.DeepEqual(got.Links, want) {
		t.Fatalf("links = %v, want %v (an empty link becomes NULL in the statement)", got.Links, want)
	}
}

func TestFlattenNoticesOfNothingIsEmpty(t *testing.T) {
	if got := flattenNotices(nil); len(got.AccountIds) != 0 {
		t.Fatalf("rows = %d, want 0", len(got.AccountIds))
	}
}
