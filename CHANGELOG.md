# Changelog

## 0.12.0

- `uptimeify_notification_channel` (data source): the API no longer has channels for a single website, so the
  lookup by `name` does not skip them any more. Organization and customer channels are unchanged.
- `uptimeify_im_outbound_integration` (resource and data source): new attribute `region` (`us` or `eu`) for
  `pagerduty_v2` (default `us`) and `opsgenie` (default `eu`). Changing it on a `pagerduty_v2` integration sends
  `routing_key_wo` along. Existing configurations plan without changes.
- `uptimeify_status_page_component`: `monitor_type` also takes `domain`, `dnsbl` and `cve`, for an
  `uptimeify_customer_domain`, `uptimeify_customer_ip` or `uptimeify_cve_monitor`. These components follow the last
  check result and have no uptime bar. `hidden_monitors` of `uptimeify_status_page` is unchanged.
- `uptimeify_organization_settings`: the documentation of `sms_overage_safety_cap_cents_monthly` now says that 0 allows
  no SMS beyond the included quota and how far organization tokens can raise the value. No change in behavior.
- `uptimeify_sso_oidc`: the documentation of `default_role` says that API tokens cannot set `admin`
  (403 `nonUserSessionForbidden`). No change in behavior.
- Documentation: a new host needs the stored secrets again, so change the matching `*_wo_version` in the same
  apply. This applies to `hostname` (SMTP, SSH, FTP and IMAP/POP3 monitors), `url` and `connect_host`
  (`uptimeify_website`), `host` (`uptimeify_smtp_settings`), `base_url` (`uptimeify_im_outbound_integration`),
  `issuer` (`uptimeify_sso_oidc`), `webhook_url` (`uptimeify_escalation_config`) and the server address in `config`
  (`uptimeify_notification_channel`). The error of the API for monitors, SMTP settings, channels and the escalation
  webhook now says so too.
- `uptimeify_website`: the documentation no longer says that a full update resets omitted fields and stores
  `ssl_error_days = 0` differently. The API changed both on 2026-12-28. No change in behavior.
- `uptimeify_website`: the documentation of `check_domain_expiry_enabled`, `domain_expiry_notice_days` and
  `domain_expiry_error_days` says that these fields start no check and no alert any more; use
  `uptimeify_customer_domain`. No change in behavior.
- `uptimeify_user`: upper and lower case in `email` no longer matter. The API stores addresses in lower case; a
  configuration such as `Ops@Example.com` failed on create with "inconsistent result after apply" or planned to
  replace the login. The state keeps the configured spelling, and changing only the spelling updates the state
  without sending anything to the API.
- Built with Go 1.27, which closes known vulnerabilities in the Go standard library and in dependencies. On macOS the
  provider now needs version 13 or later. There is no build for 32-bit Windows on ARM (`windows_arm`) any more,
  because Go dropped that port; `windows_arm64` stays.

## 0.11.0

- `uptimeify_smtp_monitor`, `uptimeify_ssh_monitor`, `uptimeify_ftp_monitor`, `uptimeify_imap_pop_monitor` and
  `uptimeify_icmp_monitor` (resources and data sources): new attribute `expected_state`. `down` alerts when the
  port or host is reachable. Except for ICMP it needs `check_mode = "tcp"`; the plan fails otherwise. Existing
  configurations plan without changes unless the option was set to `down` outside Terraform: then the plan sets
  it back to `up` until the configuration says `down`.

## 0.10.0

- `uptimeify_cve_monitor`: `entry` takes `versions`, a list of up to 20 exact versions (digits separated by
  dots, order kept, no duplicates) of one application branch; only advisories affecting at least one of them
  are reported. `entry.version` is deprecated and conflicts with `versions`; existing configurations that use
  `version` plan without changes and keep sending `version`. After `terraform import` the versions are in
  `versions`. Needs the Uptimeify API release that accepts `versions`.

## 0.9.0

- New resource `uptimeify_cve_monitor` and data source `uptimeify_cve_products`. The monitor reports newly
  published vulnerabilities (NVD, OSV, CISA KEV) for catalog products such as PHP 8.4, nginx or Debian 13.
  Products are `entry` blocks (`product_slug`, `branch`, `version`, `min_severity`); the digest and
  notification settings are `digest_interval`, `digest_hour`, `digest_weekday`, `digest_timezone`,
  `immediate_min_severity` (`none` turns it off), `immediate_on_kev` and `notify_im`. `digest_interval` is passed
  through unchecked: `immediate`, `daily` and `weekly` work today, `hourly`, `every_3_hours` and `every_12_hours`
  work once the API release that adds them is deployed on your instance. Each started 10 entries take one
  monitor quota slot.

## 0.8.0

- `uptimeify_im_routing_rule` (resource and data source): `match.monitors` selects monitors by type
  and id. `match.monitor_ids` is deprecated (an id without a type matches every monitor type) and
  will be removed after 2027-03-08.
- Provider: new attribute `allow_paid_quota_upgrade` (default `false`). When the monitor quota of the
  organization is full and automatic upgrades are switched on, the API no longer buys the next tier for
  an API token without consent and answers `paidQuotaUpgradeNotAuthorized`. Set the attribute to `true`
  to agree to the higher price; the error message now says so.
- `uptimeify_status_page_design`: `seo_title` can be set (title in the browser tab and in search
  results).
- Data source `uptimeify_im_on_call`: `schedule_id` of an entry is null, not `0`, when the person is on
  call through a team-level override of a team without schedules.
- New resource `uptimeify_third_party_monitor`: alerts when a provider the customer depends on reports a
  problem on its own status page. Providers are a map keyed by catalog slug, each with optional
  `component_ids` and `alert_statuses`. An active monitor takes one quota slot per 10 providers.
- `uptimeify_status_page_component` with `source_kind = "dependency"`: the API now requires the provider
  to be in a third-party monitor of the page's customer (`thirdPartyMonitorRequired`); documentation and
  example show how.

## 0.7.1

- `uptimeify_customer` and data source `uptimeify_package_configs`: `enable_post_request_escalation`
  is deprecated. It has no effect and will be removed after 2027-03-08 without replacement.

## 0.7.0

- `uptimeify_im_outbound_integration` (resource and data source): the ticket-system types `zammad`,
  `zendesk`, `halopsa`, `topdesk`, `autotask` and `connectwise` (one ticket per incident, a note per
  later event). New attributes `zammad_group`, `zammad_customer`, `halo_client_id`, `halo_outcome`,
  `halo_ticket_type_id`, `halo_customer_id`, `topdesk_login`, `topdesk_caller_email`,
  `autotask_username`, `autotask_company_id`, `autotask_ticket_status`, `autotask_priority`,
  `autotask_note_type`, `autotask_note_publish`, `cw_company_id`, `cw_public_key`, `cw_client_id`,
  `cw_board_id`, `cw_company_rec_id`, `ack_status`, `closed_status`; the write-only secrets
  `client_secret_wo` (`halopsa`), `api_secret_wo` and `integration_code_wo` (`autotask`) and
  `private_key_wo` (`connectwise`) with the read-only flags `has_client_secret`, `has_api_secret`,
  `has_integration_code` and `has_private_key`. `api_token_wo`, `email` and `base_url` also serve the
  new types. The back channel (`has_inbound_token`) of Zammad, Zendesk and TOPdesk is switched on in
  the Uptimeify UI, not in Terraform.
- `uptimeify_im_team` (resource and data source): `bridge_url`, the conference link of the team
  (https only), shown on every incident of the team unless the incident has its own.
- `uptimeify_organization_settings` and data source `uptimeify_organization`:
  `monitoring_user_agent`, the User-Agent header the checks of the organization send instead of the
  Uptimeify default.

## 0.6.0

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
