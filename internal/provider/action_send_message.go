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
	_ action.Action              = (*sendMessageAction)(nil)
	_ action.ActionWithConfigure = (*sendMessageAction)(nil)
)

type sendMessageAction struct {
	client *client.Client
}

type sendMessageActionModel struct {
	Username   types.String `tfsdk:"username"`
	Message    types.String `tfsdk:"message"`
	ProfileURN types.String `tfsdk:"profile_urn"`
}

func NewSendMessageAction() action.Action {
	return &sendMessageAction{}
}

func (a *sendMessageAction) Metadata(_ context.Context, req action.MetadataRequest, resp *action.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_send_message"
}

func (a *sendMessageAction) Schema(_ context.Context, _ action.SchemaRequest, resp *action.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Send a LinkedIn message through the configured browser-backed MCP server. This is an explicit side effect and requires Terraform 1.14 or newer.",
		Attributes: map[string]schema.Attribute{
			"username": schema.StringAttribute{
				Required:    true,
				Description: "LinkedIn public profile username of the recipient.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"message": schema.StringAttribute{
				Required:    true,
				Description: "Message body to send.",
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 8000),
				},
			},
			"profile_urn": schema.StringAttribute{
				Optional:    true,
				Description: "Optional profile URN discovered by the MCP profile reader. Supplying it can make recipient selection more reliable.",
			},
		},
	}
}

func (a *sendMessageAction) Configure(_ context.Context, req action.ConfigureRequest, resp *action.ConfigureResponse) {
	resp.Diagnostics.Append(configuredClient(req.ProviderData, &a.client)...)
}

func (a *sendMessageAction) Invoke(ctx context.Context, req action.InvokeRequest, resp *action.InvokeResponse) {
	var config sendMessageActionModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	arguments := map[string]any{
		"linkedin_username": strings.TrimSpace(config.Username.ValueString()),
		"message":           config.Message.ValueString(),
		"confirm_send":      true,
	}
	if !config.ProfileURN.IsNull() && strings.TrimSpace(config.ProfileURN.ValueString()) != "" {
		arguments["profile_urn"] = strings.TrimSpace(config.ProfileURN.ValueString())
	}
	result, err := a.client.CallMCPTool(ctx, "send_message", arguments)
	if err != nil {
		resp.Diagnostics.AddError("Unable to send LinkedIn message", err.Error())
		return
	}
	var outcome struct {
		Sent   bool   `json:"sent"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(result, &outcome); err != nil {
		resp.Diagnostics.AddError("Unable to verify LinkedIn message result", fmt.Sprintf("The MCP tool returned an unexpected result: %s", err))
		return
	}
	if !outcome.Sent {
		resp.Diagnostics.AddError("LinkedIn message was not sent", fmt.Sprintf("The MCP tool completed without confirming delivery (status %q).", outcome.Status))
	}
}
