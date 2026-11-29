# The workspace is connected once in the Uptimeify UI (Slack OAuth); Terraform looks it up.
data "uptimeify_im_chat_workspace" "ops" {
  external_team_id = "T024BE7LD"
}

resource "uptimeify_im_outbound_integration" "slack_card" {
  name         = "Slack incident cards"
  type         = "slack_app"
  workspace_id = data.uptimeify_im_chat_workspace.ops.id
  channel_id   = "C024BE91L"
}
