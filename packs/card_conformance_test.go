package packs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const rainPack = "../cmd/hextler/testdata/rain-signals"

const rainCases = rainPack + "/card-cases.json"

func TestScopedCardAuthorWorkflow(t *testing.T) {
	got, err := TestCards(rainPack, rainCases)
	if err != nil || got != (CardConformance{Pack: "rain-signals", Revision: 1, Cases: 3, CardPhases: 2}) {
		t.Fatal(got, err)
	}
	if report, err := LintCards(rainPack); err != nil || len(report.ReadRequirements) != 2 {
		t.Fatal(report, err)
	}

	src, err := os.ReadFile(rainPack + "/rain.star")
	if err != nil {
		t.Fatal(err)
	}
	cases, err := os.ReadFile(rainCases)
	if err != nil {
		t.Fatal(err)
	}
	dir := copyRainPack(t)
	fixture := filepath.Join(dir, "cases.json")
	for _, tc := range []struct{ name, code, fixture, want string }{
		{"syntax", "?", string(cases), "unexpected input"},
		{"missing-contract", strings.Split(string(src), "CARD_REQUIREMENTS")[0], string(cases), "no scoped card policy"},
		{"starts-no-io", "load(\"no_file\", \"secret\")\n" + string(src), string(cases), "load not implemented"},
		{"starts-no-console", "print(\"no output\")\n" + string(src), string(cases), "print disabled"},
		{"wrong-result", strings.Replace(string(src), "== phase", "!= phase", 1), string(cases), "unexpected card result"},
		{"undeclared-read", strings.Replace(string(src), "read(\"public:turn\")", "read(\"actor:resources\")", 1), string(cases), "undeclared card read"},
		{"unused-read", strings.Replace(string(src), "[\"public:turn\"]", "[\"public:turn\",\"actor:resources\"]", 1), string(cases), "unused declared read"},
		{"missing-phase", strings.Replace(string(src), "\"play\": [\"public:turn\"]", "\"play\": [\"public:turn\"], \"cancel\": []", 1), string(cases), "no test case"},
		{"too-early-read", string(src), strings.Replace(string(cases), "\"wantReads\": [{\"need\": \"public:turn\"}]", "\"wantReads\": []", 1), "unexpected read sequence"},
		{"wrong-read", string(src), strings.Replace(string(cases), "\"wantReads\": [{\"need\": \"public:turn\"}]", "\"wantReads\": [{\"need\": \"public:seats\"}]", 1), "unexpected read sequence at read 1"},
		{"missing-fact", string(src), strings.Replace(string(cases), "\"values\": [{\"need\": \"public:turn\", \"value\": \"action\"}]", "\"values\": []", 1), "missing a value"},
		{"duplicate-fact", string(src), strings.Replace(string(cases), "{\"need\": \"public:turn\", \"value\": \"action\"}", "{\"need\": \"public:turn\", \"value\": \"action\"}, {\"need\": \"public:turn\", \"value\": null}", 1), "duplicate fact"},
		{"duplicate-case", string(src), strings.Replace(string(cases), "call-too-early", "call-during-action", 1), "invalid or duplicate case name"},
		{"missing-result", string(src), strings.Replace(string(cases), ",\n    \"want\": \"signalled\"", "", 1), "expected result"},
		{"invalid-fixture", string(src), "{", "card cases"},
		{"empty-fixture", string(src), "[]", "1–1024 card cases"},
		{"too-many-cases", string(src), "[" + strings.Repeat("{},", 1024) + "{}]", "1–1024 card cases"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeCardTestFile(t, filepath.Join(dir, "rain.star"), "# specscore:implements feature/progress-cards#req:rain-signal\n"+tc.code)
			writeCardTestFile(t, fixture, tc.fixture)
			got, err := TestCards(dir, fixture)
			if got != (CardConformance{}) || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatal(got, err)
			}
		})
	}
	if _, err := TestCards(dir+"/missing", fixture); err == nil {
		t.Fatal("accepted a missing pack")
	}
	if _, err := TestCards(dir, dir+"/wrong/fixtures"); err == nil {
		t.Fatal("accepted a missing fixture directory")
	}
	if _, err := TestCards(dir, dir+"/missing"); err == nil {
		t.Fatal("accepted a missing fixture")
	}
	if err := compareCardResult([]byte("{"), []byte("null")); err == nil {
		t.Fatal("accepted an invalid result")
	}

	// Offline lint never evaluates top-level logic and rejects invalid literals.
	writeCardTestFile(t, fixture, string(cases))
	writeCardTestFile(t, filepath.Join(dir, "rain.star"), string(src)+"\nfail(\"lint must not evaluate\")")
	if _, err := LintCards(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := TestCards(dir, fixture); err == nil {
		t.Fatal("fixture execution omitted the module body")
	}
	writeCardTestFile(t, filepath.Join(dir, "rain.star"), string(src)+"\nCARD_REQUIREMENTS = {}\n")
	if _, err := LintCards(dir); err == nil {
		t.Fatal("lint accepted duplicate scope declarations")
	}
	manifestPath := filepath.Join(dir, "manifest.json")
	metadata, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	writeCardTestFile(t, manifestPath, strings.Replace(string(metadata), `"id": "rain-signals"`, `"id": "conquestor"`, 1))
	writeCardTestFile(t, filepath.Join(dir, "rain.star"), string(src))
	got, err = TestCards(dir, rainCases)
	if err != nil || got.Pack != "conquestor" {
		t.Fatal(got, err)
	}
}

func copyRainPack(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"manifest.json", "rain.star", "Rain.lean"} {
		data, err := os.ReadFile(filepath.Join(rainPack, name))
		if err != nil {
			t.Fatal(err)
		}
		writeCardTestFile(t, filepath.Join(dir, name), string(data))
	}
	return dir
}

func writeCardTestFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestSelectedCardPolicy(t *testing.T) {
	files := fixture(t)
	for _, id := range []string{"conquestor", "override-example"} {
		withCards(t, files, id, "["+cloud+"]")
	}
	const contract = "\nCARD_REQUIREMENTS = {\"cloud\": {\"play\": []}}\n"
	const callback = "def card_effect(card, phase, command, read):\n    return "
	stockPath, overridePath := "conquestor/attack.star", "override-example/attack.star"
	files[stockPath].Data = append(files[stockPath].Data, contract+callback+"\"stock\"\n"...)
	files[overridePath].Data = append(files[overridePath].Data, contract+callback+"\"override\"\n"...)
	for _, tc := range []struct{ ids, want string }{
		{"cities-and-knights,conquestor", `"stock"`},
		{"cities-and-knights,conquestor,override-example", `"override"`},
	} {
		s, err := compose(files, strings.Split(tc.ids, ","))
		if err != nil {
			t.Fatal(err)
		}
		policy, err := s.CardPolicy("attack")
		if err != nil {
			t.Fatal(err)
		}
		if !policy.HasPhase("cloud", "play") || policy.HasPhase("cloud", "unknown") {
			t.Fatal("wrong phase declaration")
		}
		got, err := policy.Apply("cloud", "play", json.RawMessage("null"), CardAudience{Actor: 1}, nil)
		if string(got) != tc.want || err != nil {
			t.Fatal(string(got), err)
		}
		selected := "conquestor"
		if tc.want == `"override"` {
			selected = "override-example"
		}
		metadata := s.CardPolicyManifest("attack")
		if metadata != string(files[selected+"/manifest.json"].Data) {
			t.Fatal("artifact did not keep the winning manifest's bytes")
		}
		source, _ := s.Program("attack")
		retained, err := CompilePinnedCardPolicy("attack", source, metadata)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := retained.Apply("cloud", "play", json.RawMessage("null"), CardAudience{Actor: 1}, nil); err != nil || string(got) != tc.want {
			t.Fatal("retained policy did not match selected policy", err)
		}
		if _, err := CompilePinnedCardPolicy("other", source, metadata); err == nil {
			t.Fatal("retained metadata selected the wrong action")
		}
		if _, err := s.CardPolicy("missing"); err == nil {
			t.Fatal("selected absent provider")
		}
	}
	// A historical provider still composes and keeps its original pin.
	s := selectPacks(t, Default)
	if _, err := s.CardPolicy("attack"); err == nil || s.CardPolicyManifest("attack") != "" {
		t.Fatal("silently qualified legacy provider")
	}
}

func TestDeepCardResults(t *testing.T) {
	nested := func(depth int, value string) string {
		return strings.Repeat("[", depth) + value + strings.Repeat("]", depth)
	}
	source := scopedInquiry[:strings.Index(scopedInquiry, "    if phase")] + "    return command"
	policy, err := compileCardPolicy("inquiry.star", source, inquiryManifest)
	if err != nil {
		t.Fatal(err)
	}
	command := json.RawMessage(nested(maxCardJSONDepth, "1"))
	got, err := policy.Apply("inquiry", "pass", command, CardAudience{Actor: 1}, nil)
	if err != nil || compareCardResult(got, command) != nil {
		t.Fatal(err, compareCardResult(got, command))
	}
	if err := compareCardResult(got, json.RawMessage(nested(maxCardJSONDepth, "2"))); err == nil {
		t.Fatal("accepted different values at the depth limit")
	}
	tooDeep := json.RawMessage(nested(maxCardJSONDepth+1, "1"))
	if _, err := policy.Apply("inquiry", "pass", tooDeep, CardAudience{Actor: 1}, nil); err == nil {
		t.Fatal("accepted too deep an input")
	}
	resultPolicy, err := compileCardPolicy("inquiry.star", source[:strings.LastIndex(source, "command")]+"[command]", inquiryManifest)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := resultPolicy.Apply("inquiry", "pass", command, CardAudience{Actor: 1}, nil); err == nil {
		t.Fatal("accepted too deep a result")
	}
}
