package provider

import (
	"context"

	"github.com/StevenBuglione/terraform-provider-linkedin/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = (*meDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*meDataSource)(nil)
)

type meDataSource struct {
	client *client.Client
}

type meDataSourceModel struct {
	ID            types.String `tfsdk:"id"`
	Sub           types.String `tfsdk:"sub"`
	PersonURN     types.String `tfsdk:"person_urn"`
	Name          types.String `tfsdk:"name"`
	GivenName     types.String `tfsdk:"given_name"`
	FamilyName    types.String `tfsdk:"family_name"`
	Picture       types.String `tfsdk:"picture"`
	Email         types.String `tfsdk:"email"`
	EmailVerified types.Bool   `tfsdk:"email_verified"`
	Locale        types.String `tfsdk:"locale"`
}

func NewMeDataSource() datasource.DataSource {
	return &meDataSource{}
}

func (d *meDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_me"
}

func (d *meDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Read the authenticated member's OpenID Connect profile from LinkedIn's supported /v2/userinfo endpoint. Requires an access token with openid and profile; email fields require email.",
		Attributes: map[string]schema.Attribute{
			"id":             schema.StringAttribute{Computed: true, Description: "Stable data source identifier (the OpenID subject)."},
			"sub":            schema.StringAttribute{Computed: true, Description: "LinkedIn OpenID subject identifier."},
			"person_urn":     schema.StringAttribute{Computed: true, Description: "Person URN suitable for authoring a member post."},
			"name":           schema.StringAttribute{Computed: true, Description: "Display name."},
			"given_name":     schema.StringAttribute{Computed: true, Description: "Given name."},
			"family_name":    schema.StringAttribute{Computed: true, Description: "Family name."},
			"picture":        schema.StringAttribute{Computed: true, Description: "Profile picture URL."},
			"email":          schema.StringAttribute{Computed: true, Sensitive: true, Description: "Email address, when the token has the email scope."},
			"email_verified": schema.BoolAttribute{Computed: true, Description: "Whether LinkedIn reports the email address as verified."},
			"locale":         schema.StringAttribute{Computed: true, Description: "Member locale returned by LinkedIn."},
		},
	}
}

func (d *meDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	resp.Diagnostics.Append(configuredClient(req.ProviderData, &d.client)...)
}

func (d *meDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	if d.client == nil || d.client.API == nil {
		resp.Diagnostics.AddError("LinkedIn API client is not configured", "Configure the provider before reading linkedin_me.")
		return
	}
	info, err := d.client.API.UserInfo(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read LinkedIn member identity", err.Error())
		return
	}
	state := meDataSourceModel{
		ID:            types.StringValue(info.Sub),
		Sub:           types.StringValue(info.Sub),
		PersonURN:     types.StringValue("urn:li:person:" + info.Sub),
		Name:          types.StringValue(info.Name),
		GivenName:     types.StringValue(info.GivenName),
		FamilyName:    types.StringValue(info.FamilyName),
		Picture:       types.StringValue(info.Picture),
		Email:         types.StringValue(info.Email),
		EmailVerified: types.BoolValue(info.EmailVerified),
		Locale:        types.StringValue(info.Locale),
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
