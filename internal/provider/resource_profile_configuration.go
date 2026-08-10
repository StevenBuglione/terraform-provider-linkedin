package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/StevenBuglione/terraform-provider-linkedin/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource              = (*profileConfigurationResource)(nil)
	_ resource.ResourceWithConfigure = (*profileConfigurationResource)(nil)
)

type profileConfigurationResource struct {
	client *client.Client
}

type profileConfigurationResourceModel struct {
	ID              types.String `tfsdk:"id"`
	ProfileJSON     types.String `tfsdk:"profile_json"`
	LastAppliedJSON types.String `tfsdk:"last_applied_json"`
	ObservedJSON    types.String `tfsdk:"observed_json"`
}

type profileUpdateResult struct {
	URL    string `json:"url"`
	Status string `json:"status"`
	Errors []struct {
		Section string `json:"section"`
		Key     string `json:"key"`
		Message string `json:"message"`
	} `json:"errors"`
}

func NewProfileConfigurationResource() resource.Resource {
	return &profileConfigurationResource{}
}

func (r *profileConfigurationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_profile_configuration"
}

func (r *profileConfigurationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Reconcile an explicitly managed subset of the authenticated member's profile through the configured LinkedIn MCP server. This uses LinkedIn's signed-in web edit forms, not a supported public profile-editing API. Omitted fields remain unmanaged. Removing the Terraform resource relinquishes management and does not clear the remote profile.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Resolved LinkedIn profile URL.",
			},
			"profile_json": schema.StringAttribute{
				Required:    true,
				Description: "Versioned JSON object describing only fields Terraform should manage. Supported keys are headline, about, experience_descriptions, projects, remove_project_ids, skills, open_to_work, and notify_network.",
			},
			"last_applied_json": schema.StringAttribute{
				Computed:    true,
				Description: "Structured result from the most recent update_my_profile MCP call.",
			},
			"observed_json": schema.StringAttribute{
				Computed:    true,
				Description: "Latest raw profile observation returned by get_my_profile. This is diagnostic output; profile_json remains the desired configuration.",
			},
		},
	}
}

func (r *profileConfigurationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	resp.Diagnostics.Append(configuredClient(req.ProviderData, &r.client)...)
}

func (r *profileConfigurationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan profileConfigurationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.apply(ctx, &plan, &resp.Diagnostics)
	if !plan.ID.IsNull() {
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	}
}

func (r *profileConfigurationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state profileConfigurationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if r.client == nil || r.client.MCP == nil {
		resp.Diagnostics.AddError("LinkedIn MCP client is not configured", "Configure mcp_endpoint before refreshing linkedin_profile_configuration.")
		return
	}

	result, err := r.client.CallReadOnlyTool(ctx, "get_my_profile", map[string]any{
		"sections":    "experience,projects,skills",
		"max_scrolls": 50,
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to refresh LinkedIn profile configuration", err.Error())
		return
	}
	state.ObservedJSON = types.StringValue(string(result))
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *profileConfigurationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan profileConfigurationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.apply(ctx, &plan, &resp.Diagnostics)
	if !plan.ID.IsNull() {
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	}
}

func (r *profileConfigurationResource) Delete(_ context.Context, _ resource.DeleteRequest, resp *resource.DeleteResponse) {
	resp.Diagnostics.AddWarning(
		"LinkedIn profile management was relinquished",
		"The Terraform resource was removed from state without clearing any remote profile fields. Profile configuration is adopt-and-manage because clearing a member profile during destroy would be destructive and surprising.",
	)
}

func (r *profileConfigurationResource) apply(ctx context.Context, state *profileConfigurationResourceModel, diagnostics interface {
	AddError(string, string)
}) {
	prepareProfileApplyState(state)
	if r.client == nil || r.client.MCP == nil {
		diagnostics.AddError("LinkedIn MCP client is not configured", "Configure mcp_endpoint before applying linkedin_profile_configuration.")
		return
	}

	profile, err := decodeProfileJSON(state.ProfileJSON.ValueString())
	if err != nil {
		diagnostics.AddError("Invalid LinkedIn profile configuration", err.Error())
		return
	}
	result, err := r.client.CallMCPTool(ctx, "update_my_profile", map[string]any{"profile": profile})
	if err != nil {
		diagnostics.AddError("Unable to update LinkedIn profile", err.Error())
		return
	}

	var update profileUpdateResult
	if err := json.Unmarshal(result, &update); err != nil {
		diagnostics.AddError("Invalid LinkedIn profile update result", fmt.Sprintf("The MCP server returned an unreadable update result: %s", err))
		return
	}
	state.LastAppliedJSON = types.StringValue(string(result))
	if update.URL != "" {
		state.ID = types.StringValue(update.URL)
	} else {
		state.ID = types.StringValue("linkedin://profile/me")
	}
	if update.Status != "success" || len(update.Errors) > 0 {
		var detail bytes.Buffer
		for _, item := range update.Errors {
			if detail.Len() > 0 {
				detail.WriteByte('\n')
			}
			fmt.Fprintf(&detail, "%s[%s]: %s", item.Section, item.Key, item.Message)
		}
		if detail.Len() == 0 {
			detail.WriteString("The MCP server reported status " + update.Status)
		}
		diagnostics.AddError("LinkedIn profile update was only partially applied", detail.String()+"\n\nThe operation is idempotent. Fix the reported field and apply again; fields already updated will be skipped.")
	}
}

func prepareProfileApplyState(state *profileConfigurationResourceModel) {
	if state.ID.IsUnknown() {
		state.ID = types.StringValue("linkedin://profile/me")
	}
	if state.LastAppliedJSON.IsUnknown() {
		state.LastAppliedJSON = types.StringNull()
	}
	if state.ObservedJSON.IsUnknown() {
		state.ObservedJSON = types.StringNull()
	}
}

func decodeProfileJSON(value string) (map[string]any, error) {
	var profile map[string]any
	if err := json.Unmarshal([]byte(value), &profile); err != nil {
		return nil, fmt.Errorf("profile_json must be a JSON object: %w", err)
	}
	if profile == nil {
		return nil, fmt.Errorf("profile_json must be a JSON object, not null")
	}
	return profile, nil
}
