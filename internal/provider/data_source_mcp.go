package provider

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"

	"github.com/StevenBuglione/terraform-provider-linkedin/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = (*mcpDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*mcpDataSource)(nil)
)

type mcpDataSource struct {
	client *client.Client
}

type mcpDataSourceModel struct {
	ID            types.String `tfsdk:"id"`
	Tool          types.String `tfsdk:"tool"`
	ArgumentsJSON types.String `tfsdk:"arguments_json"`
	ResultJSON    types.String `tfsdk:"result_json"`
}

func NewMCPDataSource() datasource.DataSource {
	return &mcpDataSource{}
}

func (d *mcpDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_mcp_data"
}

func (d *mcpDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	tools := make([]string, 0, len(client.ReadOnlyMCPTools))
	for name := range client.ReadOnlyMCPTools {
		tools = append(tools, name)
	}
	sort.Strings(tools)

	resp.Schema = schema.Schema{
		Description: "Call an allowlisted read-only tool on the configured LinkedIn MCP server. This escape hatch exposes upstream browser-backed reads while keeping write tools out of data-source evaluation.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "SHA-256 identifier derived from the tool name and normalized arguments.",
			},
			"tool": schema.StringAttribute{
				Required:    true,
				Description: "Read-only MCP tool name.",
				Validators: []validator.String{
					stringvalidator.OneOf(tools...),
				},
			},
			"arguments_json": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "JSON object containing arguments for the selected MCP tool. Defaults to an empty object.",
			},
			"result_json": schema.StringAttribute{
				Computed:    true,
				Description: "Complete MCP tool result as compact JSON.",
			},
		},
	}
}

func (d *mcpDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	resp.Diagnostics.Append(configuredClient(req.ProviderData, &d.client)...)
}

func (d *mcpDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config mcpDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	arguments := map[string]any{}
	if !config.ArgumentsJSON.IsNull() && config.ArgumentsJSON.ValueString() != "" {
		if err := json.Unmarshal([]byte(config.ArgumentsJSON.ValueString()), &arguments); err != nil {
			resp.Diagnostics.AddError("Invalid MCP arguments", err.Error())
			return
		}
	}
	normalized, err := json.Marshal(arguments)
	if err != nil {
		resp.Diagnostics.AddError("Unable to normalize MCP arguments", err.Error())
		return
	}
	result, err := d.client.CallReadOnlyTool(ctx, config.Tool.ValueString(), arguments)
	if err != nil {
		resp.Diagnostics.AddError("LinkedIn MCP tool call failed", err.Error())
		return
	}

	digest := sha256.Sum256(append([]byte(config.Tool.ValueString()+"\n"), normalized...))
	config.ID = types.StringValue(hex.EncodeToString(digest[:]))
	config.ArgumentsJSON = types.StringValue(string(normalized))
	config.ResultJSON = types.StringValue(string(result))
	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}
