resource "confluence_space_settings" "test_space_settings" {
  key                    = "TST"
  route_override_enabled = false
  content_mode           = "compact"

  # Per-space feature toggles (Space settings > Features).
  # Only the attributes you set are managed; the rest keep
  # whatever value the space already has.
  features {
    folders_enabled     = true
    blogs_enabled       = false
    whiteboards_enabled = true
  }
}
