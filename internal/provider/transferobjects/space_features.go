package transferobjects

import "encoding/json"

// GraphQL gateway shapes for Confluence Cloud space features.
// NOTE: this is an undocumented internal Atlassian API
// (https://<site>/gateway/api/graphql) used by the Confluence web UI itself.
// It may change without notice.

// SpaceTypeSettings is the full per-space features object
type SpaceTypeSettings struct {
	EnabledContentTypes SpaceEnabledContentTypes `json:"enabledContentTypes"`
	EnabledFeatures     SpaceEnabledFeatures     `json:"enabledFeatures"`
}

// SpaceEnabledContentTypes holds the content-type toggles of a space
type SpaceEnabledContentTypes struct {
	IsBlogsEnabled        bool `json:"isBlogsEnabled"`
	IsDatabasesEnabled    bool `json:"isDatabasesEnabled"`
	IsSlidesEnabled       bool `json:"isSlidesEnabled"`
	IsEmbedsEnabled       bool `json:"isEmbedsEnabled"`
	IsWhiteboardsEnabled  bool `json:"isWhiteboardsEnabled"`
	IsLivePagesEnabled    bool `json:"isLivePagesEnabled"`
	IsFoldersEnabled      bool `json:"isFoldersEnabled"`
	IsSmartFoldersEnabled bool `json:"isSmartFoldersEnabled"`
}

// SpaceEnabledFeatures holds the feature toggles of a space
type SpaceEnabledFeatures struct {
	IsAnalyticsEnabled      bool `json:"isAnalyticsEnabled"`
	IsAutomationEnabled     bool `json:"isAutomationEnabled"`
	IsCalendarsEnabled      bool `json:"isCalendarsEnabled"`
	IsContentManagerEnabled bool `json:"isContentManagerEnabled"`
	IsQuestionsEnabled      bool `json:"isQuestionsEnabled"`
	IsShortcutsEnabled      bool `json:"isShortcutsEnabled"`
	IsAppsEnabled           bool `json:"isAppsEnabled"`
}

// GraphQLRequest is a gateway request body
type GraphQLRequest struct {
	OperationName string                 `json:"operationName"`
	Query         string                 `json:"query,omitempty"`
	Variables     map[string]interface{} `json:"variables"`
}

// GraphQLError is a single error entry in a GraphQL response
type GraphQLError struct {
	Message string `json:"message"`
}

// UpdateSpaceTypeSettingsResponse is the mutation response payload
type UpdateSpaceTypeSettingsResponse struct {
	Data struct {
		UpdateSpaceTypeSettings struct {
			SpaceTypeSettings SpaceTypeSettings `json:"spaceTypeSettings"`
		} `json:"updateSpaceTypeSettings"`
	} `json:"data"`
	Errors []GraphQLError `json:"errors"`
}

// SpaceTypeSettingsQueryResponse is the read query response payload. Data is
// kept raw: the nesting of spaceTypeSettings inside it is not documented, so
// callers locate it with FindSpaceTypeSettings instead of a fixed struct.
type SpaceTypeSettingsQueryResponse struct {
	Data   json.RawMessage `json:"data"`
	Errors []GraphQLError  `json:"errors"`
}
