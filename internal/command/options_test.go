package command

import "testing"

func TestOptionsResolve(t *testing.T) {
	t.Parallel()

	o := NewOptions(map[string][]string{
		"favorite": {"fav", "star"},
		"newest":   {"new"},
	})

	tests := []struct {
		in   string
		want string
		ok   bool
	}{
		{"favorite", "favorite", true},
		{"fav", "favorite", true},
		{"STAR", "favorite", true},
		{" new ", "newest", true},
		{"asd", "", false},
		{"", "", false},
	}

	for _, tt := range tests {
		got, ok := o.Resolve(tt.in)
		if got != tt.want || ok != tt.ok {
			t.Errorf("Resolve(%q) = %q, %v; want %q, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}

func TestNewOptionsConflict(t *testing.T) {
	t.Parallel()

	defer func() {
		if recover() == nil {
			t.Fatal("expected a panic for an alias used by two options")
		}
	}()

	NewOptions(map[string][]string{"a": {"x"}, "b": {"x"}})
}
