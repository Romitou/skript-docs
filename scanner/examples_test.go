package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const checkedExport = `{"format":"skmc-syntax-export","formatVersion":1,
	"effects":[{"id":"","name":"dropped","patterns":[]},{"id":"Same","name":"A","patterns":["a"],"examples":["a"]},{"id":"Alone","name":"B","patterns":["b"]}],
	"expressions":[{"id":"Same","name":"C","patterns":["c"],"examples":["c"]},{"id":"Other","name":"D","patterns":["d"],"examples":["d"]}]}`

func TestSanitizeExamples(t *testing.T) {
	export, ids, err := sanitizeExport([]byte(checkedExport), false)
	if err != nil {
		t.Fatal(err)
	}
	checks, summary, err := SanitizeExamples([]byte(`{"format":"skmc-example-check","formatVersion":1,"extra":1,"results":[
		{"category":"effects","index":0,"status":"accepted"},
		{"category":"effects","index":1,"status":"accepted","context":"on load","error":"no","extra":true},
		{"category":"effects","index":1,"status":"refused"},
		{"category":"effects","index":2,"status":"accepted"},
		{"category":"effects","index":9,"status":"accepted"},
		{"category":"effects","index":-1,"status":"accepted"},
		{"category":"addons","index":0,"status":"accepted"},
		{"category":"expressions","index":1,"status":"validated"},
		{"category":"expressions","index":0,"status":"refused","error":"`+strings.Repeat("e", 900)+`\u0007"}]}`), export, ids)
	if err != nil {
		t.Fatal(err)
	}
	// Neither what was dropped, twice, without example, out of the export nor with an unknown status.
	if len(checks.Results) != 2 || *summary != (ExampleSummary{Accepted: 1, Refused: 1}) {
		t.Fatalf("%+v %+v", summary, checks.Results)
	}
	if got := checks.Results[0]; got != (ExampleCheck{Category: "effect", ID: "Same", Status: "accepted", Context: "on load"}) {
		t.Errorf("%+v", got)
	}
	// Under the id it is published with, renamed since an effect already has it.
	if got := checks.Results[1]; got.ID != "Same_expression" || got.Error != strings.Repeat("e", 500) {
		t.Errorf("%+v", got)
	}
	for _, raw := range []string{`nope`, `{}`, `{"format":"skmc-example-check","formatVersion":2}`} {
		if _, _, err := SanitizeExamples([]byte(raw), export, ids); err == nil {
			t.Errorf("%s: accepted", raw)
		}
	}
}

func TestPublishExamples(t *testing.T) {
	job := Job{AddonSlug: "demo", AddonName: "Demo", Release: ReleaseInfo{Tag: "v1"}, JarURL: "https://example.org/demo.jar"}
	publish := func(examples string) (string, Generation) {
		t.Helper()
		data, results := t.TempDir(), t.TempDir()
		raw, _ := json.Marshal(Result{Job: job, Status: "succeeded", Skript: "2.17.1", Minecraft: "26.3"})
		for name, content := range map[string]string{"result.json": string(raw), "export.json": checkedExport, "examples.json": examples} {
			if content != "" {
				if err := os.WriteFile(filepath.Join(results, name), []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
		}
		if _, err := Publish(data, nil, Plan{Jobs: []Job{job}}, results, time.Date(2026, 12, 24, 1, 2, 3, 0, time.UTC)); err != nil {
			t.Fatal(err)
		}
		var index AddonIndex
		if err := readJSON(filepath.Join(data, "addons", "demo", "index.json"), &index); err != nil {
			t.Fatal(err)
		}
		if index.Generations[0].Status != "succeeded" {
			t.Fatalf("%+v", index.Generations[0])
		}
		return filepath.Join(data, "addons", "demo"), index.Generations[0]
	}

	folder, gen := publish(`{"format":"skmc-example-check","formatVersion":1,"results":[{"category":"effects","index":1,"status":"unconfirmed","context":"on load","error":"x"}]}`)
	if gen.Examples != "20261224-010203-v1.examples.json" || gen.ExampleSummary == nil || gen.ExampleSummary.Unconfirmed != 1 {
		t.Fatalf("%+v", gen)
	}
	var checks ExampleChecks
	if err := readJSON(filepath.Join(folder, gen.Examples), &checks); err != nil {
		t.Fatal(err)
	}
	if checks.Addon != "demo" || checks.Generation != gen.ID || checks.Skript != "2.17.1" || checks.Minecraft != "26.3" || len(checks.Results) != 1 {
		t.Errorf("%+v", checks)
	}

	// An older image does not check them; a broken check does not take the export with it.
	if _, gen := publish(""); gen.Examples != "" || gen.ExampleSummary != nil || strings.Contains(strings.Join(gen.Warnings, "\n"), "No example check") {
		t.Errorf("without a check: %+v", gen)
	}
	if _, gen := publish("nope"); gen.Examples != "" || !strings.Contains(strings.Join(gen.Warnings, "\n"), "No example check") {
		t.Errorf("with a broken one: %+v", gen)
	}
}
