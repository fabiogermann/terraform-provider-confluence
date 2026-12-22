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

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"terraform-provider-confluence/internal/helpers"
)

// gatewayTestServer emulates the Confluence v1 settings endpoint plus the
// undocumented GraphQL gateway used for space features.
type gatewayTestServer struct {
	server           *httptest.Server
	settings         string
	features         map[string]interface{} // current server-side spaceTypeSettings
	lastMutationBody map[string]interface{}
	mutationCalls    int
	queryCalls       int
	failQuery        bool
}

func newGatewayTestServer(t *testing.T) *gatewayTestServer {
	s := &gatewayTestServer{
		settings: `{"routeOverrideEnabled":false,"contentMode":"standard","spaceKey":"KEY"}`,
		features: map[string]interface{}{
			"enabledContentTypes": map[string]interface{}{
				"isBlogsEnabled": true, "isDatabasesEnabled": true, "isSlidesEnabled": true,
				"isEmbedsEnabled": true, "isWhiteboardsEnabled": true, "isLivePagesEnabled": false,
				"isFoldersEnabled": true, "isSmartFoldersEnabled": false,
			},
			"enabledFeatures": map[string]interface{}{
				"isAnalyticsEnabled": false, "isAutomationEnabled": true, "isCalendarsEnabled": false,
				"isContentManagerEnabled": false, "isQuestionsEnabled": false,
				"isShortcutsEnabled": true, "isAppsEnabled": false,
			},
		},
	}
	s.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		body, _ := io.ReadAll(r.Body)
		switch {
		case r.URL.Path == "/rest/api/space/KEY/settings" && r.Method == "GET":
			fmt.Fprint(w, s.settings)
		case r.URL.Path == "/rest/api/space/KEY/settings" && r.Method == "PUT":
			s.settings = string(body)
			fmt.Fprint(w, s.settings)
		case strings.HasPrefix(r.URL.Path, "/gateway/api/graphql/pq/") &&
			r.URL.Query().Get("operation") == "EditFeaturesPanelSpaceTypeSettingsQuery":
			s.queryCalls++
			if s.failQuery {
				fmt.Fprint(w, `{"errors":[{"message":"PersistedQueryNotFound"}]}`)
				return
			}
			var req map[string]interface{}
			_ = json.Unmarshal(body, &req)
			variables, _ := req["variables"].(map[string]interface{})
			if _, wrapped := variables["input"]; !wrapped {
				// only the input-wrapped variables shape is accepted, so the
				// provider's fallback logic is exercised
				fmt.Fprint(w, `{"errors":[{"message":"Validation error: Variable 'input' of required type was not provided"}]}`)
				return
			}
			// answer with a deeper nesting than data.spaceTypeSettings, so the
			// tolerant response extraction is exercised
			fmt.Fprintf(w, `{"data":{"space":{"spaceTypeSettings":%s}}}`, mustJSON(t, s.features))
		case strings.HasPrefix(r.URL.Path, "/gateway/api/graphql/pq/") &&
			r.URL.Query().Get("operation") == "EditFeaturesUpdateSpaceTypeSettingsMutation":
			s.mutationCalls++
			var req map[string]interface{}
			_ = json.Unmarshal(body, &req)
			s.lastMutationBody = req
			input := req["variables"].(map[string]interface{})["input"].(map[string]interface{})
			s.features = input["spaceTypeSettings"].(map[string]interface{})
			fmt.Fprintf(w, `{"data":{"updateSpaceTypeSettings":{"spaceTypeSettings":%s,"__typename":"UpdateSpaceTypeSettingsPayload"}}}`,
				mustJSON(t, s.features))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(s.server.Close)
	return s
}

func (s *gatewayTestServer) writeFeatures(w http.ResponseWriter, t *testing.T) {
	fmt.Fprintf(w, `{"data":{"spaceTypeSettings":%s}}`, mustJSON(t, s.features))
}

func mustJSON(t *testing.T, v interface{}) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (s *gatewayTestServer) client() *helpers.Client {
	host := strings.TrimPrefix(s.server.URL, "http://")
	return helpers.NewClient(&helpers.NewClientInput{
		Site: host, SiteUseTLS: false, PublicSite: host, PublicSiteUseTLS: false,
		Context: "", Username: "user", Password: "pass",
	})
}

func fullFeaturesModel() *SpaceFeaturesModel {
	return &SpaceFeaturesModel{
		BlogsEnabled:          types.BoolNull(),
		DatabasesEnabled:      types.BoolNull(),
		SlidesEnabled:         types.BoolNull(),
		EmbedsEnabled:         types.BoolNull(),
		WhiteboardsEnabled:    types.BoolNull(),
		LivePagesEnabled:      types.BoolNull(),
		FoldersEnabled:        types.BoolNull(),
		SmartFoldersEnabled:   types.BoolNull(),
		AnalyticsEnabled:      types.BoolNull(),
		AutomationEnabled:     types.BoolNull(),
		CalendarsEnabled:      types.BoolNull(),
		ContentManagerEnabled: types.BoolNull(),
		QuestionsEnabled:      types.BoolNull(),
		ShortcutsEnabled:      types.BoolNull(),
		AppsEnabled:           types.BoolNull(),
	}
}

func createSpaceSettings(t *testing.T, r *SpaceSettingsResource, schemaResp resource.SchemaResponse, model *SpaceSettingsResourceModel) (*resource.CreateResponse, *SpaceSettingsResourceModel) {
	t.Helper()
	ctx := context.Background()
	plan := tfsdk.Plan{Schema: schemaResp.Schema}
	if diags := plan.Set(ctx, model); diags.HasError() {
		t.Fatalf("failed to seed plan: %v", diags)
	}
	resp := &resource.CreateResponse{}
	resp.State = tfsdk.State{Schema: schemaResp.Schema}
	r.Create(ctx, resource.CreateRequest{Plan: plan}, resp)
	out := &SpaceSettingsResourceModel{}
	if !resp.State.Raw.IsNull() {
		resp.State.Get(ctx, out)
	}
	return resp, out
}

func TestSpaceSettingsFeaturesCreateMerge(t *testing.T) {
	svr := newGatewayTestServer(t)
	schemaResp, r := spaceSettingsSchema(t)
	r.client = svr.client()

	features := fullFeaturesModel()
	features.FoldersEnabled = types.BoolValue(false) // only toggle we manage

	_, out := createSpaceSettings(t, r, schemaResp, &SpaceSettingsResourceModel{
		Key:                  types.StringValue("KEY"),
		RouteOverrideEnabled: types.BoolValue(false),
		ContentMode:          types.StringValue("standard"),
		Features:             features,
	})

	if svr.mutationCalls != 1 {
		t.Fatalf("expected 1 mutation call, got %d", svr.mutationCalls)
	}
	// unmanaged toggles must keep the server-side values (merge, not replace)
	ct := svr.lastMutationBody["variables"].(map[string]interface{})["input"].(map[string]interface{})["spaceTypeSettings"].(map[string]interface{})["enabledContentTypes"].(map[string]interface{})
	if ct["isFoldersEnabled"] != false {
		t.Errorf("managed toggle: expected isFoldersEnabled=false, got %v", ct["isFoldersEnabled"])
	}
	if ct["isBlogsEnabled"] != true {
		t.Errorf("unmanaged toggle was clobbered: expected isBlogsEnabled=true, got %v", ct["isBlogsEnabled"])
	}
	if ct["isWhiteboardsEnabled"] != true {
		t.Errorf("unmanaged toggle was clobbered: expected isWhiteboardsEnabled=true, got %v", ct["isWhiteboardsEnabled"])
	}
	f := svr.lastMutationBody["variables"].(map[string]interface{})["input"].(map[string]interface{})["spaceTypeSettings"].(map[string]interface{})["enabledFeatures"].(map[string]interface{})
	if f["isAutomationEnabled"] != true {
		t.Errorf("unmanaged feature was clobbered: expected isAutomationEnabled=true, got %v", f["isAutomationEnabled"])
	}
	// state reflects the mutation response
	if out.Features == nil || out.Features.FoldersEnabled.ValueBool() != false || out.Features.BlogsEnabled.ValueBool() != true {
		t.Errorf("unexpected state features: %+v", out.Features)
	}
}

func TestSpaceSettingsFeaturesUpdateNoopSkipsGateway(t *testing.T) {
	svr := newGatewayTestServer(t)
	ctx := context.Background()
	schemaResp, r := spaceSettingsSchema(t)
	r.client = svr.client()

	features := fullFeaturesModel()
	features.FoldersEnabled = types.BoolValue(false)
	model := &SpaceSettingsResourceModel{
		Key:                  types.StringValue("KEY"),
		RouteOverrideEnabled: types.BoolValue(false),
		ContentMode:          types.StringValue("standard"),
		Features:             features,
	}
	createResp, created := createSpaceSettings(t, r, schemaResp, model)
	if svr.mutationCalls != 1 {
		t.Fatalf("expected 1 mutation on create, got %d", svr.mutationCalls)
	}

	// Update with identical features -> no new mutation
	updatePlan := tfsdk.Plan{Schema: schemaResp.Schema}
	if diags := updatePlan.Set(ctx, created); diags.HasError() {
		t.Fatalf("failed to seed plan: %v", diags)
	}
	updateResp := &resource.UpdateResponse{}
	updateResp.State = tfsdk.State{Schema: schemaResp.Schema}
	r.Update(ctx, resource.UpdateRequest{Plan: updatePlan, State: createResp.State}, updateResp)
	if updateResp.Diagnostics.HasError() {
		t.Fatalf("Update returned errors: %v", updateResp.Diagnostics)
	}
	if svr.mutationCalls != 1 {
		t.Errorf("expected no additional mutation for unchanged features, got %d total", svr.mutationCalls)
	}
}

func TestSpaceSettingsFeaturesReadAndDrift(t *testing.T) {
	svr := newGatewayTestServer(t)
	ctx := context.Background()
	schemaResp, r := spaceSettingsSchema(t)
	r.client = svr.client()

	// Create WITHOUT features block -> no gateway calls at all, and the
	// state must keep features null (an absent block means unmanaged).
	createResp, created := createSpaceSettings(t, r, schemaResp, &SpaceSettingsResourceModel{
		Key:                  types.StringValue("KEY"),
		RouteOverrideEnabled: types.BoolValue(false),
		ContentMode:          types.StringValue("standard"),
	})
	if svr.mutationCalls != 0 {
		t.Fatalf("expected no mutation when features block is absent, got %d", svr.mutationCalls)
	}
	if created.Features != nil {
		t.Fatalf("expected features to stay nil when block is absent, got %+v", created.Features)
	}

	readResp := &resource.ReadResponse{}
	readResp.State = tfsdk.State{Schema: schemaResp.Schema}
	r.Read(ctx, resource.ReadRequest{State: createResp.State}, readResp)
	if readResp.Diagnostics.HasError() {
		t.Fatalf("Read returned errors: %v", readResp.Diagnostics)
	}
	var out SpaceSettingsResourceModel
	readResp.State.Get(ctx, &out)
	if out.Features != nil {
		t.Fatalf("expected features to stay nil on read when block is absent, got %+v", out.Features)
	}
	if svr.queryCalls != 0 {
		t.Fatalf("expected no gateway query for unmanaged features, got %d", svr.queryCalls)
	}

	// With the block configured, drift is picked up on read.
	features := fullFeaturesModel()
	features.FoldersEnabled = types.BoolValue(false)
	createResp2, _ := createSpaceSettings(t, r, schemaResp, &SpaceSettingsResourceModel{
		Key:                  types.StringValue("KEY"),
		RouteOverrideEnabled: types.BoolValue(false),
		ContentMode:          types.StringValue("standard"),
		Features:             features,
	})
	ct := svr.features["enabledContentTypes"].(map[string]interface{})
	ct["isFoldersEnabled"] = true // flipped back in the UI
	readResp2 := &resource.ReadResponse{}
	readResp2.State = tfsdk.State{Schema: schemaResp.Schema}
	r.Read(ctx, resource.ReadRequest{State: createResp2.State}, readResp2)
	var out2 SpaceSettingsResourceModel
	readResp2.State.Get(ctx, &out2)
	if out2.Features == nil || out2.Features.FoldersEnabled.ValueBool() != true {
		t.Errorf("expected drift to be detected, folders=%+v", out2.Features)
	}
}

func TestSpaceSettingsFeaturesReadFailureKeepsState(t *testing.T) {
	svr := newGatewayTestServer(t)
	svr.failQuery = true
	ctx := context.Background()
	schemaResp, r := spaceSettingsSchema(t)
	r.client = svr.client()

	// Create with features configured but unreadable server -> must fail
	// without sending the mutation (would clobber unmanaged toggles)
	features := fullFeaturesModel()
	features.FoldersEnabled = types.BoolValue(false)
	createResp, _ := createSpaceSettings(t, r, schemaResp, &SpaceSettingsResourceModel{
		Key:                  types.StringValue("KEY"),
		RouteOverrideEnabled: types.BoolValue(false),
		ContentMode:          types.StringValue("standard"),
		Features:             features,
	})
	if !createResp.Diagnostics.HasError() {
		t.Errorf("expected create to fail when features cannot be read before write")
	}
	if svr.mutationCalls != 0 {
		t.Errorf("mutation must not be sent when the pre-write read fails, got %d calls", svr.mutationCalls)
	}

	// Read with failing gateway and existing state -> warning, state kept
	svr2 := newGatewayTestServer(t)
	schemaResp2, r2 := spaceSettingsSchema(t)
	r2.client = svr2.client()
	_, created := createSpaceSettings(t, r2, schemaResp2, &SpaceSettingsResourceModel{
		Key:                  types.StringValue("KEY"),
		RouteOverrideEnabled: types.BoolValue(false),
		ContentMode:          types.StringValue("standard"),
		Features:             features,
	})
	svr2.failQuery = true
	state := tfsdk.State{Schema: schemaResp2.Schema}
	state.Set(ctx, created)
	readResp := &resource.ReadResponse{}
	readResp.State = tfsdk.State{Schema: schemaResp2.Schema}
	r2.Read(ctx, resource.ReadRequest{State: state}, readResp)
	if readResp.Diagnostics.HasError() {
		t.Fatalf("read failure should not be fatal, got: %v", readResp.Diagnostics)
	}
	if len(readResp.Diagnostics.Warnings()) == 0 {
		t.Errorf("expected a warning about failed features refresh")
	}
	var out SpaceSettingsResourceModel
	readResp.State.Get(ctx, &out)
	if out.Features == nil || out.Features.FoldersEnabled.ValueBool() != false {
		t.Errorf("expected prior state features to be kept, got %+v", out.Features)
	}
}
