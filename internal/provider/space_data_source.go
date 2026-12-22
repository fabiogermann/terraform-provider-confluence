package provider

import (
	"context"
	"fmt"
	"net/url"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"terraform-provider-confluence/internal/helpers"
	"terraform-provider-confluence/internal/provider/transferobjects"
)

// Ensure provider defined types fully satisfy framework interfaces
var _ datasource.DataSource = &SpaceDataSource{}

func NewSpaceDataSource() datasource.DataSource {
	return &SpaceDataSource{}
}

// SpaceDataSource defines the data source implementation.
type SpaceDataSource struct {
	client *helpers.Client
}

// SpaceDataSourceModel describes the data source data model.
type SpaceDataSourceModel struct {
	Key        types.String `tfsdk:"key"`
	Id         types.String `tfsdk:"id"`
	Name       types.String `tfsdk:"name"`
	Type       types.String `tfsdk:"type"`
	Status     types.String `tfsdk:"status"`
	HomepageId types.String `tfsdk:"homepage_id"`
}

func (d *SpaceDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_space"
}

func (d *SpaceDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Confluence space data source - looks a space up by its key using the v2 API",

		Attributes: map[string]schema.Attribute{
			"key": schema.StringAttribute{
				MarkdownDescription: "The space key (all caps)",
				Required:            true,
			},
			"id": schema.StringAttribute{
				MarkdownDescription: "The numeric space id",
				Computed:            true,
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "The name of the space",
				Computed:            true,
			},
			"type": schema.StringAttribute{
				MarkdownDescription: "The type of the space (e.g. global, personal)",
				Computed:            true,
			},
			"status": schema.StringAttribute{
				MarkdownDescription: "The status of the space (e.g. current, archived)",
				Computed:            true,
			},
			"homepage_id": schema.StringAttribute{
				MarkdownDescription: "The id of the space's homepage",
				Computed:            true,
			},
		},
	}
}

func (d *SpaceDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	// Prevent panic if the provider has not been configured.
	if req.ProviderData == nil {
		return
	}

	clients, ok := req.ProviderData.(*Clients)

	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *Clients, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)

		return
	}

	d.client = clients.Confluence
}

func (d *SpaceDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data SpaceDataSourceModel

	// Read Terraform configuration data into the model
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	var response transferobjects.SpacesV2Response
	path := fmt.Sprintf("/api/v2/spaces?keys=%s", url.QueryEscape(data.Key.ValueString()))
	if err := d.client.Get(path, &response); err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Error during request, got error: %s", err))
		return
	}

	if len(response.Results) == 0 {
		resp.Diagnostics.AddError("Not Found", fmt.Sprintf("No space with key %q found", data.Key.ValueString()))
		return
	}

	space := response.Results[0]
	data.Key = types.StringValue(space.Key)
	data.Id = types.StringValue(space.Id)
	data.Name = types.StringValue(space.Name)
	data.Type = types.StringValue(space.Type)
	data.Status = types.StringValue(space.Status)
	data.HomepageId = types.StringValue(space.HomepageId)

	// Save data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
