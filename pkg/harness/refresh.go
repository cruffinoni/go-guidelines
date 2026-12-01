package harness

import (
	"errors"
	"fmt"
)

// RefreshAll refreshes the existing managed block of every harness's
// user-level file and, when projectDir is not empty, of every project-level
// file under projectDir, so they hold instructions. Files without a block are
// left alone; see [Harness.Refresh]. It returns the paths it rewrote, and
// reports each failing file once even when several harnesses share it.
func RefreshAll(projectDir, instructions string) ([]string, error) {
	scopes := []Scope{User}
	if projectDir != "" {
		scopes = append(scopes, Local)
	}
	seen := make(map[string]bool)
	var (
		changed []string
		errs    []error
	)
	for _, h := range All() {
		for _, scope := range scopes {
			path, ok, err := h.Refresh(scope, projectDir, instructions)
			if errors.Is(err, ErrUnsupportedScope) {
				continue
			}
			if path != "" {
				if seen[path] {
					continue
				}
				seen[path] = true
			}
			switch {
			case err != nil:
				errs = append(errs, fmt.Errorf("refresh %s %s instructions: %w", h.Name(), scope, err))
			case ok:
				changed = append(changed, path)
			}
		}
	}
	return changed, errors.Join(errs...)
}
