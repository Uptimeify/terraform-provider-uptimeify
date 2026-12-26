package provider

import (
	"fmt"
	"os"
	"regexp"
	"testing"

	tfresource "github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Acceptance: a new target is refused while the stored secret is not sent again, and goes through
// once the matching *_wo_version changes in the same apply.
func TestAccSecretsNeedResendForNewTarget(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("TF_ACC not set")
	}
	accPreCheck(t)
	customer := accCustomerName(t)
	const monitorErr = `(?s)monitorSecretRequiredForNewTarget.*_wo_version`
	const channelErr = `(?s)channelSecretRequiredForNewTarget.*_wo_version`

	for _, tc := range []struct {
		name, addr, attr, from, to, wantErr string
		config                              func(target string, version int) string
	}{
		{"smtp_monitor", "uptimeify_smtp_monitor.m", "hostname", "1.1.1.1", "8.8.8.8", monitorErr, func(target string, v int) string {
			return monitorConfig(customer, "smtp", fmt.Sprintf("name = %q\nhostname = %q\nauth_user = \"tfacc\"\nauth_pass_wo = \"tfacc-secret\"\nauth_pass_wo_version = %d", accName("rt-smtp"), target, v))
		}},
		{"ssh_monitor", "uptimeify_ssh_monitor.m", "hostname", "1.1.1.1", "8.8.8.8", monitorErr, func(target string, v int) string {
			return monitorConfig(customer, "ssh", fmt.Sprintf("name = %q\nhostname = %q\nusername = \"tfacc\"\npassword_wo = \"tfacc-secret\"\nsecrets_wo_version = %d", accName("rt-ssh"), target, v))
		}},
		{"ftp_monitor", "uptimeify_ftp_monitor.m", "hostname", "1.1.1.1", "8.8.8.8", monitorErr, func(target string, v int) string {
			return monitorConfig(customer, "ftp", fmt.Sprintf("name = %q\nhostname = %q\nuser = \"tfacc\"\npassword_wo = \"tfacc-secret\"\npassword_wo_version = %d", accName("rt-ftp"), target, v))
		}},
		{"imap_pop_monitor", "uptimeify_imap_pop_monitor.m", "hostname", "1.1.1.1", "8.8.8.8", monitorErr, func(target string, v int) string {
			return monitorConfig(customer, "imap_pop", fmt.Sprintf("name = %q\nhostname = %q\nuser = \"tfacc\"\npassword_wo = \"tfacc-secret\"\npassword_wo_version = %d", accName("rt-imap"), target, v))
		}},
		{"website", "uptimeify_website.w", "url", "https://1.1.1.1/", "https://8.8.8.8/", monitorErr, func(target string, v int) string {
			return accCustomerConfig(t) + fmt.Sprintf(`
resource "uptimeify_website" "w" {
  customer_id               = tonumber(data.uptimeify_customer.c.id)
  name                      = %q
  url                       = %q
  status                    = "inactive"
  auth_mode                 = "basic"
  basic_auth_username       = "tfacc"
  basic_auth_password_wo    = "tfacc-secret"
  auth_wo_version           = %[3]d
  custom_headers_wo         = [{ name = "X-Tfacc", value = "v" }]
  custom_headers_wo_version = %[3]d
}
`, accName("rt-web"), target, v)
		}},
		{"im_outbound_integration", "uptimeify_im_outbound_integration.z", "base_url", "https://a.zammad.example.com", "https://b.zammad.example.com", `apiToken`, func(target string, v int) string {
			return imProviderBlock() + fmt.Sprintf(`
resource "uptimeify_im_outbound_integration" "z" {
  name               = %q
  type               = "zammad"
  base_url           = %q
  zammad_group       = "Users"
  zammad_customer    = "tfacc@example.com"
  api_token_wo       = "tfacc-secret"
  secrets_wo_version = %d
}
`, accName("rt-zammad"), target, v)
		}},
		{"notification_channel", "uptimeify_notification_channel.c", "config", `{"webhookUrl":"https://1.1.1.1/tfacc"}`, `{"webhookUrl":"https://8.8.8.8/tfacc"}`, channelErr, func(target string, v int) string {
			return accProviderBlock + fmt.Sprintf(`
resource "uptimeify_notification_channel" "c" {
  type                     = "webhook"
  name                     = %q
  config                   = %q
  secret_config_wo         = jsonencode({ webhookHeaders = { Authorization = "Bearer tfacc" } })
  secret_config_wo_version = %d
}
`, accName("rt-hook"), target, v)
		}},
		{"escalation_config", "uptimeify_escalation_config.e", "webhook_url", "https://1.1.1.1/tfacc", "https://8.8.8.8/tfacc", channelErr, func(target string, v int) string {
			return accProviderBlock + fmt.Sprintf(`
resource "uptimeify_escalation_config" "e" {
  webhook_url                = %q
  webhook_headers_wo         = { X-Tfacc = "v" }
  webhook_headers_wo_version = %d
}
`, target, v)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tfresource.Test(t, tfresource.TestCase{
				PreCheck:                 func() { accPreCheck(t) },
				ProtoV6ProviderFactories: testAccProviders,
				Steps: []tfresource.TestStep{
					{Config: tc.config(tc.from, 1), Check: tfresource.TestCheckResourceAttr(tc.addr, tc.attr, tc.from)},
					{Config: tc.config(tc.to, 1), ExpectError: regexp.MustCompile(tc.wantErr)},
					{Config: tc.config(tc.to, 2), Check: tfresource.TestCheckResourceAttr(tc.addr, tc.attr, tc.to)},
				},
			})
		})
	}
}
