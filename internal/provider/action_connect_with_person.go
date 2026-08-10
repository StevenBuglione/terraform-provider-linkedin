package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/StevenBuglione/terraform-provider-linkedin/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/action"
	"github.com/hashicorp/terraform-plugin-framework/action/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ action.Action              = (*connectWithPersonAction)(nil)
	_ action.ActionWithConfigure = (*connectWithPersonAction)(nil)
)

type connectWithPersonAction struct {
	client *client.Client
}

type connectWithPersonActionModel struct {
	Username types.String `tfsdk:"username"`
	Note     types.String `tfsdk:"note"`
}

func NewConnectWithPersonAction() action.Action {
	return &connectWithPersonAction{}
}

func (a *connectWithPersonAction) Metadata(_ context.Context, req action.MetadataRequest, resp *action.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_connect_with_person"
}

func (a *connectWithPersonAction) Schema(_ context.Context, _ action.SchemaRequest, resp *action.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Send a connection request, or accept an incoming request, through the configured browser-backed MCP server. This is an explicit side effect and requires Terraform 1.14 or newer.",
		Attributes: map[string]schema.Attribute{
			"username": schema.StringAttribute{
				Required:    true,
				Description: "LinkedIn public profile username.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"note": schema.StringAttribute{
				Optional:    true,
				Description: "Optional invitation note. LinkedIn account limits and Premium rules still apply.",
				Validators: []validator.String{
					stringvalidator.LengthAtMost(300),
				},
			},
		},
	}
}

func (a *connectWithPersonAction) Configure(_ context.Context, req action.ConfigureRequest, resp *action.ConfigureResponse) {
	resp.Diagnostics.Append(configuredClient(req.ProviderData, &a.client)...)
}

func (a *connectWithPersonAction) Invoke(ctx context.Context, req action.InvokeRequest, resp *action.InvokeResponse) {
	var config connectWithPersonActionModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	arguments := map[string]any{"linkedin_username": strings.TrimSpace(config.Username.ValueString())}
	if !config.Note.IsNull() && config.Note.ValueString() != "" {
		arguments["note"] = config.Note.ValueString()
	}
	result, err := a.client.CallMCPTool(ctx, "connect_with_person", arguments)
	if err != nil {
		resp.Diagnostics.AddError("Unable to connect with LinkedIn member", err.Error())
		return
	}
	var outcome struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(result, &outcome); err != nil {
		resp.Diagnostics.AddError("Unable to verify LinkedIn connection result", fmt.Sprintf("The MCP tool returned an unexpected result: %s", err))
		return
	}
	switch outcome.Status {
	case "pending", "already_connected", "connected", "accepted":
		return
	default:
		resp.Diagnostics.AddError("LinkedIn connection was not established", fmt.Sprintf("The MCP tool completed with status %q.", outcome.Status))
	}
}
