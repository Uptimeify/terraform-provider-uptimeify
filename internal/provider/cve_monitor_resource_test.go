package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	tfresource "github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/uptimeify/terraform-provider-uptimeify/internal/client"
)

func cveModel(t *testing.T, raw string) *cveMonitorModel {
	t.Helper()
	var r client.CveMonitor
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		t.Fatal(err)
	}
	m := &cveMonitorModel{}
	if d := m.fromAPI(context.Background(), &r); d.HasError() {
		t.Fatal(d)
	}
	return m
}

const cveRow = `{"id":7,"customerId":3,"name":"n","status":"active","managementType":"managed","digestInterval":"daily","digestHour":8,
"digestWeekday":1,"digestTimezone":"Europe/Berlin","immediateMinSeverity":%s,"immediateOnKev":true,"notifyIm":false,"productCount":1,"slots":1,
"products":[{"product":{"slug":"php"},"branch":"8.4","version":null,"minSeverity":"high"}]}`

// Unit: an API row survives the round trip into state and back into a body; unchanged fields are not
// sent again, a changed product list is sent whole, immediateMinSeverity none maps to null.
func TestCveMonitorBody(t *testing.T) {
	ctx := context.Background()
	body := func(create bool, plan, prior *cveMonitorModel) string {
		b, d := plan.body(ctx, create, prior)
		if d.HasError() {
			t.Fatal(d)
		}
		out, _ := json.Marshal(b)
		return string(out)
	}
	base := cveModel(t, fmt.Sprintf(cveRow, `"critical"`))
	if got := body(false, base, base); got != `{}` {
		t.Errorf("no change: %s", got)
	}

	changed := cveModel(t, fmt.Sprintf(cveRow, `null`))
	changed.DigestInterval = types.StringValue("weekly")
	if got, want := body(false, changed, base), `{"digestInterval":"weekly","immediateMinSeverity":null}`; got != want {
		t.Errorf("got %s want %s", got, want)
	}

	withVersion := cveModel(t, strings.Replace(fmt.Sprintf(cveRow, `"critical"`), `"version":null`, `"version":"8.4.3"`, 1))
	if got, want := body(false, withVersion, base), `{"products":[{"branch":"8.4","minSeverity":"high","productSlug":"php","versions":["8.4.3"]}]}`; got != want {
		t.Errorf("got %s want %s", got, want)
	}

	deprecated := cveModel(t, strings.Replace(fmt.Sprintf(cveRow, `"critical"`), `"version":null`, `"version":"8.4.3"`, 1))
	var es []cveEntryModel
	deprecated.Entry.ElementsAs(ctx, &es, false)
	es[0].Version, es[0].Versions = types.StringValue("8.4.3"), types.ListNull(types.StringType)
	deprecated.Entry, _ = types.SetValueFrom(ctx, cveEntryType, es)
	if got, want := body(false, deprecated, base), `{"products":[{"branch":"8.4","minSeverity":"high","productSlug":"php","version":"8.4.3"}]}`; got != want {
		t.Errorf("deprecated: got %s want %s", got, want)
	}

	multi := cveModel(t, strings.Replace(fmt.Sprintf(cveRow, `"critical"`), `"version":null`, `"version":"8.4.3","versions":["8.4.5","8.4.3"]`, 1))
	if got, want := body(false, multi, base), `{"products":[{"branch":"8.4","minSeverity":"high","productSlug":"php","versions":["8.4.5","8.4.3"]}]}`; got != want {
		t.Errorf("versions: got %s want %s", got, want)
	}

	base.ManagementType, base.DigestInterval, base.DigestHour = types.StringUnknown(), types.StringUnknown(), types.Int64Unknown()
	base.DigestWeekday, base.DigestTimezone, base.ImmediateMinSeverity = types.Int64Unknown(), types.StringUnknown(), types.StringUnknown()
	base.ImmediateOnKev, base.NotifyIm = types.BoolUnknown(), types.BoolUnknown()
	if got, want := body(true, base, &cveMonitorModel{}),
		`{"customerId":3,"name":"n","products":[{"branch":"8.4","minSeverity":"high","productSlug":"php"}],"status":"active"}`; got != want {
		t.Errorf("create: got %s want %s", got, want)
	}
}

type cveMock struct {
	mu       sync.Mutex
	row      map[string]any
	failNext string
	patches  []map[string]any
	creates  []map[string]any
}

func (m *cveMock) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var in map[string]any
	_ = json.NewDecoder(r.Body).Decode(&in)
	reply := func(code int, v any) {
		w.WriteHeader(code)
		if v != nil {
			_ = json.NewEncoder(w).Encode(v)
		}
	}
	switch {
	case r.URL.Path == "/api/cve-products":
		reply(200, map[string]any{"total": 1, "page": 1, "perPage": 200, "items": []map[string]any{{
			"slug": "php", "name": "PHP", "vendor": "PHP Group", "category": "runtime", "source": "nvd",
			"supportsVersion": true, "branches": []map[string]any{{"key": "8.4", "label": "PHP 8.4"}}}}})
	case r.URL.Path == "/api/cve-monitors" && r.Method == http.MethodPost:
		if m.failNext == "409" && in["allowDuplicate"] != true {
			reply(409, map[string]any{"statusCode": 409, "data": map[string]any{"code": "monitorAlreadyExists", "existingPublicId": "22222222-2222-4222-8222-222222222222"}})
			return
		}
		if m.failNext == "403" {
			reply(403, map[string]any{"statusCode": 403, "statusMessage": "Monitor quota reached", "data": map[string]any{"code": "monitorQuotaReached"}})
			return
		}
		m.creates = append(m.creates, in)
		m.row = map[string]any{"id": 7, "publicId": "11111111-1111-4111-8111-111111111111", "organizationId": 1, "status": "active",
			"managementType": "managed", "digestInterval": "daily", "digestHour": 8, "digestWeekday": 1, "digestTimezone": "Europe/Berlin",
			"immediateMinSeverity": "critical", "immediateOnKev": true, "notifyIm": false}
		m.apply(in)
		reply(201, m.row)
	case isCveMonitorPath(r.URL.Path) && m.row == nil:
		reply(404, map[string]any{"statusCode": 404, "data": map[string]any{"code": "monitorNotFound"}})
	case isCveMonitorPath(r.URL.Path) && r.Method == http.MethodGet:
		reply(200, m.row)
	case isCveMonitorPath(r.URL.Path) && r.Method == http.MethodPatch:
		m.patches = append(m.patches, in)
		m.apply(in)
		reply(200, m.row)
	case isCveMonitorPath(r.URL.Path) && r.Method == http.MethodDelete:
		m.row = nil
		reply(204, nil)
	default:
		reply(500, map[string]any{"statusMessage": "unexpected " + r.Method + " " + r.URL.Path})
	}
}

func isCveMonitorPath(p string) bool {
	return p == "/api/cve-monitors/7" || p == "/api/cve-monitors/11111111-1111-4111-8111-111111111111"
}

func (m *cveMock) apply(in map[string]any) {
	for k, v := range in {
		if k == "products" {
			var out []map[string]any
			for _, p := range v.([]any) {
				e := p.(map[string]any)
				versions, _ := e["versions"].([]any)
				if v, ok := e["version"].(string); ok && versions == nil {
					versions = []any{v}
				}
				if versions == nil {
					versions = []any{}
				}
				var first any
				if len(versions) > 0 {
					first = versions[0]
				}
				out = append(out, map[string]any{"product": map[string]any{"slug": e["productSlug"]}, "branch": e["branch"],
					"version": first, "versions": versions, "minSeverity": e["minSeverity"]})
			}
			m.row["products"], m.row["productCount"], m.row["slots"] = out, len(out), 1
			continue
		}
		if k != "allowDuplicate" {
			m.row[k] = v
		}
	}
}

func cveMockConfig(body string) string {
	return fmt.Sprintf(`
terraform {
  required_providers {
    uptimeify = { source = "uptimeify/uptimeify" }
  }
}

resource "uptimeify_cve_monitor" "m" {
  customer_id = 3
%s
}

data "uptimeify_cve_products" "all" { search = "php" }
`, body)
}

// Mock acceptance: real CLI, in-process provider, httptest API. Proves create defaults, the
// PATCH of changed fields only, import and drift without an Uptimeify instance.
func TestAccCveMonitorMock(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("TF_ACC not set")
	}
	mock := &cveMock{}
	srv := httptest.NewServer(mock)
	t.Cleanup(srv.Close)
	t.Setenv("UPTIMEIFY_ENDPOINT", srv.URL)
	t.Setenv("UPTIMEIFY_API_TOKEN", "wsm_mock")
	const a, d = "uptimeify_cve_monitor.m", "data.uptimeify_cve_products.all"

	create := cveMockConfig(`  name = "n"
  allow_duplicate = true
  entry {
    product_slug = "php"
    branch       = "8.4"
  }`)
	update := cveMockConfig(`  name = "n2"
  digest_interval = "weekly"
  immediate_min_severity = "none"
  entry {
    product_slug = "php"
    branch       = "8.4"
    min_severity = "critical"
  }
  entry {
    product_slug = "php"
    branch       = "8.3"
  }`)
	versionsCfg := cveMockConfig(`  name = "n2"
  digest_interval = "weekly"
  immediate_min_severity = "none"
  entry {
    product_slug = "php"
    branch       = "8.4"
    versions     = ["8.4.5", "8.4.3"]
  }`)
	deprecatedCfg := cveMockConfig(`  name = "n2"
  digest_interval = "weekly"
  immediate_min_severity = "none"
  entry {
    product_slug = "php"
    branch       = "8.4"
    version      = "8.4.3"
  }`)
	set := func(v string) func() { return func() { mock.mu.Lock(); mock.failNext = v; mock.mu.Unlock() } }
	entryOnly := `  name = "n"
  entry { product_slug = "php" }`
	tfresource.Test(t, tfresource.TestCase{
		ProtoV6ProviderFactories: testAccProviders,
		Steps: []tfresource.TestStep{
			{Config: cveMockConfig(`  name = "n"
  entry { product_slug = "PHP" }`), PlanOnly: true, ExpectError: regexp.MustCompile(`lower-case catalog slug`)},
			{Config: cveMockConfig(`  name = "n"
  entry { product_slug = "php" }
  entry { product_slug = "php" }
  entry {
    product_slug = "php"
    branch       = " 8.4"
  }`), PlanOnly: true, ExpectError: regexp.MustCompile(`surrounding spaces`)},
			{Config: cveMockConfig(`  name = "n"
  entry {
    product_slug = "php"
    branch       = "8.4"
  }
  entry {
    product_slug = "php"
    branch       = "8.4"
    version      = "8.4.1"
  }`), PlanOnly: true, ExpectError: regexp.MustCompile(`Duplicate entry`)},
			{Config: cveMockConfig(`  name = "n"
  entry {
    product_slug = "php"
    version      = "8.4.1"
    versions     = ["8.4.1"]
  }`), PlanOnly: true, ExpectError: regexp.MustCompile(`versions`)},
			{Config: cveMockConfig(`  name = "n"
  entry {
    product_slug = "php"
    versions     = ["8.4.x"]
  }`), PlanOnly: true, ExpectError: regexp.MustCompile(`digits separated by dots`)},
			{Config: cveMockConfig(`  name = "n"
  entry {
    product_slug = "php"
    versions     = ["8.4.1", "8.4.1"]
  }`), PlanOnly: true, ExpectError: regexp.MustCompile(`unique|duplicate`)},
			{PreConfig: set("409"), Config: cveMockConfig(entryOnly), ExpectError: regexp.MustCompile(`monitorAlreadyExists|already|allow_duplicate`)},
			{PreConfig: set("403"), Config: cveMockConfig(entryOnly), ExpectError: regexp.MustCompile(`monitorQuotaReached|quota`)},
			{Config: cveMockConfig(`  name = "n"
  digest_hour = 24
  entry { product_slug = "php" }`), PlanOnly: true, ExpectError: regexp.MustCompile(`digest_hour`)},
			{PreConfig: set(""), Config: create, Check: tfresource.ComposeAggregateTestCheckFunc(
				tfresource.TestCheckResourceAttr(a, "id", "7"),
				tfresource.TestCheckResourceAttr(a, "status", "active"),
				tfresource.TestCheckResourceAttr(a, "digest_interval", "daily"),
				tfresource.TestCheckResourceAttr(a, "immediate_min_severity", "critical"),
				tfresource.TestCheckResourceAttr(a, "entry.#", "1"),
				tfresource.TestCheckTypeSetElemNestedAttrs(a, "entry.*", map[string]string{"product_slug": "php", "branch": "8.4", "min_severity": "high"}),
				tfresource.TestCheckResourceAttr(d, "products.0.slug", "php"),
				tfresource.TestCheckResourceAttr(d, "products.0.branches.0.key", "8.4"),
				func(*terraform.State) error {
					if len(mock.creates) != 1 || mock.creates[0]["allowDuplicate"] != true {
						return fmt.Errorf("create body: %v", mock.creates)
					}
					return nil
				},
			)},
			{Config: update, Check: tfresource.ComposeAggregateTestCheckFunc(
				tfresource.TestCheckResourceAttr(a, "digest_interval", "weekly"),
				tfresource.TestCheckResourceAttr(a, "immediate_min_severity", "none"),
				tfresource.TestCheckResourceAttr(a, "entry.#", "2"),
				func(*terraform.State) error {
					last := mock.patches[len(mock.patches)-1]
					for _, k := range []string{"customerId", "status", "digestHour", "digestTimezone", "immediateOnKev"} {
						if _, ok := last[k]; ok {
							return fmt.Errorf("unchanged field %s in PATCH %v", k, last)
						}
					}
					if v, ok := last["immediateMinSeverity"]; !ok || v != nil {
						return fmt.Errorf("immediateMinSeverity must be null: %v", last)
					}
					return nil
				},
			)},
			{Config: update, PlanOnly: true},
			{Config: versionsCfg, Check: tfresource.ComposeAggregateTestCheckFunc(
				tfresource.TestCheckTypeSetElemNestedAttrs(a, "entry.*", map[string]string{"branch": "8.4", "versions.#": "2", "versions.0": "8.4.5", "versions.1": "8.4.3"}),
				func(*terraform.State) error {
					p := mock.patches[len(mock.patches)-1]["products"].([]any)[0].(map[string]any)
					if _, ok := p["version"]; ok || len(p["versions"].([]any)) != 2 {
						return fmt.Errorf("PATCH entry: %v", p)
					}
					return nil
				},
			)},
			{Config: versionsCfg, PlanOnly: true},
			{Config: deprecatedCfg, Check: tfresource.TestCheckTypeSetElemNestedAttrs(a, "entry.*", map[string]string{"version": "8.4.3"})},
			{Config: deprecatedCfg, PlanOnly: true},
			{ResourceName: a, ImportState: true, ImportStateId: "7", ImportStateVerify: true,
				ImportStateVerifyIdentifierAttribute: "id", ImportStateVerifyIgnore: []string{"allow_duplicate"}},
			{ResourceName: a, ImportState: true, ImportStateId: "11111111-1111-4111-8111-111111111111",
				ImportStateCheck: func(st []*terraform.InstanceState) error {
					if len(st) != 1 || st[0].ID != "7" || st[0].Attributes["public_id"] != "11111111-1111-4111-8111-111111111111" {
						return fmt.Errorf("import by public id: %+v", st)
					}
					return nil
				}},
			{PreConfig: func() { mock.mu.Lock(); mock.row = nil; mock.mu.Unlock() }, Config: update, PlanOnly: true, ExpectNonEmptyPlan: true},
			{Config: update, Check: tfresource.TestCheckResourceAttr(a, "id", "7")},
		},
	})
}

// Real API: needs UPTIMEIFY_ACC_CVE_PRODUCT (a catalog slug of an application, e.g. php) and UPTIMEIFY_ACC_CVE_BRANCH.
func TestAccCveMonitor(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("TF_ACC not set")
	}
	slug, branch := os.Getenv("UPTIMEIFY_ACC_CVE_PRODUCT"), os.Getenv("UPTIMEIFY_ACC_CVE_BRANCH")
	if slug == "" || branch == "" {
		t.Skip("UPTIMEIFY_ACC_CVE_PRODUCT and UPTIMEIFY_ACC_CVE_BRANCH not set")
	}
	accPreCheck(t)
	customer, name := accCustomerName(t), accName("cve")
	const a = "uptimeify_cve_monitor.m"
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
	cfg := func(name, extra, entryExtra string) string {
		return monitorConfig(customer, "cve", fmt.Sprintf("  name = %q\n%s\n  entry {\n    product_slug = %q\n    branch = %q\n%s\n  }\n",
			name, extra, slug, branch, entryExtra))
	}
	create := cfg(name, "", "")
	update := cfg(name+"-2", "  digest_interval = \"weekly\"\n  immediate_min_severity = \"none\"\n  notify_im = true", `min_severity = "critical"`)

	tfresource.Test(t, tfresource.TestCase{
		PreCheck:                 func() { accPreCheck(t) },
		ProtoV6ProviderFactories: testAccProviders,
		CheckDestroy: func(*terraform.State) error {
			if _, err := accClient().GetCveMonitor(ctx, id); !client.IsNotFound(err) {
				return fmt.Errorf("CVE monitor %s still exists (err=%v)", id, err)
			}
			return nil
		},
		Steps: []tfresource.TestStep{
			{Config: create, Check: tfresource.ComposeAggregateTestCheckFunc(save,
				tfresource.TestCheckResourceAttr(a, "status", "active"),
				tfresource.TestCheckResourceAttr(a, "digest_interval", "daily"),
				tfresource.TestCheckResourceAttr(a, "slots", "1"),
				tfresource.TestCheckResourceAttrSet(a, "public_id"),
			)},
			{Config: update, Check: tfresource.ComposeAggregateTestCheckFunc(same,
				tfresource.TestCheckResourceAttr(a, "name", name+"-2"),
				tfresource.TestCheckResourceAttr(a, "digest_interval", "weekly"),
				tfresource.TestCheckResourceAttr(a, "immediate_min_severity", "none"),
				tfresource.TestCheckResourceAttr(a, "notify_im", "true"),
			)},
			{ResourceName: a, ImportState: true, ImportStateVerify: true},
			{
				PreConfig: func() {
					if err := accClient().DeleteCveMonitor(ctx, id); err != nil {
						t.Fatal(err)
					}
				},
				Config: update, PlanOnly: true, ExpectNonEmptyPlan: true,
			},
			{Config: update, Check: save},
		},
	})
}

func TestCveEntryVersionsMapping(t *testing.T) {
	ctx := context.Background()
	row := func(products string) *client.CveMonitor {
		var r client.CveMonitor
		raw := strings.Replace(fmt.Sprintf(cveRow, `null`), `"products":[{"product":{"slug":"php"},"branch":"8.4","version":null,"minSeverity":"high"}]`, `"products":[`+products+`]`, 1)
		if err := json.Unmarshal([]byte(raw), &r); err != nil {
			t.Fatal(err)
		}
		return &r
	}
	entryOf := func(m *cveMonitorModel) cveEntryModel {
		var es []cveEntryModel
		if d := m.Entry.ElementsAs(ctx, &es, false); d.HasError() || len(es) != 1 {
			t.Fatal(d, es)
		}
		return es[0]
	}
	prior := func(version types.String, versions types.List) types.Set {
		s, d := types.SetValueFrom(ctx, cveEntryType, []cveEntryModel{{ProductSlug: types.StringValue("php"), Branch: types.StringValue("8.4"),
			Version: version, Versions: versions, MinSeverity: types.StringValue("high")}})
		if d.HasError() {
			t.Fatal(d)
		}
		return s
	}
	one := `{"product":{"slug":"php"},"branch":"8.4","version":"8.4.3","versions":["8.4.3"],"minSeverity":"high"}`
	two := `{"product":{"slug":"php"},"branch":"8.4","version":"8.4.3","versions":["8.4.3","8.4.5"],"minSeverity":"high"}`
	none := `{"product":{"slug":"php"},"branch":"8.4","version":null,"versions":[],"minSeverity":"high"}`
	nullList := types.ListNull(types.StringType)

	m := &cveMonitorModel{Entry: prior(types.StringValue("8.4.3"), nullList)}
	m.fromAPI(ctx, row(one))
	if e := entryOf(m); e.Version.ValueString() != "8.4.3" || !e.Versions.IsNull() {
		t.Errorf("deprecated version must stay in version: %+v", e)
	}

	m = &cveMonitorModel{}
	m.fromAPI(ctx, row(one))
	if e := entryOf(m); !e.Version.IsNull() || len(e.Versions.Elements()) != 1 {
		t.Errorf("import must fill versions: %+v", e)
	}

	m = &cveMonitorModel{Entry: prior(types.StringValue("8.4.3"), nullList)}
	m.fromAPI(ctx, row(two))
	if e := entryOf(m); !e.Version.IsNull() || len(e.Versions.Elements()) != 2 {
		t.Errorf("drift to two versions must show in versions: %+v", e)
	}

	m = &cveMonitorModel{Entry: prior(types.StringNull(), nullList)}
	m.fromAPI(ctx, row(none))
	if e := entryOf(m); !e.Version.IsNull() || !e.Versions.IsNull() {
		t.Errorf("no versions must stay null: %+v", e)
	}

	m = &cveMonitorModel{Entry: prior(types.StringNull(), types.ListValueMust(types.StringType, []attr.Value{}))}
	m.fromAPI(ctx, row(none))
	if e := entryOf(m); e.Versions.IsNull() || len(e.Versions.Elements()) != 0 {
		t.Errorf("configured empty list must stay empty: %+v", e)
	}
}
