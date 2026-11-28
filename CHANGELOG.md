# Changelog

## Unreleased

- `uptimeify_im_outbound_integration` (resource and data source): new types `slack_app`,
  `mattermost`, `googlechat` and `linear`; new attributes `signing_secret_wo` and `action_links`
  (`webhook`), `minimal_payload` (chat webhooks), `workspace_id`, `channel_id`, `read_only`,
  `thread_comment_sync`, `incident_channel_min_severity`, `incident_channel_private` (`slack_app`),
  `linear_team_id` (`linear`, with `api_key_wo`), and the read-only flags `has_signing_secret` and
  `has_inbound_token`. A `slack_app` integration needs a Slack workspace connected in the Uptimeify
  UI; Terraform references it by `workspace_id`.
- New data source `uptimeify_im_chat_workspace`: looks up a connected Slack workspace by
  `external_team_id` and/or `name` (fails on no or several matches), so `workspace_id` of a
  `slack_app` integration no longer has to be hard-coded. Attributes `id`, `platform`,
  `external_team_id`, `name`, `created_at`; the bot token is never returned. Needs
  `GET /api/im/chat/workspaces` (any Uptimeify version that offers `slack_app`).
