package provider

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"terraform-provider-confluence/internal/helpers"
	"terraform-provider-confluence/internal/provider/transferobjects"
)

// This file talks to the Atlassian GraphQL gateway
// (https://<site>/gateway/api/graphql), the undocumented internal API the
// Confluence web UI uses for Space settings > Features. Basic auth with an
// email + API token works against it (verified on a live tenant). The
// mutation is a persisted query: the hash identifies the query document and
// is shared by all tenants, but Atlassian can retire it with any frontend
// deploy - if that happens, reads/writes will start failing until the hash
// is updated here.

const (
	spaceFeaturesMutationHash = "c79d97215d5c48704b30fecaa125c8f85d9ea1de3efe5e200b858ce9dbd75f37"
	spaceFeaturesMutationName = "EditFeaturesUpdateSpaceTypeSettingsMutation"
	spaceFeaturesQueryHash    = "4d4d3593d12a9058216eff40fc7a6b2d6e13585f19bd6582ce54c0941d10bc48"
	spaceFeaturesQueryName    = "EditFeaturesPanelSpaceTypeSettingsQuery"
)

// SpaceFeaturesModel maps the features block to terraform attributes.
// A null attribute means "not managed by terraform" and is left untouched.
type SpaceFeaturesModel struct {
	BlogsEnabled          types.Bool `tfsdk:"blogs_enabled"`
	DatabasesEnabled      types.Bool `tfsdk:"databases_enabled"`
	SlidesEnabled         types.Bool `tfsdk:"slides_enabled"`
	EmbedsEnabled         types.Bool `tfsdk:"embeds_enabled"`
	WhiteboardsEnabled    types.Bool `tfsdk:"whiteboards_enabled"`
	LivePagesEnabled      types.Bool `tfsdk:"live_pages_enabled"`
	FoldersEnabled        types.Bool `tfsdk:"folders_enabled"`
	SmartFoldersEnabled   types.Bool `tfsdk:"smart_folders_enabled"`
	AnalyticsEnabled      types.Bool `tfsdk:"analytics_enabled"`
	AutomationEnabled     types.Bool `tfsdk:"automation_enabled"`
	CalendarsEnabled      types.Bool `tfsdk:"calendars_enabled"`
	ContentManagerEnabled types.Bool `tfsdk:"content_manager_enabled"`
	QuestionsEnabled      types.Bool `tfsdk:"questions_enabled"`
	ShortcutsEnabled      types.Bool `tfsdk:"shortcuts_enabled"`
	AppsEnabled           types.Bool `tfsdk:"apps_enabled"`
}

// spaceFeaturesQueryVariables are the plausible variables shapes of the
// persisted read query - its exact contract is not documented, so both are
// tried in order.
var spaceFeaturesQueryVariables = []map[string]interface{}{
	{"spaceKey": ""},
	{"input": map[string]interface{}{"spaceKey": ""}},
}

// readSpaceFeatures fetches the current per-space feature toggles via the
// persisted query the Confluence features panel uses. Raw ad-hoc queries are
// rejected by the gateway ("Field 'spaceTypeSettings' in type 'Query' is
// undefined"), so this must go through the persisted-query hash.
func readSpaceFeatures(client *helpers.Client, spaceKey string) (*transferobjects.SpaceTypeSettings, error) {
	path := fmt.Sprintf("/gateway/api/graphql/pq/%s?operation=%s", spaceFeaturesQueryHash, spaceFeaturesQueryName)
	var lastErr error
	for _, variables := range spaceFeaturesQueryVariables {
		body := transferobjects.GraphQLRequest{
			OperationName: spaceFeaturesQueryName,
			Variables:     substituteSpaceKey(variables, spaceKey),
		}
		var response transferobjects.SpaceTypeSettingsQueryResponse
		if err := client.PostAbsolute(path, body, &response); err != nil {
			return nil, err
		}
		if len(response.Errors) > 0 {
			lastErr = fmt.Errorf("graphql errors: %s", joinGraphQLErrors(response.Errors))
			continue
		}
		settings, err := findSpaceTypeSettings(response.Data)
		if err != nil {
			lastErr = err
			continue
		}
		return settings, nil
	}
	return nil, lastErr
}

// substituteSpaceKey returns a copy of the variables template with the space
// key filled in.
func substituteSpaceKey(template map[string]interface{}, spaceKey string) map[string]interface{} {
	out := make(map[string]interface{}, len(template))
	for k, v := range template {
		if nested, ok := v.(map[string]interface{}); ok {
			out[k] = substituteSpaceKey(nested, spaceKey)
		} else if s, ok := v.(string); ok && s == "" {
			out[k] = spaceKey
		} else {
			out[k] = v
		}
	}
	return out
}

// findSpaceTypeSettings locates the spaceTypeSettings object anywhere in the
// response data and unmarshals it. Returning an error when it is absent is
// load-bearing: a zero-value struct would silently report every toggle as
// disabled and the merge logic would then overwrite the space's real values.
func findSpaceTypeSettings(data json.RawMessage) (*transferobjects.SpaceTypeSettings, error) {
	var node interface{}
	if err := json.Unmarshal(data, &node); err != nil {
		return nil, fmt.Errorf("could not decode query response: %w", err)
	}
	raw := findSpaceTypeSettingsNode(node)
	if raw == nil {
		return nil, fmt.Errorf("spaceTypeSettings not found in query response")
	}
	var settings transferobjects.SpaceTypeSettings
	if err := json.Unmarshal(raw, &settings); err != nil {
		return nil, fmt.Errorf("could not decode spaceTypeSettings: %w", err)
	}
	return &settings, nil
}

func findSpaceTypeSettingsNode(node interface{}) json.RawMessage {
	switch typed := node.(type) {
	case map[string]interface{}:
		for key, value := range typed {
			if key == "spaceTypeSettings" {
				if obj, ok := value.(map[string]interface{}); ok {
					if _, found := obj["enabledContentTypes"]; found {
						raw, err := json.Marshal(obj)
						if err == nil {
							return raw
						}
					}
				}
			}
			if raw := findSpaceTypeSettingsNode(value); raw != nil {
				return raw
			}
		}
	case []interface{}:
		for _, item := range typed {
			if raw := findSpaceTypeSettingsNode(item); raw != nil {
				return raw
			}
		}
	}
	return nil
}

// writeSpaceFeatures replaces the per-space feature toggles. The mutation
// takes the FULL settings object - callers must merge, not send partials.
func writeSpaceFeatures(client *helpers.Client, spaceKey string, settings *transferobjects.SpaceTypeSettings) (*transferobjects.SpaceTypeSettings, error) {
	body := transferobjects.GraphQLRequest{
		OperationName: spaceFeaturesMutationName,
		Variables: map[string]interface{}{
			"input": map[string]interface{}{
				"spaceKey":          spaceKey,
				"spaceTypeSettings": settings,
			},
		},
	}
	var response transferobjects.UpdateSpaceTypeSettingsResponse
	path := fmt.Sprintf("/gateway/api/graphql/pq/%s?operation=%s", spaceFeaturesMutationHash, spaceFeaturesMutationName)
	if err := client.PostAbsolute(path, body, &response); err != nil {
		return nil, err
	}
	if len(response.Errors) > 0 {
		return nil, fmt.Errorf("graphql errors: %s", joinGraphQLErrors(response.Errors))
	}
	return &response.Data.UpdateSpaceTypeSettings.SpaceTypeSettings, nil
}

func joinGraphQLErrors(errors []transferobjects.GraphQLError) string {
	messages := make([]string, 0, len(errors))
	for _, e := range errors {
		messages = append(messages, e.Message)
	}
	return strings.Join(messages, "; ")
}

// overlayFeatures returns a copy of base with every non-null attribute of
// overlay applied.
func overlayFeatures(base *transferobjects.SpaceTypeSettings, overlay *SpaceFeaturesModel) *transferobjects.SpaceTypeSettings {
	out := *base
	apply := func(dst *bool, v types.Bool) {
		if !v.IsNull() && !v.IsUnknown() {
			*dst = v.ValueBool()
		}
	}
	ct := &out.EnabledContentTypes
	apply(&ct.IsBlogsEnabled, overlay.BlogsEnabled)
	apply(&ct.IsDatabasesEnabled, overlay.DatabasesEnabled)
	apply(&ct.IsSlidesEnabled, overlay.SlidesEnabled)
	apply(&ct.IsEmbedsEnabled, overlay.EmbedsEnabled)
	apply(&ct.IsWhiteboardsEnabled, overlay.WhiteboardsEnabled)
	apply(&ct.IsLivePagesEnabled, overlay.LivePagesEnabled)
	apply(&ct.IsFoldersEnabled, overlay.FoldersEnabled)
	apply(&ct.IsSmartFoldersEnabled, overlay.SmartFoldersEnabled)
	f := &out.EnabledFeatures
	apply(&f.IsAnalyticsEnabled, overlay.AnalyticsEnabled)
	apply(&f.IsAutomationEnabled, overlay.AutomationEnabled)
	apply(&f.IsCalendarsEnabled, overlay.CalendarsEnabled)
	apply(&f.IsContentManagerEnabled, overlay.ContentManagerEnabled)
	apply(&f.IsQuestionsEnabled, overlay.QuestionsEnabled)
	apply(&f.IsShortcutsEnabled, overlay.ShortcutsEnabled)
	apply(&f.IsAppsEnabled, overlay.AppsEnabled)
	return &out
}

// featuresModelFromSettings maps the API object onto the terraform model.
func featuresModelFromSettings(s *transferobjects.SpaceTypeSettings) *SpaceFeaturesModel {
	ct := s.EnabledContentTypes
	f := s.EnabledFeatures
	return &SpaceFeaturesModel{
		BlogsEnabled:          types.BoolValue(ct.IsBlogsEnabled),
		DatabasesEnabled:      types.BoolValue(ct.IsDatabasesEnabled),
		SlidesEnabled:         types.BoolValue(ct.IsSlidesEnabled),
		EmbedsEnabled:         types.BoolValue(ct.IsEmbedsEnabled),
		WhiteboardsEnabled:    types.BoolValue(ct.IsWhiteboardsEnabled),
		LivePagesEnabled:      types.BoolValue(ct.IsLivePagesEnabled),
		FoldersEnabled:        types.BoolValue(ct.IsFoldersEnabled),
		SmartFoldersEnabled:   types.BoolValue(ct.IsSmartFoldersEnabled),
		AnalyticsEnabled:      types.BoolValue(f.IsAnalyticsEnabled),
		AutomationEnabled:     types.BoolValue(f.IsAutomationEnabled),
		CalendarsEnabled:      types.BoolValue(f.IsCalendarsEnabled),
		ContentManagerEnabled: types.BoolValue(f.IsContentManagerEnabled),
		QuestionsEnabled:      types.BoolValue(f.IsQuestionsEnabled),
		ShortcutsEnabled:      types.BoolValue(f.IsShortcutsEnabled),
		AppsEnabled:           types.BoolValue(f.IsAppsEnabled),
	}
}
