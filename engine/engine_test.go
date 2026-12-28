package engine

import "testing"

// specscore:verifies feature/conquestor-attack#ac:transaction
func TestFailClosed(t *testing.T) {
	r := Rule{ID: "test", Accept: "ok", Event: "done", Reject: []string{"no"}}
	for name, src := range map[string]string{
		"load":       "load(\"x\", \"propose\")",
		"missing":    "x = 1",
		"call":       "def propose(): return fail('bad')",
		"unexpected": "def propose(): return 'surprise'",
		"type":       "def propose(): return True",
		"output":     "def propose():\n    print('x')\n    return 'ok'",
		"steps":      "def propose():\n    for i in range(50000):\n        pass\n    return 'ok'",
		"init steps": "x = [i for i in range(50000)]\ndef propose(): return 'ok'",
	} {
		t.Run(name, func(t *testing.T) {
			r.Source = src
			out, err := Apply(r, Ready, nil)
			if err == nil || out.Slot != Ready || len(out.Events) != 0 || out.Decision != "" {
				t.Fatalf("got %+v, %v", out, err)
			}
			if name == "steps" || name == "init steps" || name == "load" {
				t.Log(err)
			}
		})
	}
	if _, err := Apply(r, "bad", nil); err == nil {
		t.Fatal("invalid slot accepted")
	}
	for _, reserved := range []Rule{
		{ID: "test", Accept: "ok", Event: "done", Reject: []string{"spent"}, Source: "def propose(): return 'spent'"},
		{ID: "test", Accept: "spent", Event: "done", Source: "def propose(): return 'spent'"},
	} {
		if out, err := Apply(reserved, Ready, nil); err == nil || out.Slot != Ready || len(out.Events) != 0 {
			t.Fatal("reserved code accepted", reserved, out, err)
		}
	}
	// A spent slot cannot reach even a broken script.
	if out, err := Apply(r, Spent, nil); err != nil || out.Decision != "spent" {
		t.Fatal(out, err)
	}
}

// specscore:verifies feature/conquestor-attack#ac:transaction
func TestAnotherPolicy(t *testing.T) {
	r := Rule{ID: "fixture", Accept: "ok", Event: "done", Source: "def propose(x): return x"}
	facts := []string{"ok"}
	out, err := Apply(r, Ready, facts)
	facts[0] = "changed"
	if err != nil || out.Slot != Spent || len(out.Events) != 1 || out.Events[0].Facts[0] != "ok" {
		t.Fatal(out, err)
	}
}
