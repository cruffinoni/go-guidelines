package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRootRefreshesInstructionsBeforeOtherCommands(t *testing.T) {
	for name, args := range map[string][]string{
		"version": {"version"},
		"rules":   {"rules"},
	} {
		t.Run(name, func(t *testing.T) {
			calls := 0
			refresh := func(context.Context) ([]string, error) {
				calls++
				return []string{"/home/u/.claude/CLAUDE.md"}, nil
			}
			stdout, stderr, code := runCLIWithRefresh(t, newFakeCatalog(t), refresh, args...)
			require.Equalf(t, 0, code, "stderr: %s", stderr)
			assert.Equal(t, 1, calls)
			assert.Equal(t, "gg-lint: refreshed instructions: /home/u/.claude/CLAUDE.md\n", stderr)
			assert.NotContains(t, stdout, "refreshed")
		})
	}
}

func TestRootDoesNotRefreshForHarnessOrCompletion(t *testing.T) {
	for name, args := range map[string][]string{
		"harness setup":     {"harness", "setup", "claude"},
		"harness remove":    {"harness", "remove", "claude"},
		"sync-instructions": {"sync-instructions", "claude"},
		"completion":        {"completion", "bash"},
		"__complete":        {"__complete", "scan", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
			t.Chdir(t.TempDir())
			refresh := func(context.Context) ([]string, error) {
				t.Error("refresh must not run")
				return nil, nil
			}
			_, stderr, code := runCLIWithRefresh(t, newFakeCatalog(t), refresh, args...)
			require.Equalf(t, 0, code, "stderr: %s", stderr)
		})
	}
}

func TestRootRefreshFailureOnlyWarns(t *testing.T) {
	refresh := func(context.Context) ([]string, error) {
		return nil, errors.New("boom")
	}
	stdout, stderr, code := runCLIWithRefresh(t, newFakeCatalog(t), refresh, "version")
	assert.Equal(t, 0, code)
	assert.NotEmpty(t, stdout)
	assert.Equal(t, "gg-lint: warning: boom\n", stderr)
}

func TestRefreshInstructions(t *testing.T) {
	// Point every harness's user directory away from the developer's own.
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // os.UserHomeDir uses USERPROFILE on Windows
	t.Setenv("AppData", filepath.Join(home, "AppData"))
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("CODEX_HOME", "")
	userDir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", userDir)
	project := t.TempDir()
	t.Chdir(project)
	stale := "<!-- gg-lint:start -->\nold\n<!-- gg-lint:end -->\n"
	userFile := filepath.Join(userDir, "CLAUDE.md")
	require.NoError(t, os.WriteFile(userFile, []byte(stale), 0o644))
	localFile := filepath.Join(project, "AGENTS.md")
	require.NoError(t, os.WriteFile(localFile, []byte(stale), 0o644))

	_, stderr, code := runCLIWithRefresh(t, newFakeCatalog(t), refreshInstructions, "version")
	require.Equalf(t, 0, code, "stderr: %s", stderr)
	assert.Contains(t, stderr, "gg-lint: refreshed instructions: "+userFile+"\n")
	fresh := "<!-- gg-lint:start -->\n" + instructions + "\n<!-- gg-lint:end -->\n"
	for _, file := range []string{userFile, localFile} {
		content, err := os.ReadFile(file)
		require.NoError(t, err)
		assert.Equal(t, fresh, string(content), file)
	}
}
