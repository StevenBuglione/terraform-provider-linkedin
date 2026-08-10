package provider

import (
	"context"
	"fmt"
	"net/http"
	"regexp"

	"github.com/StevenBuglione/terraform-provider-linkedin/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = (*postResource)(nil)
	_ resource.ResourceWithConfigure   = (*postResource)(nil)
	_ resource.ResourceWithImportState = (*postResource)(nil)
)

type postResource struct {
	client *client.Client
}

type postResourceModel struct {
	ID                        types.String `tfsdk:"id"`
	Author                    types.String `tfsdk:"author"`
	Commentary                types.String `tfsdk:"commentary"`
	Visibility                types.String `tfsdk:"visibility"`
	FeedDistribution          types.String `tfsdk:"feed_distribution"`
	IsReshareDisabledByAuthor types.Bool   `tfsdk:"is_reshare_disabled_by_author"`
	LifecycleState            types.String `tfsdk:"lifecycle_state"`
	CreatedAt                 types.Int64  `tfsdk:"created_at"`
	LastModifiedAt            types.Int64  `tfsdk:"last_modified_at"`
}

func NewPostResource() resource.Resource {
	return &postResource{}
}

func (r *postResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_post"
}

func (r *postResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	requiresReplace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		Description: "Publish and manage a LinkedIn text post through the supported Posts API. Creation, updates, and deletion require w_member_social (or the corresponding organization permission). Remote refresh and import require a read permission that LinkedIn restricts; when LinkedIn returns 403 during refresh, the provider preserves state and emits a warning.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "LinkedIn post URN returned in the x-restli-id response header.",
			},
			"author": schema.StringAttribute{
				Optional:      true,
				Computed:      true,
				Description:   "Author Person or Organization URN. Omit to derive urn:li:person:{sub} from /v2/userinfo.",
				PlanModifiers: requiresReplace,
				Validators: []validator.String{
					stringvalidator.RegexMatches(regexp.MustCompile(`^urn:li:(person|organization):[^\s]+$`), "must be a LinkedIn Person or Organization URN"),
				},
			},
			"commentary": schema.StringAttribute{
				Required:    true,
				Description: "Text displayed in the post.",
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 3000),
				},
			},
			"visibility": schema.StringAttribute{
				Optional:      true,
				Computed:      true,
				Description:   "Post visibility. Defaults to PUBLIC.",
				PlanModifiers: requiresReplace,
				Validators: []validator.String{
					stringvalidator.OneOf("PUBLIC", "CONNECTIONS"),
				},
			},
			"feed_distribution": schema.StringAttribute{
				Optional:      true,
				Computed:      true,
				Description:   "Feed distribution mode. Defaults to MAIN_FEED.",
				PlanModifiers: requiresReplace,
				Validators: []validator.String{
					stringvalidator.OneOf("MAIN_FEED", "NONE"),
				},
			},
			"is_reshare_disabled_by_author": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Whether the author disabled resharing. Defaults to false.",
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.RequiresReplace(),
				},
			},
			"lifecycle_state": schema.StringAttribute{
				Computed:    true,
				Description: "Lifecycle state reported by LinkedIn.",
			},
			"created_at": schema.Int64Attribute{
				Computed:    true,
				Description: "LinkedIn creation timestamp in epoch milliseconds, when readable.",
			},
			"last_modified_at": schema.Int64Attribute{
				Computed:    true,
				Description: "LinkedIn last-modified timestamp in epoch milliseconds, when readable.",
			},
		},
	}
}

func (r *postResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	resp.Diagnostics.Append(configuredClient(req.ProviderData, &r.client)...)
}

func (r *postResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan postResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if r.client == nil || r.client.API == nil {
		resp.Diagnostics.AddError("LinkedIn API client is not configured", "Configure the provider before creating linkedin_post.")
		return
	}

	author := plan.Author.ValueString()
	if plan.Author.IsNull() || author == "" {
		info, err := r.client.API.UserInfo(ctx)
		if err != nil {
			resp.Diagnostics.AddError("Unable to determine LinkedIn post author", "The author was omitted and /v2/userinfo could not be read. Set author explicitly or grant openid and profile.\n\n"+err.Error())
			return
		}
		author = "urn:li:person:" + info.Sub
	}
	visibility := "PUBLIC"
	if !plan.Visibility.IsNull() {
		visibility = plan.Visibility.ValueString()
	}
	feedDistribution := "MAIN_FEED"
	if !plan.FeedDistribution.IsNull() {
		feedDistribution = plan.FeedDistribution.ValueString()
	}
	reshareDisabled := false
	if !plan.IsReshareDisabledByAuthor.IsNull() {
		reshareDisabled = plan.IsReshareDisabledByAuthor.ValueBool()
	}

	id, err := r.client.API.CreatePost(ctx, client.CreatePostRequest{
		Author:                    author,
		Commentary:                plan.Commentary.ValueString(),
		Visibility:                visibility,
		FeedDistribution:          feedDistribution,
		IsReshareDisabledByAuthor: reshareDisabled,
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to publish LinkedIn post", err.Error())
		return
	}
	plan.ID = types.StringValue(id)
	plan.Author = types.StringValue(author)
	plan.Visibility = types.StringValue(visibility)
	plan.FeedDistribution = types.StringValue(feedDistribution)
	plan.IsReshareDisabledByAuthor = types.BoolValue(reshareDisabled)
	plan.LifecycleState = types.StringValue("PUBLISHED")

	if post, readErr := r.client.API.GetPost(ctx, id); readErr == nil {
		applyPostToState(&plan, post)
	} else if client.IsStatus(readErr, http.StatusForbidden) {
		resp.Diagnostics.AddWarning("LinkedIn post was created but cannot be refreshed", "LinkedIn accepted the post, but this token cannot read it. The r_member_social permission is restricted; the provider will preserve known state. Post URN: "+id)
	} else {
		resp.Diagnostics.AddWarning("LinkedIn post was created but refresh failed", fmt.Sprintf("The post was created as %s, but its initial read failed: %s", id, readErr))
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *postResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state postResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	post, err := r.client.API.GetPost(ctx, state.ID.ValueString())
	if err != nil {
		switch {
		case client.IsStatus(err, http.StatusNotFound):
			resp.State.RemoveResource(ctx)
		case client.IsStatus(err, http.StatusForbidden):
			resp.Diagnostics.AddWarning("LinkedIn did not permit post refresh", "The token does not have permission to read this post, so the provider preserved its last known state. LinkedIn currently restricts r_member_social.\n\n"+err.Error())
		default:
			resp.Diagnostics.AddError("Unable to refresh LinkedIn post", err.Error())
		}
		return
	}
	applyPostToState(&state, post)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *postResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan postResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.API.UpdatePost(ctx, plan.ID.ValueString(), plan.Commentary.ValueString()); err != nil {
		resp.Diagnostics.AddError("Unable to update LinkedIn post", err.Error())
		return
	}
	if post, err := r.client.API.GetPost(ctx, plan.ID.ValueString()); err == nil {
		applyPostToState(&plan, post)
	} else if client.IsStatus(err, http.StatusForbidden) {
		resp.Diagnostics.AddWarning("LinkedIn post was updated but cannot be refreshed", "The token does not have permission to read this post, so the provider preserved the planned state.")
	} else {
		resp.Diagnostics.AddWarning("LinkedIn post was updated but refresh failed", err.Error())
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *postResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state postResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.API.DeletePost(ctx, state.ID.ValueString()); err != nil && !client.IsStatus(err, http.StatusNotFound) {
		resp.Diagnostics.AddError("Unable to delete LinkedIn post", err.Error())
	}
}

func (r *postResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func applyPostToState(state *postResourceModel, post *client.Post) {
	state.ID = types.StringValue(post.ID)
	state.Author = types.StringValue(post.Author)
	state.Commentary = types.StringValue(post.Commentary)
	state.Visibility = types.StringValue(post.Visibility)
	state.FeedDistribution = types.StringValue(post.Distribution.FeedDistribution)
	state.IsReshareDisabledByAuthor = types.BoolValue(post.IsReshareDisabledByAuthor)
	state.LifecycleState = types.StringValue(post.LifecycleState)
	state.CreatedAt = types.Int64Value(post.CreatedAt)
	state.LastModifiedAt = types.Int64Value(post.LastModifiedAt)
}
