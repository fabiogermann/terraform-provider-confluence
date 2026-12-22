# add a group to a project role
resource "confluence_jira_project_role_member" "developers_group" {
  project = "PROJ"
  role    = "Developers"
  group   = "project-developers"
}

# add an individual user (by Atlassian account id) to a project role
resource "confluence_jira_project_role_member" "project_admin" {
  project    = "PROJ"
  role       = "Administrators"
  account_id = "5b10ac8d82e05b22cc7d4ef5"
}
