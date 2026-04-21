package loader

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	defaultClaudeDirName = ".claude"
	projectsSubdirName   = "projects"
	envClaudeConfigDir   = "CLAUDE_CONFIG_DIR"
	envXDGConfigHome     = "XDG_CONFIG_HOME"
)

// ClaudePaths returns the list of Claude config roots whose <root>/projects exists.
// Honors CLAUDE_CONFIG_DIR (comma-separated). Falls back to $XDG_CONFIG_HOME/claude
// and ~/.claude, deduped.
func ClaudePaths() ([]string, error) {
	if v := strings.TrimSpace(os.Getenv(envClaudeConfigDir)); v != "" {
		var valid []string
		for _, raw := range strings.Split(v, ",") {
			p := strings.TrimSpace(raw)
			if p == "" {
				continue
			}
			abs, err := filepath.Abs(p)
			if err != nil {
				continue
			}
			if isProjectsDir(abs) {
				valid = append(valid, abs)
			}
		}
		if len(valid) == 0 {
			return nil, fmt.Errorf("%s set but no valid <dir>/projects found", envClaudeConfigDir)
		}
		return dedupe(valid), nil
	}

	var out []string
	home, _ := os.UserHomeDir()

	// XDG default
	xdg := os.Getenv(envXDGConfigHome)
	if xdg == "" && home != "" {
		xdg = filepath.Join(home, ".config")
	}
	if xdg != "" {
		cand, _ := filepath.Abs(filepath.Join(xdg, "claude"))
		if isProjectsDir(cand) {
			out = append(out, cand)
		}
	}

	// Legacy default
	if home != "" {
		cand, _ := filepath.Abs(filepath.Join(home, defaultClaudeDirName))
		if isProjectsDir(cand) {
			out = append(out, cand)
		}
	}

	return dedupe(out), nil
}

// ProjectsDir returns <claudePath>/projects.
func ProjectsDir(claudePath string) string {
	return filepath.Join(claudePath, projectsSubdirName)
}

func isProjectsDir(root string) bool {
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return false
	}
	sub, err := os.Stat(filepath.Join(root, projectsSubdirName))
	return err == nil && sub.IsDir()
}

func dedupe(in []string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, p := range in {
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	return out
}

// FindJSONLFiles walks <claudePath>/projects and returns all *.jsonl files.
func FindJSONLFiles(claudePath string) ([]string, error) {
	root := ProjectsDir(claudePath)
	var files []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if d.IsDir() {
			return nil
		}
		if strings.HasSuffix(d.Name(), ".jsonl") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	return files, nil
}

// ExtractProject pulls the project segment out of a JSONL path.
// Given <anything>/projects/<project>/<sessionId>/<file>.jsonl -> <project>.
// Returns "unknown" when the path doesn't contain a "projects" component.
func ExtractProject(jsonlPath string) string {
	clean := filepath.ToSlash(filepath.Clean(jsonlPath))
	parts := strings.Split(clean, "/")
	for i := 0; i < len(parts); i++ {
		if parts[i] == projectsSubdirName && i+1 < len(parts) {
			return parts[i+1]
		}
	}
	return "unknown"
}

// ExtractSessionKey returns (projectPath, sessionId) derived from a JSONL file
// rooted under <claudePath>/projects.
// Layout: <baseDir>/<projectPath>/<sessionId>/<file>.jsonl
func ExtractSessionKey(claudePath, jsonlPath string) (project, session string) {
	base := ProjectsDir(claudePath)
	rel, err := filepath.Rel(base, jsonlPath)
	if err != nil {
		return "Unknown Project", ""
	}
	rel = filepath.ToSlash(rel)
	parts := strings.Split(rel, "/")
	if len(parts) < 2 {
		return "Unknown Project", ""
	}
	session = parts[len(parts)-2]
	project = strings.Join(parts[:len(parts)-2], "/")
	if project == "" {
		project = "Unknown Project"
	}
	return project, session
}
