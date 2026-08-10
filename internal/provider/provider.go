package provider

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/StevenBuglione/terraform-provider-linkedin/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/action"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	defaultAPIBaseURL = "https://api.linkedin.com"
	defaultAPIVersion = "202607"
	defaultTimeout    = int64(180)
)

var (
	_ provider.Provider            = (*LinkedInProvider)(nil)
	_ provider.ProviderWithActions = (*LinkedInProvider)(nil)
)

type LinkedInProvider struct {
	version string
}

type providerModel struct {
	AccessToken           types.String `tfsdk:"access_token"`
	APIBaseURL            types.String `tfsdk:"api_base_url"`
	APIVersion            types.String `tfsdk:"api_version"`
	MCPEndpoint           types.String `tfsdk:"mcp_endpoint"`
	MCPBearerToken        types.String `tfsdk:"mcp_bearer_token"`
	RequestTimeoutSeconds types.Int64  `tfsdk:"request_timeout_seconds"`
}

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &LinkedInProvider{version: version}
	}
}

func (p *LinkedInProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "linkedin"
	resp.Version = p.version
}

func (p *LinkedInProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manage supported LinkedIn posts through the official API and read or reconcile an authenticated member profile through a separately running LinkedIn MCP server. Browser-backed profile editing is not part of LinkedIn's supported public API.",
		Attributes: map[string]schema.Attribute{
			"access_token": schema.StringAttribute{
				Description: "LinkedIn OAuth 2.0 member access token. May also be set with LINKEDIN_ACCESS_TOKEN. Keep tokens out of configuration files.",
				Optional:    true,
				Sensitive:   true,
			},
			"api_base_url": schema.StringAttribute{
				Description: "LinkedIn API base URL. May also be set with LINKEDIN_API_BASE_URL. Defaults to https://api.linkedin.com; override only for testing or an approved proxy.",
				Optional:    true,
			},
			"api_version": schema.StringAttribute{
				Description: "LinkedIn Marketing API version header in YYYYMM format. May also be set with LINKEDIN_API_VERSION. Defaults to 202607.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(regexp.MustCompile(`^\d{6}$`), "must be a LinkedIn API version in YYYYMM format"),
				},
			},
			"mcp_endpoint": schema.StringAttribute{
				Description: "Streamable HTTP endpoint for a compatible LinkedIn MCP server, for example http://127.0.0.1:8080/mcp. Profile resources require the update_my_profile tool. May also be set with LINKEDIN_MCP_ENDPOINT.",
				Optional:    true,
			},
			"mcp_bearer_token": schema.StringAttribute{
				Description: "Optional bearer token used with an authenticated reverse proxy in front of the MCP endpoint. May also be set with LINKEDIN_MCP_BEARER_TOKEN.",
				Optional:    true,
				Sensitive:   true,
			},
			"request_timeout_seconds": schema.Int64Attribute{
				Description: "Timeout in seconds for LinkedIn API and MCP requests. May also be set with LINKEDIN_REQUEST_TIMEOUT_SECONDS. Defaults to 180 because browser-backed reads can be slow.",
				Optional:    true,
				Validators: []validator.Int64{
					int64validator.Between(1, 3600),
				},
			},
		},
	}
}

func (p *LinkedInProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var config providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	for name, value := range map[string]types.String{
		"access_token":     config.AccessToken,
		"api_base_url":     config.APIBaseURL,
		"api_version":      config.APIVersion,
		"mcp_endpoint":     config.MCPEndpoint,
		"mcp_bearer_token": config.MCPBearerToken,
	} {
		if value.IsUnknown() {
			resp.Diagnostics.AddAttributeError(path.Root(name), "Unknown provider configuration", fmt.Sprintf("The %s value must be known before the provider can be configured.", name))
		}
	}
	if config.RequestTimeoutSeconds.IsUnknown() {
		resp.Diagnostics.AddAttributeError(path.Root("request_timeout_seconds"), "Unknown provider configuration", "request_timeout_seconds must be known before the provider can be configured.")
	}
	if resp.Diagnostics.HasError() {
		return
	}

	accessToken := configuredString(config.AccessToken, "LINKEDIN_ACCESS_TOKEN", "")
	apiBaseURL := configuredString(config.APIBaseURL, "LINKEDIN_API_BASE_URL", defaultAPIBaseURL)
	apiVersion := configuredString(config.APIVersion, "LINKEDIN_API_VERSION", defaultAPIVersion)
	mcpEndpoint := configuredString(config.MCPEndpoint, "LINKEDIN_MCP_ENDPOINT", "")
	mcpBearerToken := configuredString(config.MCPBearerToken, "LINKEDIN_MCP_BEARER_TOKEN", "")
	timeout := configuredInt64(config.RequestTimeoutSeconds, "LINKEDIN_REQUEST_TIMEOUT_SECONDS", defaultTimeout)
	if !regexp.MustCompile(`^\d{6}$`).MatchString(apiVersion) {
		resp.Diagnostics.AddAttributeError(path.Root("api_version"), "Invalid LinkedIn API version", fmt.Sprintf("Expected YYYYMM, got %q. Check api_version or LINKEDIN_API_VERSION.", apiVersion))
	}
	if timeout < 1 || timeout > 3600 {
		resp.Diagnostics.AddAttributeError(path.Root("request_timeout_seconds"), "Invalid LinkedIn request timeout", fmt.Sprintf("Expected a value from 1 through 3600 seconds, got %d. Check request_timeout_seconds or LINKEDIN_REQUEST_TIMEOUT_SECONDS.", timeout))
	}
	if resp.Diagnostics.HasError() {
		return
	}

	httpClient := &http.Client{Timeout: time.Duration(timeout) * time.Second}
	apiClient, err := client.NewAPIClient(apiBaseURL, accessToken, apiVersion, httpClient)
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("api_base_url"), "Invalid LinkedIn API configuration", err.Error())
		return
	}

	configuredClient := &client.Client{API: apiClient}
	if mcpEndpoint != "" {
		mcpClient, err := client.NewMCPClient(mcpEndpoint, mcpBearerToken, httpClient)
		if err != nil {
			resp.Diagnostics.AddAttributeError(path.Root("mcp_endpoint"), "Invalid LinkedIn MCP configuration", err.Error())
			return
		}
		configuredClient.MCP = mcpClient
	}

	resp.ResourceData = configuredClient
	resp.DataSourceData = configuredClient
	resp.ActionData = configuredClient
}

func (p *LinkedInProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewPostResource,
		NewProfileConfigurationResource,
	}
}

func (p *LinkedInProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewMeDataSource,
		NewProfileDataSource,
		NewMCPDataSource,
	}
}

func (p *LinkedInProvider) Actions(_ context.Context) []func() action.Action {
	return []func() action.Action{
		NewSendMessageAction,
		NewConnectWithPersonAction,
	}
}

func configuredString(value types.String, environment, fallback string) string {
	if !value.IsNull() {
		return strings.TrimSpace(value.ValueString())
	}
	if fromEnvironment := strings.TrimSpace(os.Getenv(environment)); fromEnvironment != "" {
		return fromEnvironment
	}
	return fallback
}

func configuredInt64(value types.Int64, environment string, fallback int64) int64 {
	if !value.IsNull() {
		return value.ValueInt64()
	}
	if fromEnvironment := strings.TrimSpace(os.Getenv(environment)); fromEnvironment != "" {
		var parsed int64
		if _, err := fmt.Sscan(fromEnvironment, &parsed); err == nil && parsed > 0 {
			return parsed
		}
	}
	return fallback
}
