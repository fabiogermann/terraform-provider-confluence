package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"terraform-provider-confluence/internal/helpers"
)

// v2TestServer emulates the Confluence Cloud v2 API. Any call to a removed v1
// space endpoint is recorded in v1Hits so tests can assert the provider no
// longer calls them (Atlassian removed them, they return 410 Gone).
type v2TestServer struct {
	server *httptest.Server
	v1Hits []string
	pages  map[string]string
}

func newV2TestServer(t *testing.T, handler func(s *v2TestServer, w http.ResponseWriter, r *http.Request)) *v2TestServer {
	s := &v2TestServer{pages: make(map[string]string)}
	s.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/rest/api/") {
			s.v1Hits = append(s.v1Hits, r.Method+" "+r.URL.String())
			w.WriteHeader(http.StatusGone)
			fmt.Fprint(w, `{"status_code": 410, "message": "This deprecated endpoint has been removed."}`)
			return
		}
		handler(s, w, r)
	}))
	t.Cleanup(s.server.Close)
	return s
}

func (s *v2TestServer) client() *helpers.Client {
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

func readSpacePermission(t *testing.T, client *helpers.Client, model *SpacePermissionResourceModel) (*resource.ReadResponse, *SpacePermissionResourceModel) {
	t.Helper()
	ctx := context.Background()

	r := &SpacePermissionResource{client: client}
	schemaResp := &resource.SchemaResponse{}
	r.Schema(ctx, resource.SchemaRequest{}, schemaResp)

	state := tfsdk.State{Schema: schemaResp.Schema}
	if diags := state.Set(ctx, model); diags.HasError() {
		t.Fatalf("failed to seed state: %v", diags)
	}

	resp := &resource.ReadResponse{}
	resp.State.Schema = schemaResp.Schema
	r.Read(ctx, resource.ReadRequest{State: state}, resp)

	out := &SpacePermissionResourceModel{}
	if !resp.State.Raw.IsNull() {
		if diags := resp.State.Get(ctx, out); diags.HasError() {
			t.Fatalf("failed to read state: %v", diags)
		}
	}
	return resp, out
}

func TestSpacePermissionResourceReadUsesV2Api(t *testing.T) {
	svr := newV2TestServer(t, func(s *v2TestServer, w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/v2/spaces" && r.URL.Query().Get("keys") == "KEY":
			fmt.Fprint(w, `{"results":[{"id":"987","key":"KEY","name":"Some Space","type":"global","status":"current"}]}`)
		case r.URL.Path == "/api/v2/spaces/987/permissions" && r.URL.Query().Get("cursor") == "":
			fmt.Fprint(w, `{
				"results":[
					{"id":"1001","principal":{"type":"group","id":"groupName"},"operation":{"key":"create","targetType":"page"}},
					{"id":"1002","principal":{"type":"group","id":"otherGroup"},"operation":{"key":"read","targetType":"space"}},
					{"id":"1003","principal":{"type":"user","id":"abc123account"},"operation":{"key":"read","targetType":"space"}}
				],
				"_links":{"next":"/wiki/api/v2/spaces/987/permissions?limit=250&cursor=cursor2"}
			}`)
		case r.URL.Path == "/api/v2/spaces/987/permissions" && r.URL.Query().Get("cursor") == "cursor2":
			fmt.Fprint(w, `{
				"results":[
					{"id":"1004","principal":{"type":"group","id":"groupName"},"operation":{"key":"read","targetType":"space"}}
				],
				"_links":{}
			}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	model := &SpacePermissionResourceModel{
		Key:   types.StringValue("KEY"),
		Group: types.StringValue("groupName"),
		Operations: types.ListValueMust(types.StringType, []attr.Value{
			types.StringValue("create:page"),
			types.StringValue("read:space"),
		}),
		OperationIds: types.MapNull(types.StringType),
		Id:           types.StringValue(""),
	}

	resp, out := readSpacePermission(t, svr.client(), model)

	if resp.Diagnostics.HasError() {
		t.Fatalf("Read returned errors: %v", resp.Diagnostics)
	}
	if len(svr.v1Hits) > 0 {
		t.Fatalf("provider called removed v1 endpoints: %v", svr.v1Hits)
	}
	if out.Id.ValueString() != "1001:1004" {
		t.Errorf("expected id %q, got %q", "1001:1004", out.Id.ValueString())
	}

	var opIds map[string]string
	out.OperationIds.ElementsAs(context.Background(), &opIds, false)
	if len(opIds) != 2 {
		t.Fatalf("expected 2 operation ids, got %d: %v", len(opIds), opIds)
	}
	if opIds["create:page"] != "1001" {
		t.Errorf("expected create:page=1001, got %q", opIds["create:page"])
	}
	if opIds["read:space"] != "1004" {
		t.Errorf("expected read:space=1004, got %q", opIds["read:space"])
	}
}

func TestSpacePermissionResourceReadSpaceGone(t *testing.T) {
	svr := newV2TestServer(t, func(s *v2TestServer, w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"results":[]}`)
	})

	model := &SpacePermissionResourceModel{
		Key:   types.StringValue("KEY"),
		Group: types.StringValue("groupName"),
		Operations: types.ListValueMust(types.StringType, []attr.Value{
			types.StringValue("read:space"),
		}),
		OperationIds: types.MapNull(types.StringType),
		Id:           types.StringValue("1001"),
	}

	resp, _ := readSpacePermission(t, svr.client(), model)

	if resp.Diagnostics.HasError() {
		t.Fatalf("Read returned errors: %v", resp.Diagnostics)
	}
	if !resp.State.Raw.IsNull() {
		t.Errorf("expected resource to be removed from state when space is gone")
	}
}

func readSpace(t *testing.T, client *helpers.Client, model *SpaceResourceModel) (*resource.ReadResponse, *SpaceResourceModel) {
	t.Helper()
	ctx := context.Background()

	r := &SpaceResource{client: client}
	schemaResp := &resource.SchemaResponse{}
	r.Schema(ctx, resource.SchemaRequest{}, schemaResp)

	state := tfsdk.State{Schema: schemaResp.Schema}
	if diags := state.Set(ctx, model); diags.HasError() {
		t.Fatalf("failed to seed state: %v", diags)
	}

	resp := &resource.ReadResponse{}
	resp.State.Schema = schemaResp.Schema
	r.Read(ctx, resource.ReadRequest{State: state}, resp)

	out := &SpaceResourceModel{}
	if !resp.State.Raw.IsNull() {
		if diags := resp.State.Get(ctx, out); diags.HasError() {
			t.Fatalf("failed to read state: %v", diags)
		}
	}
	return resp, out
}

func TestSpaceResourceReadUsesV2Api(t *testing.T) {
	svr := newV2TestServer(t, func(s *v2TestServer, w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v2/spaces" && r.URL.Query().Get("keys") == "KEY" {
			fmt.Fprint(w, `{"results":[{"id":"987","key":"KEY","name":"Some Space","type":"global","status":"current"}]}`)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})

	model := &SpaceResourceModel{
		Key:  types.StringValue("KEY"),
		Name: types.StringValue("Old Name"),
		Id:   types.StringValue("111"),
	}

	resp, out := readSpace(t, svr.client(), model)

	if resp.Diagnostics.HasError() {
		t.Fatalf("Read returned errors: %v", resp.Diagnostics)
	}
	if len(svr.v1Hits) > 0 {
		t.Fatalf("provider called removed v1 endpoints: %v", svr.v1Hits)
	}
	if out.Id.ValueString() != "987" {
		t.Errorf("expected id %q, got %q", "987", out.Id.ValueString())
	}
	if out.Name.ValueString() != "Some Space" {
		t.Errorf("expected name refreshed from API, got %q", out.Name.ValueString())
	}
}

func TestSpaceResourceReadSpaceGone(t *testing.T) {
	svr := newV2TestServer(t, func(s *v2TestServer, w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"results":[]}`)
	})

	model := &SpaceResourceModel{
		Key:  types.StringValue("KEY"),
		Name: types.StringValue("Some Space"),
		Id:   types.StringValue("987"),
	}

	resp, _ := readSpace(t, svr.client(), model)

	if resp.Diagnostics.HasError() {
		t.Fatalf("Read returned errors: %v", resp.Diagnostics)
	}
	if !resp.State.Raw.IsNull() {
		t.Errorf("expected resource to be removed from state when space is gone")
	}
}
