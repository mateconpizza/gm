package application

import "strings"

var ModeOptions = []string{"auto", "always", "never"}

type Flags struct {
	// Actions
	Menu   bool   // Menu mode
	List   bool   // List items
	Print  bool   // Print something
	All    bool   // Include all items
	Rename string // Rename action

	// Output format
	Output  string // Output
	Field   string // Bookmarks fields
	Preview string // Menu preview
	Sort    string // Sort by
	Reverse bool   // Reverse output
	Filter  string // Filter by
	Format  string // Format type
	Pager   string //

	// Filtering and pagination
	Head int      // Head limit
	Tail int      // Tail limit
	Tags []string // Tags list to filter bookmarks

	// Configuration and behavior
	Color    bool   // Application color enable
	ColorStr string // WithColor enable color output
	Force    bool   // Force action without confirmation
	Yes      bool   // Assume "yes" on most questions
	Path     string // Custom database path
	Verbose  int    // Verbose output level
	Version  bool   // App version
}

func NewFlags() *Flags {
	return &Flags{
		ColorStr: "never",
	}
}

// UseColor reports whether color output should be used.
func UseColor(mode string, stdinPiped, stdoutPiped, stderrPiped, noColor func() bool) bool {
	switch mode {
	case "always":
		return true
	case "never":
		return false
	default: // auto
		return !stdinPiped() &&
			!stdoutPiped() &&
			!stderrPiped() &&
			!noColor()
	}
}

func colorFlag(args []string) string {
	for i, arg := range args {
		switch {
		case arg == "--color":
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				return args[i+1]
			}
			return "auto"

		case strings.HasPrefix(arg, "--color="):
			return strings.TrimPrefix(arg, "--color=")
		}
	}

	return "auto"
}
