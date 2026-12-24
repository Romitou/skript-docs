package main

import "testing"

func TestUntranslatedTypesAreReadable(t *testing.T) {
	for in, want := range map[string]string{
		"send %types.bungeeplayer% to %text%":         "send %bungeeplayer% to %text%",
		"%types.activegroup/types.partfilter% (is|a)": "%activegroup/partfilter% (is|a)",
		"%-types.guild%":         "%-guild%",
		"types.activity":         "activity",
		"%my types.% subtypes.x": "%my types.% subtypes.x",
	} {
		if got := readableType(in); got != want {
			t.Errorf("readableType(%q) = %q, want %q", in, got, want)
		}
	}
	old := Item{ID: "a", Patterns: []string{"kick %types.guild%"}, ReturnType: "types.guild"}
	if fields := changedFields(old, Item{ID: "a", Patterns: []string{"kick %guild%"}, ReturnType: "guild"}); len(fields) != 0 {
		t.Errorf("a cleaned name is no change: %v", fields)
	}
}
