package provider

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework-validators/datasourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/uptimeify/terraform-provider-uptimeify/internal/client"
)

var (
	_ resource.ResourceWithConfigure            = &imOutboundResource{}
	_ resource.ResourceWithImportState          = &imOutboundResource{}
	_ resource.ResourceWithValidateConfig       = &imOutboundResource{}
	_ datasource.DataSourceWithConfigure        = &imOutboundDataSource{}
	_ datasource.DataSourceWithConfigValidators = &imOutboundDataSource{}
)

type imOutboundResource struct{ client *client.Client }

// imOutboundModel is shared by the uptimeify_im_outbound_integration resource and data source.
type imOutboundModel struct {
	ID             types.String `tfsdk:"id"`
	OrganizationID types.Int64  `tfsdk:"organization_id"`
	TeamID         types.Int64  `tfsdk:"team_id"`
	Type           types.String `tfsdk:"type"`
	Name           types.String `tfsdk:"name"`
	IsActive       types.Bool   `tfsdk:"is_active"`
	FilterTeamIDs  types.List   `tfsdk:"filter_team_ids"`
	FilterSeverity types.List   `tfsdk:"filter_severities"`
	EventKinds     types.List   `tfsdk:"event_kinds"`
	Email          types.String `tfsdk:"email"`
	BaseURL        types.String `tfsdk:"base_url"`
	ProjectKey     types.String `tfsdk:"project_key"`
	HasWebhookURL  types.Bool   `tfsdk:"has_webhook_url"`
	HasBearerToken types.Bool   `tfsdk:"has_bearer_token"`
	HasHeaders     types.Bool   `tfsdk:"has_headers"`
	HasAPIToken    types.Bool   `tfsdk:"has_api_token"`
	HasRoutingKey  types.Bool   `tfsdk:"has_routing_key"`
	HasAPIKey      types.Bool   `tfsdk:"has_api_key"`
	// Added with the slack_app, mattermost, googlechat and linear types.
	HasSigningSecret           types.Bool   `tfsdk:"has_signing_secret"`
	HasInboundToken            types.Bool   `tfsdk:"has_inbound_token"`
	ActionLinks                types.Bool   `tfsdk:"action_links"`
	MinimalPayload             types.Bool   `tfsdk:"minimal_payload"`
	WorkspaceID                types.Int64  `tfsdk:"workspace_id"`
	ChannelID                  types.String `tfsdk:"channel_id"`
	ReadOnly                   types.Bool   `tfsdk:"read_only"`
	ThreadCommentSync          types.Bool   `tfsdk:"thread_comment_sync"`
	IncidentChannelMinSeverity types.String `tfsdk:"incident_channel_min_severity"`
	IncidentChannelPrivate     types.Bool   `tfsdk:"incident_channel_private"`
	LinearTeamID               types.String `tfsdk:"linear_team_id"`
	Region                     types.String `tfsdk:"region"`
	// Added with the ticket-system types (zammad, zendesk, halopsa, topdesk, autotask, connectwise).
	HasClientSecret      types.Bool   `tfsdk:"has_client_secret"`
	HasAPISecret         types.Bool   `tfsdk:"has_api_secret"`
	HasIntegrationCode   types.Bool   `tfsdk:"has_integration_code"`
	HasPrivateKey        types.Bool   `tfsdk:"has_private_key"`
	ZammadGroup          types.String `tfsdk:"zammad_group"`
	ZammadCustomer       types.String `tfsdk:"zammad_customer"`
	HaloClientID         types.String `tfsdk:"halo_client_id"`
	HaloOutcome          types.String `tfsdk:"halo_outcome"`
	HaloTicketTypeID     types.String `tfsdk:"halo_ticket_type_id"`
	HaloCustomerID       types.String `tfsdk:"halo_customer_id"`
	TopdeskLogin         types.String `tfsdk:"topdesk_login"`
	TopdeskCallerEmail   types.String `tfsdk:"topdesk_caller_email"`
	AutotaskUsername     types.String `tfsdk:"autotask_username"`
	AutotaskCompanyID    types.String `tfsdk:"autotask_company_id"`
	AutotaskTicketStatus types.String `tfsdk:"autotask_ticket_status"`
	AutotaskPriority     types.String `tfsdk:"autotask_priority"`
	AutotaskNoteType     types.String `tfsdk:"autotask_note_type"`
	AutotaskNotePublish  types.String `tfsdk:"autotask_note_publish"`
	CwCompanyID          types.String `tfsdk:"cw_company_id"`
	CwPublicKey          types.String `tfsdk:"cw_public_key"`
	CwClientID           types.String `tfsdk:"cw_client_id"`
	CwBoardID            types.String `tfsdk:"cw_board_id"`
	CwCompanyRecID       types.String `tfsdk:"cw_company_rec_id"`
	AckStatus            types.String `tfsdk:"ack_status"`
	ClosedStatus         types.String `tfsdk:"closed_status"`
	CreatedAt            types.String `tfsdk:"created_at"`
	UpdatedAt            types.String `tfsdk:"updated_at"`
}

// imOutboundResourceModel adds the write-only secrets (config only, never in state).
type imOutboundResourceModel struct {
	imOutboundModel
	WebhookURLWO      types.String `tfsdk:"webhook_url_wo"`
	BearerTokenWO     types.String `tfsdk:"bearer_token_wo"`
	HeadersWO         types.Map    `tfsdk:"headers_wo"`
	APITokenWO        types.String `tfsdk:"api_token_wo"`
	RoutingKeyWO      types.String `tfsdk:"routing_key_wo"`
	APIKeyWO          types.String `tfsdk:"api_key_wo"`
	SigningSecretWO   types.String `tfsdk:"signing_secret_wo"`
	ClientSecretWO    types.String `tfsdk:"client_secret_wo"`
	APISecretWO       types.String `tfsdk:"api_secret_wo"`
	IntegrationCodeWO types.String `tfsdk:"integration_code_wo"`
	PrivateKeyWO      types.String `tfsdk:"private_key_wo"`
	SecretsWOVersion  types.Int64  `tfsdk:"secrets_wo_version"`
}

// outboundFieldTypes: the types each config attribute belongs to. The API keeps keys of other
// types unencrypted and returns them, so a secret on the wrong type would leak.
// Mirrors validateIntegrationConfigShape and SECRET_FIELDS of the app (outbound-access.ts,
// outbound-secrets.ts).
var chatTypes = []string{"slack", "teams", "discord", "mattermost", "googlechat"}

var outboundFieldTypes = map[string][]string{
	"webhook_url_wo":                append(slices.Clone(chatTypes), "webhook"),
	"minimal_payload":               chatTypes,
	"bearer_token_wo":               {"webhook"},
	"headers_wo":                    {"webhook"},
	"signing_secret_wo":             {"webhook"},
	"action_links":                  {"webhook"},
	"workspace_id":                  {"slack_app"},
	"channel_id":                    {"slack_app"},
	"read_only":                     {"slack_app"},
	"thread_comment_sync":           {"slack_app"},
	"incident_channel_min_severity": {"slack_app"},
	"incident_channel_private":      {"slack_app"},
	"api_token_wo":                  {"jira", "zammad", "zendesk", "topdesk"},
	"email":                         {"jira", "zendesk"},
	"base_url":                      {"jira", "zammad", "zendesk", "halopsa", "topdesk", "autotask", "connectwise"},
	"project_key":                   {"jira"},
	"routing_key_wo":                {"pagerduty_v2"},
	"api_key_wo":                    {"opsgenie", "linear"},
	"linear_team_id":                {"linear"},
	"region":                        {"pagerduty_v2", "opsgenie"},
	"client_secret_wo":              {"halopsa"},
	"api_secret_wo":                 {"autotask"},
	"integration_code_wo":           {"autotask"},
	"private_key_wo":                {"connectwise"},
}

// ticketField is a non-secret string field of a ticket-system type (zammad to connectwise).
type ticketField struct {
	api     string   // config key in the API
	types   []string // the types that use it
	desc    string
	numeric bool // the API takes only a numeric id (up to 12 digits)
}

// ticketFields mirror configInput of im-outbound.ts and PSA_REQUIRED/PSA_ID_FIELDS of outbound-access.ts.
var ticketFields = map[string]ticketField{
	"zammad_group":           {"zammadGroup", []string{"zammad"}, "`zammad`: name of the Zammad group tickets are created in, required.", false},
	"zammad_customer":        {"zammadCustomer", []string{"zammad"}, "`zammad`: email address of the ticket customer (Zammad creates the customer if needed), required.", false},
	"halo_client_id":         {"haloClientId", []string{"halopsa"}, "`halopsa`: client id of the Halo API application (Client ID and Secret, scope `all`), required.", false},
	"halo_outcome":           {"haloOutcome", []string{"halopsa"}, "`halopsa`: name of the action outcome every note is created with, e.g. a private note outcome, required.", false},
	"halo_ticket_type_id":    {"haloTicketTypeId", []string{"halopsa"}, "`halopsa`: ticket type id (`tickettype_id`), optional.", true},
	"halo_customer_id":       {"haloCustomerId", []string{"halopsa"}, "`halopsa`: Halo client id the ticket belongs to (`client_id`), optional.", true},
	"topdesk_login":          {"topdeskLogin", []string{"topdesk"}, "`topdesk`: login name of the operator or API account that owns `api_token_wo`, required.", false},
	"topdesk_caller_email":   {"topdeskCallerEmail", []string{"topdesk"}, "`topdesk`: email of a registered caller, optional; unset = the unregistered caller name Uptimeify.", false},
	"autotask_username":      {"autotaskUsername", []string{"autotask"}, "`autotask`: user name of the API-only user, required.", false},
	"autotask_company_id":    {"autotaskCompanyId", []string{"autotask"}, "`autotask`: `companyID` of new tickets, required.", true},
	"autotask_ticket_status": {"autotaskTicketStatus", []string{"autotask"}, "`autotask`: status picklist id of new tickets, required.", true},
	"autotask_priority":      {"autotaskPriority", []string{"autotask"}, "`autotask`: priority picklist id of new tickets, required.", true},
	"autotask_note_type":     {"autotaskNoteType", []string{"autotask"}, "`autotask`: `noteType` picklist id of notes, required.", true},
	"autotask_note_publish":  {"autotaskNotePublish", []string{"autotask"}, "`autotask`: `publish` picklist id of notes, required.", true},
	"cw_company_id":          {"cwCompanyId", []string{"connectwise"}, "`connectwise`: company id of the login, required.", false},
	"cw_public_key":          {"cwPublicKey", []string{"connectwise"}, "`connectwise`: public key of the API member, required.", false},
	"cw_client_id":           {"cwClientId", []string{"connectwise"}, "`connectwise`: `clientId` of your integration (developer.connectwise.com), required.", false},
	"cw_board_id":            {"cwBoardId", []string{"connectwise"}, "`connectwise`: service board id of new tickets, required.", true},
	"cw_company_rec_id":      {"cwCompanyRecId", []string{"connectwise"}, "`connectwise`: company record id of new tickets, required.", true},
	"ack_status": {"ackStatus", []string{"halopsa", "topdesk", "autotask", "connectwise"}, "`halopsa`/`autotask`/`connectwise`: " +
		"numeric status id, `topdesk`: processing status name, set when the incident is acknowledged. Unset = the status stays.", false},
	"closed_status": {"closedStatus", []string{"halopsa", "topdesk", "autotask", "connectwise"}, "`halopsa`/`autotask`/`connectwise`: " +
		"numeric status id, `topdesk`: processing status name, set when the incident is resolved (`topdesk` also closes it). " +
		"Unset = the status stays.", false},
}

func init() {
	for name, f := range ticketFields {
		outboundFieldTypes[name] = f.types
		plainAPIKeys[name] = f.api
	}
}

// ticketRefs points at the model fields of ticketFields.
func (m *imOutboundModel) ticketRefs() map[string]*types.String {
	return map[string]*types.String{
		"zammad_group": &m.ZammadGroup, "zammad_customer": &m.ZammadCustomer, "halo_client_id": &m.HaloClientID,
		"halo_outcome": &m.HaloOutcome, "halo_ticket_type_id": &m.HaloTicketTypeID, "halo_customer_id": &m.HaloCustomerID,
		"topdesk_login": &m.TopdeskLogin, "topdesk_caller_email": &m.TopdeskCallerEmail, "autotask_username": &m.AutotaskUsername,
		"autotask_company_id": &m.AutotaskCompanyID, "autotask_ticket_status": &m.AutotaskTicketStatus,
		"autotask_priority": &m.AutotaskPriority, "autotask_note_type": &m.AutotaskNoteType,
		"autotask_note_publish": &m.AutotaskNotePublish, "cw_company_id": &m.CwCompanyID, "cw_public_key": &m.CwPublicKey,
		"cw_client_id": &m.CwClientID, "cw_board_id": &m.CwBoardID, "cw_company_rec_id": &m.CwCompanyRecID,
		"ack_status": &m.AckStatus, "closed_status": &m.ClosedStatus,
	}
}

// ticketAPI returns the API values of ticketFields, keyed by attribute name.
func ticketAPI(c *client.ImOutboundConfig) map[string]*string {
	return map[string]*string{
		"zammad_group": c.ZammadGroup, "zammad_customer": c.ZammadCustomer, "halo_client_id": c.HaloClientID,
		"halo_outcome": c.HaloOutcome, "halo_ticket_type_id": c.HaloTicketTypeID, "halo_customer_id": c.HaloCustomerID,
		"topdesk_login": c.TopdeskLogin, "topdesk_caller_email": c.TopdeskCallerEmail, "autotask_username": c.AutotaskUsername,
		"autotask_company_id": c.AutotaskCompanyID, "autotask_ticket_status": c.AutotaskTicketStatus,
		"autotask_priority": c.AutotaskPriority, "autotask_note_type": c.AutotaskNoteType,
		"autotask_note_publish": c.AutotaskNotePublish, "cw_company_id": c.CwCompanyID, "cw_public_key": c.CwPublicKey,
		"cw_client_id": c.CwClientID, "cw_board_id": c.CwBoardID, "cw_company_rec_id": c.CwCompanyRecID,
		"ack_status": c.AckStatus, "closed_status": c.ClosedStatus,
	}
}

func (m *imOutboundResourceModel) configFields() map[string]attr.Value {
	f := m.plainFields()
	for k, v := range map[string]attr.Value{
		"webhook_url_wo": m.WebhookURLWO, "bearer_token_wo": m.BearerTokenWO, "headers_wo": m.HeadersWO,
		"signing_secret_wo": m.SigningSecretWO, "api_token_wo": m.APITokenWO, "routing_key_wo": m.RoutingKeyWO,
		"api_key_wo": m.APIKeyWO, "client_secret_wo": m.ClientSecretWO, "api_secret_wo": m.APISecretWO,
		"integration_code_wo": m.IntegrationCodeWO, "private_key_wo": m.PrivateKeyWO,
	} {
		f[k] = v
	}
	return f
}

// plainFields are the non-secret config attributes, keyed by attribute name.
func (m *imOutboundModel) plainFields() map[string]attr.Value {
	f := map[string]attr.Value{
		"email": m.Email, "base_url": m.BaseURL, "project_key": m.ProjectKey, "linear_team_id": m.LinearTeamID, "region": m.Region,
		"minimal_payload": m.MinimalPayload, "action_links": m.ActionLinks, "workspace_id": m.WorkspaceID,
		"channel_id": m.ChannelID, "read_only": m.ReadOnly, "thread_comment_sync": m.ThreadCommentSync,
		"incident_channel_min_severity": m.IncidentChannelMinSeverity, "incident_channel_private": m.IncidentChannelPrivate,
	}
	for name, ref := range m.ticketRefs() {
		f[name] = *ref
	}
	return f
}

// plainAPIKeys maps plainFields names to the API config keys.
var plainAPIKeys = map[string]string{
	"email": "email", "base_url": "baseUrl", "project_key": "projectKey", "linear_team_id": "linearTeamId", "region": "region",
	"minimal_payload": "minimalPayload", "action_links": "actionLinks", "workspace_id": "workspaceId",
	"channel_id": "channelId", "read_only": "readOnly", "thread_comment_sync": "threadCommentSync",
	"incident_channel_min_severity": "incidentChannelMinSeverity", "incident_channel_private": "incidentChannelPrivate",
}

// isTrue: the API leaves a boolean switch out until it is set; absent = false.
func isTrue(b *bool) types.Bool { return types.BoolValue(b != nil && *b) }

func (m *imOutboundModel) fromAPI(o *client.ImOutbound) {
	m.ID = types.StringValue(strconv.FormatInt(o.ID, 10))
	m.OrganizationID = types.Int64Value(o.OrganizationID)
	m.TeamID = types.Int64PointerValue(o.TeamID)
	m.Type = types.StringValue(o.Type)
	m.Name = types.StringValue(o.Name)
	m.IsActive = types.BoolValue(o.IsActive)
	m.FilterTeamIDs = listOf(types.Int64Type, o.Filters.Teams, types.Int64Value)
	m.FilterSeverity = listOf(types.StringType, o.Filters.Severities, types.StringValue)
	m.EventKinds = listOf(types.StringType, o.Filters.EventKinds, types.StringValue)
	m.Email = types.StringPointerValue(o.Config.Email)
	m.BaseURL = types.StringPointerValue(o.Config.BaseURL)
	m.ProjectKey = types.StringPointerValue(o.Config.ProjectKey)
	m.HasWebhookURL = types.BoolValue(o.Config.HasWebhookURL)
	m.HasBearerToken = types.BoolValue(o.Config.HasBearerToken)
	m.HasHeaders = types.BoolValue(o.Config.HasHeaders)
	m.HasAPIToken = types.BoolValue(o.Config.HasAPIToken)
	m.HasRoutingKey = types.BoolValue(o.Config.HasRoutingKey)
	m.HasAPIKey = types.BoolValue(o.Config.HasAPIKey)
	m.HasSigningSecret = types.BoolValue(o.Config.HasSigningSecret)
	m.HasInboundToken = types.BoolValue(o.Config.HasInboundToken)
	m.ActionLinks = isTrue(o.Config.ActionLinks)
	m.MinimalPayload = isTrue(o.Config.MinimalPayload)
	m.WorkspaceID = types.Int64PointerValue(o.Config.WorkspaceID)
	m.ChannelID = types.StringPointerValue(o.Config.ChannelID)
	m.ReadOnly = isTrue(o.Config.ReadOnly)
	m.ThreadCommentSync = isTrue(o.Config.ThreadCommentSync)
	m.IncidentChannelMinSeverity = types.StringPointerValue(o.Config.IncidentChannelMinSeverity)
	m.IncidentChannelPrivate = isTrue(o.Config.IncidentChannelPrivate)
	m.LinearTeamID = types.StringPointerValue(o.Config.LinearTeamID)
	m.Region = types.StringPointerValue(o.Config.Region)
	m.HasClientSecret = types.BoolValue(o.Config.HasClientSecret)
	m.HasAPISecret = types.BoolValue(o.Config.HasAPISecret)
	m.HasIntegrationCode = types.BoolValue(o.Config.HasIntegrationCode)
	m.HasPrivateKey = types.BoolValue(o.Config.HasPrivateKey)
	api := ticketAPI(&o.Config)
	for name, ref := range m.ticketRefs() {
		*ref = types.StringPointerValue(api[name])
	}
	m.CreatedAt = types.StringValue(o.CreatedAt)
	m.UpdatedAt = types.StringValue(o.UpdatedAt)
}

// listOf builds a list value; nil = null, empty = [] (the API keeps the difference).
func listOf[T any, V attr.Value](elem attr.Type, in []T, val func(T) V) types.List {
	if in == nil {
		return types.ListNull(elem)
	}
	elems := make([]attr.Value, 0, len(in))
	for _, v := range in {
		elems = append(elems, val(v))
	}
	return types.ListValueMust(elem, elems)
}

func NewImOutboundResource() resource.Resource { return &imOutboundResource{} }

func (r *imOutboundResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_im_outbound_integration"
}

func (r *imOutboundResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	secret := func(d string) schema.StringAttribute {
		return schema.StringAttribute{Optional: true, WriteOnly: true, Sensitive: true,
			Description: d + " Write-only: sent on create and whenever `secrets_wo_version` changes."}
	}
	has := func(d string) schema.BoolAttribute { return schema.BoolAttribute{Computed: true, Description: d} }
	flag := func(d string) schema.BoolAttribute {
		return schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false),
			Description: d + " Default `false`."}
	}
	resp.Schema = schema.Schema{
		Description: "An Incident Management outbound integration: forwards incident events to Slack (incoming webhook " +
			"or the Uptimeify Slack app), Microsoft Teams, Discord, Mattermost, Google Chat, Jira, Linear, Zammad, " +
			"Zendesk, HaloPSA, TOPdesk, Autotask, ConnectWise, PagerDuty (Events v2), Opsgenie or a generic webhook. The " +
			"ticket systems open one ticket per incident and add a note per later event. Incident Management must be active for the organization. URLs, " +
			"tokens, keys and header values are secrets the API never returns, so they are write-only here; `has_*` " +
			"tells whether one is stored. A stored secret cannot be cleared by removing it from the configuration (the " +
			"API keeps it); replace the integration instead. `slack_app` posts through a Slack workspace that an org " +
			"admin connected in the Uptimeify UI (OAuth); Terraform cannot connect one, it only references it by " +
			"`workspace_id` (look it up with the `uptimeify_im_chat_workspace` data source). Import with the numeric id.",
		Attributes: map[string]schema.Attribute{
			"id":              schema.StringAttribute{Computed: true, PlanModifiers: keep, Description: "Numeric integration id."},
			"organization_id": schema.Int64Attribute{Computed: true, PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()}},
			"team_id": schema.Int64Attribute{Optional: true, Description: "Owning team; unset = organization-wide (needs an org admin).",
				Validators: []validator.Int64{int64validator.AtLeast(1)}},
			"type": schema.StringAttribute{Required: true,
				Description: "`slack`, `slack_app`, `teams`, `discord`, `mattermost`, `googlechat`, `jira`, `linear`, " +
					"`zammad`, `zendesk`, `halopsa`, `topdesk`, `autotask`, `connectwise`, `pagerduty_v2`, `opsgenie` or `webhook`. Changing it replaces the integration.",
				Validators:    []validator.String{stringvalidator.OneOf(client.ImOutboundTypes...)},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}},
			"name": schema.StringAttribute{Required: true, Description: "1 to 200 characters, no surrounding whitespace.",
				Validators: []validator.String{stringvalidator.LengthBetween(1, 200)}},
			"is_active": schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(true),
				Description: "Default `true`."},
			"filter_team_ids": schema.ListAttribute{ElementType: types.Int64Type, Optional: true,
				Description: "Only incidents of these teams (of the organization). Unset = all.",
				Validators:  []validator.List{listvalidator.ValueInt64sAre(int64validator.AtLeast(1))}},
			"filter_severities": schema.ListAttribute{ElementType: types.StringType, Optional: true,
				Description: "Only these severities, `sev1` to `sev4`. Unset = all.",
				Validators:  []validator.List{listvalidator.ValueStringsAre(sevValidator...)}},
			"event_kinds": schema.ListAttribute{ElementType: types.StringType, Optional: true, Computed: true,
				Description: "Events to forward: `incident_created`, `acknowledged`, `severity_changed`, `status_changed`, " +
					"`comment`, `resolved`. Unset = all, except `jira`, where the server stores `[\"incident_created\"]`. " +
					"Removing it from the configuration keeps the stored list.",
				Validators: []validator.List{listvalidator.ValueStringsAre(stringvalidator.OneOf(client.ImOutboundEventKinds...))}},
			"webhook_url_wo":  secret("`slack`/`teams`/`discord`/`mattermost`/`googlechat`/`webhook`: target URL (public http(s)), required."),
			"bearer_token_wo": secret("`webhook`: sent as `Authorization: Bearer`."),
			"headers_wo": schema.MapAttribute{ElementType: types.StringType, Optional: true, WriteOnly: true, Sensitive: true,
				Description: "`webhook`: extra request headers. Write-only: sent on create and whenever `secrets_wo_version` " +
					"changes, then replacing the stored set (unset = remove all)."},
			"api_token_wo": secret("`jira`, `zendesk`: API token; `zammad`: token with the permission `ticket.agent`; " +
				"`topdesk`: application password of `topdesk_login`. Required."),
			"client_secret_wo":    secret("`halopsa`: client secret of the Halo API application, required."),
			"api_secret_wo":       secret("`autotask`: secret of the API user, required."),
			"integration_code_wo": secret("`autotask`: API tracking identifier (integration code), required."),
			"private_key_wo":      secret("`connectwise`: private key of the API member, required."),
			"routing_key_wo":      secret("`pagerduty_v2`: integration routing key, required."),
			"api_key_wo":          secret("`opsgenie`/`linear`: API key, required."),
			"signing_secret_wo": schema.StringAttribute{Optional: true, WriteOnly: true, Sensitive: true,
				Validators: []validator.String{stringvalidator.LengthAtLeast(16)},
				Description: "`webhook`: HMAC key, at least 16 characters. Every delivery then carries `X-Webhook-Signature`, " +
					"the hex HMAC-SHA256 of the raw body. Write-only: sent on create and whenever `secrets_wo_version` changes."},
			"action_links": flag("`webhook`: the payload of an open incident carries signed `actions.resolveUrl` (and " +
				"`actions.acknowledgeUrl` until acknowledged), valid 24 hours, usable without an Uptimeify account by anyone " +
				"who can read the payload."),
			"minimal_payload": flag("`slack`/`teams`/`discord`/`mattermost`/`googlechat`: the message carries only severity, " +
				"title, event kind and link (no team, status, comment text, values or actor)."),
			"workspace_id": schema.Int64Attribute{Optional: true, Validators: []validator.Int64{int64validator.AtLeast(1)},
				Description: "`slack_app`: id of a Slack workspace connected to the organization (connected in the UI), required. " +
					"Look it up with the `uptimeify_im_chat_workspace` data source."},
			"channel_id": schema.StringAttribute{Optional: true,
				Validators:  []validator.String{stringvalidator.RegexMatches(regexp.MustCompile(`^[CG][A-Z0-9]{2,20}$`), "must be a Slack channel id (C... or G...)")},
				Description: "`slack_app`: Slack channel id (starts with `C` or `G`), not the channel name, required."},
			"read_only": flag("`slack_app`: card without action buttons, for stakeholder channels."),
			"thread_comment_sync": flag("`slack_app`: replies of linked users in the thread of an incident card are stored " +
				"as timeline comments (needs the Events subscription of the Slack app)."),
			"incident_channel_min_severity": schema.StringAttribute{Optional: true, Validators: sevValidator,
				Description: "`slack_app`: incidents of this severity or worse (`sev1` to `sev4`) also get their own Slack " +
					"channel, archived on resolve. Unset = off."},
			"incident_channel_private": flag("`slack_app`: create that incident channel as a private channel (needs the " +
				"bot scope `groups:write`). Only takes effect with `incident_channel_min_severity`."),
			"linear_team_id": schema.StringAttribute{Optional: true,
				Validators:  []validator.String{stringvalidator.RegexMatches(regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`), "must be a Linear team id (UUID)")},
				Description: "`linear`: id (UUID) of the Linear team issues are created in, not the team key, required."},
			"region": schema.StringAttribute{Optional: true, Computed: true, PlanModifiers: keep,
				Validators: []validator.String{stringvalidator.OneOf("us", "eu")},
				Description: "`pagerduty_v2` (default `us`), `opsgenie` (default `eu`): region of the account the key belongs " +
					"to, `us` or `eu`. A PagerDuty routing key works only in its own region: change `routing_key_wo` in the same " +
					"apply, it is sent along. Alerts already open in the previous region stay open there. Removing the " +
					"attribute keeps the stored region."},
			"has_signing_secret": has("Whether a webhook signing secret is stored."),
			"has_inbound_token": has("`jira`/`zammad`/`zendesk`/`topdesk`: whether the back channel from the ticket system " +
				"is switched on (managed outside Terraform)."),
			"has_client_secret":    has("Whether a HaloPSA client secret is stored."),
			"has_api_secret":       has("Whether an Autotask API secret is stored."),
			"has_integration_code": has("Whether an Autotask integration code is stored."),
			"has_private_key":      has("Whether a ConnectWise private key is stored."),
			"secrets_wo_version":   schema.Int64Attribute{Optional: true, Description: "Change to resend every `*_wo` value."},
			"email": schema.StringAttribute{Optional: true,
				Description: "`jira`: account email; `zendesk`: email of the agent the API token belongs to. Required."},
			"base_url": schema.StringAttribute{Optional: true, Description: "https only, required. `jira`, `zammad`: site URL; " +
				"`zendesk`: `https://{subdomain}.zendesk.com`; `halopsa`: the Halo URL (also serves `/auth/token`); `topdesk`: " +
				"`https://{name}.topdesk.net`; `autotask`: zone URL from zoneInformation, e.g. " +
				"`https://webservices3.autotask.net/atservicesrest`; `connectwise`: full API base with codebase, e.g. " +
				"`https://api-eu.myconnectwise.net/v4_6_release/apis/3.0`. Stored secrets are not reused for another URL: change " +
				"`secrets_wo_version` in the same apply, else 400 `invalidRequestBody`."},
			"project_key":      schema.StringAttribute{Optional: true, Description: "`jira`: project key, required."},
			"has_webhook_url":  has("Whether a webhook URL is stored."),
			"has_bearer_token": has("Whether a bearer token is stored."),
			"has_headers":      has("Whether custom headers are stored."),
			"has_api_token":    has("Whether an API token (Jira, Zammad, Zendesk, TOPdesk) is stored."),
			"has_routing_key":  has("Whether a PagerDuty routing key is stored."),
			"has_api_key":      has("Whether an Opsgenie or Linear API key is stored."),
			"created_at":       schema.StringAttribute{Computed: true, PlanModifiers: keep},
			"updated_at":       schema.StringAttribute{Computed: true},
		},
	}
	numericID := stringvalidator.RegexMatches(regexp.MustCompile(`^\d{1,12}$`), "must be a numeric id")
	for name, f := range ticketFields {
		a := schema.StringAttribute{Optional: true, Description: f.desc}
		if f.numeric {
			a.Validators = []validator.String{numericID}
		}
		resp.Schema.Attributes[name] = a
	}
}

func (r *imOutboundResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var cfg imOutboundResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() || cfg.Type.IsUnknown() || cfg.Type.IsNull() {
		return
	}
	typ := cfg.Type.ValueString()
	for name, v := range cfg.configFields() {
		if !v.IsNull() && !slices.Contains(outboundFieldTypes[name], typ) {
			resp.Diagnostics.AddAttributeError(path.Root(name), name+" not allowed",
				fmt.Sprintf("%s is not used by type %q; the API would store it unencrypted. Allowed for: %v.", name, typ, outboundFieldTypes[name]))
		}
	}
}

func (r *imOutboundResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if c, ok := req.ProviderData.(*client.Client); ok {
		r.client = c
	}
}

// outboundSecrets returns the configured write-only values as API config keys.
func outboundSecrets(ctx context.Context, cfg *imOutboundResourceModel) map[string]any {
	out := map[string]any{}
	for key, v := range map[string]types.String{"webhookUrl": cfg.WebhookURLWO, "bearerToken": cfg.BearerTokenWO,
		"apiToken": cfg.APITokenWO, "routingKey": cfg.RoutingKeyWO, "apiKey": cfg.APIKeyWO, "signingSecret": cfg.SigningSecretWO,
		"clientSecret": cfg.ClientSecretWO, "apiSecret": cfg.APISecretWO, "integrationCode": cfg.IntegrationCodeWO,
		"privateKey": cfg.PrivateKeyWO} {
		if !v.IsNull() {
			out[key] = v.ValueString()
		}
	}
	if cfg.Type.ValueString() == "webhook" {
		out["headers"] = channelHeaders(ctx, cfg.HeadersWO)
	}
	return out
}

// outboundFilters is the full filters object (PATCH replaces it). eventKinds unknown = keep fallback.
func outboundFilters(ctx context.Context, m *imOutboundModel, fallback types.List) map[string]any {
	f := map[string]any{}
	if !m.FilterTeamIDs.IsNull() && !m.FilterTeamIDs.IsUnknown() {
		var ids []int64
		m.FilterTeamIDs.ElementsAs(ctx, &ids, false)
		f["teams"] = ids
	}
	if !m.FilterSeverity.IsNull() && !m.FilterSeverity.IsUnknown() {
		var sev []string
		m.FilterSeverity.ElementsAs(ctx, &sev, false)
		f["severities"] = sev
	}
	kinds := m.EventKinds
	if kinds.IsUnknown() {
		kinds = fallback
	}
	if !kinds.IsNull() && !kinds.IsUnknown() {
		var k []string
		kinds.ElementsAs(ctx, &k, false)
		f["eventKinds"] = k
	}
	return f
}

// plainOutboundConfig returns the changed non-secret config keys of the plan's type; a removed
// value is sent as null (the switches fall back to false through their default, never null).
func plainOutboundConfig(plan, prev *imOutboundModel) map[string]any {
	out := map[string]any{}
	prevFields := prev.plainFields()
	for name, v := range plan.plainFields() {
		if v.IsUnknown() || v.Equal(prevFields[name]) || !slices.Contains(outboundFieldTypes[name], plan.Type.ValueString()) {
			continue
		}
		switch t := v.(type) {
		case types.String:
			out[plainAPIKeys[name]] = t.ValueStringPointer()
		case types.Bool:
			out[plainAPIKeys[name]] = t.ValueBoolPointer()
		case types.Int64:
			out[plainAPIKeys[name]] = t.ValueInt64Pointer()
		}
	}
	return out
}

func (r *imOutboundResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, cfg imOutboundResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	config := plainOutboundConfig(&plan.imOutboundModel, &imOutboundModel{})
	for k, v := range outboundSecrets(ctx, &cfg) {
		config[k] = v
	}
	body := map[string]any{"name": plan.Name.ValueString(), "type": plan.Type.ValueString(), "config": config,
		"filters": outboundFilters(ctx, &plan.imOutboundModel, types.ListNull(types.StringType)), "isActive": plan.IsActive.ValueBool()}
	if !plan.TeamID.IsNull() {
		body["teamId"] = plan.TeamID.ValueInt64()
	}
	o, err := r.client.CreateImOutbound(ctx, body)
	if err != nil {
		resp.Diagnostics.AddError("Creating outbound integration failed", err.Error())
		return
	}
	plan.fromAPI(o)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *imOutboundResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state imOutboundResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	o, err := r.client.GetImOutbound(ctx, state.ID.ValueString())
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Reading outbound integration failed", err.Error())
		return
	}
	state.fromAPI(o)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// outboundPatch builds the PATCH body: changed fields only; secrets when the version changes.
func outboundPatch(ctx context.Context, plan, state, cfg *imOutboundResourceModel) map[string]any {
	patch := map[string]any{}
	if !plan.Name.Equal(state.Name) {
		patch["name"] = plan.Name.ValueString()
	}
	if !plan.TeamID.Equal(state.TeamID) {
		patch["teamId"] = plan.TeamID.ValueInt64Pointer()
	}
	if !plan.IsActive.Equal(state.IsActive) {
		patch["isActive"] = plan.IsActive.ValueBool()
	}
	if !plan.FilterTeamIDs.Equal(state.FilterTeamIDs) || !plan.FilterSeverity.Equal(state.FilterSeverity) ||
		(!plan.EventKinds.IsUnknown() && !plan.EventKinds.Equal(state.EventKinds)) {
		patch["filters"] = outboundFilters(ctx, &plan.imOutboundModel, state.EventKinds)
	}
	config := plainOutboundConfig(&plan.imOutboundModel, &state.imOutboundModel)
	if !plan.SecretsWOVersion.Equal(state.SecretsWOVersion) {
		for k, v := range outboundSecrets(ctx, cfg) {
			config[k] = v
		}
	}
	// The API does not reuse the stored routing key for another region.
	if _, ok := config["region"]; ok && plan.Type.ValueString() == "pagerduty_v2" && !cfg.RoutingKeyWO.IsNull() {
		config["routingKey"] = cfg.RoutingKeyWO.ValueString()
	}
	if len(config) > 0 {
		patch["config"] = config
	}
	return patch
}

func (r *imOutboundResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state, cfg imOutboundResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := state.ID.ValueString()
	var o *client.ImOutbound
	var err error
	if patch := outboundPatch(ctx, &plan, &state, &cfg); len(patch) > 0 {
		o, err = r.client.UpdateImOutbound(ctx, id, patch)
	} else {
		o, err = r.client.GetImOutbound(ctx, id)
	}
	if err != nil {
		resp.Diagnostics.AddError("Updating outbound integration failed", err.Error())
		return
	}
	plan.fromAPI(o)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *imOutboundResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state imOutboundResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteImOutbound(ctx, state.ID.ValueString()); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Deleting outbound integration failed", err.Error())
	}
}

func (r *imOutboundResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// data source

type imOutboundDataSource struct{ client *client.Client }

func NewImOutboundDataSource() datasource.DataSource { return &imOutboundDataSource{} }

func (d *imOutboundDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_im_outbound_integration"
}

func (d *imOutboundDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	var rs resource.SchemaResponse
	(&imOutboundResource{}).Schema(ctx, resource.SchemaRequest{}, &rs)
	attrs := dataSourceAttributes(rs.Schema, "secrets_wo_version")
	attrs["id"] = dschema.StringAttribute{Optional: true, Computed: true, Description: "Numeric integration id."}
	attrs["name"] = dschema.StringAttribute{Optional: true, Computed: true}
	resp.Schema = dschema.Schema{
		Description: "Look up one Incident Management outbound integration by `id` or by `name` (exactly one). " +
			"Fails when no or several integrations match the name. Secrets are never returned.",
		Attributes: attrs,
	}
}

func (d *imOutboundDataSource) ConfigValidators(context.Context) []datasource.ConfigValidator {
	return []datasource.ConfigValidator{datasourcevalidator.ExactlyOneOf(path.MatchRoot("id"), path.MatchRoot("name"))}
}

func (d *imOutboundDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if c, ok := req.ProviderData.(*client.Client); ok {
		d.client = c
	}
}

func (d *imOutboundDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg imOutboundModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var found *client.ImOutbound
	if !cfg.ID.IsNull() {
		o, err := d.client.GetImOutbound(ctx, cfg.ID.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Reading outbound integration failed", err.Error())
			return
		}
		found = o
	} else {
		all, err := d.client.ListImOutbound(ctx)
		if err != nil {
			resp.Diagnostics.AddError("Listing outbound integrations failed", err.Error())
			return
		}
		all = slices.DeleteFunc(all, func(o client.ImOutbound) bool { return o.Name != cfg.Name.ValueString() })
		if len(all) != 1 {
			resp.Diagnostics.AddError("Outbound integration lookup by name failed",
				fmt.Sprintf("%d outbound integrations are named %q, expected exactly 1. Use id instead.", len(all), cfg.Name.ValueString()))
			return
		}
		found = &all[0]
	}
	cfg.fromAPI(found)
	resp.Diagnostics.Append(resp.State.Set(ctx, &cfg)...)
}
