package agent

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// workspaceTrustGrant records a CLI-documented trust grant for an ephemeral workspace.
type workspaceTrustGrant struct {
	cleanup func()
}

func (g *workspaceTrustGrant) runCleanup() {
	if g != nil && g.cleanup != nil {
		g.cleanup()
		g.cleanup = nil
	}
}

// grantClaudeWorkspaceTrust marks workDir trusted in ~/.claude.json (projects[].hasTrustDialogAccepted).
// See Claude Code docs: workspace trust is persisted per project path in claude.json.
func grantClaudeWorkspaceTrust(workDir string) (*workspaceTrustGrant, error) {
	abs, err := filepath.Abs(workDir)
	if err != nil {
		return nil, err
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	configPath := filepath.Join(home, ".claude.json")

	data := map[string]any{}
	if raw, err := os.ReadFile(configPath); err == nil {
		_ = json.Unmarshal(raw, &data)
	}
	projects, _ := data["projects"].(map[string]any)
	if projects == nil {
		projects = map[string]any{}
		data["projects"] = projects
	}
	entry, _ := projects[abs].(map[string]any)
	if entry == nil {
		entry = map[string]any{}
	}
	entry["hasTrustDialogAccepted"] = true
	projects[abs] = entry

	encoded, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(configPath, encoded, 0600); err != nil {
		return nil, err
	}

	grant := &workspaceTrustGrant{
		cleanup: func() {
			raw, err := os.ReadFile(configPath)
			if err != nil {
				return
			}
			var cfg map[string]any
			if json.Unmarshal(raw, &cfg) != nil {
				return
			}
			projects, _ := cfg["projects"].(map[string]any)
			if projects == nil {
				return
			}
			delete(projects, abs)
			out, err := json.MarshalIndent(cfg, "", "  ")
			if err != nil {
				return
			}
			_ = os.WriteFile(configPath, out, 0600)
		},
	}
	return grant, nil
}

// cursorProjectKey maps an absolute workspace path to ~/.cursor/projects/<key>/.
func cursorProjectKey(absPath string) string {
	p := filepath.Clean(absPath)
	p = strings.TrimPrefix(p, string(filepath.Separator))
	p = strings.ReplaceAll(p, string(filepath.Separator), "-")
	p = strings.ReplaceAll(p, " ", "-")
	return p
}

// grantCursorWorkspaceTrust writes ~/.cursor/projects/<key>/.workspace-trusted.
// Cursor Agent documents --trust for headless mode; interactive sessions use this marker file.
func grantCursorWorkspaceTrust(workDir string) (*workspaceTrustGrant, error) {
	abs, err := filepath.Abs(workDir)
	if err != nil {
		return nil, err
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	projectDir := filepath.Join(home, ".cursor", "projects", cursorProjectKey(abs))
	if err := os.MkdirAll(projectDir, 0755); err != nil {
		return nil, err
	}

	trustFile := filepath.Join(projectDir, ".workspace-trusted")
	payload := fmt.Sprintf(`{
  "trustedAt": %q,
  "workspacePath": %q
}
`, time.Now().UTC().Format(time.RFC3339Nano), abs)
	if err := os.WriteFile(trustFile, []byte(payload), 0644); err != nil {
		return nil, err
	}

	grant := &workspaceTrustGrant{
		cleanup: func() {
			_ = os.Remove(trustFile)
		},
	}
	return grant, nil
}

// grantCopilotWorkspaceTrust uses COPILOT_HOME with trustedFolders (GitHub Copilot CLI docs).
func grantCopilotWorkspaceTrust(workDir string) (copilotHome string, grant *workspaceTrustGrant, err error) {
	abs, err := filepath.Abs(workDir)
	if err != nil {
		return "", nil, err
	}

	copilotHome, err = os.MkdirTemp("", "hypermux-copilot-home-")
	if err != nil {
		return "", nil, err
	}

	cfg := map[string]any{
		"trustedFolders": []string{abs},
	}
	encoded, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		_ = os.RemoveAll(copilotHome)
		return "", nil, err
	}
	if err := os.WriteFile(filepath.Join(copilotHome, "config.json"), encoded, 0600); err != nil {
		_ = os.RemoveAll(copilotHome)
		return "", nil, err
	}

	grant = &workspaceTrustGrant{
		cleanup: func() {
			_ = os.RemoveAll(copilotHome)
		},
	}
	return copilotHome, grant, nil
}
