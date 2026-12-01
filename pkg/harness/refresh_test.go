package harness

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRefreshRewritesExistingBlocks(t *testing.T) {
	tests := map[string]struct {
		before       string
		after        string
		instructions string
	}{
		"stale current block": {
			before: "notes\xff\n\n" + startMarker + "\nold\n" + endMarker + "\n\nmore\x00",
			after:  "notes\xff\n\n" + startMarker + "\nnew\n" + endMarker + "\n\nmore\x00",
		},
		"multi-line instructions follow CRLF": {
			before:       "notes\r\n" + startMarker + "\r\nold\r\n" + endMarker + "\r\n",
			after:        "notes\r\n" + startMarker + "\r\nline one\r\nline two\r\n" + endMarker + "\r\n",
			instructions: "line one\nline two",
		},
		"multi-line instructions follow LF": {
			before:       startMarker + "\nold\n" + endMarker + "\n",
			after:        startMarker + "\nline one\nline two\n" + endMarker + "\n",
			instructions: "line one\r\nline two",
		},
		"legacy block migrated, CRLF kept": {
			before: "notes\r\n<!-- gg-lint:claude:start -->\r\nold\r\n<!-- gg-lint:claude:end -->\r\n",
			after:  "notes\r\n" + startMarker + "\r\nnew\r\n" + endMarker + "\r\n",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			target := filepath.Join(dir, "NOTES.md")
			writeFile(t, target, []byte(tt.before))
			instructions := tt.instructions
			if instructions == "" {
				instructions = "new"
			}

			got, changed, err := fixture("").Refresh(Local, dir, instructions)
			require.NoError(t, err)
			assert.True(t, changed)
			assert.Equal(t, target, got)
			assert.Equal(t, tt.after, string(readFile(t, target)))

			_, changed, err = fixture("").Refresh(Local, dir, instructions)
			require.NoError(t, err)
			assert.False(t, changed, "repeat refresh reported a change")
		})
	}
}

func TestRefreshLeavesFilesWithoutBlocksUntouched(t *testing.T) {
	for name, original := range map[string]string{"empty": "", "notes": "notes\r\n\x00"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			target := filepath.Join(dir, "NOTES.md")
			writeFile(t, target, []byte(original))
			before, err := os.Stat(target)
			require.NoError(t, err)
			f := fixture("")
			f.header = "---\nname: fixture\n---\n"

			_, changed, err := f.Refresh(Local, dir, "new")
			require.NoError(t, err)
			assert.False(t, changed)
			after, err := os.Stat(target)
			require.NoError(t, err)
			assert.True(t, os.SameFile(before, after))
			assert.Equal(t, []byte(original), readFile(t, target))
		})
	}
}

func TestRefreshMissingPathsCreateNothing(t *testing.T) {
	for _, scope := range []Scope{Local, User} {
		t.Run(scope.String(), func(t *testing.T) {
			root := t.TempDir()
			base := filepath.Join(root, "base")
			parent := filepath.Join(base, "nested")
			f := fixture(base)
			f.localFile = "nested/USER.md"
			target := filepath.Join(parent, "USER.md")
			for _, missing := range []string{base, parent, target} {
				got, changed, err := f.Refresh(scope, base, "new")
				require.NoError(t, err)
				assert.False(t, changed)
				assert.Equal(t, target, got)
				_, err = os.Lstat(missing)
				require.ErrorIs(t, err, fs.ErrNotExist)
				if missing != target {
					require.NoError(t, os.Mkdir(missing, 0o755))
				}
			}
		})
	}
}

func TestRefreshSkipsDanglingUserSymlink(t *testing.T) {
	base := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(base, "nested"), 0o755))
	link := filepath.Join(base, "nested", "USER.md")
	makeSymlink(t, filepath.Join(base, "missing.md"), link)

	_, changed, err := fixture(base).Refresh(User, "", "new")
	require.NoError(t, err)
	assert.False(t, changed)
	_, err = os.Stat(filepath.Join(base, "missing.md"))
	assert.ErrorIs(t, err, fs.ErrNotExist)
}

func TestRefreshFollowsUserSymlink(t *testing.T) {
	base, dotfiles := t.TempDir(), t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(base, "nested"), 0o755))
	real := filepath.Join(dotfiles, "USER.md")
	writeFile(t, real, []byte(startMarker+"\nold\n"+endMarker+"\n"))
	makeSymlink(t, real, filepath.Join(base, "nested", "USER.md"))

	got, changed, err := fixture(base).Refresh(User, "", "new")
	require.NoError(t, err)
	assert.True(t, changed)
	want, err := filepath.EvalSymlinks(real) // macOS temp dirs live under a symlink
	require.NoError(t, err)
	assert.Equal(t, want, got)
	assert.Equal(t, startMarker+"\nnew\n"+endMarker+"\n", string(readFile(t, real)))
}

func TestRefreshSkipsProjectSymlink(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "AGENTS.md")
	before := startMarker + "\nold\n" + endMarker + "\n"
	writeFile(t, real, []byte(before))
	makeSymlink(t, "AGENTS.md", filepath.Join(dir, "NOTES.md"))

	_, changed, err := fixture("").Refresh(Local, dir, "new")
	require.NoError(t, err)
	assert.False(t, changed)
	assert.Equal(t, before, string(readFile(t, real)))
}

func TestRefreshReportsMalformedMarkers(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "NOTES.md")
	writeFile(t, target, []byte(startMarker+"\n"))

	_, changed, err := fixture("").Refresh(Local, dir, "new")
	require.ErrorIs(t, err, ErrMalformedMarkers)
	assert.False(t, changed)
	assert.Equal(t, startMarker+"\n", string(readFile(t, target)))
}

func TestRefreshAll(t *testing.T) {
	home := isolateHome(t)
	claudeDir := filepath.Join(home, ".claude")
	require.NoError(t, os.Mkdir(claudeDir, 0o755))
	stale := "keep\n\n" + startMarker + "\nold\n" + endMarker + "\n"
	writeFile(t, filepath.Join(claudeDir, "CLAUDE.md"), []byte(stale))

	project := t.TempDir()
	writeFile(t, filepath.Join(project, "AGENTS.md"), []byte(stale))
	writeFile(t, filepath.Join(project, "GEMINI.md"), []byte("no block here\n"))
	writeFile(t, filepath.Join(project, "CLAUDE.md"), []byte(startMarker+"\n")) // malformed

	changed, err := RefreshAll(project, "new")
	require.ErrorIs(t, err, ErrMalformedMarkers)
	assert.Equal(t, 1, strings.Count(err.Error(), filepath.Join(project, "CLAUDE.md")), "error reported once: %v", err)
	assert.ElementsMatch(t, []string{
		filepath.Join(claudeDir, "CLAUDE.md"),
		filepath.Join(project, "AGENTS.md"), // shared by several harnesses, reported once
	}, changed)

	fresh := "keep\n\n" + startMarker + "\nnew\n" + endMarker + "\n"
	assert.Equal(t, fresh, string(readFile(t, filepath.Join(claudeDir, "CLAUDE.md"))))
	assert.Equal(t, fresh, string(readFile(t, filepath.Join(project, "AGENTS.md"))))
	assert.Equal(t, "no block here\n", string(readFile(t, filepath.Join(project, "GEMINI.md"))))
	assert.NoDirExists(t, filepath.Join(home, ".codex"), "refresh must not create directories")
}

func TestRefreshAllWithoutProjectSkipsLocalFiles(t *testing.T) {
	isolateHome(t)
	cwd := t.TempDir()
	t.Chdir(cwd)
	stale := startMarker + "\nold\n" + endMarker + "\n"
	writeFile(t, filepath.Join(cwd, "AGENTS.md"), []byte(stale))

	changed, err := RefreshAll("", "new")
	require.NoError(t, err)
	assert.Empty(t, changed)
	assert.Equal(t, stale, string(readFile(t, filepath.Join(cwd, "AGENTS.md"))))
}
