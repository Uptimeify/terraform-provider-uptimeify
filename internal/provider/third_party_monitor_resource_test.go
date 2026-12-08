package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	tfresource "github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/uptimeify/terraform-provider-uptimeify/internal/client"
)

// Unit: an API row survives the round trip into state and back into a body; an unchanged provider
// list is not sent again, a changed one is sent whole.
func TestThirdPartyMonitorBody(t *testing.T) {
	ctx := context.Background()
	row := func(raw string) *thirdPartyMonitorModel {
		var r client.ThirdPartyMonitor
		if err := json.Unmarshal([]byte(raw), &r); err != nil {
			t.Fatal(err)
		}
		m := &thirdPartyMonitorModel{}
		if d := m.fromAPI(ctx, &r); d.HasError() {
			t.Fatal(d)
		}
		return m
	}
	whole := row(`{"id":7,"customerId":3,"name":"n","status":"active","managementType":"managed","providers":[{"provider":{"slug":"github"},"componentIds":[],"alertStatuses":["major_outage"]}]}`)
	part := row(`{"id":7,"customerId":3,"name":"n","status":"active","managementType":"managed","providers":[{"provider":{"slug":"github"},"componentIds":[5],"alertStatuses":[]}]}`)
	body := func(create bool, plan, prior *thirdPartyMonitorModel) string {
		b, d := plan.body(ctx, create, prior)
		if d.HasError() {
			t.Fatal(d)
		}
		out, _ := json.Marshal(b)
		return string(out)
	}
	if got := body(false, whole, whole); got != `{}` {
		t.Errorf("no change: %s", got)
	}
	if got, want := body(false, part, whole), `{"providers":[{"alertStatuses":[],"componentIds":[5],"providerSlug":"github"}]}`; got != want {
		t.Errorf("got %s want %s", got, want)
	}
	if got, want := body(false, whole, part), `{"providers":[{"alertStatuses":["major_outage"],"componentIds":[],"providerSlug":"github"}]}`; got != want {
		t.Errorf("got %s want %s", got, want)
	}
	whole.ManagementType = types.StringUnknown()
	if got, want := body(true, whole, &thirdPartyMonitorModel{}),
		`{"customerId":3,"name":"n","providers":[{"alertStatuses":["major_outage"],"componentIds":[],"providerSlug":"github"}],"status":"active"}`; got != want {
		t.Errorf("got %s want %s", got, want)
	}
}

func TestAccThirdPartyMonitor(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("TF_ACC not set")
	}
	slug := os.Getenv("UPTIMEIFY_ACC_DEPENDENCY_SLUG")
	if slug == "" {
		t.Skip("UPTIMEIFY_ACC_DEPENDENCY_SLUG not set")
	}
	accPreCheck(t)
	customer, name := accCustomerName(t), accName("tp")
	const a = "uptimeify_third_party_monitor.m"
	ctx := context.Background()
	var id string
	save := func(s *terraform.State) error {
		id = s.RootModule().Resources[a].Primary.ID
		return nil
	}
	same := func(s *terraform.State) error {
		if got := s.RootModule().Resources[a].Primary.ID; got != id {
			return fmt.Errorf("monitor was replaced: %s -> %s", id, got)
		}
		return nil
	}
	cfg := func(name, entry, extra string) string {
		return monitorConfig(customer, "third_party", fmt.Sprintf("  name = %q\n  providers = { %q = %s }\n%s", name, slug, entry, extra))
	}
	create := cfg(name, "{}", "")
	update := cfg(name+"-2", `{ alert_statuses = ["degraded", "maintenance"] }`, `  status = "disabled"`)

	tfresource.Test(t, tfresource.TestCase{
		PreCheck:                 func() { accPreCheck(t) },
		ProtoV6ProviderFactories: testAccProviders,
		CheckDestroy: func(*terraform.State) error {
			if _, err := accClient().GetThirdPartyMonitor(ctx, id); !client.IsNotFound(err) {
				return fmt.Errorf("third-party monitor %s still exists (err=%v)", id, err)
			}
			return nil
		},
		Steps: []tfresource.TestStep{
			{Config: create, Check: tfresource.ComposeAggregateTestCheckFunc(save,
				tfresource.TestCheckResourceAttr(a, "status", "active"),
				tfresource.TestCheckResourceAttr(a, "providers.%", "1"),
				tfresource.TestCheckResourceAttr(a, "providers."+slug+".alert_statuses.#", "2"),
				tfresource.TestCheckTypeSetElemAttr(a, "providers."+slug+".alert_statuses.*", "major_outage"),
				tfresource.TestCheckNoResourceAttr(a, "providers."+slug+".component_ids"),
				tfresource.TestCheckResourceAttrSet(a, "public_id"),
			)},
			{Config: update, Check: tfresource.ComposeAggregateTestCheckFunc(same,
				tfresource.TestCheckResourceAttr(a, "name", name+"-2"),
				tfresource.TestCheckResourceAttr(a, "status", "disabled"),
				tfresource.TestCheckTypeSetElemAttr(a, "providers."+slug+".alert_statuses.*", "degraded"),
			)},
			{ResourceName: a, ImportState: true, ImportStateVerify: true},
			{ // drift: deleted outside Terraform
				PreConfig: func() {
					if err := accClient().DeleteThirdPartyMonitor(ctx, id); err != nil {
						t.Fatal(err)
					}
				},
				Config: update, PlanOnly: true, ExpectNonEmptyPlan: true,
			},
			{Config: update, Check: save},
		},
	})
}
