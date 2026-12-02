package command

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Options is the set of values a flag accepts: canonical names plus aliases.
type Options struct {
	names  []string          // canonical names, sorted: used for help, completion and errors
	lookup map[string]string // lowercased name or alias -> canonical name
}

// NewOptions builds Options from a canonical-name -> aliases map. It panics
// if two options claim the same word, since that is a bug in a static table.
func NewOptions(aliases map[string][]string) Options {
	o := Options{
		names:  slices.Sorted(maps.Keys(aliases)),
		lookup: make(map[string]string),
	}

	add := func(word, canonical string) {
		if prev, dup := o.lookup[word]; dup && prev != canonical {
			panic(fmt.Sprintf("command: option %q is used by both %q and %q", word, prev, canonical))
		}
		o.lookup[word] = canonical
	}

	for _, canonical := range o.names { // sorted, so the panic message is stable
		add(canonical, canonical)
		for _, a := range aliases[canonical] {
			add(a, canonical)
		}
	}

	return o
}

// OptionsOf builds Options without aliases, for flags like --format.
func OptionsOf(names ...string) Options {
	m := make(map[string][]string, len(names))
	for _, n := range names {
		m[n] = nil
	}
	return NewOptions(m)
}

// Names returns the canonical names, sorted.
func (o Options) Names() []string { return o.names }

// Resolve maps a user-typed value (name or alias, any case) to its canonical
// name.
func (o Options) Resolve(v string) (string, bool) {
	c, ok := o.lookup[strings.ToLower(strings.TrimSpace(v))]
	return c, ok
}
