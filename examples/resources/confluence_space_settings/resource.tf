resource "confluence_space_settings" "test_space_settings" {
  key                    = "TST"
  route_override_enabled = false
  content_mode           = "compact"
}
