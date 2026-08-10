package provider

import (
	"fmt"

	"github.com/StevenBuglione/terraform-provider-linkedin/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/diag"
)

func configuredClient(data any, target **client.Client) diag.Diagnostics {
	var diagnostics diag.Diagnostics
	if data == nil {
		return diagnostics
	}
	configured, ok := data.(*client.Client)
	if !ok {
		diagnostics.AddError(
			"Unexpected provider configuration type",
			fmt.Sprintf("Expected *client.Client, got %T. This is a provider bug; please report it.", data),
		)
		return diagnostics
	}
	*target = configured
	return diagnostics
}
