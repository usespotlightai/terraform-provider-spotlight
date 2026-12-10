package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/usespotlightai/terraform-provider-spotlight/internal/client"
	"github.com/usespotlightai/terraform-provider-spotlight/internal/fakeapi"
)

func checkedMemories(t *testing.T, model MemoriesResourceModel) diag.Diagnostics {
	t.Helper()

	fake := fakeapi.New(t)
	api, err := client.New(client.Config{URL: fake.URL, Token: fakeapi.Token, ProviderVersion: "test"})
	if err != nil {
		t.Fatal(err)
	}

	workspace, err := api.CreateWorkspace(t.Context(), client.WorkspaceInput{Name: "Acme", Slug: "acme"})
	if err != nil {
		t.Fatal(err)
	}
	team, err := api.CreateTeam(t.Context(), workspace.ID, client.TeamInput{Key: "core", Name: "Core"})
	if err != nil {
		t.Fatal(err)
	}
	if model.TeamID.IsNull() {
		model.TeamID = types.StringValue(team.ID)
	}

	plan := tfsdk.Plan{Schema: memoriesSchema(), Raw: tftypes.NewValue(memoriesSchema().Type().TerraformType(t.Context()), nil)}
	if diags := plan.Set(t.Context(), model); diags.HasError() {
		t.Fatal(diags)
	}

	resp := &resource.ValidateConfigResponse{}
	(&MemoriesResource{client: api}).ValidateConfig(t.Context(), resource.ValidateConfigRequest{Config: tfsdk.Config{Schema: memoriesSchema(), Raw: plan.Raw}}, resp)

	return resp.Diagnostics
}

func configuredMemories(files map[string]string) MemoriesResourceModel {
	return MemoriesResourceModel{
		ID:       types.StringNull(),
		Version:  types.Int64Null(),
		Address:  types.StringNull(),
		TeamID:   types.StringNull(),
		Line:     types.StringNull(),
		Station:  types.StringNull(),
		Source:   types.ObjectNull(memoriesSourceTypes),
		Files:    stringMap(files),
		Writable: types.BoolNull(),
		Warnings: types.ListNull(memoriesWarningType),
	}
}

func TestMemoriesCheckWarnsWhenTheSourceDoesNotMatch(t *testing.T) {
	model := configuredMemories(map[string]string{"upload-retries": "Uploads retry in the request.\n"})
	model.Source = types.ObjectValueMust(memoriesSourceTypes, map[string]attr.Value{
		"repository": types.StringValue("acme/platform"),
		"path":       types.StringValue("memory/core"),
	})

	diags := checkedMemories(t, model)

	if diags.HasError() || diags.WarningsCount() != 1 {
		t.Fatalf("diagnostics = %v, want one warning", diags)
	}

	warned, ok := diags.Warnings()[0].(diag.DiagnosticWithPath)
	if !ok || !warned.Path().Equal(path.Root("source")) {
		t.Fatalf("warning %v is not at source", diags.Warnings()[0])
	}
}

func TestMemoriesCheckRefusesABadFileAtItsName(t *testing.T) {
	diags := checkedMemories(t, configuredMemories(map[string]string{"upload-retries": "---\npaths:\n  - src\n---\n   \n"}))

	if diags.ErrorsCount() != 1 {
		t.Fatalf("diagnostics = %v, want one error", diags)
	}

	refused, ok := diags.Errors()[0].(diag.DiagnosticWithPath)
	if !ok || !refused.Path().Equal(path.Root("files").AtMapKey("upload-retries")) {
		t.Fatalf("error %v is not at files[\"upload-retries\"]", diags.Errors()[0])
	}
}

func TestMemoriesCheckSkipsWhatIsNotKnown(t *testing.T) {
	model := configuredMemories(map[string]string{"upload-retries": "Uploads retry in the request.\n"})
	model.TeamID = types.StringUnknown()

	if diags := checkedMemories(t, model); len(diags) != 0 {
		t.Fatalf("diagnostics = %v, want none while team_id is unknown", diags)
	}
}

func TestMemoriesCheckFailingWarnsAndLeavesItToTheApply(t *testing.T) {
	model := configuredMemories(map[string]string{"upload-retries": "Uploads retry in the request.\n"})
	model.TeamID = types.StringValue("no-such-team")

	diags := checkedMemories(t, model)

	if diags.HasError() || diags.WarningsCount() != 1 || diags.Warnings()[0].Summary() != "Memories were not checked" {
		t.Fatalf("diagnostics = %v, want the warning that nothing was checked", diags)
	}
}
