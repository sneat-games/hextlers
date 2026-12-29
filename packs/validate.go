package packs

import (
	"context"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/sneat-games/hextlers/engine"
)

// Declared is the count of accepted proposals, including developments.
// Evaluations is the expected number of policy calls on ready slots.
type Report struct {
	Cases       int `json:"cases"`
	Evaluations int `json:"evaluations"`
	Declared    int `json:"declared"`
}

// Validate checks an active rule against its executable model in a trusted
// checkout. All selected files, including superseded rules, must be current.
// specscore:implements feature/conquestor-attack#req:check
func (s Selection) Validate(action string) (Report, error) {
	b, ok := s.active[action]
	if !ok {
		return Report{}, fmt.Errorf("unknown action %q", action)
	}
	if err := s.checkSources(os.DirFS("packs")); err != nil {
		return Report{}, err
	}
	return s.validateModel(b, false)
}

func (s Selection) validateModel(b binding, local bool) (Report, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	version, err := exec.CommandContext(ctx, "lean", "--version").CombinedOutput()
	if err != nil {
		return Report{}, fmt.Errorf("lean --version: %w: %s", err, version)
	}
	if !strings.HasPrefix(string(version), "Lean (version 4.36.0,") {
		return Report{}, fmt.Errorf("expected Lean 4.36.0, got %s", version)
	}
	cmd := exec.CommandContext(ctx, "lean", "-DwarningAsError=true", "--run", "packs/"+b.modelPath)
	if local {
		// Compare the bytes we fingerprinted, even if the source tree changes.
		cmd = exec.CommandContext(ctx, "lean", "-DwarningAsError=true", "--stdin", "--run", b.modelPath)
		cmd.Stdin = strings.NewReader(s.files[b.modelPath])
	}
	rows, err := cmd.CombinedOutput()
	if err != nil {
		return Report{}, fmt.Errorf("failed Lean check: %w: %s", err, rows)
	}
	return s.compare(string(rows), b)
}

func (s Selection) checkSources(src fs.FS) error {
	for _, path := range slices.Sorted(maps.Keys(s.files)) {
		data, err := fs.ReadFile(src, path)
		if err != nil {
			return err
		}
		if string(data) != s.files[path] {
			return fmt.Errorf("%s differs from embedded source: rebuild hextler", path)
		}
	}
	return nil
}

func (s Selection) ValidateAll() (map[string]Report, error) {
	reports := map[string]Report{}
	for _, name := range s.names() {
		r, err := s.Validate(name)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		reports[name] = r
	}
	if len(reports) == 0 {
		return nil, fmt.Errorf("no active rules")
	}
	return reports, nil
}

func (s Selection) compare(output string, b binding) (Report, error) {
	for _, name := range b.Proofs {
		header := "'" + name + "' depends on axioms: [propext]\n"
		rest, ok := strings.CutPrefix(output, header)
		if !ok {
			return Report{}, fmt.Errorf("missing proof or unexpected axioms for %s", name)
		}
		output = rest
	}
	expected := make(map[string]string)
	for _, line := range strings.Split(strings.TrimSuffix(output, "\n"), "\n") {
		key, body, ok := strings.Cut(line, "|")
		if !ok || body == "" || expected[key] != "" {
			return Report{}, fmt.Errorf("invalid or duplicate model row %q", line)
		}
		expected[key] = body
	}
	var report Report
	for _, args := range scenarios(b.Action.Inputs) {
		key := strings.Join(args, " ")
		out, err := s.Execute(b.Action.Name, args)
		if err != nil {
			return Report{}, fmt.Errorf("%s: %w", key, err)
		}
		got := out.Decision + "|" + string(out.Slot)
		for _, e := range out.Events {
			got += "|" + e.Rule + " " + e.Kind + " " + strings.Join(e.Facts, " ")
		}
		if got != expected[key] {
			return Report{}, fmt.Errorf("%s: model %q, engine %q", key, expected[key], got)
		}
		delete(expected, key)
		report.Cases++
		if args[len(args)-1] == string(engine.Ready) {
			report.Evaluations++
		}
		report.Declared += s.Count(b.Action.Metric, out.Events)
	}
	asked, err := b.checkAnswers(expected)
	if err != nil {
		return Report{}, err
	}
	report.Cases += asked
	report.Evaluations += asked
	if len(expected) != 0 || report.Declared != b.Successes {
		return Report{}, fmt.Errorf("unexpected event count or domain: %+v, %d extra rows", report, len(expected))
	}
	return report, nil
}

func scenarios(inputs [][]string) [][]string {
	rows := [][]string{{}}
	for _, domain := range append(slices.Clone(inputs), []string{string(engine.Ready), string(engine.Spent)}) {
		var next [][]string
		for _, row := range rows {
			for _, value := range domain {
				next = append(next, append(slices.Clone(row), value))
			}
		}
		rows = next
	}
	return rows
}
