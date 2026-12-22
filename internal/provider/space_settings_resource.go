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
	Key                  types.String        `tfsdk:"key"`
	RouteOverrideEnabled types.Bool          `tfsdk:"route_override_enabled"`
	ContentMode          types.String        `tfsdk:"content_mode"`
	Features             *SpaceFeaturesModel `tfsdk:"features"`
	Id                   types.String        `tfsdk:"id"`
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
			"features": schema.SingleNestedAttribute{
				MarkdownDescription: "Per-space feature toggles (Space settings > Features). Managed through the " +
					"undocumented Atlassian GraphQL gateway the Confluence UI uses - it may break without notice. " +
					"Omit the block entirely to leave all toggles unmanaged. Attributes left unset inside the " +
					"block keep whatever value the space already has.",
				Optional: true,
				Attributes: map[string]schema.Attribute{
					"blogs_enabled":           schema.BoolAttribute{Optional: true, Computed: true, MarkdownDescription: "Blogs"},
					"databases_enabled":       schema.BoolAttribute{Optional: true, Computed: true, MarkdownDescription: "Databases"},
					"slides_enabled":          schema.BoolAttribute{Optional: true, Computed: true, MarkdownDescription: "Slides"},
					"embeds_enabled":          schema.BoolAttribute{Optional: true, Computed: true, MarkdownDescription: "Smart Links / embeds"},
					"whiteboards_enabled":     schema.BoolAttribute{Optional: true, Computed: true, MarkdownDescription: "Whiteboards"},
					"live_pages_enabled":      schema.BoolAttribute{Optional: true, Computed: true, MarkdownDescription: "Live docs"},
					"folders_enabled":         schema.BoolAttribute{Optional: true, Computed: true, MarkdownDescription: "Folders"},
					"smart_folders_enabled":   schema.BoolAttribute{Optional: true, Computed: true, MarkdownDescription: "Smart folders"},
					"analytics_enabled":       schema.BoolAttribute{Optional: true, Computed: true, MarkdownDescription: "Analytics"},
					"automation_enabled":      schema.BoolAttribute{Optional: true, Computed: true, MarkdownDescription: "Automation"},
					"calendars_enabled":       schema.BoolAttribute{Optional: true, Computed: true, MarkdownDescription: "Calendars"},
					"content_manager_enabled": schema.BoolAttribute{Optional: true, Computed: true, MarkdownDescription: "Content manager"},
					"questions_enabled":       schema.BoolAttribute{Optional: true, Computed: true, MarkdownDescription: "Questions"},
					"shortcuts_enabled":       schema.BoolAttribute{Optional: true, Computed: true, MarkdownDescription: "Shortcuts"},
					"apps_enabled":            schema.BoolAttribute{Optional: true, Computed: true, MarkdownDescription: "Apps"},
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

	// Per-space feature toggles via the (undocumented) GraphQL gateway.
	if data.Features != nil {
		updated, err := r.writeMergedFeatures(data.Key.ValueString(), data.Features)
		if err != nil {
			resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Error updating space features, got error: \n%s", err))
			return
		}
		data.Features = updated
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

	// Refresh the per-space feature toggles - only when the block is
	// configured (an absent block means unmanaged). Failure here is not
	// fatal: keep prior state values so the v1 settings still refresh.
	if data.Features != nil {
		features, err := readSpaceFeatures(r.client, data.Key.ValueString())
		if err != nil {
			resp.Diagnostics.AddWarning("Features Read Error",
				fmt.Sprintf("Could not refresh space features via the GraphQL gateway, keeping prior state values: %s", err))
		} else {
			data.Features = featuresModelFromSettings(features)
		}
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

	var prior *SpaceSettingsResourceModel
	if data.Features != nil {
		resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
		if resp.Diagnostics.HasError() {
			return
		}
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

	// Only call the gateway when the planned toggles actually differ from
	// state - the mutation rewrites the whole object, so skip no-ops.
	if data.Features != nil {
		if spaceFeaturesUnchanged(data.Features, prior.Features) {
			// No-op: keep the fully-known prior state values rather than
			// writing the same settings back.
			data.Features = prior.Features
		} else {
			updated, err := r.writeMergedFeatures(data.Key.ValueString(), data.Features)
			if err != nil {
				resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Error updating space features, got error: \n%s", err))
				return
			}
			data.Features = updated
		}
	}

	// Save updated data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// writeMergedFeatures reads the current server-side toggles, overlays the
// managed (non-null) attributes and writes the full object back. Reading
// first is mandatory: the mutation replaces every toggle, so sending only
// the managed subset would reset everything else.
func (r *SpaceSettingsResource) writeMergedFeatures(spaceKey string, managed *SpaceFeaturesModel) (*SpaceFeaturesModel, error) {
	current, err := readSpaceFeatures(r.client, spaceKey)
	if err != nil {
		return nil, fmt.Errorf("could not read current space features before update (refusing to overwrite unmanaged toggles): %w", err)
	}
	merged := overlayFeatures(current, managed)
	updated, err := writeSpaceFeatures(r.client, spaceKey, merged)
	if err != nil {
		return nil, err
	}
	return featuresModelFromSettings(updated), nil
}

// spaceFeaturesUnchanged reports whether a planned features model carries no
// effective change over the prior state. Null and unknown plan attributes are
// wildcards (unmanaged or not yet known) and never count as changes.
func spaceFeaturesUnchanged(plan, prior *SpaceFeaturesModel) bool {
	if plan == nil {
		return true
	}
	if prior == nil {
		return false
	}
	unchanged := func(p, s types.Bool) bool {
		if p.IsNull() || p.IsUnknown() {
			return true
		}
		return p.Equal(s)
	}
	return unchanged(plan.BlogsEnabled, prior.BlogsEnabled) &&
		unchanged(plan.DatabasesEnabled, prior.DatabasesEnabled) &&
		unchanged(plan.SlidesEnabled, prior.SlidesEnabled) &&
		unchanged(plan.EmbedsEnabled, prior.EmbedsEnabled) &&
		unchanged(plan.WhiteboardsEnabled, prior.WhiteboardsEnabled) &&
		unchanged(plan.LivePagesEnabled, prior.LivePagesEnabled) &&
		unchanged(plan.FoldersEnabled, prior.FoldersEnabled) &&
		unchanged(plan.SmartFoldersEnabled, prior.SmartFoldersEnabled) &&
		unchanged(plan.AnalyticsEnabled, prior.AnalyticsEnabled) &&
		unchanged(plan.AutomationEnabled, prior.AutomationEnabled) &&
		unchanged(plan.CalendarsEnabled, prior.CalendarsEnabled) &&
		unchanged(plan.ContentManagerEnabled, prior.ContentManagerEnabled) &&
		unchanged(plan.QuestionsEnabled, prior.QuestionsEnabled) &&
		unchanged(plan.ShortcutsEnabled, prior.ShortcutsEnabled) &&
		unchanged(plan.AppsEnabled, prior.AppsEnabled)
}

func (r *SpaceSettingsResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data *SpaceSettingsResourceModel

	// Read Terraform prior state data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	// Settings cannot be deleted - reset them to the Confluence defaults instead.
	// Space feature toggles are intentionally left untouched on destroy:
	// their "defaults" differ per tenant and plan, so resetting would guess.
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
