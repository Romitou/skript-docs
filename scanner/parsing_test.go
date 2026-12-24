package main

import (
	"encoding/json"
	"testing"
)

func TestParsingIsSanitized(t *testing.T) {
	var parsing *Parsing
	if parsing.sanitized(nil) != nil {
		t.Error("an export without parsing gets none")
	}
	raw := `{"patterns": [{"pattern": "wake\u0007 %robots%", "single": false, "extra": 1}, {"pattern": ""}],
		"body": "none", "returns": "robot", "changers": {"set": ["strings"], "reset": [], "explode": ["x"]},
		"onlyIn": ["#1", "#9", "skript:join", "elsewhere"], "values": [], "literals": false, "from": ["string"], "to": [], "constants": ["a\u0007"], "events": []}`
	if err := json.Unmarshal([]byte(raw), &parsing); err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(parsing.sanitized(map[string]string{"#1": "robot-boot"}))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"patterns":[{"pattern":"wake %robots%","single":false}],"returns":"robot","changers":{"reset":[],"set":["strings"]},` +
		`"onlyIn":["robot-boot","skript:join"],"values":[],"literals":false,"constants":["a"],"events":[],"from":["string"],"to":[]}`
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
