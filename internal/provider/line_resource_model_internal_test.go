package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/usespotlightai/terraform-provider-spotlight/internal/client"
)

// State written before must_hold existed holds it as null; the answer reads none, so an unchanged line plans no change (DOP-68).
func TestLineModelFillsMustHoldStateFromBeforeItLacks(t *testing.T) {
	claims := types.ListValueMust(types.StringType, nil)
	answer := client.Line{Definition: client.Definition{"stations": []any{
		map[string]any{"key": "build", "judge": map[string]any{"claims": []any{"Adds a test."}, "passThreshold": 1.0}},
	}}}
	prior := LineResourceModel{Stations: []lineStation{{
		Key:   types.StringValue("build"),
		Judge: &lineJudge{Claims: claims, PassThreshold: types.Float64Value(1), MustHold: types.SetNull(types.StringType)},
	}}}

	judge := lineModel(answer, &prior).Stations[0].Judge

	if judge.MustHold.IsNull() || len(judge.MustHold.Elements()) != 0 {
		t.Fatalf("must_hold = %s, want none", judge.MustHold)
	}
	if !prior.Stations[0].Judge.MustHold.IsNull() {
		t.Fatal("the prior state changed")
	}

	held := types.SetValueMust(types.StringType, nil)
	prior.Stations[0].Judge.MustHold = held
	if got := lineModel(answer, &prior).Stations[0].Judge.MustHold; !got.Equal(held) {
		t.Fatalf("must_hold = %s, want the one in state", got)
	}
}

func TestLineModelFillsTheDefaultAgentThatStateFromBeforeItLacks(t *testing.T) {
	answer := client.Line{Definition: client.Definition{"defaultAgent": "juno"}}

	if got := lineModel(answer, &LineResourceModel{}).DefaultAgent; got.ValueString() != "juno" {
		t.Fatalf("default_agent = %s, want juno, so that a plan shows that it goes away", got)
	}

	kept := types.StringValue("milo")
	if got := lineModel(answer, &LineResourceModel{DefaultAgent: kept}).DefaultAgent; !got.Equal(kept) {
		t.Fatalf("default_agent = %s, want %s", got, kept)
	}
}
