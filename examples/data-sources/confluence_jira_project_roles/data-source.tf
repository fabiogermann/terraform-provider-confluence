# all project roles of the Jira instance
data "confluence_jira_project_roles" "all" {}

# a single role looked up by name
data "confluence_jira_project_roles" "developers" {
  name = "Developers"
}
