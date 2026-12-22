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
var _ datasource.DataSource = &JiraProjectDataSource{}

func NewJiraProjectDataSource() datasource.DataSource {
	return &JiraProjectDataSource{}
}

// JiraProjectDataSource defines the data source implementation.
type JiraProjectDataSource struct {
	client *helpers.Client
}

// JiraProjectDataSourceModel describes the data source data model.
type JiraProjectDataSourceModel struct {
	Key            types.String `tfsdk:"key"`
	Id             types.String `tfsdk:"id"`
	Name           types.String `tfsdk:"name"`
	Description    types.String `tfsdk:"description"`
	ProjectTypeKey types.String `tfsdk:"project_type_key"`
	Style          types.String `tfsdk:"style"`
	Simplified     types.Bool   `tfsdk:"simplified"`
	Archived       types.Bool   `tfsdk:"archived"`
	Url            types.String `tfsdk:"url"`
}

func (d *JiraProjectDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_jira_project"
}

func (d *JiraProjectDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Jira project data source - looks a project up by its key",

		Attributes: map[string]schema.Attribute{
			"key": schema.StringAttribute{
				MarkdownDescription: "The project key (e.g. PROJ)",
				Required:            true,
			},
			"id": schema.StringAttribute{
				MarkdownDescription: "The numeric project id",
				Computed:            true,
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "The project name",
				Computed:            true,
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "The project description",
				Computed:            true,
			},
			"project_type_key": schema.StringAttribute{
				MarkdownDescription: "The project type (e.g. software, service_desk, business)",
				Computed:            true,
			},
			"style": schema.StringAttribute{
				MarkdownDescription: "The project style (e.g. next-gen, classic)",
				Computed:            true,
			},
			"simplified": schema.BoolAttribute{
				MarkdownDescription: "Whether the project is simplified",
				Computed:            true,
			},
			"archived": schema.BoolAttribute{
				MarkdownDescription: "Whether the project is archived",
				Computed:            true,
			},
			"url": schema.StringAttribute{
				MarkdownDescription: "The URL of the project",
				Computed:            true,
			},
		},
	}
}

func (d *JiraProjectDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

	d.client = clients.Jira
}

func (d *JiraProjectDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data JiraProjectDataSourceModel

	// Read Terraform configuration data into the model
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	var project transferobjects.JiraProject
	path := fmt.Sprintf("/rest/api/3/project/%s", url.PathEscape(data.Key.ValueString()))
	if err := d.client.Get(path, &project); err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Error during request, got error: %s", err))
		return
	}

	data.Id = types.StringValue(project.Id)
	data.Key = types.StringValue(project.Key)
	data.Name = types.StringValue(project.Name)
	data.Description = types.StringValue(project.Description)
	data.ProjectTypeKey = types.StringValue(project.ProjectTypeKey)
	data.Style = types.StringValue(project.Style)
	data.Simplified = types.BoolValue(project.Simplified)
	data.Archived = types.BoolValue(project.Archived)
	data.Url = types.StringValue(project.Url)

	// Save data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
