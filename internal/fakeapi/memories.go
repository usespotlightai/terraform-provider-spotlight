package fakeapi

import (
	"encoding/json"
	"maps"
	"net/http"
	"regexp"
	"strings"
)

var (
	memoryName       = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,99}$`)
	repositoryName   = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	frontmatterField = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_-]*):`)
)

// Folder sets the markdown files that a folder in a repository holds at the
// head of its default branch. A memory set whose source names the folder is
// writable only when its files match them.
func (s *Server) Folder(repository, path string, files map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.folders[repository+"/"+path] = maps.Clone(files)
}

func memorySetAddress(teamKey string, fields map[string]any) string {
	address := teamKey
	for _, key := range []string{"line", "station"} {
		if named := textOf(fields[key]); named != "" {
			address += "/" + named
		}
	}

	return address
}

func memorySet(body map[string]any) (map[string]any, []fieldError) {
	var errs []fieldError

	line, _ := body["line"].(string)
	station, _ := body["station"].(string)
	if station != "" && line == "" {
		errs = append(errs, fieldError{"station", "needs a line; a station is a station of a line"})
	}

	var source any
	if given := objectOf(body["source"]); given != nil {
		repository, folder := textOf(given["repository"]), textOf(given["path"])
		if !repositoryName.MatchString(repository) {
			errs = append(errs, fieldError{"source.repository", "names the repository as owner/name, not " + repository})
		}
		if folder == "" || strings.HasPrefix(folder, "/") || strings.HasSuffix(folder, "/") {
			errs = append(errs, fieldError{"source.path", "is a folder from the repository root, with no leading or trailing slash"})
		}
		source = map[string]any{"repository": repository, "path": folder}
	}

	files := map[string]any{}
	for name, content := range objectOf(body["files"]) {
		text := textOf(content)
		files[name] = text

		if !memoryName.MatchString(name) {
			errs = append(errs, fieldError{keyed("files", name), "is lowercase letters, digits, - and _, with no .md"})
			continue
		}

		if problem := memoryFileProblem(text); problem != "" {
			errs = append(errs, fieldError{keyed("files", name), problem})
		}
	}

	return map[string]any{
		"line":    nullable(line),
		"station": nullable(station),
		"source":  source,
		"files":   files,
	}, errs
}

func nullable(text string) any {
	if text == "" {
		return nil
	}

	return text
}

func memoryFileProblem(text string) string {
	body := text
	if rest, ok := strings.CutPrefix(text, "---\n"); ok {
		front, after, closed := strings.Cut(rest, "\n---\n")
		if !closed {
			return "starts with frontmatter that is not YAML between --- lines"
		}

		for _, each := range strings.Split(front, "\n") {
			field := frontmatterField.FindStringSubmatch(each)
			if field != nil && field[1] != "repository" && field[1] != "paths" {
				return "has only repository and paths in its frontmatter, not " + field[1]
			}
		}

		body = after
	}

	if trimmed := strings.TrimSpace(body); trimmed == "" || len([]rune(trimmed)) > 1000 {
		return "says what to remember in 1 to 1,000 characters after its frontmatter"
	}

	return ""
}

func (s *Server) writableIn(fields map[string]any) (bool, []any) {
	source := objectOf(fields["source"])
	if source == nil {
		return false, []any{}
	}

	repository, folder := textOf(source["repository"]), textOf(source["path"])
	held, ok := s.folders[repository+"/"+folder]

	files := map[string]string{}
	for name, content := range objectOf(fields["files"]) {
		files[name] = textOf(content)
	}

	if ok && maps.Equal(held, files) {
		return true, []any{}
	}

	return false, []any{warned("source", "files do not match "+repository+"/"+folder+", so Spotlight cannot add memories here")}
}

func (s *Server) checkMemorySet(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		problem(w, http.StatusBadRequest, "bad-request", "The request is malformed", err.Error(), nil)
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.exists(r.PathValue("owner"), "team") {
		problem(w, http.StatusNotFound, "not-found", "No such team", "There is no team here that you may see", nil)
		return
	}

	fields, errs := memorySet(body)
	problems := make([]any, 0, len(errs))
	for _, each := range errs {
		problems = append(problems, map[string]any{"path": each.path, "message": each.message, "severity": "error"})
	}

	warnings := []any{}
	if len(errs) == 0 {
		_, warnings = s.writableIn(fields)
	}

	writeJSON(w, http.StatusOK, "application/json", map[string]any{"problems": problems, "warnings": warnings})
}
