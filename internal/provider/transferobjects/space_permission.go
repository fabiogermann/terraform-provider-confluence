package transferobjects

// Content is a primary resource in Confluence
type SpacePermission struct {
	Id        FlexInt               `json:"id,omitempty"`
	Subject   *Subject              `json:"subject,omitempty"`
	Operation *Operation            `json:"operation,omitempty"`
	Links     *SpacePermissionLinks `json:"_links,omitempty"`
}

// Subject is part of SpacePermission
type Subject struct {
	Type       string `json:"type,omitempty"`
	Identifier string `json:"identifier,omitempty"`
}

// Operation is part of SpacePermission
type Operation struct {
	Key    string `json:"key,omitempty"`
	Target string `json:"target,omitempty"`
}

// SpacePermissionLinks is part of SpacePermission
type SpacePermissionLinks struct {
	Base       string `json:"base,omitempty"`
	WebUI      string `json:"webui,omitempty"`
	Context    string `json:"context,omitempty"`
	Self       string `json:"self,omitempty"`
	Collection string `json:"collection,omitempty"`
}

// SpacePermissionAssignmentsResponse is the response body of
// GET /api/v2/spaces/{id}/permissions
type SpacePermissionAssignmentsResponse struct {
	Results []SpacePermissionAssignment `json:"results,omitempty"`
	Links   *V2Links                    `json:"_links,omitempty"`
}

// SpacePermissionAssignment is a single permission grant on a space,
// as returned by the Confluence Cloud v2 API
type SpacePermissionAssignment struct {
	Id        string                    `json:"id,omitempty"`
	Principal *SpacePermissionPrincipal `json:"principal,omitempty"`
	Operation *SpacePermissionOperation `json:"operation,omitempty"`
}

// SpacePermissionPrincipal identifies the entity a permission applies to.
// For groups the Id is the group name.
type SpacePermissionPrincipal struct {
	Type string `json:"type,omitempty"`
	Id   string `json:"id,omitempty"`
}

// SpacePermissionOperation describes the granted operation
type SpacePermissionOperation struct {
	Key        string `json:"key,omitempty"`
	TargetType string `json:"targetType,omitempty"`
}
