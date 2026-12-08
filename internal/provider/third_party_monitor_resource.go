package provider

import (
	"context"
	"regexp"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/uptimeify/terraform-provider-uptimeify/internal/client"
)

var (
	_ resource.ResourceWithConfigure   = &thirdPartyMonitorResource{}
	_ resource.ResourceWithImportState = &thirdPartyMonitorResource{}
)

type thirdPartyMonitorResource struct{ client *client.Client }

type thirdPartyMonitorModel struct {
	ID             types.String `tfsdk:"id"`
	PublicID       types.String `tfsdk:"public_id"`
	OrganizationID types.Int64  `tfsdk:"organization_id"`
	CustomerID     types.Int64  `tfsdk:"customer_id"`
	Name           types.String `tfsdk:"name"`
	Providers      types.Map    `tfsdk:"providers"`
	Status         types.String `tfsdk:"status"`
	ManagementType types.String `tfsdk:"management_type"`
	AllowDuplicate types.Bool   `tfsdk:"allow_duplicate"`
}

type thirdPartyProviderModel struct {
	ComponentIDs  types.Set `tfsdk:"component_ids"`
	AlertStatuses types.Set `tfsdk:"alert_statuses"`
}

var thirdPartyProviderType = types.ObjectType{AttrTypes: map[string]attr.Type{
	"component_ids":  types.SetType{ElemType: types.Int64Type},
	"alert_statuses": types.SetType{ElemType: types.StringType},
}}

func (m *thirdPartyMonitorModel) fromAPI(ctx context.Context, row *client.ThirdPartyMonitor) diag.Diagnostics {
	m.ID = types.StringValue(strconv.FormatInt(row.ID, 10))
	m.PublicID = types.StringValue(row.PublicID)
	m.OrganizationID = types.Int64Value(row.OrganizationID)
	m.CustomerID = types.Int64Value(row.CustomerID)
	m.Name = types.StringValue(row.Name)
	m.Status = types.StringValue(row.Status)
	m.ManagementType = types.StringValue(row.ManagementType)
	var diags diag.Diagnostics
	entries := map[string]thirdPartyProviderModel{}
	for _, p := range row.Providers {
		e := thirdPartyProviderModel{ComponentIDs: types.SetNull(types.Int64Type)}
		var d diag.Diagnostics
		if len(p.ComponentIDs) > 0 {
			e.ComponentIDs, d = types.SetValueFrom(ctx, types.Int64Type, p.ComponentIDs)
			diags.Append(d...)
		}
		e.AlertStatuses, d = types.SetValueFrom(ctx, types.StringType, append([]string{}, p.AlertStatuses...))
		diags.Append(d...)
		entries[p.Provider.Slug] = e
	}
	var d diag.Diagnostics
	m.Providers, d = types.MapValueFrom(ctx, thirdPartyProviderType, entries)
	diags.Append(d...)
	return diags
}

// body holds the POST body (b.create) or the changed keys of a PATCH.
func (m *thirdPartyMonitorModel) body(ctx context.Context, create bool, prior *thirdPartyMonitorModel) (map[string]any, diag.Diagnostics) {
	b := newBody(create)
	b.put("customerId", m.CustomerID, prior.CustomerID, m.CustomerID.ValueInt64())
	b.put("name", m.Name, prior.Name, m.Name.ValueString())
	b.put("status", m.Status, prior.Status, m.Status.ValueString())
	b.put("managementType", m.ManagementType, prior.ManagementType, m.ManagementType.ValueString())

	var diags diag.Diagnostics
	if b.changed(m.Providers, prior.Providers) {
		entries := map[string]thirdPartyProviderModel{}
		diags.Append(m.Providers.ElementsAs(ctx, &entries, false)...)
		list := []map[string]any{}
		for slug, e := range entries {
			ids, statuses := []int64{}, []string{}
			diags.Append(e.ComponentIDs.ElementsAs(ctx, &ids, false)...)
			diags.Append(e.AlertStatuses.ElementsAs(ctx, &statuses, false)...)
			if ids == nil {
				ids = []int64{}
			}
			list = append(list, map[string]any{"providerSlug": slug, "componentIds": ids, "alertStatuses": statuses})
		}
		b.body["providers"] = list
	}
	return b.body, diags
}

func NewThirdPartyMonitorResource() resource.Resource { return &thirdPartyMonitorResource{} }

func (r *thirdPartyMonitorResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_third_party_monitor"
}

func (r *thirdPartyMonitorResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		Description: "A third-party monitor: alerts when a provider the customer depends on (payment, hosting, mail) reports a " +
			"problem on its own status page. Uptimeify does not measure these providers; the monitor shows what they report and " +
			"never counts towards uptime or SLA figures. One monitor can watch many providers: an active monitor takes one quota " +
			"slot per 10 providers or part thereof (1 to 10 = 1, 11 to 20 = 2). Import with the numeric id or the public id.",
		Attributes: map[string]schema.Attribute{
			"id":        schema.StringAttribute{Computed: true, PlanModifiers: keep, Description: "Numeric monitor id."},
			"public_id": schema.StringAttribute{Computed: true, PlanModifiers: keep, Description: "Public UUID of the monitor."},
			"organization_id": schema.Int64Attribute{Computed: true,
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()}},
			"customer_id": schema.Int64Attribute{Required: true, Validators: []validator.Int64{int64validator.AtLeast(1)},
				Description: "Customer the monitor belongs to. Changing it moves the monitor to another customer of the same organization in place."},
			"name": schema.StringAttribute{Required: true, Description: "Display name, 1 to 255 characters, no surrounding spaces.",
				Validators: []validator.String{stringvalidator.LengthBetween(1, 255), trimmedText}},
			"providers": schema.MapNestedAttribute{
				Required: true,
				Description: "The watched providers, keyed by their slug in the status catalog (`GET /api/public/dependencies`), e.g. " +
					"`github`. At least one. Removing a provider resolves its open incident without an all-clear notification.",
				Validators: []validator.Map{mapvalidator.SizeAtLeast(1), mapvalidator.KeysAre(
					stringvalidator.LengthBetween(1, 200),
					stringvalidator.RegexMatches(regexp.MustCompile(`^[^\sA-Z]+$`), "must be a lower-case provider slug"))},
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"component_ids": schema.SetAttribute{ElementType: types.Int64Type, Optional: true,
						Description: "Only these components of the provider (`components[].id` of `GET /api/public/dependencies/{slug}`). Unset = the whole provider.",
						Validators:  []validator.Set{setvalidator.SizeBetween(1, 500), setvalidator.ValueInt64sAre(int64validator.AtLeast(1))}},
					"alert_statuses": schema.SetAttribute{ElementType: types.StringType, Optional: true, Computed: true,
						Default: setdefault.StaticValue(types.SetValueMust(types.StringType,
							[]attr.Value{types.StringValue("partial_outage"), types.StringValue("major_outage")})),
						Description: "Reported statuses that raise an alert: `degraded`, `partial_outage`, `major_outage`, `maintenance`. " +
							"Defaults to `partial_outage` and `major_outage`; an empty set never alerts.",
						Validators: []validator.Set{setvalidator.ValueStringsAre(
							stringvalidator.OneOf("degraded", "partial_outage", "major_outage", "maintenance"))}},
				}},
			},
			"status": schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString("active"),
				Description: "`active` (counts against the monitor quota) or `disabled`. Defaults to `active`.",
				Validators:  []validator.String{stringvalidator.OneOf("active", "disabled")}},
			"management_type": schema.StringAttribute{Optional: true, Computed: true, PlanModifiers: keep,
				Description: managementTypeDesc, Validators: []validator.String{monitorManagementTypes}},
			"allow_duplicate": schema.BoolAttribute{Optional: true, WriteOnly: true,
				Description: "Create the monitor even if the customer already watches one of these providers in another monitor. " +
					"Without it the create fails with 409 `monitorAlreadyExists`. Sent with create only."},
		},
	}
}

func (r *thirdPartyMonitorResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if c, ok := req.ProviderData.(*client.Client); ok {
		r.client = c
	}
}

func (r *thirdPartyMonitorResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, cfg thirdPartyMonitorModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body, d := plan.body(ctx, true, &thirdPartyMonitorModel{})
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}
	if cfg.AllowDuplicate.ValueBool() {
		body["allowDuplicate"] = true
	}
	row, err := r.client.CreateThirdPartyMonitor(ctx, body)
	if err != nil {
		resp.Diagnostics.AddError("Creating third-party monitor failed", createErrorDetail(err, "uptimeify_third_party_monitor"))
		return
	}
	resp.Diagnostics.Append(plan.fromAPI(ctx, row)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *thirdPartyMonitorResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state thirdPartyMonitorModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	row, err := r.client.GetThirdPartyMonitor(ctx, state.ID.ValueString())
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Reading third-party monitor failed", err.Error())
		return
	}
	resp.Diagnostics.Append(state.fromAPI(ctx, row)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *thirdPartyMonitorResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state thirdPartyMonitorModel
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
	row, err := r.client.UpdateThirdPartyMonitor(ctx, state.ID.ValueString(), patch)
	if err != nil {
		resp.Diagnostics.AddError("Updating third-party monitor failed", err.Error())
		return
	}
	resp.Diagnostics.Append(plan.fromAPI(ctx, row)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *thirdPartyMonitorResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state thirdPartyMonitorModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteThirdPartyMonitor(ctx, state.ID.ValueString()); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Deleting third-party monitor failed", err.Error())
	}
}

func (r *thirdPartyMonitorResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
