## 1.1.2

FIXES:
* `confluence_space_settings`: fix "Value Conversion Error ... Path: features ... cannot handle unknown values" when the `features` block is omitted. The block is now Optional-only (absent = unmanaged), so no unknown object can reach the state model. Unconfigured blocks no longer trigger gateway calls; no-op updates keep prior state instead of rewriting.

## 1.1.1

FIXES:
* `confluence_space_settings` features block: reads now use the persisted query the Confluence features panel uses (`EditFeaturesPanelSpaceTypeSettingsQuery`) - raw ad-hoc GraphQL queries are rejected by the gateway. Both plausible variables shapes are tried, the response is searched for the settings object at any nesting depth, and a missing object is an explicit error instead of silently reading all toggles as disabled.

## 1.1.0

FEATURES:
* `confluence_space_settings`: new `features` block managing the per-space feature toggles (Space settings > Features): `folders_enabled`, `blogs_enabled`, `databases_enabled`, `slides_enabled`, `embeds_enabled`, `whiteboards_enabled`, `live_pages_enabled`, `smart_folders_enabled`, `analytics_enabled`, `automation_enabled`, `calendars_enabled`, `content_manager_enabled`, `questions_enabled`, `shortcuts_enabled`, `apps_enabled`. Only attributes you set are managed; unset toggles keep the space's current values (read-merge-write). NOTE: this uses the undocumented Atlassian GraphQL gateway the Confluence UI uses - it may break without notice.

## 1.0.0

BREAKING CHANGES:
* `confluence_space` and `confluence_space_permission` reads migrated to the Confluence Cloud v2 API after Atlassian removed the v1 endpoints (`GET /rest/api/space/{key}`, `GET /rest/api/space/{key}?expand=permissions` now return 410 Gone)
* `confluence_space`/`confluence_space_permission`: resources whose space no longer exists are now removed from state instead of raising an error
* provider configuration is now also used for Jira calls; a `Clients` struct is passed to resources/data sources

FEATURES:
* new resource `confluence_jira_project_role_member` - project role membership for groups (name or `group_id`) and individuals (`account_id`)
* new data source `confluence_jira_project` - look a Jira project up by key
* new data source `confluence_jira_project_roles` - list Jira project roles or filter by name
* new resource `confluence_space_settings` - manage per-space feature toggles (`route_override_enabled`, `content_mode`)
* new data source `confluence_space` - look a Confluence space up by key
* `confluence_space_permission`: `account_id` attribute for permissioning individual users (exactly one of `group`/`account_id`)
* provider: new optional `jira_context` attribute

ENHANCEMENTS:
* dependencies upgraded: terraform-plugin-framework v1.19.0, terraform-plugin-sdk/v2 v2.41.1, terraform-plugin-go v0.31.0, terraform-plugin-log v0.11.0, terraform-plugin-docs v0.25.0; go 1.26
* docs regenerated with tfplugindocs; examples now embedded on every page
* tests: active test suite covering request payloads, pagination and schema validation

## 0.2.16

FIXES: 
* fixed issue when atlassian group has more than 200 members - added pagination


## 0.1.0 (Unreleased)

FEATURES:
