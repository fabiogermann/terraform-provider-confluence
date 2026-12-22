package transferobjects

// JiraProject is the subset of the Jira Cloud project object used by this provider.
// Returned by GET /rest/api/3/project/{projectIdOrKey}
type JiraProject struct {
	Id             string `json:"id,omitempty"`
	Key            string `json:"key,omitempty"`
	Name           string `json:"name,omitempty"`
	Description    string `json:"description,omitempty"`
	ProjectTypeKey string `json:"projectTypeKey,omitempty"`
	Style          string `json:"style,omitempty"`
	Simplified     bool   `json:"simplified"`
	Archived       bool   `json:"archived"`
	Url            string `json:"url,omitempty"`
}

// JiraProjectRole is a Jira project role. GET /rest/api/3/role returns the
// roles without actors; GET /rest/api/3/project/{key}/role/{id} includes them.
type JiraProjectRole struct {
	Id          int64           `json:"id,omitempty"`
	Name        string          `json:"name,omitempty"`
	Description string          `json:"description,omitempty"`
	Actors      []JiraRoleActor `json:"actors,omitempty"`
}

// JiraRoleActor is a single actor (user or group) in a project role
type JiraRoleActor struct {
	Id          int64           `json:"id,omitempty"`
	DisplayName string          `json:"displayName,omitempty"`
	Type        string          `json:"type,omitempty"` // atlassian-user-role-actor | atlassian-group-role-actor
	ActorUser   *JiraActorUser  `json:"actorUser,omitempty"`
	ActorGroup  *JiraActorGroup `json:"actorGroup,omitempty"`
}

// JiraActorUser identifies a user actor by accountId
type JiraActorUser struct {
	AccountId string `json:"accountId,omitempty"`
}

// JiraActorGroup identifies a group actor by name and/or groupId
type JiraActorGroup struct {
	Name        string `json:"name,omitempty"`
	DisplayName string `json:"displayName,omitempty"`
	GroupId     string `json:"groupId,omitempty"`
}

// JiraActorsMap is the request body for POST /rest/api/3/project/{key}/role/{id}
// Exactly one field should be set.
type JiraActorsMap struct {
	User    []string `json:"user,omitempty"`
	Group   []string `json:"group,omitempty"`
	GroupId []string `json:"groupId,omitempty"`
}
