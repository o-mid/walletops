package httpapi

import "testing"

func TestValidUUID(t *testing.T) {
	if !ValidUUID("95bf97f1-68de-43ed-be84-f8849c1df469") {
		t.Fatal("expected canonical uuid to pass")
	}
	if ValidUUID("not-a-uuid") {
		t.Fatal("expected malformed id to fail")
	}
	if ValidUUID("95bf97f168de43edbe84f8849c1df469") {
		t.Fatal("expected uuid without hyphens to fail")
	}
}
