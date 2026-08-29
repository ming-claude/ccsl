package segment

import "testing"

// The registry is the single source of truth for which groups exist, so these
// tests assert properties of whatever is registered rather than a copy of the
// list. The cross-package obligations a group carries — an icon in every style
// mode, a colour in every theme — are checked by TestRegistryInvariants in
// internal/pipeline, which can see the style and theme packages.

func TestDefaultRegistry_NoDuplicateNames(t *testing.T) {
	seen := map[string]bool{}
	for _, g := range DefaultRegistry().All() {
		if seen[g.Name()] {
			t.Fatalf("duplicate group name: %s", g.Name())
		}
		seen[g.Name()] = true
	}
}

func TestDefaultRegistry_GroupsAreWellFormed(t *testing.T) {
	for _, g := range DefaultRegistry().All() {
		if g.Name() == "" {
			t.Errorf("%T has an empty name", g)
		}
		if g.DefaultPriority() <= 0 {
			t.Errorf("group %q has priority %d; the width budget hides by ascending priority and 0 would always go first", g.Name(), g.DefaultPriority())
		}
		childKeys := map[string]bool{}
		for _, c := range g.Children() {
			if c.Key == "" {
				t.Errorf("group %q has a child with no key, so it cannot be disabled", g.Name())
			}
			if c.Seg == nil {
				t.Errorf("group %q child %q has no segment", g.Name(), c.Key)
				continue
			}
			if childKeys[c.Key] {
				t.Errorf("group %q has duplicate child key %q", g.Name(), c.Key)
			}
			childKeys[c.Key] = true
		}
	}
}

// A group must render nothing rather than panic when every data source is
// absent, which is what happens on the very first invocation of a session.
func TestDefaultRegistry_RendersEmptyContext(t *testing.T) {
	ctx := &RenderContext{Style: StylePlain}
	for _, g := range DefaultRegistry().All() {
		if out := g.Render(ctx); out != nil && out.Primary == "" {
			t.Errorf("group %q returned a non-nil output with empty text; return nil instead", g.Name())
		}
	}
}

func TestRegistry_Names(t *testing.T) {
	r := DefaultRegistry()
	names := r.Names()
	if len(names) != len(r.All()) {
		t.Fatalf("Names() returned %d entries, All() returned %d", len(names), len(r.All()))
	}
	for _, n := range names {
		if r.Get(n) == nil {
			t.Errorf("Names() returned %q but Get(%q) is nil", n, n)
		}
	}
}
