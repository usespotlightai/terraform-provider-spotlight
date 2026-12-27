package fakeapi

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// FirstHarness is the harness that the fake gives an agent that names none.
const FirstHarness = "claude-code"

var (
	agentName      = regexp.MustCompile(`^\p{L}[\p{L}\p{M}\p{N}-]{0,23}$`)
	agentTool      = regexp.MustCompile(`^[a-z][a-z0-9-]*(\.[a-z0-9]+(-[a-z0-9]+)*)?$`)
	agentEvent     = regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)+$`)
	agentReserved  = []string{"spotlight", "here", "channel", "everyone"}
	agentHarnesses = []string{"claude-code", "cursor", "codex", "opencode"}
)

func agent(body map[string]any) (map[string]any, []fieldError) {
	out := map[string]any{"managedBy": "terraform", "avatar": body["avatar"]}
	var errs []fieldError

	key := strings.TrimSpace(textOf(body["key"]))
	if why := wordsLike("juno")(key); why != "" {
		errs = append(errs, fieldError{"key", why})
	}
	out["key"] = key

	name := strings.TrimSpace(textOf(body["name"]))
	switch {
	case !agentName.MatchString(name):
		errs = append(errs, fieldError{"name", "must be one word of at most 24 characters that starts with a letter"})
	case slices.Contains(agentReserved, strings.ToLower(name)):
		errs = append(errs, fieldError{"name", "can’t be " + name + ". Please choose another name"})
	}
	out["name"] = name

	role := strings.TrimSpace(textOf(body["role"]))
	if len([]rune(role)) > 80 {
		errs = append(errs, fieldError{"role", "must be at most 80 characters"})
	}
	out["role"] = role
	out["prompt"] = textOf(body["prompt"])

	for _, field := range []string{"harness", "model", "effort"} {
		out[field] = nullable(textOf(body[field]))
	}
	if harness := textOf(body["harness"]); harness != "" && !slices.Contains(agentHarnesses, harness) {
		errs = append(errs, fieldError{"harness", "must be one of " + strings.Join(agentHarnesses, ", ")})
	}

	out["repositories"] = nil
	if body["repositories"] != nil {
		out["repositories"] = texts(body["repositories"])
	}

	tools := texts(body["tools"])
	for at, each := range tools {
		if !agentTool.MatchString(textOf(each)) {
			errs = append(errs, fieldError{fmt.Sprintf("tools[%d]", at), "must name an integration, as in sentry, or one of its tools, as in sentry.list-issues"})
		}
	}
	out["tools"] = tools

	tasks := map[string]any{"lines": texts(objectOf(body["tasks"])["lines"]), "file": "automatic", "maxOpen": 2}
	for field := range tasks {
		if written := objectOf(body["tasks"])[field]; written != nil && field != "lines" {
			tasks[field] = written
		}
	}
	out["tasks"] = tasks

	out["monthlyCeiling"] = body["monthlyCeiling"]
	if body["monthlyCeiling"] == nil {
		out["monthlyCeiling"] = 50
	}

	out["routines"] = agentRoutines(listOf(body["routines"]), &errs)

	return out, errs
}

func agentRoutines(written []any, errs *[]fieldError) []any {
	routines := make([]any, 0, len(written))
	seen := map[string]bool{}

	for at, each := range written {
		read := objectOf(each)
		in := fmt.Sprintf("routines[%d]", at)

		key := textOf(read["key"])
		if why := wordsLike("shared-causes")(key); why != "" {
			*errs = append(*errs, fieldError{in, why})
		}
		if seen[key] {
			*errs = append(*errs, fieldError{"routines", "must name " + key + " only once"})
		}
		seen[key] = true

		match := objectOf(read["match"])
		if match == nil {
			match = map[string]any{}
		}

		routine := map[string]any{"key": key, "cron": nil, "timezone": nil, "on": nil, "match": match, "instruction": read["instruction"]}
		if cron := textOf(read["cron"]); cron != "" {
			if len(strings.Fields(cron)) != 5 {
				*errs = append(*errs, fieldError{in + ".cron", "is not a valid schedule"})
			}

			routine["cron"], routine["timezone"] = cron, "UTC"
			if zone := textOf(read["timezone"]); zone != "" {
				routine["timezone"] = zone
			}
		} else {
			if !agentEvent.MatchString(textOf(read["on"])) {
				*errs = append(*errs, fieldError{in + ".on", "must name an event, as in github.checks.failed"})
			}

			routine["on"] = read["on"]
		}

		routines = append(routines, routine)
	}

	return routines
}

// settledAgent fills what an agent leaves out with what it has, and refuses
// the name of another agent in the workspace.
func (s *Server) settledAgent(kind, team string, existing *resource, fields map[string]any) []fieldError {
	if kind != "agent" {
		return nil
	}

	had := map[string]any{"avatar": map[string]any{"shape": "flower", "color": "amber"}, "harness": FirstHarness}
	if existing != nil {
		had = existing.fields
	}
	for _, field := range []string{"avatar", "harness"} {
		if fields[field] == nil {
			fields[field] = had[field]
		}
	}

	workspace := s.workspaceOf(&resource{kind: kind, owner: team})
	for _, each := range s.stored {
		if each.kind == kind && each != existing && s.workspaceOf(each) == workspace && strings.EqualFold(textOf(each.fields["name"]), textOf(fields["name"])) {
			return []fieldError{{"name", textOf(fields["name"]) + " is the name of another agent in this workspace. Please choose another name"}}
		}
	}

	return nil
}

// linesMissing warns about each line that the team of an agent does not have.
func (s *Server) linesMissing(stored *resource) []any {
	warnings := []any{}

	for _, key := range stringsOf(objectOf(stored.fields["tasks"])["lines"]) {
		found := false
		for _, each := range s.stored {
			found = found || (each.kind == "line" && each.owner == stored.owner && textOf(each.fields["key"]) == key)
		}
		if !found {
			warnings = append(warnings, warned("tasks.lines", "the team has no line "+key+", so the agent starts no tasks on it"))
		}
	}

	return warnings
}

// addedInApp tells whether people manage an agent in the app. Spotlight
// deletes such an agent with its team.
func addedInApp(stored *resource) bool {
	return stored.kind == "agent" && stored.fields["managedBy"] == "app"
}
