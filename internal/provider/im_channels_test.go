package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	tfresource "github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/uptimeify/terraform-provider-uptimeify/internal/client"
)

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Unit: the channel PATCH carries only changed fields; secrets only on a version bump (headers then
// replace the stored set, unset = {}), the URL also on a type change; a removed email is null.
func TestImChannelPatch(t *testing.T) {
	ctx := context.Background()
	base := func() imChannelResourceModel {
		var m imChannelResourceModel
		m.Name, m.Type = types.StringValue("n"), types.StringValue("slack")
		m.TeamID, m.Email = types.Int64Null(), types.StringNull()
		m.IsActive, m.SecretsWOVersion = types.BoolValue(true), types.Int64Value(1)
		m.WebhookURLWO, m.HeadersWO = types.StringNull(), types.MapNull(types.StringType)
		return m
	}
	state, plan, cfg := base(), base(), base()
	cfg.WebhookURLWO = types.StringValue("https://hooks.example.com/x")
	if got := mustJSON(t, channelPatch(ctx, &plan, &state, &cfg)); got != `{}` {
		t.Errorf("no change: %s", got)
	}
	plan.SecretsWOVersion = types.Int64Value(2)
	if got := mustJSON(t, channelPatch(ctx, &plan, &state, &cfg)); got != `{"config":{"headers":{},"webhookUrl":"https://hooks.example.com/x"}}` {
		t.Errorf("version bump: %s", got)
	}
	plan = base()
	plan.Type, plan.Email, plan.TeamID = types.StringValue("email"), types.StringValue("a@example.com"), types.Int64Value(3)
	state.Email = types.StringValue("old@example.com")
	if got := mustJSON(t, channelPatch(ctx, &plan, &state, &cfg)); got != `{"config":{"email":"a@example.com","webhookUrl":"https://hooks.example.com/x"},"teamId":3,"type":"email"}` {
		t.Errorf("type change: %s", got)
	}
	plan, cfg = base(), base()
	if got := mustJSON(t, channelPatch(ctx, &plan, &state, &cfg)); got != `{"config":{"email":null}}` {
		t.Errorf("email removed: %s", got)
	}
}

// Unit: the outbound PATCH replaces the whole filters object and keeps the stored event kinds when
// the plan leaves them unknown; secrets go out only on a version bump.
func TestImOutboundPatch(t *testing.T) {
	ctx := context.Background()
	base := func() imOutboundResourceModel {
		var m imOutboundResourceModel
		m.Name, m.Type = types.StringValue("n"), types.StringValue("webhook")
		m.TeamID, m.IsActive = types.Int64Null(), types.BoolValue(true)
		m.FilterTeamIDs, m.FilterSeverity = types.ListNull(types.Int64Type), types.ListNull(types.StringType)
		m.EventKinds = types.ListValueMust(types.StringType, []attr.Value{types.StringValue("resolved")})
		m.Email, m.BaseURL, m.ProjectKey = types.StringNull(), types.StringNull(), types.StringNull()
		m.SecretsWOVersion = types.Int64Value(1)
		m.WebhookURLWO, m.BearerTokenWO, m.APITokenWO = types.StringNull(), types.StringNull(), types.StringNull()
		m.RoutingKeyWO, m.APIKeyWO, m.HeadersWO = types.StringNull(), types.StringNull(), types.MapNull(types.StringType)
		return m
	}
	state, plan, cfg := base(), base(), base()
	cfg.BearerTokenWO = types.StringValue("tok")
	plan.EventKinds = types.ListUnknown(types.StringType)
	if got := mustJSON(t, outboundPatch(ctx, &plan, &state, &cfg)); got != `{}` {
		t.Errorf("unknown event kinds alone: %s", got)
	}
	plan.FilterSeverity = types.ListValueMust(types.StringType, []attr.Value{types.StringValue("sev1")})
	if got := mustJSON(t, outboundPatch(ctx, &plan, &state, &cfg)); got != `{"filters":{"eventKinds":["resolved"],"severities":["sev1"]}}` {
		t.Errorf("filters: %s", got)
	}
	plan = base()
	plan.SecretsWOVersion = types.Int64Value(2)
	if got := mustJSON(t, outboundPatch(ctx, &plan, &state, &cfg)); got != `{"config":{"bearerToken":"tok","headers":{}}}` {
		t.Errorf("version bump: %s", got)
	}
}

// outboundTestModel: every attribute known, switches at their default false.
func outboundTestModel(typ string) imOutboundResourceModel {
	var m imOutboundResourceModel
	m.Name, m.Type = types.StringValue("n"), types.StringValue(typ)
	m.TeamID, m.IsActive = types.Int64Null(), types.BoolValue(true)
	m.FilterTeamIDs, m.FilterSeverity, m.EventKinds = types.ListNull(types.Int64Type), types.ListNull(types.StringType), types.ListNull(types.StringType)
	m.Email, m.BaseURL, m.ProjectKey, m.LinearTeamID = types.StringNull(), types.StringNull(), types.StringNull(), types.StringNull()
	m.WorkspaceID, m.ChannelID, m.IncidentChannelMinSeverity = types.Int64Null(), types.StringNull(), types.StringNull()
	f := types.BoolValue(false)
	m.ActionLinks, m.MinimalPayload, m.ReadOnly, m.ThreadCommentSync, m.IncidentChannelPrivate = f, f, f, f, f
	m.SecretsWOVersion = types.Int64Value(1)
	m.WebhookURLWO, m.BearerTokenWO, m.APITokenWO, m.SigningSecretWO = types.StringNull(), types.StringNull(), types.StringNull(), types.StringNull()
	m.RoutingKeyWO, m.APIKeyWO, m.HeadersWO = types.StringNull(), types.StringNull(), types.MapNull(types.StringType)
	return m
}

// Unit: the non-secret config of the newer types. Create sends only the keys of the plan's type;
// a removed incident channel severity goes out as null (= off), a switch back to false as false.
func TestImOutboundNewTypesConfig(t *testing.T) {
	ctx := context.Background()
	app := outboundTestModel("slack_app")
	app.WorkspaceID, app.ChannelID = types.Int64Value(5), types.StringValue("C0TFACC")
	app.ReadOnly, app.IncidentChannelMinSeverity = types.BoolValue(true), types.StringValue("sev2")
	app.MinimalPayload = types.BoolValue(true) // not a slack_app key; ValidateConfig rejects it, never sent
	if got := mustJSON(t, plainOutboundConfig(&app.imOutboundModel, &imOutboundModel{})); got != `{"channelId":"C0TFACC","incidentChannelMinSeverity":"sev2","incidentChannelPrivate":false,"readOnly":true,"threadCommentSync":false,"workspaceId":5}` {
		t.Errorf("slack_app create: %s", got)
	}
	plan := app
	plan.ReadOnly, plan.IncidentChannelMinSeverity, plan.ThreadCommentSync = types.BoolValue(false), types.StringNull(), types.BoolValue(true)
	if got := mustJSON(t, outboundPatch(ctx, &plan, &app, &plan)); got != `{"config":{"incidentChannelMinSeverity":null,"readOnly":false,"threadCommentSync":true}}` {
		t.Errorf("slack_app patch: %s", got)
	}

	lin := outboundTestModel("linear")
	lin.LinearTeamID, lin.APIKeyWO = types.StringValue("9cfb482a-81e3-4154-b5b9-2c805e70a02d"), types.StringValue("lin_api_x")
	if got := mustJSON(t, plainOutboundConfig(&lin.imOutboundModel, &imOutboundModel{})); got != `{"linearTeamId":"9cfb482a-81e3-4154-b5b9-2c805e70a02d"}` {
		t.Errorf("linear create: %s", got)
	}
	if got := mustJSON(t, outboundSecrets(ctx, &lin)); got != `{"apiKey":"lin_api_x"}` {
		t.Errorf("linear secrets: %s", got)
	}

	hook := outboundTestModel("webhook")
	sig := fmt.Sprint(1234567890, 123456) // built at runtime: gitleaks flags secret-shaped literals
	hook.SigningSecretWO, hook.ActionLinks = types.StringValue(sig), types.BoolValue(true)
	if got := mustJSON(t, plainOutboundConfig(&hook.imOutboundModel, &imOutboundModel{})); got != `{"actionLinks":true}` {
		t.Errorf("webhook create: %s", got)
	}
	if got := mustJSON(t, outboundSecrets(ctx, &hook)); got != `{"headers":{},"signingSecret":"`+sig+`"}` {
		t.Errorf("webhook secrets: %s", got)
	}
}

// Unit: region goes out for PagerDuty and Opsgenie only; removed from the configuration it is unknown
// in the plan and never sent (the API rejects null).
func TestImOutboundRegion(t *testing.T) {
	ctx := context.Background()
	for _, typ := range []string{"pagerduty_v2", "opsgenie"} {
		state := outboundTestModel(typ)
		plan := state
		plan.Region = types.StringValue("eu")
		if got := mustJSON(t, outboundPatch(ctx, &plan, &state, &plan)); got != `{"config":{"region":"eu"}}` {
			t.Errorf("%s region set: %s", typ, got)
		}
		state, plan.Region = plan, types.StringUnknown()
		if got := mustJSON(t, outboundPatch(ctx, &plan, &state, &plan)); got != `{}` {
			t.Errorf("%s region removed: %s", typ, got)
		}
	}
	jira := outboundTestModel("jira")
	jira.Region = types.StringValue("eu")
	if got := mustJSON(t, plainOutboundConfig(&jira.imOutboundModel, &imOutboundModel{})); got != `{}` {
		t.Errorf("jira create: %s", got)
	}

	var sch resource.SchemaResponse
	NewImOutboundResource().Schema(ctx, resource.SchemaRequest{}, &sch)
	if a := sch.Schema.Attributes["region"]; !a.IsOptional() || !a.IsComputed() {
		t.Error("region must be optional and computed, otherwise removing it sends null")
	}
	eu := "eu"
	var m imOutboundModel
	m.fromAPI(&client.ImOutbound{ID: 1, Type: "pagerduty_v2", Config: client.ImOutboundConfig{Region: &eu}})
	if m.Region.ValueString() != "eu" {
		t.Errorf("fromAPI: %v", m.Region)
	}
}

// Unit: the ticket-system types send their own keys only, secrets under the API names, a removed
// optional id as null; ValidateConfig-relevant ownership comes from ticketFields.
func TestImOutboundTicketTypes(t *testing.T) {
	ctx := context.Background()
	at := outboundTestModel("autotask")
	at.BaseURL, at.AutotaskUsername = types.StringValue("https://webservices3.autotask.net/atservicesrest"), types.StringValue("api@example.com")
	at.AutotaskCompanyID, at.AutotaskTicketStatus, at.AutotaskPriority = types.StringValue("1"), types.StringValue("2"), types.StringValue("3")
	at.AutotaskNoteType, at.AutotaskNotePublish, at.AckStatus = types.StringValue("4"), types.StringValue("5"), types.StringValue("6")
	at.ZammadGroup = types.StringValue("Users") // not an autotask key, never sent
	at.APISecretWO, at.IntegrationCodeWO = types.StringValue("sec"), types.StringValue("code")
	if got := mustJSON(t, plainOutboundConfig(&at.imOutboundModel, &imOutboundModel{})); got != `{"ackStatus":"6","autotaskCompanyId":"1","autotaskNotePublish":"5","autotaskNoteType":"4","autotaskPriority":"3","autotaskTicketStatus":"2","autotaskUsername":"api@example.com","baseUrl":"https://webservices3.autotask.net/atservicesrest"}` {
		t.Errorf("autotask create: %s", got)
	}
	if got := mustJSON(t, outboundSecrets(ctx, &at)); got != `{"apiSecret":"sec","integrationCode":"code"}` {
		t.Errorf("autotask secrets: %s", got)
	}

	halo := outboundTestModel("halopsa")
	halo.HaloTicketTypeID, halo.ClosedStatus = types.StringValue("12"), types.StringValue("9")
	plan := halo
	plan.HaloTicketTypeID, plan.ClosedStatus = types.StringNull(), types.StringValue("8")
	if got := mustJSON(t, outboundPatch(ctx, &plan, &halo, &plan)); got != `{"config":{"closedStatus":"8","haloTicketTypeId":null}}` {
		t.Errorf("halopsa patch: %s", got)
	}
	plan.SecretsWOVersion, plan.ClientSecretWO = types.Int64Value(2), types.StringValue("cs")
	if got := mustJSON(t, outboundPatch(ctx, &plan, &halo, &plan)); got != `{"config":{"clientSecret":"cs","closedStatus":"8","haloTicketTypeId":null}}` {
		t.Errorf("halopsa secret bump: %s", got)
	}

	cw, api := "C1", "pub"
	var m imOutboundModel
	m.fromAPI(&client.ImOutbound{ID: 1, Type: "connectwise", Config: client.ImOutboundConfig{CwCompanyID: &cw, CwPublicKey: &api, HasPrivateKey: true}})
	if m.CwCompanyID.ValueString() != "C1" || m.CwPublicKey.ValueString() != "pub" || !m.HasPrivateKey.ValueBool() || !m.CwBoardID.IsNull() || !m.ZammadGroup.IsNull() {
		t.Errorf("connectwise fromAPI: %+v", m)
	}

	for name, f := range ticketFields {
		if outboundFieldTypes[name] == nil || plainAPIKeys[name] != f.api || snake(f.api) != name {
			t.Errorf("%s: not registered or attribute name is not the snake_case of %s", name, f.api)
		}
	}
	for _, typ := range []string{"zammad", "zendesk", "halopsa", "topdesk", "autotask", "connectwise"} {
		if !slices.Contains(client.ImOutboundTypes, typ) {
			t.Errorf("type %s missing", typ)
		}
	}
}

// Unit: absent switches read as false, so an import of an integration that never set them is clean.
func TestImOutboundFromAPISwitches(t *testing.T) {
	yes, ws, sev := true, int64(4), "sev1"
	var m imOutboundModel
	m.fromAPI(&client.ImOutbound{ID: 1, Type: "slack_app", Config: client.ImOutboundConfig{ReadOnly: &yes, WorkspaceID: &ws, IncidentChannelMinSeverity: &sev}})
	if !m.ReadOnly.ValueBool() || m.ThreadCommentSync.IsNull() || m.ThreadCommentSync.ValueBool() || m.WorkspaceID.ValueInt64() != 4 ||
		m.IncidentChannelMinSeverity.ValueString() != "sev1" || !m.ChannelID.IsNull() {
		t.Errorf("fromAPI: %+v", m)
	}
}

// Unit: every type of the app contract is accepted, and every field belongs to a known type.
func TestImOutboundFieldTypes(t *testing.T) {
	for name, typs := range outboundFieldTypes {
		for _, typ := range typs {
			if !slices.Contains(client.ImOutboundTypes, typ) {
				t.Errorf("%s: unknown type %q", name, typ)
			}
		}
	}
	m := outboundTestModel("webhook")
	for name := range m.configFields() {
		if _, ok := outboundFieldTypes[name]; !ok {
			t.Errorf("%s has no entry in outboundFieldTypes", name)
		}
	}
}

// Acceptance: org-wide Slack channel with write-only URL and headers, team-scoped email channel.
func imChannelConfig(team int64, name string, step int) string {
	active, hdr, ver, email := "true", `{ "X-Tfacc" = "a" }`, 1, "tfacc@example.com"
	if step == 2 {
		active, hdr, ver, email = "false", `{ "X-Tfacc" = "b", "X-Second" = "c" }`, 2, "tfacc2@example.com"
	}
	return imProviderBlock() + fmt.Sprintf(`
resource "uptimeify_im_channel" "slack" {
  name               = "%[2]s-slack"
  type               = "slack"
  is_active          = %[3]s
  webhook_url_wo     = "https://hooks.slack.com/services/T000/B000/tfacc%[5]d"
  headers_wo         = %[4]s
  secrets_wo_version = %[5]d
}

resource "uptimeify_im_channel" "mail" {
  name    = "%[2]s-mail"
  type    = "email"
  team_id = %[1]d
  email   = %[6]q
}

data "uptimeify_im_channel" "by_name" { name = uptimeify_im_channel.slack.name }
`, team, name, active, hdr, ver, email)
}

func TestAccImChannel(t *testing.T) {
	team := accImTeam(t)
	name := fmt.Sprintf("tfacc-ch-%d", time.Now().Unix()%1_000_000)
	var slackID, mailID string
	const s, m = "uptimeify_im_channel.slack", "uptimeify_im_channel.mail"

	tfresource.Test(t, tfresource.TestCase{
		PreCheck:                 func() { accPreCheck(t) },
		ProtoV6ProviderFactories: testAccProviders,
		CheckDestroy: func(*terraform.State) error {
			for _, id := range []string{slackID, mailID} {
				if _, err := accClient().GetImChannel(context.Background(), id); !client.IsNotFound(err) {
					return fmt.Errorf("channel %s still exists (err=%v)", id, err)
				}
			}
			return nil
		},
		Steps: []tfresource.TestStep{
			{
				Config: imChannelConfig(team, name, 1),
				Check: tfresource.ComposeAggregateTestCheckFunc(
					tfresource.TestCheckResourceAttr(s, "has_webhook_url", "true"),
					tfresource.TestCheckResourceAttr(s, "header_names.#", "1"),
					tfresource.TestCheckResourceAttr(s, "header_names.0", "X-Tfacc"),
					tfresource.TestCheckResourceAttr(s, "is_active", "true"),
					tfresource.TestCheckNoResourceAttr(s, "team_id"),
					tfresource.TestCheckNoResourceAttr(s, "webhook_url_wo"),
					tfresource.TestCheckNoResourceAttr(s, "headers_wo"),
					tfresource.TestCheckResourceAttr(m, "team_id", fmt.Sprint(team)),
					tfresource.TestCheckResourceAttr(m, "email", "tfacc@example.com"),
					tfresource.TestCheckResourceAttr(m, "has_webhook_url", "false"),
					tfresource.TestCheckResourceAttrPair("data.uptimeify_im_channel.by_name", "id", s, "id"),
					func(st *terraform.State) error {
						slackID = st.RootModule().Resources[s].Primary.ID
						mailID = st.RootModule().Resources[m].Primary.ID
						return nil
					},
				),
			},
			{ // update in place: deactivate, new headers (version bump), new email
				Config: imChannelConfig(team, name, 2),
				Check: tfresource.ComposeAggregateTestCheckFunc(
					tfresource.TestCheckResourceAttr(s, "is_active", "false"),
					tfresource.TestCheckResourceAttr(s, "header_names.#", "2"),
					tfresource.TestCheckResourceAttr(s, "header_names.0", "X-Second"),
					tfresource.TestCheckResourceAttr(m, "email", "tfacc2@example.com"),
					tfresource.TestCheckResourceAttr("data.uptimeify_im_channel.by_name", "is_active", "false"),
					func(st *terraform.State) error {
						if st.RootModule().Resources[s].Primary.ID != slackID {
							return fmt.Errorf("slack channel was replaced")
						}
						return nil
					},
				),
			},
			{
				ResourceName:            s,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"secrets_wo_version"},
			},
			{
				ResourceName:      m,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{ // drift: deleted outside Terraform -> plan not empty
				PreConfig: func() {
					accPreCheck(t)
					if err := accClient().DeleteImChannel(context.Background(), slackID); err != nil {
						t.Fatal(err)
					}
				},
				Config:             withoutDataSources(imChannelConfig(team, name, 2)),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{ // recreate, then destroy + CheckDestroy
				Config: imChannelConfig(team, name, 2),
				Check: func(st *terraform.State) error {
					slackID = st.RootModule().Resources[s].Primary.ID
					return nil
				},
			},
		},
	})
}

// Acceptance: one integration per secret shape. The targets are never called on save.
func imOutboundConfig(team int64, name string, step int) string {
	kinds, sev, active, ver, hook, on := `["incident_created", "resolved"]`, `["sev1"]`, "true", 1, "a", "true"
	linTeam := "9cfb482a-81e3-4154-b5b9-2c805e70a02d"
	// ticket systems: step 2 changes a plain field, drops the optional ids and resends the secrets
	region := "eu"
	zgroup, haloOpt, ack := "Users", `halo_ticket_type_id = "31"`+"\n  halo_customer_id = \"12\"", "21"
	if step == 2 {
		kinds, sev, active, ver, hook, on = `["resolved"]`, `["sev1", "sev2"]`, "false", 2, "b", "false"
		linTeam = "1d2c3b4a-0000-4000-8000-00000000abcd"
		zgroup, haloOpt, ack = "Ops", "", "22"
		region = "us"
	}
	return imProviderBlock() + fmt.Sprintf(`
resource "uptimeify_im_outbound_integration" "hook" {
  name               = "%[2]s-hook"
  type               = "webhook"
  team_id            = %[1]d
  is_active          = %[5]s
  filter_team_ids    = [%[1]d]
  filter_severities  = %[4]s
  event_kinds        = %[3]s
  webhook_url_wo     = "https://hooks.example.com/tfacc-%[7]s"
  bearer_token_wo    = "tfacc-bearer-%[7]s"
  headers_wo         = { "X-Tfacc" = "%[7]s" }
  signing_secret_wo  = "tfacc-signing-secret-%[7]s"
  action_links       = %[8]s
  secrets_wo_version = %[6]d
}

resource "uptimeify_im_outbound_integration" "mm" {
  name            = "%[2]s-mm"
  type            = "mattermost"
  webhook_url_wo  = "https://hooks.example.com/tfacc-mm"
  minimal_payload = %[8]s
}

resource "uptimeify_im_outbound_integration" "gc" {
  name           = "%[2]s-gc"
  type           = "googlechat"
  webhook_url_wo = "https://hooks.example.com/tfacc-gc"
}

resource "uptimeify_im_outbound_integration" "lin" {
  name           = "%[2]s-lin"
  type           = "linear"
  linear_team_id = "%[9]s"
  api_key_wo     = "tfacc-linear-key"
}

resource "uptimeify_im_outbound_integration" "jira" {
  name         = "%[2]s-jira"
  type         = "jira"
  email        = "tfacc@example.com"
  base_url     = "https://tfacc.atlassian.net"
  project_key  = "TFACC"
  api_token_wo = "tfacc-jira-token"
}

resource "uptimeify_im_outbound_integration" "pd" {
  name           = "%[2]s-pd"
  type           = "pagerduty_v2"
  region             = "%[13]s"
  routing_key_wo     = "tfacc-routing-key-%[7]s"
  secrets_wo_version = %[6]d
}

resource "uptimeify_im_outbound_integration" "zammad" {
  name               = "%[2]s-zammad"
  type               = "zammad"
  base_url           = "https://tfacc.zammad.example.com"
  zammad_group       = "%[10]s"
  zammad_customer    = "tfacc@example.com"
  api_token_wo       = "tfacc-zammad-token-%[7]s"
  secrets_wo_version = %[6]d
}

resource "uptimeify_im_outbound_integration" "zendesk" {
  name         = "%[2]s-zendesk"
  type         = "zendesk"
  base_url     = "https://tfacc.zendesk.com"
  email        = "agent@example.com"
  api_token_wo = "tfacc-zendesk-token"
}

resource "uptimeify_im_outbound_integration" "halo" {
  name               = "%[2]s-halo"
  type               = "halopsa"
  base_url           = "https://tfacc.halopsa.com"
  halo_client_id     = "tfacc-client"
  halo_outcome       = "Private Note"
  %[11]s
  ack_status         = "%[12]s"
  client_secret_wo   = "tfacc-halo-secret-%[7]s"
  secrets_wo_version = %[6]d
}

resource "uptimeify_im_outbound_integration" "topdesk" {
  name                 = "%[2]s-topdesk"
  type                 = "topdesk"
  base_url             = "https://tfacc.topdesk.net"
  topdesk_login        = "tfacc-api"
  topdesk_caller_email = "caller@example.com"
  ack_status           = "In progress"
  closed_status        = "Closed"
  api_token_wo         = "tfacc-topdesk-token"
}

resource "uptimeify_im_outbound_integration" "autotask" {
  name                   = "%[2]s-autotask"
  type                   = "autotask"
  base_url               = "https://webservices3.autotask.net/atservicesrest"
  autotask_username      = "tfacc@example.com"
  autotask_company_id    = "0"
  autotask_ticket_status = "1"
  autotask_priority      = "2"
  autotask_note_type     = "1"
  autotask_note_publish  = "1"
  closed_status          = "5"
  api_secret_wo          = "tfacc-autotask-secret"
  integration_code_wo    = "tfacc-autotask-code"
}

resource "uptimeify_im_outbound_integration" "cw" {
  name              = "%[2]s-cw"
  type              = "connectwise"
  base_url          = "https://api-eu.myconnectwise.net/v4_6_release/apis/3.0"
  cw_company_id     = "tfacc"
  cw_public_key     = "tfacc-public"
  cw_client_id      = "00000000-0000-4000-8000-000000000001"
  cw_board_id       = "1"
  cw_company_rec_id = "250"
  private_key_wo    = "tfacc-cw-private"
}

data "uptimeify_im_outbound_integration" "by_name" { name = uptimeify_im_outbound_integration.hook.name }
`, team, name, kinds, sev, active, ver, hook, on, linTeam, zgroup, haloOpt, ack, region)
}

func TestAccImOutboundIntegration(t *testing.T) {
	team := accImTeam(t)
	name := fmt.Sprintf("tfacc-ob-%d", time.Now().Unix()%1_000_000)
	ids := map[string]string{}
	const h, j, p = "uptimeify_im_outbound_integration.hook", "uptimeify_im_outbound_integration.jira", "uptimeify_im_outbound_integration.pd"
	const mm, gc, lin = "uptimeify_im_outbound_integration.mm", "uptimeify_im_outbound_integration.gc", "uptimeify_im_outbound_integration.lin"
	const zm, zd, halo = "uptimeify_im_outbound_integration.zammad", "uptimeify_im_outbound_integration.zendesk", "uptimeify_im_outbound_integration.halo"
	const td, at, cw = "uptimeify_im_outbound_integration.topdesk", "uptimeify_im_outbound_integration.autotask", "uptimeify_im_outbound_integration.cw"
	capture := func(st *terraform.State) error {
		for _, r := range []string{h, j, p, mm, gc, lin, zm, zd, halo, td, at, cw} {
			ids[r] = st.RootModule().Resources[r].Primary.ID
		}
		return nil
	}

	tfresource.Test(t, tfresource.TestCase{
		PreCheck:                 func() { accPreCheck(t) },
		ProtoV6ProviderFactories: testAccProviders,
		CheckDestroy: func(*terraform.State) error {
			for _, id := range ids {
				if _, err := accClient().GetImOutbound(context.Background(), id); !client.IsNotFound(err) {
					return fmt.Errorf("outbound integration %s still exists (err=%v)", id, err)
				}
			}
			return nil
		},
		Steps: []tfresource.TestStep{
			{
				Config: imOutboundConfig(team, name, 1),
				Check: tfresource.ComposeAggregateTestCheckFunc(
					tfresource.TestCheckResourceAttr(h, "has_webhook_url", "true"),
					tfresource.TestCheckResourceAttr(h, "has_bearer_token", "true"),
					tfresource.TestCheckResourceAttr(h, "has_headers", "true"),
					tfresource.TestCheckResourceAttr(h, "event_kinds.#", "2"),
					tfresource.TestCheckResourceAttr(h, "filter_team_ids.0", fmt.Sprint(team)),
					tfresource.TestCheckNoResourceAttr(h, "bearer_token_wo"),
					tfresource.TestCheckResourceAttr(j, "event_kinds.#", "1"), // server default for jira
					tfresource.TestCheckResourceAttr(j, "event_kinds.0", "incident_created"),
					tfresource.TestCheckResourceAttr(j, "has_api_token", "true"),
					tfresource.TestCheckResourceAttr(j, "base_url", "https://tfacc.atlassian.net"),
					tfresource.TestCheckNoResourceAttr(j, "team_id"),
					tfresource.TestCheckResourceAttr(p, "has_routing_key", "true"),
					tfresource.TestCheckResourceAttr(p, "region", "eu"),
					tfresource.TestCheckNoResourceAttr(p, "event_kinds"),
					tfresource.TestCheckResourceAttrPair("data.uptimeify_im_outbound_integration.by_name", "id", h, "id"),
					tfresource.TestCheckResourceAttr(h, "has_signing_secret", "true"),
					tfresource.TestCheckResourceAttr(h, "action_links", "true"),
					tfresource.TestCheckResourceAttr(h, "minimal_payload", "false"),
					tfresource.TestCheckResourceAttr(j, "has_inbound_token", "false"),
					tfresource.TestCheckResourceAttr(mm, "has_webhook_url", "true"),
					tfresource.TestCheckResourceAttr(mm, "minimal_payload", "true"),
					tfresource.TestCheckResourceAttr(gc, "has_webhook_url", "true"),
					tfresource.TestCheckResourceAttr(gc, "minimal_payload", "false"),
					tfresource.TestCheckResourceAttr(lin, "has_api_key", "true"),
					tfresource.TestCheckResourceAttr(lin, "linear_team_id", "9cfb482a-81e3-4154-b5b9-2c805e70a02d"),
					tfresource.TestCheckNoResourceAttr(lin, "api_key_wo"),
					tfresource.TestCheckResourceAttr(zm, "has_api_token", "true"),
					tfresource.TestCheckResourceAttr(zm, "zammad_group", "Users"),
					tfresource.TestCheckResourceAttr(zm, "has_inbound_token", "false"),
					tfresource.TestCheckResourceAttr(zd, "has_api_token", "true"),
					tfresource.TestCheckResourceAttr(zd, "email", "agent@example.com"),
					tfresource.TestCheckResourceAttr(halo, "has_client_secret", "true"),
					tfresource.TestCheckResourceAttr(halo, "halo_ticket_type_id", "31"),
					tfresource.TestCheckResourceAttr(halo, "halo_customer_id", "12"),
					tfresource.TestCheckResourceAttr(halo, "ack_status", "21"),
					tfresource.TestCheckNoResourceAttr(halo, "client_secret_wo"),
					tfresource.TestCheckResourceAttr(td, "has_api_token", "true"),
					tfresource.TestCheckResourceAttr(td, "closed_status", "Closed"),
					tfresource.TestCheckResourceAttr(td, "topdesk_caller_email", "caller@example.com"),
					tfresource.TestCheckResourceAttr(at, "has_api_secret", "true"),
					tfresource.TestCheckResourceAttr(at, "has_integration_code", "true"),
					tfresource.TestCheckResourceAttr(at, "autotask_company_id", "0"),
					tfresource.TestCheckResourceAttr(cw, "has_private_key", "true"),
					tfresource.TestCheckResourceAttr(cw, "cw_company_rec_id", "250"),
					capture,
				),
			},
			{ // update in place: filters, deactivate, secrets resent
				Config: imOutboundConfig(team, name, 2),
				Check: tfresource.ComposeAggregateTestCheckFunc(
					tfresource.TestCheckResourceAttr(h, "is_active", "false"),
					tfresource.TestCheckResourceAttr(h, "event_kinds.#", "1"),
					tfresource.TestCheckResourceAttr(h, "filter_severities.#", "2"),
					tfresource.TestCheckResourceAttr(h, "has_headers", "true"),
					tfresource.TestCheckResourceAttr("data.uptimeify_im_outbound_integration.by_name", "is_active", "false"),
					tfresource.TestCheckResourceAttr("data.uptimeify_im_outbound_integration.by_name", "action_links", "false"),
					tfresource.TestCheckResourceAttr(h, "action_links", "false"),
					tfresource.TestCheckResourceAttr(h, "has_signing_secret", "true"),
					tfresource.TestCheckResourceAttr(mm, "minimal_payload", "false"),
					tfresource.TestCheckResourceAttr(lin, "linear_team_id", "1d2c3b4a-0000-4000-8000-00000000abcd"),
					tfresource.TestCheckResourceAttr(p, "region", "us"),
					tfresource.TestCheckResourceAttr(zm, "zammad_group", "Ops"),
					tfresource.TestCheckResourceAttr(zm, "has_api_token", "true"),
					tfresource.TestCheckNoResourceAttr(halo, "halo_ticket_type_id"),
					tfresource.TestCheckNoResourceAttr(halo, "halo_customer_id"),
					tfresource.TestCheckResourceAttr(halo, "ack_status", "22"),
					tfresource.TestCheckResourceAttr(halo, "has_client_secret", "true"),
					func(st *terraform.State) error {
						for _, r := range []string{h, mm, lin, zm, halo} {
							if st.RootModule().Resources[r].Primary.ID != ids[r] {
								return fmt.Errorf("%s was replaced", r)
							}
						}
						return nil
					},
				),
			},
			{ResourceName: h, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"secrets_wo_version"}},
			{ResourceName: j, ImportState: true, ImportStateVerify: true},
			{ResourceName: mm, ImportState: true, ImportStateVerify: true},
			{ResourceName: lin, ImportState: true, ImportStateVerify: true},
			{ResourceName: zm, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"secrets_wo_version"}},
			{ResourceName: zd, ImportState: true, ImportStateVerify: true},
			{ResourceName: halo, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"secrets_wo_version"}},
			{ResourceName: td, ImportState: true, ImportStateVerify: true},
			{ResourceName: at, ImportState: true, ImportStateVerify: true},
			{ResourceName: cw, ImportState: true, ImportStateVerify: true},
			{ // field drift: minimal_payload switched on outside Terraform -> plan not empty
				PreConfig: func() {
					accPreCheck(t)
					if _, err := accClient().UpdateImOutbound(context.Background(), ids[mm], map[string]any{"config": map[string]any{"minimalPayload": true}}); err != nil {
						t.Fatal(err)
					}
				},
				Config:             withoutDataSources(imOutboundConfig(team, name, 2)),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{Config: imOutboundConfig(team, name, 2), Check: tfresource.TestCheckResourceAttr(mm, "minimal_payload", "false")},
			{ // region removed from the configuration: the stored one stays
				Config: strings.Replace(imOutboundConfig(team, name, 2), `region             = "us"`, "", 1),
				Check:  tfresource.TestCheckResourceAttr(p, "region", "us"),
			},
			{ // drift: deleted outside Terraform -> plan not empty
				PreConfig: func() {
					accPreCheck(t)
					if err := accClient().DeleteImOutbound(context.Background(), ids[h]); err != nil {
						t.Fatal(err)
					}
				},
				Config:             withoutDataSources(imOutboundConfig(team, name, 2)),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{Config: imOutboundConfig(team, name, 2), Check: capture},
		},
	})
}

// Acceptance: slack_app against a connected workspace, looked up with uptimeify_im_chat_workspace by
// its Slack team id (UPTIMEIFY_ACC_SLACK_TEAM_ID); UPTIMEIFY_ACC_SLACK_WORKSPACE_ID is its id, to
// check the lookup. website-monitoring seeds one; connecting a real one needs the Slack OAuth flow.
// Nothing is sent to Slack on save.
func TestAccImOutboundSlackApp(t *testing.T) {
	ws, team := os.Getenv("UPTIMEIFY_ACC_SLACK_WORKSPACE_ID"), os.Getenv("UPTIMEIFY_ACC_SLACK_TEAM_ID")
	if ws == "" || team == "" {
		t.Skip("UPTIMEIFY_ACC_SLACK_WORKSPACE_ID / UPTIMEIFY_ACC_SLACK_TEAM_ID not set: slack_app needs a connected Slack workspace")
	}
	accImTeam(t) // activates IM
	name := fmt.Sprintf("tfacc-oba-%d", time.Now().Unix()%1_000_000)
	const r = "uptimeify_im_outbound_integration.app"
	var id string
	cfg := func(extra string) string {
		return imProviderBlock() + fmt.Sprintf(`
data "uptimeify_im_chat_workspace" "ws" {
  external_team_id = %q
}

resource "uptimeify_im_outbound_integration" "app" {
  name         = %q
  type         = "slack_app"
  workspace_id = data.uptimeify_im_chat_workspace.ws.id
%s
}
`, team, name, extra)
	}
	step1 := cfg(`  channel_id                    = "C0TFACC01"
  read_only                     = true
  thread_comment_sync           = true
  incident_channel_min_severity = "sev2"
  incident_channel_private      = true`)
	step2 := cfg(`  channel_id = "G0TFACC02"`)
	tfresource.Test(t, tfresource.TestCase{
		PreCheck:                 func() { accPreCheck(t) },
		ProtoV6ProviderFactories: testAccProviders,
		CheckDestroy: func(*terraform.State) error {
			if _, err := accClient().GetImOutbound(context.Background(), id); !client.IsNotFound(err) {
				return fmt.Errorf("slack_app integration %s still exists (err=%v)", id, err)
			}
			return nil
		},
		Steps: []tfresource.TestStep{
			{ // first, so the post-test destroy runs a valid config: a channel name is rejected before any API call
				Config:      cfg(`  channel_id = "#general"`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Slack channel id`),
			},
			{ // webhook_url_wo does not belong to slack_app
				Config:      cfg("  channel_id = \"G0TFACC02\"\n  webhook_url_wo = \"https://hooks.example.com/x\""),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`not allowed`),
			},
			{
				Config: step1,
				Check: tfresource.ComposeAggregateTestCheckFunc(
					tfresource.TestCheckResourceAttr(r, "workspace_id", ws),
					tfresource.TestCheckResourceAttr(r, "channel_id", "C0TFACC01"),
					tfresource.TestCheckResourceAttr(r, "read_only", "true"),
					tfresource.TestCheckResourceAttr(r, "thread_comment_sync", "true"),
					tfresource.TestCheckResourceAttr(r, "incident_channel_min_severity", "sev2"),
					tfresource.TestCheckResourceAttr(r, "incident_channel_private", "true"),
					tfresource.TestCheckResourceAttr(r, "has_webhook_url", "false"),
					func(st *terraform.State) error { id = st.RootModule().Resources[r].Primary.ID; return nil },
				),
			},
			{ // in place: other channel, switches off, incident channel off (null)
				Config: step2,
				Check: tfresource.ComposeAggregateTestCheckFunc(
					tfresource.TestCheckResourceAttr(r, "channel_id", "G0TFACC02"),
					tfresource.TestCheckResourceAttr(r, "read_only", "false"),
					tfresource.TestCheckResourceAttr(r, "thread_comment_sync", "false"),
					tfresource.TestCheckNoResourceAttr(r, "incident_channel_min_severity"),
					tfresource.TestCheckResourceAttr(r, "incident_channel_private", "false"),
					func(st *terraform.State) error {
						if st.RootModule().Resources[r].Primary.ID != id {
							return fmt.Errorf("slack_app integration was replaced")
						}
						return nil
					},
				),
			},
			{ResourceName: r, ImportState: true, ImportStateVerify: true},
			{ // drift: read_only switched on outside Terraform
				PreConfig: func() {
					accPreCheck(t)
					if _, err := accClient().UpdateImOutbound(context.Background(), id, map[string]any{"config": map[string]any{"readOnly": true}}); err != nil {
						t.Fatal(err)
					}
				},
				Config:             step2,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{Config: step2, Check: tfresource.TestCheckResourceAttr(r, "read_only", "false")},
		},
	})
}

// Acceptance: the on-call read works for the organization and for a team (no tiers yet = empty).
// Unit: a team-level override of a team without schedules has scheduleId null; that must not become schedule 0.
func TestImOnCallNullSchedule(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"items":[{"teamId":1,"scheduleId":null,"userId":"a","userName":null,"userImage":null,"shiftEndsAt":"x"},` +
			`{"teamId":1,"scheduleId":7,"userId":"b","userName":null,"userImage":null,"shiftEndsAt":"x"}]}`))
	}))
	defer srv.Close()
	ctx := context.Background()
	d := &imOnCallDataSource{client: client.New(srv.URL, "wsm_test", "test")}
	var sch datasource.SchemaResponse
	d.Schema(ctx, datasource.SchemaRequest{}, &sch)
	read := func(schedule types.Int64) []imOnCallEntryModel {
		st := tfsdk.State{Schema: sch.Schema}
		if diags := st.Set(ctx, &imOnCallModel{TeamID: types.Int64Null(), ScheduleID: schedule}); diags.HasError() {
			t.Fatal(diags)
		}
		resp := datasource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: sch.Schema, Raw: st.Raw}}, &resp)
		var m imOnCallModel
		if resp.Diagnostics.Append(resp.State.Get(ctx, &m)...); resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
		return m.Entries
	}
	if got := read(types.Int64Null()); len(got) != 2 || !got[0].ScheduleID.IsNull() || got[1].ScheduleID.ValueInt64() != 7 {
		t.Fatalf("all: %+v", got)
	}
	if got := read(types.Int64Value(7)); len(got) != 1 || got[0].UserID.ValueString() != "b" {
		t.Fatalf("filtered: %+v", got)
	}
}

func TestAccImOnCall(t *testing.T) {
	team := accImTeam(t)
	tfresource.Test(t, tfresource.TestCase{
		PreCheck:                 func() { accPreCheck(t) },
		ProtoV6ProviderFactories: testAccProviders,
		Steps: []tfresource.TestStep{{
			Config: imProviderBlock() + fmt.Sprintf(`
data "uptimeify_im_on_call" "org" {}
data "uptimeify_im_on_call" "team" { team_id = %d }
`, team),
			Check: tfresource.ComposeAggregateTestCheckFunc(
				tfresource.TestCheckResourceAttrSet("data.uptimeify_im_on_call.org", "entries.#"),
				tfresource.TestCheckNoResourceAttr("data.uptimeify_im_on_call.org", "tiers"),
				tfresource.TestCheckResourceAttr("data.uptimeify_im_on_call.team", "entries.#", "0"),
				tfresource.TestCheckResourceAttr("data.uptimeify_im_on_call.team", "tiers.#", "0"),
			),
		}},
	})
}
