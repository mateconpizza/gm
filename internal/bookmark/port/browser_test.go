package port

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mateconpizza/gm/internal/sys/browser/blink"
	"github.com/mateconpizza/gm/internal/sys/browser/gecko"
)

func TestSpecs(t *testing.T) {
	t.Parallel()

	seen := make(map[string]bool)

	for _, s := range slices.Concat(gecko.Specs, blink.Specs) {
		if seen[strings.ToLower(s.Name)] {
			t.Errorf("duplicate browser name %q", s.Name)
		}
		seen[strings.ToLower(s.Name)] = true

		if len(s.Dirs) == 0 {
			t.Errorf("%s: no directories", s.Name)
		}

		for _, d := range s.Dirs {
			switch {
			case filepath.IsAbs(d):
				t.Errorf("%s: %q must be relative to $HOME", s.Name, d)
			case strings.Contains(d, ".config/.config"):
				t.Errorf("%s: %q repeats .config", s.Name, d)
			case strings.Contains(d, "%"):
				t.Errorf("%s: %q contains %%", s.Name, d)
			}
		}
	}
}
