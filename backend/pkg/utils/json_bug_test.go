package utils

import "testing"

func TestToJSON_StringValue(t *testing.T) {
	got := string(ToJSON("hi"))
	if got != `"hi"` {
		t.Fatalf("ToJSON(%q)=%s, want %q", "hi", got, `"hi"`)
	}
}
