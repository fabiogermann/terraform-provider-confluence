resource "confluence_space_permission" "test_space_permissions" {
  key = "TST"
  operations = [
    "create:comment",
    "read:space",
  ]
  group = "group_name"
}

# permissions for an individual user (by Atlassian account id)
resource "confluence_space_permission" "test_user_permissions" {
  key = "TST"
  operations = [
    "read:space",
  ]
  account_id = "5b10ac8d82e05b22cc7d4ef5"
}
