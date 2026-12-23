package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	rschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	tfresource "github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/uptimeify/terraform-provider-uptimeify/internal/client"
)

// lowercasingUsersAPI stores login addresses in lower case, like POST /api/users does.
type lowercasingUsersAPI struct {
	mu                       sync.Mutex
	users                    map[string]string
	posts, patches, failures int
}

func (a *lowercasingUsersAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	id := strings.TrimPrefix(r.URL.Path, "/api/users/")
	user := func(id string) map[string]any {
		return map[string]any{"id": id, "email": a.users[id], "name": "", "role": "editor", "isActive": true,
			"createdAt": "t", "customerAccess": []any{}, "language": nil}
	}
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/api/users":
		var in client.UserCreate
		_ = json.NewDecoder(r.Body).Decode(&in)
		a.posts++
		id = fmt.Sprintf("u%d", a.posts)
		a.users[id] = strings.ToLower(in.Email)
		_ = json.NewEncoder(w).Encode(map[string]any{"user": map[string]any{"id": id}})
	case a.users[id] == "":
		w.WriteHeader(http.StatusNotFound)
	case r.Method == http.MethodGet:
		_ = json.NewEncoder(w).Encode(user(id))
	case r.Method == http.MethodPatch:
		a.patches++
		_ = json.NewEncoder(w).Encode(map[string]any{"user": user(id)})
	case r.Method == http.MethodDelete:
		delete(a.users, id)
		_, _ = w.Write([]byte(`{}`))
	default:
		a.failures++
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

// Unit: the API answers in lower case; the state keeps the configured spelling and nothing is sent.
func TestOrgUserEmailCaseIsNoChange(t *testing.T) {
	api := &lowercasingUsersAPI{users: map[string]string{"u1": "ops@example.test"}}
	srv := httptest.NewServer(api)
	defer srv.Close()
	ctx := context.Background()
	r := &orgUserResource{client: client.New(srv.URL, "wsm_test", "test")}
	var sch resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &sch)
	model := func(email string) *orgUserModel {
		return &orgUserModel{ID: types.StringValue("u1"), Email: types.StringValue(email), Role: types.StringValue("editor"),
			IsActive: types.BoolValue(true), CustomerIDs: types.SetValueMust(types.Int64Type, []attr.Value{})}
	}
	emailOf := func(s tfsdk.State) string {
		var v types.String
		s.GetAttribute(ctx, path.Root("email"), &v)
		return v.ValueString()
	}

	state := tfsdk.State{Schema: sch.Schema}
	state.Set(ctx, model("Ops@Example.test"))
	read := resource.ReadResponse{State: state}
	r.Read(ctx, resource.ReadRequest{State: state}, &read)
	if read.Diagnostics.HasError() || emailOf(read.State) != "Ops@Example.test" {
		t.Fatalf("read: email %q, diags %v", emailOf(read.State), read.Diagnostics)
	}

	state.Set(ctx, model("ops@example.test"))
	plan := tfsdk.Plan{Schema: sch.Schema}
	plan.Set(ctx, model("Ops@Example.test"))
	upd := resource.UpdateResponse{State: state}
	r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, &upd)
	if upd.Diagnostics.HasError() || emailOf(upd.State) != "Ops@Example.test" || api.patches != 0 {
		t.Fatalf("update: email %q, patches %d, diags %v", emailOf(upd.State), api.patches, upd.Diagnostics)
	}

	for to, want := range map[string]bool{"Ops@Example.test": false, "other@example.test": true} {
		plan.Set(ctx, model(to))
		req := planmodifier.StringRequest{Path: path.Root("email"), State: state, Plan: plan,
			StateValue: types.StringValue("ops@example.test"), PlanValue: types.StringValue(to), ConfigValue: types.StringValue(to)}
		resp := planmodifier.StringResponse{PlanValue: req.PlanValue}
		for _, m := range sch.Schema.Attributes["email"].(rschema.StringAttribute).PlanModifiers {
			m.PlanModifyString(ctx, req, &resp)
		}
		if resp.RequiresReplace != want {
			t.Fatalf("ops@example.test -> %s: replace %v, want %v", to, resp.RequiresReplace, want)
		}
	}
}

// Acceptance: the same through the real CLI, against the lowercasing API above.
func TestAccOrgUserEmailCase(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("TF_ACC not set")
	}
	api := &lowercasingUsersAPI{users: map[string]string{}}
	srv := httptest.NewServer(api)
	defer srv.Close()
	t.Setenv("UPTIMEIFY_ENDPOINT", srv.URL)
	t.Setenv("UPTIMEIFY_API_TOKEN", "wsm_test")

	const addr = "uptimeify_user.u"
	cfg := func(email string) string {
		return imProviderBlock() + fmt.Sprintf("\nresource \"uptimeify_user\" \"u\" {\n  email = %q\n  role  = \"editor\"\n}\n", email)
	}
	action := func(a plancheck.ResourceActionType) tfresource.ConfigPlanChecks {
		return tfresource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(addr, a)}}
	}
	invited := func(n int) tfresource.TestCheckFunc {
		return func(*terraform.State) error {
			if api.posts != n || api.patches != 0 || api.failures != 0 {
				return fmt.Errorf("invitations %d (want %d), patches %d, unexpected calls %d", api.posts, n, api.patches, api.failures)
			}
			return nil
		}
	}
	tfresource.Test(t, tfresource.TestCase{
		ProtoV6ProviderFactories: testAccProviders,
		Steps: []tfresource.TestStep{
			{Config: cfg("Ops@Example.test"), Check: tfresource.ComposeAggregateTestCheckFunc(invited(1),
				tfresource.TestCheckResourceAttr(addr, "email", "Ops@Example.test"))},
			{Config: cfg("ops@example.test"), ConfigPlanChecks: action(plancheck.ResourceActionUpdate), Check: invited(1)},
			{Config: cfg("OPS@example.test"), ConfigPlanChecks: action(plancheck.ResourceActionUpdate), Check: invited(1)},
			{Config: cfg("OPS@example.test"), ConfigPlanChecks: action(plancheck.ResourceActionNoop), Check: invited(1)},
			{Config: cfg("other@example.test"), ConfigPlanChecks: action(plancheck.ResourceActionReplace), Check: invited(2)},
		},
	})
}
