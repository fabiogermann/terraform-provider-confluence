package provider

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/resourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"terraform-provider-confluence/internal/helpers"
	"terraform-provider-confluence/internal/provider/transferobjects"
)

// Ensure provider defined types fully satisfy framework interfaces
var _ resource.Resource = &JiraProjectRoleMemberResource{}
var _ resource.ResourceWithImportState = &JiraProjectRoleMemberResource{}
var _ resource.ResourceWithConfigValidators = &JiraProjectRoleMemberResource{}

func NewJiraProjectRoleMemberResource() resource.Resource {
	return &JiraProjectRoleMemberResource{}
}

// JiraProjectRoleMemberResource defines the resource implementation.
type JiraProjectRoleMemberResource struct {
	client *helpers.Client
}

// JiraProjectRoleMemberResourceModel describes the resource data model.
type JiraProjectRoleMemberResourceModel struct {
	Project   types.String `tfsdk:"project"`
	Role      types.String `tfsdk:"role"`
	Group     types.String `tfsdk:"group"`
	GroupId   types.String `tfsdk:"group_id"`
	AccountId types.String `tfsdk:"account_id"`
	Id        types.String `tfsdk:"id"`
}

func (r *JiraProjectRoleMemberResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_jira_project_role_member"
}

func (r *JiraProjectRoleMemberResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Jira project role membership. Manages a single actor (group or individual user) in a Jira project's role.",

		Attributes: map[string]schema.Attribute{
			"project": schema.StringAttribute{
				MarkdownDescription: "The Jira project key (or id)",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"role": schema.StringAttribute{
				MarkdownDescription: "The name of the project role (e.g. \"Developers\", \"Administrators\")",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"group": schema.StringAttribute{
				MarkdownDescription: "The name of the group to add to the role. Exactly one of group, group_id, account_id must be set.",
				Optional:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"group_id": schema.StringAttribute{
				MarkdownDescription: "The id of the group to add to the role (stable across group renames). Exactly one of group, group_id, account_id must be set.",
				Optional:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"account_id": schema.StringAttribute{
				MarkdownDescription: "The Atlassian account id of the individual user to add to the role. Exactly one of group, group_id, account_id must be set.",
				Optional:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Resource identifier (project/roleId/actor)",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *JiraProjectRoleMemberResource) ConfigValidators(ctx context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{
		resourcevalidator.ExactlyOneOf(
			path.MatchRoot("group"),
			path.MatchRoot("group_id"),
			path.MatchRoot("account_id"),
		),
	}
}

func (r *JiraProjectRoleMemberResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	// Prevent panic if the provider has not been configured.
	if req.ProviderData == nil {
		return
	}

	clients, ok := req.ProviderData.(*Clients)

	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *Clients, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)

		return
	}

	r.client = clients.Jira
}

// actorKind returns "user", "group" or "groupId" depending on which attribute is set.
func (m *JiraProjectRoleMemberResourceModel) actorKind() string {
	switch {
	case !m.AccountId.IsNull():
		return "user"
	case !m.GroupId.IsNull():
		return "groupId"
	default:
		return "group"
	}
}

// actorValue returns the account id, group id or group name of the actor.
func (m *JiraProjectRoleMemberResourceModel) actorValue() string {
	switch m.actorKind() {
	case "user":
		return m.AccountId.ValueString()
	case "groupId":
		return m.GroupId.ValueString()
	default:
		return m.Group.ValueString()
	}
}

func (m *JiraProjectRoleMemberResourceModel) compositeId(roleId int64) string {
	return fmt.Sprintf("%s/%d/%s:%s", m.Project.ValueString(), roleId, m.actorKind(), m.actorValue())
}

// actorPresent checks whether the actor described by the model is in the role's actor list.
func (m *JiraProjectRoleMemberResourceModel) actorPresent(role *transferobjects.JiraProjectRole) bool {
	for _, actor := range role.Actors {
		switch m.actorKind() {
		case "user":
			if actor.ActorUser != nil && actor.ActorUser.AccountId == m.AccountId.ValueString() {
				return true
			}
		case "groupId":
			if actor.ActorGroup != nil && actor.ActorGroup.GroupId == m.GroupId.ValueString() {
				return true
			}
		default:
			if actor.ActorGroup != nil && actor.ActorGroup.Name == m.Group.ValueString() {
				return true
			}
		}
	}
	return false
}

// resolveRoleId maps a role name to its numeric id using the global role catalog.
func (r *JiraProjectRoleMemberResource) resolveRoleId(name string) (int64, error) {
	var roles []transferobjects.JiraProjectRole
	if err := r.client.Get("/rest/api/3/role", &roles); err != nil {
		return 0, err
	}
	for _, role := range roles {
		if role.Name == name {
			return role.Id, nil
		}
	}
	return 0, fmt.Errorf("project role %q not found", name)
}

// resolveRoleName maps a role id back to its name (used by import).
func (r *JiraProjectRoleMemberResource) resolveRoleName(id int64) (string, error) {
	var roles []transferobjects.JiraProjectRole
	if err := r.client.Get("/rest/api/3/role", &roles); err != nil {
		return "", err
	}
	for _, role := range roles {
		if role.Id == id {
			return role.Name, nil
		}
	}
	return "", fmt.Errorf("project role with id %d not found", id)
}

func isNotFound(err error) bool {
	return err != nil && strings.Contains(err.Error(), "404")
}

func (r *JiraProjectRoleMemberResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data *JiraProjectRoleMemberResourceModel

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	roleId, err := r.resolveRoleId(data.Role.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Error resolving project role: %s", err))
		return
	}

	body := transferobjects.JiraActorsMap{}
	switch data.actorKind() {
	case "user":
		body.User = []string{data.AccountId.ValueString()}
	case "groupId":
		body.GroupId = []string{data.GroupId.ValueString()}
	default:
		body.Group = []string{data.Group.ValueString()}
	}

	var role transferobjects.JiraProjectRole
	path := fmt.Sprintf("/rest/api/3/project/%s/role/%d", url.PathEscape(data.Project.ValueString()), roleId)
	if err := r.client.Post(path, body, &role, []string{}); err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Error during request, got error: \n%s", err))
		return
	}

	data.Id = types.StringValue(data.compositeId(roleId))

	// Save data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *JiraProjectRoleMemberResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data *JiraProjectRoleMemberResourceModel

	// Read Terraform prior state data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	roleId, err := r.resolveRoleId(data.Role.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Error resolving project role: %s", err))
		return
	}

	var role transferobjects.JiraProjectRole
	path := fmt.Sprintf("/rest/api/3/project/%s/role/%d", url.PathEscape(data.Project.ValueString()), roleId)
	if err := r.client.Get(path, &role); err != nil {
		if isNotFound(err) {
			// Project or role is gone
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Error during request, got error: %s", err))
		return
	}

	if !data.actorPresent(&role) {
		// The membership no longer exists
		resp.State.RemoveResource(ctx)
		return
	}

	data.Id = types.StringValue(data.compositeId(roleId))

	// Save updated data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *JiraProjectRoleMemberResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data *JiraProjectRoleMemberResourceModel

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)

	// Update not supported - all attributes force replacement
	resp.Diagnostics.AddError("Schema Error", "UPDATE operation not supported")

	// Save updated data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *JiraProjectRoleMemberResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data *JiraProjectRoleMemberResourceModel

	// Read Terraform prior state data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	roleId, err := r.resolveRoleId(data.Role.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Error resolving project role: %s", err))
		return
	}

	path := fmt.Sprintf("/rest/api/3/project/%s/role/%d?%s=%s",
		url.PathEscape(data.Project.ValueString()), roleId,
		data.actorKind(), url.QueryEscape(data.actorValue()))
	if err := r.client.Delete(path); err != nil && !isNotFound(err) {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Error during request, got error: %s", err))
	}
}

func (r *JiraProjectRoleMemberResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Expected format: <project>/<roleId>/<actorKind>:<actorValue>
	// e.g. "PROJ/10002/group:developers" or "PROJ/10002/user:5b10ac8d82e05b22cc7d4ef5"
	parts := strings.Split(req.ID, "/")
	if len(parts) != 3 {
		resp.Diagnostics.AddError(
			"Unexpected Import Identifier",
			fmt.Sprintf("Expected import identifier with format: project/roleId/actorKind:actorValue. Got: %q", req.ID),
		)
		return
	}
	roleId, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		resp.Diagnostics.AddError("Unexpected Import Identifier", fmt.Sprintf("Role id must be numeric. Got: %q", parts[1]))
		return
	}
	actorParts := strings.SplitN(parts[2], ":", 2)
	if len(actorParts) != 2 {
		resp.Diagnostics.AddError("Unexpected Import Identifier", fmt.Sprintf("Actor must have format kind:value. Got: %q", parts[2]))
		return
	}

	roleName, err := r.resolveRoleName(roleId)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Error resolving project role: %s", err))
		return
	}

	data := &JiraProjectRoleMemberResourceModel{
		Project:   types.StringValue(parts[0]),
		Role:      types.StringValue(roleName),
		Group:     types.StringNull(),
		GroupId:   types.StringNull(),
		AccountId: types.StringNull(),
		Id:        types.StringValue(req.ID),
	}
	switch actorParts[0] {
	case "user":
		data.AccountId = types.StringValue(actorParts[1])
	case "groupId":
		data.GroupId = types.StringValue(actorParts[1])
	case "group":
		data.Group = types.StringValue(actorParts[1])
	default:
		resp.Diagnostics.AddError("Unexpected Import Identifier", fmt.Sprintf("Actor kind must be one of user, group, groupId. Got: %q", actorParts[0]))
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
