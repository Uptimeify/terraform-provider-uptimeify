package provider

import (
	"context"
	"regexp"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/uptimeify/terraform-provider-uptimeify/internal/client"
)

var (
	_ resource.ResourceWithConfigure   = &cveMonitorResource{}
	_ resource.ResourceWithImportState = &cveMonitorResource{}

	_ resource.ResourceWithValidateConfig = &cveMonitorResource{}
)

var cveSlug = stringvalidator.RegexMatches(regexp.MustCompile(`^[a-z0-9][a-z0-9._+-]*$`), "must be a lower-case catalog slug without surrounding spaces")

var cveVersion = stringvalidator.RegexMatches(regexp.MustCompile(`^[0-9]+(\.[0-9]+)*$`), "must be digits separated by dots, e.g. 8.4.3")

// immediateOff is the attribute value for the API's immediateMinSeverity null.
const immediateOff = "none"

type cveMonitorResource struct{ client *client.Client }

type cveMonitorModel struct {
	ID                   types.String `tfsdk:"id"`
	PublicID             types.String `tfsdk:"public_id"`
	OrganizationID       types.Int64  `tfsdk:"organization_id"`
	CustomerID           types.Int64  `tfsdk:"customer_id"`
	Name                 types.String `tfsdk:"name"`
	Entry                types.Set    `tfsdk:"entry"`
	Status               types.String `tfsdk:"status"`
	ManagementType       types.String `tfsdk:"management_type"`
	DigestInterval       types.String `tfsdk:"digest_interval"`
	DigestHour           types.Int64  `tfsdk:"digest_hour"`
	DigestWeekday        types.Int64  `tfsdk:"digest_weekday"`
	DigestTimezone       types.String `tfsdk:"digest_timezone"`
	ImmediateMinSeverity types.String `tfsdk:"immediate_min_severity"`
	ImmediateOnKev       types.Bool   `tfsdk:"immediate_on_kev"`
	NotifyIm             types.Bool   `tfsdk:"notify_im"`
	ProductCount         types.Int64  `tfsdk:"product_count"`
	Slots                types.Int64  `tfsdk:"slots"`
	AllowDuplicate       types.Bool   `tfsdk:"allow_duplicate"`
}

type cveEntryModel struct {
	ProductSlug types.String `tfsdk:"product_slug"`
	Branch      types.String `tfsdk:"branch"`
	Version     types.String `tfsdk:"version"`
	Versions    types.List   `tfsdk:"versions"`
	MinSeverity types.String `tfsdk:"min_severity"`
}

var cveEntryType = types.ObjectType{AttrTypes: map[string]attr.Type{
	"product_slug": types.StringType,
	"branch":       types.StringType,
	"version":      types.StringType,
	"versions":     types.ListType{ElemType: types.StringType},
	"min_severity": types.StringType,
}}

func optString(s *string) types.String {
	if s == nil {
		return types.StringNull()
	}
	return types.StringValue(*s)
}

func (m *cveMonitorModel) fromAPI(ctx context.Context, row *client.CveMonitor) diag.Diagnostics {
	m.ID = types.StringValue(strconv.FormatInt(row.ID, 10))
	m.PublicID = types.StringValue(row.PublicID)
	m.OrganizationID = types.Int64Value(row.OrganizationID)
	m.CustomerID = types.Int64Value(row.CustomerID)
	m.Name = types.StringValue(row.Name)
	m.Status = types.StringValue(row.Status)
	m.ManagementType = types.StringValue(row.ManagementType)
	m.DigestInterval = types.StringValue(row.DigestInterval)
	m.DigestHour = types.Int64Value(row.DigestHour)
	m.DigestWeekday = types.Int64Value(row.DigestWeekday)
	m.DigestTimezone = types.StringValue(row.DigestTimezone)
	m.ImmediateMinSeverity = types.StringValue(immediateOff)
	if row.ImmediateMinSeverity != nil {
		m.ImmediateMinSeverity = types.StringValue(*row.ImmediateMinSeverity)
	}
	m.ImmediateOnKev = types.BoolValue(row.ImmediateOnKev)
	m.NotifyIm = types.BoolValue(row.NotifyIm)
	m.ProductCount = types.Int64Value(row.ProductCount)
	m.Slots = types.Int64Value(row.Slots)
	var diags diag.Diagnostics
	prior := map[string]cveEntryModel{}
	if !m.Entry.IsNull() && !m.Entry.IsUnknown() {
		var old []cveEntryModel
		diags.Append(m.Entry.ElementsAs(ctx, &old, false)...)
		for _, e := range old {
			prior[cveEntryKey(e.ProductSlug.ValueString(), optStringPtr(e.Branch))] = e
		}
	}
	entries := make([]cveEntryModel, 0, len(row.Products))
	for _, p := range row.Products {
		e := cveEntryModel{ProductSlug: types.StringValue(p.Product.Slug), Branch: optString(p.Branch),
			Version: types.StringNull(), Versions: types.ListNull(types.StringType), MinSeverity: types.StringValue(p.MinSeverity)}
		versions := p.Versions
		if len(versions) == 0 && p.Version != nil {
			versions = []string{*p.Version}
		}
		old, had := prior[cveEntryKey(p.Product.Slug, p.Branch)]
		switch {
		case len(versions) == 0:
			if had && !old.Versions.IsNull() && !old.Versions.IsUnknown() {
				e.Versions = types.ListValueMust(types.StringType, []attr.Value{})
			}
		case len(versions) == 1 && had && !old.Version.IsNull() && old.Versions.IsNull():
			e.Version = types.StringValue(versions[0])
		default:
			vals := make([]attr.Value, len(versions))
			for i, v := range versions {
				vals[i] = types.StringValue(v)
			}
			e.Versions = types.ListValueMust(types.StringType, vals)
		}
		entries = append(entries, e)
	}
	var d diag.Diagnostics
	m.Entry, d = types.SetValueFrom(ctx, cveEntryType, entries)
	diags.Append(d...)
	return diags
}

func optStringPtr(s types.String) *string {
	if s.IsNull() || s.IsUnknown() {
		return nil
	}
	v := s.ValueString()
	return &v
}

func cveEntryKey(slug string, branch *string) string {
	if branch == nil {
		return slug + "\x00-"
	}
	return slug + "\x00+" + *branch
}

func (m *cveMonitorModel) body(ctx context.Context, create bool, prior *cveMonitorModel) (map[string]any, diag.Diagnostics) {
	b := newBody(create)
	b.put("customerId", m.CustomerID, prior.CustomerID, m.CustomerID.ValueInt64())
	b.put("name", m.Name, prior.Name, m.Name.ValueString())
	b.put("status", m.Status, prior.Status, m.Status.ValueString())
	b.put("managementType", m.ManagementType, prior.ManagementType, m.ManagementType.ValueString())
	b.put("digestInterval", m.DigestInterval, prior.DigestInterval, m.DigestInterval.ValueString())
	b.put("digestHour", m.DigestHour, prior.DigestHour, m.DigestHour.ValueInt64())
	b.put("digestWeekday", m.DigestWeekday, prior.DigestWeekday, m.DigestWeekday.ValueInt64())
	b.put("digestTimezone", m.DigestTimezone, prior.DigestTimezone, m.DigestTimezone.ValueString())
	if b.changed(m.ImmediateMinSeverity, prior.ImmediateMinSeverity) {
		if m.ImmediateMinSeverity.ValueString() == immediateOff {
			b.body["immediateMinSeverity"] = nil
		} else {
			b.body["immediateMinSeverity"] = m.ImmediateMinSeverity.ValueString()
		}
	}
	b.put("immediateOnKev", m.ImmediateOnKev, prior.ImmediateOnKev, m.ImmediateOnKev.ValueBool())
	b.put("notifyIm", m.NotifyIm, prior.NotifyIm, m.NotifyIm.ValueBool())

	var diags diag.Diagnostics
	if b.changed(m.Entry, prior.Entry) {
		var entries []cveEntryModel
		diags.Append(m.Entry.ElementsAs(ctx, &entries, false)...)
		list := make([]map[string]any, 0, len(entries))
		for _, e := range entries {
			item := map[string]any{"productSlug": e.ProductSlug.ValueString(), "minSeverity": e.MinSeverity.ValueString()}
			if !e.Branch.IsNull() {
				item["branch"] = e.Branch.ValueString()
			}
			if !e.Versions.IsNull() && !e.Versions.IsUnknown() {
				var vs []string
				diags.Append(e.Versions.ElementsAs(ctx, &vs, false)...)
				if vs == nil {
					vs = []string{}
				}
				item["versions"] = vs
			} else if !e.Version.IsNull() {
				item["version"] = e.Version.ValueString()
			}
			list = append(list, item)
		}
		b.body["products"] = list
	}
	return b.body, diags
}

func NewCveMonitorResource() resource.Resource { return &cveMonitorResource{} }

func (r *cveMonitorResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_cve_monitor"
}

func (r *cveMonitorResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	keepS := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	keepI := []planmodifier.Int64{int64planmodifier.UseStateForUnknown()}
	keepB := []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()}
	severity := stringvalidator.OneOf("low", "medium", "high", "critical")
	resp.Schema = schema.Schema{
		Description: "A CVE monitor: Uptimeify reports newly published vulnerabilities (NVD, OSV, CISA KEV) for the " +
			"software products the customer runs, picked from a catalog (`uptimeify_cve_products`), e.g. PHP 8.4, nginx or " +
			"Debian 13. It does not scan the customer's systems and never counts towards uptime or SLA figures. An active monitor " +
			"takes max(1, ceil(products / 10)) quota slots (1 to 10 products = 1, 11 to 20 = 2); a full quota fails the create " +
			"with 403. Import with the numeric id or the public id.",
		Attributes: map[string]schema.Attribute{
			"id":              schema.StringAttribute{Computed: true, PlanModifiers: keepS, Description: "Numeric monitor id."},
			"public_id":       schema.StringAttribute{Computed: true, PlanModifiers: keepS, Description: "Public UUID of the monitor."},
			"organization_id": schema.Int64Attribute{Computed: true, PlanModifiers: keepI},
			"customer_id": schema.Int64Attribute{Required: true, Validators: []validator.Int64{int64validator.AtLeast(1)},
				Description: "Customer the monitor belongs to. Changing it moves the monitor to another customer of the same organization in place."},
			"name": schema.StringAttribute{Required: true, Description: "Display name, 1 to 255 characters, no surrounding spaces.",
				Validators: []validator.String{stringvalidator.LengthBetween(1, 255), trimmedText}},
			"status": schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString("active"),
				Description: "`active` (counts against the monitor quota) or `disabled` (not evaluated, no quota). Defaults to `active`.",
				Validators:  []validator.String{stringvalidator.OneOf("active", "disabled")}},
			"management_type": schema.StringAttribute{Optional: true, Computed: true, PlanModifiers: keepS,
				Description: managementTypeDesc, Validators: []validator.String{monitorManagementTypes}},
			"digest_interval": schema.StringAttribute{Optional: true, Computed: true, PlanModifiers: keepS,
				Description: "How advisories are mailed: `daily` (default on create; removing the attribute keeps the current value) or `weekly` send one summary at `digest_hour`; `immediate` " +
					"sends every reported advisory on its own. The API also knows `hourly`, `every_3_hours` and `every_12_hours` " +
					"once the release that adds them is deployed on your instance; the value is passed through unchecked."},
			"digest_hour": schema.Int64Attribute{Optional: true, Computed: true, PlanModifiers: keepI,
				Description: "Hour (0 to 23) of the summary mail in `digest_timezone`. Defaults to 8 on create; removing the attribute keeps the current value.",
				Validators:  []validator.Int64{int64validator.Between(0, 23)}},
			"digest_weekday": schema.Int64Attribute{Optional: true, Computed: true, PlanModifiers: keepI,
				Description: "Weekday of the weekly summary, ISO: 1 = Monday to 7 = Sunday. Defaults to 1 on create; removing the attribute keeps the current value.",
				Validators:  []validator.Int64{int64validator.Between(1, 7)}},
			"digest_timezone": schema.StringAttribute{Optional: true, Computed: true, PlanModifiers: keepS,
				Description: "IANA time zone for `digest_hour`. Defaults to `Europe/Berlin` on create; removing the attribute keeps the current value.",
				Validators:  []validator.String{stringvalidator.LengthBetween(1, 64)}},
			"immediate_min_severity": schema.StringAttribute{Optional: true, Computed: true, PlanModifiers: keepS,
				Description: "Advisories at or above this severity (`low`, `medium`, `high`, `critical`) are sent right away, once. " +
					"Defaults to `critical` on create; `none` turns it off. Removing the attribute keeps the current value.",
				Validators: []validator.String{stringvalidator.OneOf("low", "medium", "high", "critical", immediateOff)}},
			"immediate_on_kev": schema.BoolAttribute{Optional: true, Computed: true, PlanModifiers: keepB,
				Description: "Send advisories on the CISA list of actively exploited vulnerabilities right away. Defaults to true on create; removing the attribute keeps the current value."},
			"notify_im": schema.BoolAttribute{Optional: true, Computed: true, PlanModifiers: keepB,
				Description: "Also raise an event in Incident Management for every advisory that is sent right away. Defaults to false on create; removing the attribute keeps the current value."},
			"product_count": schema.Int64Attribute{Computed: true, Description: "Number of entries."},
			"slots":         schema.Int64Attribute{Computed: true, Description: "Quota slots the monitor takes (0 when disabled)."},
			"allow_duplicate": schema.BoolAttribute{Optional: true, WriteOnly: true,
				Description: "Create the monitor even if the customer already has a CVE monitor with one of these products and branches. " +
					"Without it the create fails with 409 `monitorAlreadyExists`. Sent with create only."},
		},
		Blocks: map[string]schema.Block{
			"entry": schema.SetNestedBlock{
				Description: "A watched product, at least one, at most 200. The same product may appear once per branch. " +
					"Entries that stay (same product and branch) keep their findings; removed entries lose theirs without a notification; " +
					"a changed `versions` or `min_severity` makes the entry start over (findings of the last 30 days are recorded without a notification).",
				Validators: []validator.Set{setvalidator.SizeBetween(1, 200)},
				NestedObject: schema.NestedBlockObject{Attributes: map[string]schema.Attribute{
					"product_slug": schema.StringAttribute{Required: true, Validators: []validator.String{stringvalidator.LengthBetween(1, 200), cveSlug},
						Description: "Slug of a catalog product, see the data source `uptimeify_cve_products`."},
					"branch": schema.StringAttribute{Optional: true, Validators: []validator.String{stringvalidator.LengthBetween(1, 50), trimmedText},
						Description: "One of the branches the product offers: a version prefix for applications (`8.4`), a release for distributions (`13`). Unset = every branch."},
					"version": schema.StringAttribute{Optional: true, DeprecationMessage: "Use `versions` instead; `version = \"8.4.3\"` equals `versions = [\"8.4.3\"]`.",
						Validators: []validator.String{stringvalidator.LengthBetween(1, 50), trimmedText,
							stringvalidator.ConflictsWith(path.MatchRelative().AtParent().AtName("versions"))},
						Description: "Deprecated, use `versions`. Exact version, digits separated by dots (`8.4.3`). Applications only. Cannot be combined with `versions`."},
					"versions": schema.ListAttribute{Optional: true, ElementType: types.StringType,
						Validators: []validator.List{listvalidator.SizeAtMost(20), listvalidator.UniqueValues(),
							listvalidator.ValueStringsAre(stringvalidator.LengthBetween(1, 50), cveVersion)},
						Description: "Exact versions, at most 20, each digits separated by dots (`8.4.3`), inside `branch`. Applications only: then only advisories whose " +
							"affected range contains at least one of them are reported. Order is kept; each version may appear once. " +
							"Unset or empty = no version check. Distributions answer 400 `versionNotSupported`."},
					"min_severity": schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString("high"),
						Description: "Lowest severity reported for this product: `low`, `medium`, `high` or `critical`. Defaults to `high`. Advisories without a severity are always reported.",
						Validators:  []validator.String{severity}},
				}},
			},
		},
	}
}

func (r *cveMonitorResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if c, ok := req.ProviderData.(*client.Client); ok {
		r.client = c
	}
}

func (r *cveMonitorResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, cfg cveMonitorModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body, d := plan.body(ctx, true, &cveMonitorModel{})
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}
	if cfg.AllowDuplicate.ValueBool() {
		body["allowDuplicate"] = true
	}
	row, err := r.client.CreateCveMonitor(ctx, body)
	if err != nil {
		resp.Diagnostics.AddError("Creating CVE monitor failed", createErrorDetail(err, "uptimeify_cve_monitor"))
		return
	}
	resp.Diagnostics.Append(plan.fromAPI(ctx, row)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *cveMonitorResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state cveMonitorModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	row, err := r.client.GetCveMonitor(ctx, state.ID.ValueString())
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Reading CVE monitor failed", err.Error())
		return
	}
	resp.Diagnostics.Append(state.fromAPI(ctx, row)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *cveMonitorResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state cveMonitorModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	patch, d := plan.body(ctx, false, &state)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}
	row, err := r.client.UpdateCveMonitor(ctx, state.ID.ValueString(), patch)
	if err != nil {
		resp.Diagnostics.AddError("Updating CVE monitor failed", err.Error())
		return
	}
	resp.Diagnostics.Append(plan.fromAPI(ctx, row)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *cveMonitorResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state cveMonitorModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteCveMonitor(ctx, state.ID.ValueString()); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Deleting CVE monitor failed", err.Error())
	}
}

func (r *cveMonitorResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *cveMonitorResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var set types.Set
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("entry"), &set)...)
	if resp.Diagnostics.HasError() || set.IsUnknown() || set.IsNull() {
		return
	}
	var entries []cveEntryModel
	resp.Diagnostics.Append(set.ElementsAs(ctx, &entries, false)...)
	seen := map[string]bool{}
	for _, e := range entries {
		if e.ProductSlug.IsUnknown() || e.Branch.IsUnknown() {
			continue
		}
		key := e.ProductSlug.ValueString() + "\x00" + e.Branch.ValueString() + "\x00" + strconv.FormatBool(e.Branch.IsNull())
		if seen[key] {
			resp.Diagnostics.AddAttributeError(path.Root("entry"), "Duplicate entry",
				"Two entry blocks name product "+e.ProductSlug.ValueString()+" with the same branch; use one entry per product and branch.")
		}
		seen[key] = true
	}
}
