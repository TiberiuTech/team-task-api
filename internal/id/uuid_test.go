package id

import "testing"

func TestNewReturnsValidUUID(t *testing.T) {
	value, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if !Valid(value) {
		t.Fatalf("generated UUID %q is invalid", value)
	}
}

func TestValidUUID(t *testing.T) {
	if !Valid("78da4c26-3c83-4d7b-b736-73dd5c88b8f2") {
		t.Fatal("expected valid UUID to pass")
	}
	for _, value := range []string{"", "not-a-uuid", "78da4c263c834d7bb73673dd5c88b8f2"} {
		if Valid(value) {
			t.Errorf("Valid(%q) = true, want false", value)
		}
	}
}
