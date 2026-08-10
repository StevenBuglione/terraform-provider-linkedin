package provider

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/StevenBuglione/terraform-provider-linkedin/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = (*profileDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*profileDataSource)(nil)
)

type profileDataSource struct {
	client *client.Client
}

type profileDataSourceModel struct {
	ID         types.String `tfsdk:"id"`
	Username   types.String `tfsdk:"username"`
	Sections   types.Set    `tfsdk:"sections"`
	MaxScrolls types.Int64  `tfsdk:"max_scrolls"`
	URL        types.String `tfsdk:"url"`
	ResultJSON types.String `tfsdk:"result_json"`
}

func NewProfileDataSource() datasource.DataSource {
	return &profileDataSource{}
}

func (d *profileDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_profile"
}

func (d *profileDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Read your own or another visible LinkedIn profile through the configured browser-backed MCP server. This is web automation, not LinkedIn's supported developer API.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Resolved profile URL, used as the data source identifier.",
			},
			"username": schema.StringAttribute{
				Optional:    true,
				Description: "LinkedIn public profile username. Omit to read the authenticated member's own profile.",
			},
			"sections": schema.SetAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Extra sections to scrape, such as experience, education, interests, honors, languages, certifications, skills, projects, contact_info, or posts.",
			},
			"max_scrolls": schema.Int64Attribute{
				Optional:    true,
				Description: "Maximum pagination attempts per requested section (1-50).",
				Validators: []validator.Int64{
					int64validator.Between(1, 50),
				},
			},
			"url": schema.StringAttribute{
				Computed:    true,
				Description: "Resolved LinkedIn profile URL.",
			},
			"result_json": schema.StringAttribute{
				Computed:    true,
				Description: "Complete MCP result as compact JSON. Profile sections are intentionally raw because LinkedIn page structure changes frequently.",
			},
		},
	}
}

func (d *profileDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	resp.Diagnostics.Append(configuredClient(req.ProviderData, &d.client)...)
}

func (d *profileDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config profileDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	arguments := map[string]any{}
	var sections []string
	if !config.Sections.IsNull() && !config.Sections.IsUnknown() {
		resp.Diagnostics.Append(config.Sections.ElementsAs(ctx, &sections, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
		if len(sections) > 0 {
			arguments["sections"] = strings.Join(sections, ",")
		}
	}
	if !config.MaxScrolls.IsNull() {
		arguments["max_scrolls"] = config.MaxScrolls.ValueInt64()
	}

	tool := "get_my_profile"
	if !config.Username.IsNull() && strings.TrimSpace(config.Username.ValueString()) != "" {
		tool = "get_person_profile"
		arguments["linkedin_username"] = strings.TrimSpace(config.Username.ValueString())
	}
	result, err := d.client.CallReadOnlyTool(ctx, tool, arguments)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read LinkedIn profile through MCP", err.Error())
		return
	}

	var envelope struct {
		URL string `json:"url"`
	}
	_ = json.Unmarshal(result, &envelope)
	if envelope.URL == "" {
		envelope.URL = "linkedin://profile/" + strings.TrimSpace(config.Username.ValueString())
		if config.Username.IsNull() || config.Username.ValueString() == "" {
			envelope.URL = "linkedin://profile/me"
		}
	}
	config.ID = types.StringValue(envelope.URL)
	config.URL = types.StringValue(envelope.URL)
	config.ResultJSON = types.StringValue(string(result))
	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}
