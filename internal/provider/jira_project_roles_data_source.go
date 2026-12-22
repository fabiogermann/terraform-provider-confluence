package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"terraform-provider-confluence/internal/helpers"
	"terraform-provider-confluence/internal/provider/transferobjects"
)

// Ensure provider defined types fully satisfy framework interfaces
var _ datasource.DataSource = &JiraProjectRolesDataSource{}

func NewJiraProjectRolesDataSource() datasource.DataSource {
	return &JiraProjectRolesDataSource{}
}

// JiraProjectRolesDataSource defines the data source implementation.
type JiraProjectRolesDataSource struct {
	client *helpers.Client
}

// JiraProjectRolesDataSourceModel describes the data source data model.
type JiraProjectRolesDataSourceModel struct {
	Name  types.String        `tfsdk:"name"`
	Roles []JiraProjectRoleVm `tfsdk:"roles"`
	Id    types.String        `tfsdk:"id"`
}

// JiraProjectRoleVm is a single role entry in the roles list
type JiraProjectRoleVm struct {
	Id          types.Int64  `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
}

func (d *JiraProjectRolesDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_jira_project_roles"
}

func (d *JiraProjectRolesDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Jira project roles data source - lists the project roles of the Jira instance, optionally filtered by name",

		Attributes: map[string]schema.Attribute{
			"name": schema.StringAttribute{
				MarkdownDescription: "Optional role name to filter by (exact match, case insensitive)",
				Optional:            true,
			},
			"roles": schema.ListNestedAttribute{
				MarkdownDescription: "The project roles",
				Computed:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.Int64Attribute{
							MarkdownDescription: "The role id",
							Computed:            true,
						},
						"name": schema.StringAttribute{
							MarkdownDescription: "The role name",
							Computed:            true,
						},
						"description": schema.StringAttribute{
							MarkdownDescription: "The role description",
							Computed:            true,
						},
					},
				},
			},
			"id": schema.StringAttribute{
				MarkdownDescription: "Data source identifier",
				Computed:            true,
			},
		},
	}
}

func (d *JiraProjectRolesDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *JiraProjectRolesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data JiraProjectRolesDataSourceModel

	// Read Terraform configuration data into the model
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	var roles []transferobjects.JiraProjectRole
	if err := d.client.Get("/rest/api/3/role", &roles); err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Error during request, got error: %s", err))
		return
	}

	data.Roles = []JiraProjectRoleVm{}
	for _, role := range roles {
		if !data.Name.IsNull() && !strings.EqualFold(role.Name, data.Name.ValueString()) {
			continue
		}
		data.Roles = append(data.Roles, JiraProjectRoleVm{
			Id:          types.Int64Value(role.Id),
			Name:        types.StringValue(role.Name),
			Description: types.StringValue(role.Description),
		})
	}

	if !data.Name.IsNull() && len(data.Roles) == 0 {
		resp.Diagnostics.AddError("Not Found", fmt.Sprintf("No project role named %q found", data.Name.ValueString()))
		return
	}

	data.Id = types.StringValue(helpers.Sha256String(fmt.Sprintf("jira-project-roles-%d", len(data.Roles))))

	// Save data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
