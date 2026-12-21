package listing

import "testing"

func TestIsValidListingIDRejects(t *testing.T) {
	id := "not-a-uuid"

	if isValidListingID(id) {
		t.Errorf("isValidListingID(%q) = true, want false", id)
	}
}
