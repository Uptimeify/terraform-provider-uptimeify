package provider

import (
	"context"
	"fmt"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework-validators/datasourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/uptimeify/terraform-provider-uptimeify/internal/client"
)

var (
	_ datasource.DataSourceWithConfigure        = &imChatWorkspaceDataSource{}
	_ datasource.DataSourceWithConfigValidators = &imChatWorkspaceDataSource{}
)

type imChatWorkspaceDataSource struct{ client *client.Client }

type imChatWorkspaceModel struct {
	ID             types.String `tfsdk:"id"`
	Platform       types.String `tfsdk:"platform"`
	ExternalTeamID types.String `tfsdk:"external_team_id"`
	Name           types.String `tfsdk:"name"`
	CreatedAt      types.String `tfsdk:"created_at"`
}

func NewImChatWorkspaceDataSource() datasource.DataSource { return &imChatWorkspaceDataSource{} }

func (d *imChatWorkspaceDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_im_chat_workspace"
}

func (d *imChatWorkspaceDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Look up a chat workspace connected to the organization, to set `workspace_id` of a `slack_app` " +
			"`uptimeify_im_outbound_integration` without hard-coding it. Set `external_team_id`, `name` or both; every attribute set " +
			"must match. Fails when no or several workspaces match. Connecting a workspace needs the Slack OAuth flow in the " +
			"Uptimeify UI and cannot be done with Terraform. The bot token is never returned.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{Computed: true, Description: "Numeric workspace id; use it as `workspace_id`."},
			"platform": schema.StringAttribute{Optional: true, Computed: true, Validators: []validator.String{stringvalidator.OneOf("slack")},
				Description: "Chat platform. Only `slack` exists; it is the default."},
			"external_team_id": schema.StringAttribute{Optional: true, Computed: true,
				Description: "Slack team id of the workspace (starts with `T`). Unique: a Slack workspace belongs to one organization only."},
			"name": schema.StringAttribute{Optional: true, Computed: true,
				Description: "Workspace name as Slack reported it when the workspace was connected; not updated by a later rename in Slack."},
			"created_at": schema.StringAttribute{Computed: true, Description: "When the workspace was connected."},
		},
	}
}

func (d *imChatWorkspaceDataSource) ConfigValidators(context.Context) []datasource.ConfigValidator {
	return []datasource.ConfigValidator{datasourcevalidator.AtLeastOneOf(path.MatchRoot("external_team_id"), path.MatchRoot("name"))}
}

func (d *imChatWorkspaceDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if c, ok := req.ProviderData.(*client.Client); ok {
		d.client = c
	}
}

// matchChatWorkspaces keeps the workspaces that match every criterion that is set ("" = any).
func matchChatWorkspaces(all []client.IMChatWorkspace, platform, teamID, name string) []client.IMChatWorkspace {
	var out []client.IMChatWorkspace
	for _, w := range all {
		if w.Platform != platform || (teamID != "" && w.ExternalTeamID != teamID) || (name != "" && (w.Name == nil || *w.Name != name)) {
			continue
		}
		out = append(out, w)
	}
	return out
}

func (d *imChatWorkspaceDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg imChatWorkspaceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	platform := cfg.Platform.ValueString()
	if platform == "" {
		platform = "slack"
	}
	all, err := d.client.ListIMChatWorkspaces(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Listing chat workspaces failed", err.Error())
		return
	}
	hits := matchChatWorkspaces(all, platform, cfg.ExternalTeamID.ValueString(), cfg.Name.ValueString())
	if len(hits) != 1 {
		resp.Diagnostics.AddError("Chat workspace lookup failed",
			fmt.Sprintf("%d %s workspaces match external_team_id %q and name %q, expected exactly 1. A workspace is connected in the Uptimeify UI (Incident Management, Outbound integrations).",
				len(hits), platform, cfg.ExternalTeamID.ValueString(), cfg.Name.ValueString()))
		return
	}
	w := hits[0]
	cfg.ID = types.StringValue(strconv.FormatInt(w.ID, 10))
	cfg.Platform = types.StringValue(w.Platform)
	cfg.ExternalTeamID = types.StringValue(w.ExternalTeamID)
	cfg.Name = types.StringPointerValue(w.Name)
	cfg.CreatedAt = types.StringValue(w.CreatedAt)
	resp.Diagnostics.Append(resp.State.Set(ctx, &cfg)...)
}
