package provider

import "testing"

func TestDecodeProfileJSON(t *testing.T) {
	profile, err := decodeProfileJSON(`{"schema_version":1,"headline":"Software Engineer"}`)
	if err != nil {
		t.Fatal(err)
	}
	if got := profile["headline"]; got != "Software Engineer" {
		t.Fatalf("headline = %#v", got)
	}
}

func TestDecodeProfileJSONRejectsNonObject(t *testing.T) {
	for _, input := range []string{"null", "[]", "not json", `{"headline":"x"}{}`} {
		if _, err := decodeProfileJSON(input); err == nil {
			t.Fatalf("decodeProfileJSON(%q) succeeded", input)
		}
	}
}
