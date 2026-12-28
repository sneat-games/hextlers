package match

import "testing"

func TestRulesBoundToSourceAndProfile(t *testing.T) {
	if _, _, err := fingerprint("missing", "a", "b"); err == nil {
		t.Fatal("missing selection")
	}
	seen := map[[32]byte]bool{}
	for _, pair := range [][2]string{{"abc", "d"}, {"ab", "cd"}, {"abc", "cd"}} {
		_, digest, err := StandardRules(pair[0], pair[1])
		if err != nil || seen[digest] {
			t.Fatal(digest, err)
		}
		seen[digest] = true
	}
}
