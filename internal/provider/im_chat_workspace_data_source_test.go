package provider

import (
	"fmt"
	"os"
	"regexp"
	"testing"

	tfresource "github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/uptimeify/terraform-provider-uptimeify/internal/client"
)

func TestMatchChatWorkspaces(t *testing.T) {
	acme, ops := "Acme", "Ops"
	all := []client.IMChatWorkspace{
		{ID: 1, Platform: "slack", ExternalTeamID: "T1", Name: &acme},
		{ID: 2, Platform: "slack", ExternalTeamID: "T2", Name: &acme},
		{ID: 3, Platform: "slack", ExternalTeamID: "T3", Name: &ops},
		{ID: 4, Platform: "slack", ExternalTeamID: "T4"},
		{ID: 5, Platform: "teams", ExternalTeamID: "T5", Name: &ops},
	}
	ids := func(ws []client.IMChatWorkspace) (out []int64) {
		for _, w := range ws {
			out = append(out, w.ID)
		}
		return out
	}
	for _, tc := range []struct {
		teamID, name string
		want         []int64
	}{
		{"T3", "", []int64{3}},
		{"", "Ops", []int64{3}},     // other platform left out
		{"", "Acme", []int64{1, 2}}, // ambiguous: the data source errors
		{"T2", "Acme", []int64{2}},  // both set: both must match
		{"T3", "Acme", nil},         // contradicting criteria
		{"T5", "", nil},             // other platform
		{"T4", "", []int64{4}},      // workspace without name
		{"", "nope", nil},
	} {
		if got := ids(matchChatWorkspaces(all, "slack", tc.teamID, tc.name)); fmt.Sprint(got) != fmt.Sprint(tc.want) {
			t.Errorf("team %q name %q: got %v, want %v", tc.teamID, tc.name, got, tc.want)
		}
	}
}

// Acceptance: website-monitoring seeds a workspace (team id in UPTIMEIFY_ACC_SLACK_TEAM_ID, name
// tfacc-ws, id in UPTIMEIFY_ACC_SLACK_WORKSPACE_ID); connecting a real one needs the Slack OAuth flow.
func TestAccImChatWorkspaceDataSource(t *testing.T) {
	team, wsID := os.Getenv("UPTIMEIFY_ACC_SLACK_TEAM_ID"), os.Getenv("UPTIMEIFY_ACC_SLACK_WORKSPACE_ID")
	if team == "" || wsID == "" {
		t.Skip("UPTIMEIFY_ACC_SLACK_TEAM_ID / UPTIMEIFY_ACC_SLACK_WORKSPACE_ID not set: needs a connected Slack workspace")
	}
	accImTeam(t) // activates IM
	const d = "data.uptimeify_im_chat_workspace.ws"
	tfresource.Test(t, tfresource.TestCase{
		PreCheck:                 func() { accPreCheck(t) },
		ProtoV6ProviderFactories: testAccProviders,
		Steps: []tfresource.TestStep{
			// Failing lookups first: the post-test destroy runs the last config, which must be valid.
			{
				Config:      imProviderBlock() + `data "uptimeify_im_chat_workspace" "none" { external_team_id = "TTFACCNONE" }`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`0 slack workspaces match`),
			},
			{
				Config:      imProviderBlock() + `data "uptimeify_im_chat_workspace" "nothing" {}`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?s)external_team_id.*name`),
			},
			{
				Config: imProviderBlock() + fmt.Sprintf(`
data "uptimeify_im_chat_workspace" "ws" {
  external_team_id = %q
}
data "uptimeify_im_chat_workspace" "by_both" {
  external_team_id = %q
  name             = "tfacc-ws"
}
`, team, team),
				Check: tfresource.ComposeAggregateTestCheckFunc(
					tfresource.TestCheckResourceAttr(d, "id", wsID),
					tfresource.TestCheckResourceAttr(d, "platform", "slack"),
					tfresource.TestCheckResourceAttr(d, "name", "tfacc-ws"),
					tfresource.TestCheckResourceAttrSet(d, "created_at"),
					tfresource.TestCheckResourceAttr("data.uptimeify_im_chat_workspace.by_both", "id", wsID),
				),
			},
		},
	})
}
