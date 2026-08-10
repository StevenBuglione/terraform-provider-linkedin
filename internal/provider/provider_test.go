package provider

import (
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestConfiguredStringPrecedence(t *testing.T) {
	t.Setenv("LINKEDIN_TEST_VALUE", "environment")
	if got := configuredString(types.StringValue("configuration"), "LINKEDIN_TEST_VALUE", "fallback"); got != "configuration" {
		t.Fatalf("configured value = %q", got)
	}
	if got := configuredString(types.StringNull(), "LINKEDIN_TEST_VALUE", "fallback"); got != "environment" {
		t.Fatalf("environment value = %q", got)
	}
	if err := os.Unsetenv("LINKEDIN_TEST_VALUE"); err != nil {
		t.Fatal(err)
	}
	if got := configuredString(types.StringNull(), "LINKEDIN_TEST_VALUE", "fallback"); got != "fallback" {
		t.Fatalf("fallback value = %q", got)
	}
}

func TestConfiguredInt64(t *testing.T) {
	t.Setenv("LINKEDIN_TEST_TIMEOUT", "42")
	if got := configuredInt64(types.Int64Null(), "LINKEDIN_TEST_TIMEOUT", 180); got != 42 {
		t.Fatalf("timeout = %d", got)
	}
	if got := configuredInt64(types.Int64Value(7), "LINKEDIN_TEST_TIMEOUT", 180); got != 7 {
		t.Fatalf("configured timeout = %d", got)
	}
}
