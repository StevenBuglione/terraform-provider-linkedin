package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestPrepareProfileApplyStateResolvesComputedValues(t *testing.T) {
	state := profileConfigurationResourceModel{
		ID:              types.StringUnknown(),
		LastAppliedJSON: types.StringUnknown(),
		ObservedJSON:    types.StringUnknown(),
	}

	prepareProfileApplyState(&state)

	if got := state.ID.ValueString(); got != "linkedin://profile/me" {
		t.Fatalf("id = %q", got)
	}
	if !state.LastAppliedJSON.IsNull() {
		t.Fatalf("last_applied_json = %#v", state.LastAppliedJSON)
	}
	if !state.ObservedJSON.IsNull() {
		t.Fatalf("observed_json = %#v", state.ObservedJSON)
	}
}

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
