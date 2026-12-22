package provider

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
)

// TestProviderSchemaSmoke instantiates the real protocol server and requests the
// full provider schema. This runs the framework's own schema validation for
// every resource and data source (including config validators), which the
// unit tests calling Schema() directly do not exercise.
func TestProviderSchemaSmoke(t *testing.T) {
	server, err := testAccProtoV6ProviderFactories["confluence"]()
	if err != nil {
		t.Fatalf("failed to instantiate provider server: %v", err)
	}

	resp, err := server.GetProviderSchema(context.Background(), &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatalf("GetProviderSchema failed: %v", err)
	}

	for _, diag := range resp.Diagnostics {
		if diag.Severity == tfprotov6.DiagnosticSeverityError {
			t.Fatalf("schema diagnostic error: %s: %s", diag.Summary, diag.Detail)
		}
	}

	expectedResources := []string{
		"confluence_group",
		"confluence_group_membership",
		"confluence_space",
		"confluence_space_permission",
		"confluence_space_settings",
		"confluence_jira_project_role_member",
	}
	for _, name := range expectedResources {
		if _, ok := resp.ResourceSchemas[name]; !ok {
			t.Errorf("expected resource %q in provider schema", name)
		}
	}

	expectedDataSources := []string{
		"confluence_group_membership",
		"confluence_space",
		"confluence_jira_project",
		"confluence_jira_project_roles",
	}
	for _, name := range expectedDataSources {
		if _, ok := resp.DataSourceSchemas[name]; !ok {
			t.Errorf("expected data source %q in provider schema", name)
		}
	}
}
