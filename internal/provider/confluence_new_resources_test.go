package provider

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"terraform-provider-confluence/internal/helpers"
)

// confTestServer emulates Confluence Cloud for the settings resource and space data source.
type confTestServer struct {
	server       *httptest.Server
	settingsBody string
	settings     string
	lastPutBody  string
	putCount     int
}

func newConfTestServer(t *testing.T) *confTestServer {
	s := &confTestServer{
		settings: `{"routeOverrideEnabled":true,"contentMode":"compact","spaceKey":"KEY"}`,
	}
	s.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/v2/spaces":
			fmt.Fprint(w, `{"results":[{"id":"987","key":"KEY","name":"Some Space","type":"global","status":"current","homepageId":"456"}]}`)
		case r.URL.Path == "/api/v2/spaces-empty":
			fmt.Fprint(w, `{"results":[]}`)
		case r.URL.Path == "/rest/api/space/KEY/settings" && r.Method == "GET":
			fmt.Fprint(w, s.settings)
		case r.URL.Path == "/rest/api/space/KEY/settings" && r.Method == "PUT":
			b, _ := io.ReadAll(r.Body)
			s.lastPutBody = string(b)
			s.settings = s.lastPutBody
			s.putCount++
			fmt.Fprint(w, s.settings)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(s.server.Close)
	return s
}

func (s *confTestServer) client() *helpers.Client {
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

func readSpaceDs(t *testing.T, client *helpers.Client, key string) (*datasource.ReadResponse, *SpaceDataSourceModel) {
	t.Helper()
	ctx := context.Background()
	d := &SpaceDataSource{client: client}
	schemaResp := &datasource.SchemaResponse{}
	d.Schema(ctx, datasource.SchemaRequest{}, schemaResp)

	// tfsdk.Config has no Set method - seed a Plan and reuse its Raw value
	seeder := tfsdk.Plan{Schema: schemaResp.Schema}
	if diags := seeder.Set(ctx, &SpaceDataSourceModel{Key: types.StringValue(key)}); diags.HasError() {
		t.Fatalf("failed to seed config: %v", diags)
	}
	cfg := tfsdk.Config{Schema: schemaResp.Schema, Raw: seeder.Raw}

	resp := &datasource.ReadResponse{}
	resp.State = tfsdk.State{Schema: schemaResp.Schema}
	d.Read(ctx, datasource.ReadRequest{Config: cfg}, resp)

	out := &SpaceDataSourceModel{}
	if !resp.State.Raw.IsNull() {
		resp.State.Get(ctx, out)
	}
	return resp, out
}

func TestSpaceDataSource(t *testing.T) {
	svr := newConfTestServer(t)

	resp, out := readSpaceDs(t, svr.client(), "KEY")
	if resp.Diagnostics.HasError() {
		t.Fatalf("Read returned errors: %v", resp.Diagnostics)
	}
	if out.Id.ValueString() != "987" || out.Name.ValueString() != "Some Space" {
		t.Errorf("unexpected space: id=%q name=%q", out.Id.ValueString(), out.Name.ValueString())
	}
	if out.Type.ValueString() != "global" || out.Status.ValueString() != "current" || out.HomepageId.ValueString() != "456" {
		t.Errorf("unexpected fields: type=%q status=%q homepage=%q",
			out.Type.ValueString(), out.Status.ValueString(), out.HomepageId.ValueString())
	}
}

func TestSpaceDataSourceNotFound(t *testing.T) {
	svr := newConfTestServer(t)
	// point at the empty-results variant by using a key the mux answers with []
	svr2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"results":[]}`)
	}))
	t.Cleanup(svr2.Close)
	host := strings.TrimPrefix(svr2.URL, "http://")
	client := helpers.NewClient(&helpers.NewClientInput{Site: host, SiteUseTLS: false, PublicSite: host, PublicSiteUseTLS: false, Context: "", Username: "u", Password: "p"})

	resp, _ := readSpaceDs(t, client, "NOPE")
	if !resp.Diagnostics.HasError() {
		t.Errorf("expected error for missing space")
	}
	_ = svr
}

func spaceSettingsSchema(t *testing.T) (resource.SchemaResponse, *SpaceSettingsResource) {
	t.Helper()
	r := &SpaceSettingsResource{}
	schemaResp := &resource.SchemaResponse{}
	r.Schema(context.Background(), resource.SchemaRequest{}, schemaResp)
	return *schemaResp, r
}

func TestSpaceSettingsLifecycle(t *testing.T) {
	svr := newConfTestServer(t)
	ctx := context.Background()
	schemaResp, r := spaceSettingsSchema(t)
	r.client = svr.client()

	model := &SpaceSettingsResourceModel{
		Key:                  types.StringValue("KEY"),
		RouteOverrideEnabled: types.BoolValue(true),
		ContentMode:          types.StringValue("compact"),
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
	if svr.lastPutBody != `{"routeOverrideEnabled":true,"contentMode":"compact"}` {
		t.Errorf("unexpected PUT body on create: %s", svr.lastPutBody)
	}
	var created SpaceSettingsResourceModel
	createResp.State.Get(ctx, &created)
	if created.Id.ValueString() != "KEY" || !created.RouteOverrideEnabled.ValueBool() || created.ContentMode.ValueString() != "compact" {
		t.Errorf("unexpected state after create: %+v", created)
	}

	// Read (server has drifted values)
	svr.settings = `{"routeOverrideEnabled":false,"contentMode":"standard","spaceKey":"KEY"}`
	readResp := &resource.ReadResponse{}
	readResp.State = tfsdk.State{Schema: schemaResp.Schema}
	r.Read(ctx, resource.ReadRequest{State: createResp.State}, readResp)
	if readResp.Diagnostics.HasError() {
		t.Fatalf("Read returned errors: %v", readResp.Diagnostics)
	}
	var read SpaceSettingsResourceModel
	readResp.State.Get(ctx, &read)
	if read.RouteOverrideEnabled.ValueBool() || read.ContentMode.ValueString() != "standard" {
		t.Errorf("expected drift to be picked up, got: %+v", read)
	}

	// Update
	updatePlan := tfsdk.Plan{Schema: schemaResp.Schema}
	updatePlan.Set(ctx, &SpaceSettingsResourceModel{
		Key:                  types.StringValue("KEY"),
		RouteOverrideEnabled: types.BoolValue(true),
		ContentMode:          types.StringValue("standard"),
	})
	updateResp := &resource.UpdateResponse{}
	updateResp.State = tfsdk.State{Schema: schemaResp.Schema}
	r.Update(ctx, resource.UpdateRequest{Plan: updatePlan, State: createResp.State}, updateResp)
	if updateResp.Diagnostics.HasError() {
		t.Fatalf("Update returned errors: %v", updateResp.Diagnostics)
	}
	if svr.lastPutBody != `{"routeOverrideEnabled":true,"contentMode":"standard"}` {
		t.Errorf("unexpected PUT body on update: %s", svr.lastPutBody)
	}

	// Delete resets to defaults
	delResp := &resource.DeleteResponse{}
	r.Delete(ctx, resource.DeleteRequest{State: updateResp.State}, delResp)
	if delResp.Diagnostics.HasError() {
		t.Fatalf("Delete returned errors: %v", delResp.Diagnostics)
	}
	if svr.lastPutBody != `{"routeOverrideEnabled":false,"contentMode":"standard"}` {
		t.Errorf("expected delete to reset defaults, got: %s", svr.lastPutBody)
	}
	if svr.putCount != 3 {
		t.Errorf("expected 3 PUTs (create, update, delete-reset), got %d", svr.putCount)
	}
}

func TestSpacePermissionResourceReadUserSubject(t *testing.T) {
	svr := newV2TestServer(t, func(s *v2TestServer, w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/v2/spaces":
			fmt.Fprint(w, `{"results":[{"id":"987","key":"KEY","name":"Some Space"}]}`)
		case r.URL.Path == "/api/v2/spaces/987/permissions":
			fmt.Fprint(w, `{
				"results":[
					{"id":"2001","principal":{"type":"user","id":"acc-123"},"operation":{"key":"read","targetType":"space"}},
					{"id":"2002","principal":{"type":"user","id":"acc-other"},"operation":{"key":"read","targetType":"space"}},
					{"id":"2003","principal":{"type":"group","id":"someGroup"},"operation":{"key":"read","targetType":"space"}}
				],
				"_links":{}
			}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	model := &SpacePermissionResourceModel{
		Key:       types.StringValue("KEY"),
		Group:     types.StringNull(),
		AccountId: types.StringValue("acc-123"),
		Operations: types.ListValueMust(types.StringType, []attr.Value{
			types.StringValue("read:space"),
		}),
		OperationIds: types.MapNull(types.StringType),
		Id:           types.StringValue(""),
	}

	resp, out := readSpacePermission(t, svr.client(), model)

	if resp.Diagnostics.HasError() {
		t.Fatalf("Read returned errors: %v", resp.Diagnostics)
	}
	if out.Id.ValueString() != "2001" {
		t.Errorf("expected only the matching user's permission id, got %q", out.Id.ValueString())
	}
	var opIds map[string]string
	out.OperationIds.ElementsAs(context.Background(), &opIds, false)
	if opIds["read:space"] != "2001" || len(opIds) != 1 {
		t.Errorf("unexpected operation ids: %v", opIds)
	}
}

func TestSpacePermissionCreateUserSubjectMapping(t *testing.T) {
	model := &SpacePermissionResourceModel{
		Key:       types.StringValue("KEY"),
		Group:     types.StringNull(),
		AccountId: types.StringValue("acc-123"),
		Operations: types.ListValueMust(types.StringType, []attr.Value{
			types.StringValue("read:space"),
			types.StringValue("create:page"),
		}),
	}
	requests := spacePermissionMappingFromResourceModel(context.Background(), model)
	if len(requests) != 2 {
		t.Fatalf("expected 2 permission requests, got %d", len(requests))
	}
	// read:space must come first (Confluence requires read before other grants)
	if requests[0].Subject.Type != "user" || requests[0].Subject.Identifier != "acc-123" {
		t.Errorf("expected user subject, got %+v", requests[0].Subject)
	}
	if requests[0].Operation.Key != "read" || requests[0].Operation.Target != "space" {
		t.Errorf("expected read:space first, got %s:%s", requests[0].Operation.Key, requests[0].Operation.Target)
	}
}
