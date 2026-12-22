package provider

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"terraform-provider-confluence/internal/helpers"
	"terraform-provider-confluence/internal/provider/transferobjects"
)

// Ensure provider defined types fully satisfy framework interfaces
var _ resource.Resource = &SpaceSettingsResource{}
var _ resource.ResourceWithImportState = &SpaceSettingsResource{}

func NewSpaceSettingsResource() resource.Resource {
	return &SpaceSettingsResource{}
}

// SpaceSettingsResource defines the resource implementation.
// It manages the per-space feature toggles Confluence Cloud exposes through
// GET/PUT /rest/api/space/{spaceKey}/settings.
type SpaceSettingsResource struct {
	client *helpers.Client
}

// SpaceSettingsResourceModel describes the resource data model.
type SpaceSettingsResourceModel struct {
	Key                  types.String `tfsdk:"key"`
	RouteOverrideEnabled types.Bool   `tfsdk:"route_override_enabled"`
	ContentMode          types.String `tfsdk:"content_mode"`
	Id                   types.String `tfsdk:"id"`
}

func (r *SpaceSettingsResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_space_settings"
}

func (r *SpaceSettingsResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Confluence space settings resource - manages the per-space feature toggles " +
			"(route override, content mode) exposed by the Confluence Cloud API",

		Attributes: map[string]schema.Attribute{
			"key": schema.StringAttribute{
				MarkdownDescription: "The space key of the confluence space (all caps)",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"route_override_enabled": schema.BoolAttribute{
				MarkdownDescription: "Whether an override for the space home is used (e.g. an app theme displays a page other than the space homepage)",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			"content_mode": schema.StringAttribute{
				MarkdownDescription: "The content rendering mode for the space: standard or compact (compact renders more densely)",
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString("standard"),
				Validators: []validator.String{
					stringvalidator.OneOf("standard", "compact"),
				},
			},
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Resource identifier (the space key)",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *SpaceSettingsResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

	r.client = clients.Confluence
}

func (r *SpaceSettingsResource) putSettings(data *SpaceSettingsResourceModel) (*transferobjects.SpaceSettings, error) {
	body := transferobjects.SpaceSettingsUpdate{
		RouteOverrideEnabled: data.RouteOverrideEnabled.ValueBool(),
		ContentMode:          data.ContentMode.ValueString(),
	}
	var response transferobjects.SpaceSettings
	path := fmt.Sprintf("/rest/api/space/%s/settings", url.PathEscape(data.Key.ValueString()))
	if err := r.client.Put(path, body, &response, []string{}); err != nil {
		return nil, err
	}
	return &response, nil
}

func (r *SpaceSettingsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data *SpaceSettingsResourceModel

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	settings, err := r.putSettings(data)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Error during request, got error: \n%s", err))
		return
	}

	data.Id = types.StringValue(data.Key.ValueString())
	data.RouteOverrideEnabled = types.BoolValue(settings.RouteOverrideEnabled)
	if settings.ContentMode != "" {
		data.ContentMode = types.StringValue(settings.ContentMode)
	}

	// Save data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *SpaceSettingsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data *SpaceSettingsResourceModel

	// Read Terraform prior state data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	var settings transferobjects.SpaceSettings
	path := fmt.Sprintf("/rest/api/space/%s/settings", url.PathEscape(data.Key.ValueString()))
	if err := r.client.Get(path, &settings); err != nil {
		if strings.Contains(err.Error(), "404") {
			// The space is gone
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Error during request, got error: %s", err))
		return
	}

	data.Id = types.StringValue(data.Key.ValueString())
	data.RouteOverrideEnabled = types.BoolValue(settings.RouteOverrideEnabled)
	if settings.ContentMode != "" {
		data.ContentMode = types.StringValue(settings.ContentMode)
	}

	// Save updated data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *SpaceSettingsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data *SpaceSettingsResourceModel

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	settings, err := r.putSettings(data)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Error during request, got error: \n%s", err))
		return
	}

	data.Id = types.StringValue(data.Key.ValueString())
	data.RouteOverrideEnabled = types.BoolValue(settings.RouteOverrideEnabled)
	if settings.ContentMode != "" {
		data.ContentMode = types.StringValue(settings.ContentMode)
	}

	// Save updated data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *SpaceSettingsResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data *SpaceSettingsResourceModel

	// Read Terraform prior state data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	// Settings cannot be deleted - reset them to the Confluence defaults instead.
	defaults := &SpaceSettingsResourceModel{
		Key:                  data.Key,
		RouteOverrideEnabled: types.BoolValue(false),
		ContentMode:          types.StringValue("standard"),
	}
	if _, err := r.putSettings(defaults); err != nil && !strings.Contains(err.Error(), "404") {
		resp.Diagnostics.AddWarning("Client Error", fmt.Sprintf("Error resetting space settings to defaults, got error: %s", err))
	}
}

func (r *SpaceSettingsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Import by space key
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("key"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}
