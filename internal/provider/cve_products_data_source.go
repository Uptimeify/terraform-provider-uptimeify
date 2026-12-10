package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/uptimeify/terraform-provider-uptimeify/internal/client"
)

var _ datasource.DataSourceWithConfigure = &cveProductsDataSource{}

type cveProductsDataSource struct{ client *client.Client }

type cveProductBranchModel struct {
	Key   types.String `tfsdk:"key"`
	Label types.String `tfsdk:"label"`
}

type cveProductModel struct {
	Slug            types.String            `tfsdk:"slug"`
	Name            types.String            `tfsdk:"name"`
	Vendor          types.String            `tfsdk:"vendor"`
	Category        types.String            `tfsdk:"category"`
	Source          types.String            `tfsdk:"source"`
	SupportsVersion types.Bool              `tfsdk:"supports_version"`
	Branches        []cveProductBranchModel `tfsdk:"branches"`
}

type cveProductsModel struct {
	ID       types.String      `tfsdk:"id"`
	Search   types.String      `tfsdk:"search"`
	Category types.String      `tfsdk:"category"`
	Products []cveProductModel `tfsdk:"products"`
}

func NewCveProductsDataSource() datasource.DataSource { return &cveProductsDataSource{} }

func (d *cveProductsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_cve_products"
}

func (d *cveProductsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "The catalog of software products a `uptimeify_cve_monitor` can watch (`GET /api/cve-products`), all pages.",
		Attributes: map[string]schema.Attribute{
			"id":     schema.StringAttribute{Computed: true, Description: "Always `cve-products`."},
			"search": schema.StringAttribute{Optional: true, Description: "Only products whose product or vendor name matches."},
			"category": schema.StringAttribute{Optional: true,
				Description: "Only this category, for example `runtime`, `webserver`, `database`, `application` or `distribution`."},
			"products": schema.ListNestedAttribute{Computed: true, Description: "The matching products, in the order of the API.",
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"slug":     schema.StringAttribute{Computed: true, Description: "Use as `product_slug` of an `entry`."},
					"name":     schema.StringAttribute{Computed: true},
					"vendor":   schema.StringAttribute{Computed: true},
					"category": schema.StringAttribute{Computed: true},
					"source": schema.StringAttribute{Computed: true,
						Description: "`nvd` = application, reported per CVE. `osv` = distribution, reported per security advisory."},
					"supports_version": schema.BoolAttribute{Computed: true, Description: "false for distributions: no exact `version`."},
					"branches": schema.ListNestedAttribute{Computed: true,
						Description: "Branches you can pick (`key` is the value for `branch`). Empty = the product has no branch list.",
						NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
							"key":   schema.StringAttribute{Computed: true},
							"label": schema.StringAttribute{Computed: true},
						}}},
				}}},
		},
	}
}

func (d *cveProductsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if c, ok := req.ProviderData.(*client.Client); ok {
		d.client = c
	}
}

func (d *cveProductsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m cveProductsModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	rows, err := d.client.ListCveProducts(ctx, m.Search.ValueString(), m.Category.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Reading CVE product catalog failed", err.Error())
		return
	}
	m.ID = types.StringValue("cve-products")
	m.Products = make([]cveProductModel, 0, len(rows))
	for _, p := range rows {
		item := cveProductModel{Slug: types.StringValue(p.Slug), Name: types.StringValue(p.Name),
			Vendor: optString(p.Vendor), Category: optString(p.Category), Source: types.StringValue(p.Source),
			SupportsVersion: types.BoolValue(p.SupportsVersion), Branches: make([]cveProductBranchModel, 0, len(p.Branches))}
		for _, b := range p.Branches {
			item.Branches = append(item.Branches, cveProductBranchModel{Key: types.StringValue(b.Key), Label: types.StringValue(b.Label)})
		}
		m.Products = append(m.Products, item)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
