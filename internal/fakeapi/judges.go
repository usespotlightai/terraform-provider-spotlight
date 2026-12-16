package fakeapi

import (
	"fmt"
	"slices"
	"strings"
)

var (
	judgeHarnesses = []string{"claude-code", "cursor", "codex", "opencode"}
	judgeEfforts   = []string{"low", "medium", "high", "xhigh", "max"}
)

func teamJudge(body map[string]any) (map[string]any, []fieldError) {
	out, errs := named(body, "harness", "profile", "model", "effort")

	if harness := textOf(out["harness"]); harness != "" && !slices.Contains(judgeHarnesses, harness) {
		errs = append(errs, fieldError{"harness", fmt.Sprintf("names no harness a runner can start; it starts %s", strings.Join(judgeHarnesses, ", "))})
	}

	if effort := textOf(out["effort"]); effort != "" && !slices.Contains(judgeEfforts, effort) {
		errs = append(errs, fieldError{"effort", "is one of " + strings.Join(judgeEfforts, ", ")})
	}

	return out, errs
}

// unknownProfile refuses a team judge that names a harness profile its team
// does not have.
func (s *Server) unknownProfile(kind, team string, fields map[string]any) []fieldError {
	profile := textOf(fields["profile"])
	if kind != "team-judge" || profile == "" || s.profileOf(team, profile) != nil {
		return nil
	}

	return []fieldError{{"profile", fmt.Sprintf("The team has no harness profile %s.", profile)}}
}

func (s *Server) profileOf(team, key string) *resource {
	for _, each := range s.stored {
		if each.kind == "harness-profile" && each.owner == team && textOf(each.fields["key"]) == key {
			return each
		}
	}

	return nil
}

// judging tells whether the judge of a harness profile's team names it.
func (s *Server) judging(stored *resource) bool {
	if stored.kind != "harness-profile" {
		return false
	}

	for _, each := range s.stored {
		if each.kind == "team-judge" && each.owner == stored.owner && textOf(each.fields["profile"]) == textOf(stored.fields["key"]) {
			return true
		}
	}

	return false
}
