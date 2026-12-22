package transferobjects

// Content is a primary resource in Confluence
type Space struct {
	Id    FlexInt     `json:"id,omitempty"`
	Name  string      `json:"name,omitempty"`
	Key   string      `json:"key,omitempty"`
	Links *SpaceLinks `json:"_links,omitempty"`
}

// ContentLinks is part of Content
type SpaceLinks struct {
	Base  string `json:"base,omitempty"`
	WebUI string `json:"webui,omitempty"`
}

// SpacesV2Response is the response body of GET /api/v2/spaces
type SpacesV2Response struct {
	Results []SpaceV2 `json:"results,omitempty"`
	Links   *V2Links  `json:"_links,omitempty"`
}

// SpaceV2 is a space as returned by the Confluence Cloud v2 API
type SpaceV2 struct {
	Id         string `json:"id,omitempty"`
	Key        string `json:"key,omitempty"`
	Name       string `json:"name,omitempty"`
	Type       string `json:"type,omitempty"`
	Status     string `json:"status,omitempty"`
	HomepageId string `json:"homepageId,omitempty"`
}

// V2Links holds the pagination links returned by v2 API list endpoints
type V2Links struct {
	Next string `json:"next,omitempty"`
	Base string `json:"base,omitempty"`
}

// SpaceSettings is the response of GET /rest/api/space/{spaceKey}/settings
type SpaceSettings struct {
	RouteOverrideEnabled bool   `json:"routeOverrideEnabled"`
	ContentMode          string `json:"contentMode,omitempty"`
	SpaceKey             string `json:"spaceKey,omitempty"`
}

// SpaceSettingsUpdate is the request body of PUT /rest/api/space/{spaceKey}/settings
type SpaceSettingsUpdate struct {
	RouteOverrideEnabled bool   `json:"routeOverrideEnabled"`
	ContentMode          string `json:"contentMode,omitempty"`
}
