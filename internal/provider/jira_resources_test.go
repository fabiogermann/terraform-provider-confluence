package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"terraform-provider-confluence/internal/helpers"
)

// jiraTestServer emulates the Jira Cloud v3 API for project role membership tests.
type jiraTestServer struct {
	server      *httptest.Server
	actors      []string // actor identifiers currently in the role, kind:value
	lastMethod  string
	lastPath    string
	lastQuery   string
	lastBody    string
	roleMissing bool
}

func newJiraTestServer(t *testing.T) *jiraTestServer {
	s := &jiraTestServer{}
	s.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.lastMethod, s.lastPath, s.lastQuery = r.Method, r.URL.Path, r.URL.RawQuery
		if r.Body != nil {
			b, _ := io.ReadAll(r.Body)
			s.lastBody = string(b)
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == "GET" && r.URL.Path == "/rest/api/3/role":
			fmt.Fprint(w, `[
				{"id":10001,"name":"Administrators","description":"Admins"},
				{"id":10002,"name":"Developers","description":"People who write code"}
			]`)
		case r.Method == "GET" && r.URL.Path == "/rest/api/3/project/PROJ":
			fmt.Fprint(w, `{"id":"10050","key":"PROJ","name":"Project PROJ","description":"desc","projectTypeKey":"software","style":"next-gen","simplified":true,"archived":false,"url":"https://example.atlassian.net/browse/PROJ"}`)
		case r.Method == "GET" && r.URL.Path == "/rest/api/3/project/MISSING":
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"errorMessages":["No project could be found with key 'MISSING'."],"errors":{}}`)
		case r.URL.Path == "/rest/api/3/project/PROJ/role/10002":
			s.handleRole(w, r)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(s.server.Close)
	return s
}

func (s *jiraTestServer) handleRole(w http.ResponseWriter, r *http.Request) {
	if s.roleMissing {
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"errorMessages":["No role could be found."],"errors":{}}`)
		return
	}
	switch r.Method {
	case "POST":
		var body map[string][]string
		_ = json.Unmarshal([]byte(s.lastBody), &body)
		for kind, values := range body {
			for _, v := range values {
				s.actors = append(s.actors, kind+":"+v)
			}
		}
		s.writeRole(w)
	case "GET":
		s.writeRole(w)
	case "DELETE":
		q := r.URL.Query()
		for _, kind := range []string{"user", "group", "groupId"} {
			if v := q.Get(kind); v != "" {
				filtered := s.actors[:0]
				for _, a := range s.actors {
					if a != kind+":"+v {
						filtered = append(filtered, a)
					}
				}
				s.actors = filtered
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *jiraTestServer) writeRole(w http.ResponseWriter) {
	var actors []string
	for i, a := range s.actors {
		kind, value, _ := strings.Cut(a, ":")
		switch kind {
		case "user":
			actors = append(actors, fmt.Sprintf(`{"id":%d,"displayName":"User %s","type":"atlassian-user-role-actor","actorUser":{"accountId":"%s"}}`, 500+i, value, value))
		default: // group, groupId
			actors = append(actors, fmt.Sprintf(`{"id":%d,"displayName":"%s","type":"atlassian-group-role-actor","actorGroup":{"name":"%s","groupId":"%s"}}`, 500+i, value, value, value))
		}
	}
	fmt.Fprintf(w, `{"id":10002,"name":"Developers","description":"People who write code","actors":[%s]}`, strings.Join(actors, ","))
}

func (s *jiraTestServer) client() *helpers.Client {
	host := strings.TrimPrefix(s.server.URL, "http://")
	return helpers.NewClient(&helpers.NewClientInput{
		Site:             host,
		SiteUseTLS:       false,
		PublicSite:       host,
		PublicSiteUseTLS: false,
		Context:          "",
		Username:         "user",
		Password:         "pass",
	})
}

func jiraRoleMemberSchema(t *testing.T) (resource.SchemaResponse, *JiraProjectRoleMemberResource) {
	t.Helper()
	r := &JiraProjectRoleMemberResource{}
	schemaResp := &resource.SchemaResponse{}
	r.Schema(context.Background(), resource.SchemaRequest{}, schemaResp)
	return *schemaResp, r
}

func TestJiraProjectRoleMemberGroupLifecycle(t *testing.T) {
	svr := newJiraTestServer(t)
	ctx := context.Background()
	schemaResp, r := jiraRoleMemberSchema(t)
	r.client = svr.client()

	model := &JiraProjectRoleMemberResourceModel{
		Project:   types.StringValue("PROJ"),
		Role:      types.StringValue("Developers"),
		Group:     types.StringValue("developers"),
		GroupId:   types.StringNull(),
		AccountId: types.StringNull(),
	}

	// Create
	plan := tfsdk.Plan{Schema: schemaResp.Schema}
	if diags := plan.Set(ctx, model); diags.HasError() {
		t.Fatalf("failed to seed plan: %v", diags)
	}
	createResp := &resource.CreateResponse{}
	createResp.State = tfsdk.State{Schema: schemaResp.Schema}
	r.Create(ctx, resource.CreateRequest{Plan: plan}, createResp)
	if createResp.Diagnostics.HasError() {
		t.Fatalf("Create returned errors: %v", createResp.Diagnostics)
	}
	var created JiraProjectRoleMemberResourceModel
	createResp.State.Get(ctx, &created)
	if created.Id.ValueString() != "PROJ/10002/group:developers" {
		t.Errorf("unexpected id after create: %q", created.Id.ValueString())
	}
	if svr.lastBody != `{"group":["developers"]}` {
		t.Errorf("unexpected POST body: %s", svr.lastBody)
	}

	// Read (membership present)
	readResp := &resource.ReadResponse{}
	readResp.State = tfsdk.State{Schema: schemaResp.Schema}
	r.Read(ctx, resource.ReadRequest{State: createResp.State}, readResp)
	if readResp.Diagnostics.HasError() {
		t.Fatalf("Read returned errors: %v", readResp.Diagnostics)
	}
	if readResp.State.Raw.IsNull() {
		t.Errorf("expected membership to still exist")
	}

	// Read (membership removed externally)
	svr.actors = nil
	readResp2 := &resource.ReadResponse{}
	readResp2.State = tfsdk.State{Schema: schemaResp.Schema}
	r.Read(ctx, resource.ReadRequest{State: createResp.State}, readResp2)
	if !readResp2.State.Raw.IsNull() {
		t.Errorf("expected resource to be removed from state when actor is gone")
	}

	// Delete
	svr.actors = []string{"group:developers"}
	delResp := &resource.DeleteResponse{}
	r.Delete(ctx, resource.DeleteRequest{State: createResp.State}, delResp)
	if delResp.Diagnostics.HasError() {
		t.Fatalf("Delete returned errors: %v", delResp.Diagnostics)
	}
	if svr.lastMethod != "DELETE" || svr.lastQuery != "group=developers" {
		t.Errorf("expected DELETE with group=developers, got %s ?%s", svr.lastMethod, svr.lastQuery)
	}
	if len(svr.actors) != 0 {
		t.Errorf("expected actor to be removed on server, have: %v", svr.actors)
	}
}

func TestJiraProjectRoleMemberAccountId(t *testing.T) {
	svr := newJiraTestServer(t)
	ctx := context.Background()
	schemaResp, r := jiraRoleMemberSchema(t)
	r.client = svr.client()

	model := &JiraProjectRoleMemberResourceModel{
		Project:   types.StringValue("PROJ"),
		Role:      types.StringValue("Developers"),
		Group:     types.StringNull(),
		GroupId:   types.StringNull(),
		AccountId: types.StringValue("5b10ac8d82e05b22cc7d4ef5"),
	}

	plan := tfsdk.Plan{Schema: schemaResp.Schema}
	plan.Set(ctx, model)
	createResp := &resource.CreateResponse{}
	createResp.State = tfsdk.State{Schema: schemaResp.Schema}
	r.Create(ctx, resource.CreateRequest{Plan: plan}, createResp)
	if createResp.Diagnostics.HasError() {
		t.Fatalf("Create returned errors: %v", createResp.Diagnostics)
	}
	if svr.lastBody != `{"user":["5b10ac8d82e05b22cc7d4ef5"]}` {
		t.Errorf("unexpected POST body for user actor: %s", svr.lastBody)
	}

	// Read finds the user actor
	readResp := &resource.ReadResponse{}
	readResp.State = tfsdk.State{Schema: schemaResp.Schema}
	r.Read(ctx, resource.ReadRequest{State: createResp.State}, readResp)
	if readResp.Diagnostics.HasError() || readResp.State.Raw.IsNull() {
		t.Fatalf("expected user membership to be found, diags: %v", readResp.Diagnostics)
	}

	// Delete uses the user query parameter
	delResp := &resource.DeleteResponse{}
	r.Delete(ctx, resource.DeleteRequest{State: createResp.State}, delResp)
	if svr.lastQuery != "user=5b10ac8d82e05b22cc7d4ef5" {
		t.Errorf("expected DELETE with user param, got ?%s", svr.lastQuery)
	}
}

func TestJiraProjectRoleMemberUnknownRole(t *testing.T) {
	svr := newJiraTestServer(t)
	ctx := context.Background()
	schemaResp, r := jiraRoleMemberSchema(t)
	r.client = svr.client()

	model := &JiraProjectRoleMemberResourceModel{
		Project:   types.StringValue("PROJ"),
		Role:      types.StringValue("NoSuchRole"),
		Group:     types.StringValue("developers"),
		GroupId:   types.StringNull(),
		AccountId: types.StringNull(),
	}
	plan := tfsdk.Plan{Schema: schemaResp.Schema}
	plan.Set(ctx, model)
	createResp := &resource.CreateResponse{}
	createResp.State = tfsdk.State{Schema: schemaResp.Schema}
	r.Create(ctx, resource.CreateRequest{Plan: plan}, createResp)
	if !createResp.Diagnostics.HasError() {
		t.Errorf("expected error for unknown role name")
	}
}

func readJiraProjectDs(t *testing.T, client *helpers.Client, key string) (*datasource.ReadResponse, *JiraProjectDataSourceModel) {
	t.Helper()
	ctx := context.Background()
	d := &JiraProjectDataSource{client: client}
	schemaResp := &datasource.SchemaResponse{}
	d.Schema(ctx, datasource.SchemaRequest{}, schemaResp)

	// tfsdk.Config has no Set method - seed a Plan and reuse its Raw value
	seeder := tfsdk.Plan{Schema: schemaResp.Schema}
	if diags := seeder.Set(ctx, &JiraProjectDataSourceModel{Key: types.StringValue(key)}); diags.HasError() {
		t.Fatalf("failed to seed config: %v", diags)
	}
	cfg := tfsdk.Config{Schema: schemaResp.Schema, Raw: seeder.Raw}

	resp := &datasource.ReadResponse{}
	resp.State = tfsdk.State{Schema: schemaResp.Schema}
	d.Read(ctx, datasource.ReadRequest{Config: cfg}, resp)

	out := &JiraProjectDataSourceModel{}
	if !resp.State.Raw.IsNull() {
		resp.State.Get(ctx, out)
	}
	return resp, out
}

func TestJiraProjectDataSource(t *testing.T) {
	svr := newJiraTestServer(t)

	resp, out := readJiraProjectDs(t, svr.client(), "PROJ")
	if resp.Diagnostics.HasError() {
		t.Fatalf("Read returned errors: %v", resp.Diagnostics)
	}
	if out.Id.ValueString() != "10050" || out.Name.ValueString() != "Project PROJ" {
		t.Errorf("unexpected project: id=%q name=%q", out.Id.ValueString(), out.Name.ValueString())
	}
	if out.ProjectTypeKey.ValueString() != "software" || !out.Simplified.ValueBool() || out.Archived.ValueBool() {
		t.Errorf("unexpected flags: type=%q simplified=%v archived=%v",
			out.ProjectTypeKey.ValueString(), out.Simplified.ValueBool(), out.Archived.ValueBool())
	}

	resp404, _ := readJiraProjectDs(t, svr.client(), "MISSING")
	if !resp404.Diagnostics.HasError() {
		t.Errorf("expected error for missing project")
	}
}

func readJiraRolesDs(t *testing.T, client *helpers.Client, name types.String) (*datasource.ReadResponse, *JiraProjectRolesDataSourceModel) {
	t.Helper()
	ctx := context.Background()
	d := &JiraProjectRolesDataSource{client: client}
	schemaResp := &datasource.SchemaResponse{}
	d.Schema(ctx, datasource.SchemaRequest{}, schemaResp)

	// tfsdk.Config has no Set method - seed a Plan and reuse its Raw value
	seeder := tfsdk.Plan{Schema: schemaResp.Schema}
	if diags := seeder.Set(ctx, &JiraProjectRolesDataSourceModel{Name: name}); diags.HasError() {
		t.Fatalf("failed to seed config: %v", diags)
	}
	cfg := tfsdk.Config{Schema: schemaResp.Schema, Raw: seeder.Raw}

	resp := &datasource.ReadResponse{}
	resp.State = tfsdk.State{Schema: schemaResp.Schema}
	d.Read(ctx, datasource.ReadRequest{Config: cfg}, resp)

	out := &JiraProjectRolesDataSourceModel{}
	if !resp.State.Raw.IsNull() {
		resp.State.Get(ctx, out)
	}
	return resp, out
}

func TestJiraProjectRolesDataSource(t *testing.T) {
	svr := newJiraTestServer(t)

	// unfiltered
	resp, out := readJiraRolesDs(t, svr.client(), types.StringNull())
	if resp.Diagnostics.HasError() {
		t.Fatalf("Read returned errors: %v", resp.Diagnostics)
	}
	if len(out.Roles) != 2 {
		t.Fatalf("expected 2 roles, got %d", len(out.Roles))
	}

	// filtered, case insensitive
	resp2, out2 := readJiraRolesDs(t, svr.client(), types.StringValue("developers"))
	if resp2.Diagnostics.HasError() {
		t.Fatalf("Read returned errors: %v", resp2.Diagnostics)
	}
	if len(out2.Roles) != 1 || out2.Roles[0].Id.ValueInt64() != 10002 {
		t.Fatalf("expected only role 10002, got %+v", out2.Roles)
	}

	// filtered to nothing -> error
	resp3, _ := readJiraRolesDs(t, svr.client(), types.StringValue("nope"))
	if !resp3.Diagnostics.HasError() {
		t.Errorf("expected error when role name matches nothing")
	}
}
