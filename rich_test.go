package main

import (
	"encoding/json"
	"os"
	"testing"
)

func TestRichFixture(t *testing.T) {
	q := RichRequest{Profile: profiles[0], Tab: "tab-1", Path: "/dots/demo", MessageID: "card-1", Index: 0, Question: "Choose?", Label: "Yes"}
	if !q.valid() {
		t.Fatal("valid rejected")
	}
	bad := q
	bad.Path = "/c/00000000-0000-4000-8000-000000000001"
	if bad.valid() {
		t.Fatal("regular chat accepted")
	}
	im := q
	im.MessageID = "image-1"
	im.Name = "test.png"
	im.Question = ""
	im.Label = ""
	bad = q
	bad.Label = "Wrong"
	disabled := q
	disabled.Index = 1
	disabled.Label = "No"
	x := map[string]string{"snapshot": snapshotFor(Request{Path: q.Path}), "choice": richJS(q, "choice"), "wrong": richJS(bad, "choice"), "disabled": richJS(disabled, "choice"), "image": richJS(im, "image")}
	if out := os.Getenv("RICH_FIXTURE_OUTPUT"); out != "" {
		b, _ := json.Marshal(x)
		if e := os.WriteFile(out, b, 0600); e != nil {
			t.Fatal(e)
		}
	}
}
