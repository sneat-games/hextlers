package trading_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	sj "go.starlark.net/lib/json"
	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

// specscore:verifies feature/trading#ac:ports
// specscore:verifies feature/trading#ac:payments
// specscore:verifies feature/trading#ac:negotiation
func TestTrading(t *testing.T) {
	dir := t.TempDir()
	lean := func(args ...string) []byte {
		t.Helper()
		cmd := exec.Command("lean", append([]string{"-DwarningAsError=true"}, args...)...)
		cmd.Env = append(os.Environ(), "LEAN_PATH="+dir)
		raw, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v\n%s", args, err, raw)
		}
		return raw
	}
	lean("-o", filepath.Join(dir, "Trading.olean"), "Trading.lean")
	proofs := strings.Fields("specialist generic ordinary noHome refusal stale unfunded consent exactPrice noRepeatPartner once conservation completed bankConsumes recordedPeer")
	var audit strings.Builder
	audit.WriteString("import Trading\n")
	for _, name := range proofs {
		fmt.Fprintf(&audit, "#print axioms Trading.%s\n", name)
	}
	file := filepath.Join(dir, "Proofs.lean")
	if err := os.WriteFile(file, []byte(audit.String()), 0600); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(lean(file))), "\n")
	if len(lines) != len(proofs) {
		t.Fatal(lines)
	}
	for i, line := range lines {
		name := "'Trading." + proofs[i] + "'"
		if line == name+" does not depend on any axioms" {
			continue
		}
		axioms, ok := strings.CutPrefix(line, name+" depends on axioms: [")
		if !ok || !strings.HasSuffix(axioms, "]") {
			t.Fatal(line)
		}
		for _, ax := range strings.Split(strings.TrimSuffix(axioms, "]"), ", ") {
			if ax != "propext" && ax != "Classical.choice" && ax != "Quot.sound" {
				t.Fatal(line)
			}
		}
	}
	thread := &starlark.Thread{Name: "trading"}
	thread.SetMaxExecutionSteps(4000000)
	mod, err := starlark.ExecFileOptions(&syntax.FileOptions{}, thread, "trading.star", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	decode, _ := sj.Module.Attr("decode")
	encode, _ := sj.Module.Attr("encode")
	call := func(fn starlark.Value, args ...starlark.Value) starlark.Value {
		t.Helper()
		value, err := starlark.Call(thread, fn, starlark.Tuple(args), nil)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	rows := bytes.Split(bytes.TrimSpace(lean("--run", "Cases.lean")), []byte("\n"))
	if len(rows) != 897 {
		t.Fatalf("expected 897 cases, got %d", len(rows))
	}
	for i, row := range rows {
		data := call(decode, starlark.String(row)).(*starlark.List)
		data.Freeze()
		actual := call(mod["settle"], data.Index(0), data.Index(1), data.Index(2))
		normalized := func(v starlark.Value) any {
			var result any
			if err := json.Unmarshal([]byte(call(encode, v).(starlark.String)), &result); err != nil {
				t.Fatal(err)
			}
			return result
		}
		if !reflect.DeepEqual(normalized(actual), normalized(data.Index(3))) {
			t.Fatalf("case %d: %s\nStarlark: %v", i, row, actual)
		}
	}
	t.Logf("%d proof audits and %d Lean/Starlark comparisons passed", len(proofs), len(rows))
}
