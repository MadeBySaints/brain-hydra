package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func timeNow() time.Time { return time.Now() }

func TestStatusFootprint(t *testing.T) {
	cases := []struct {
		name      string
		installed bool
		wantLine  string
		files     int
		shared    int
		registers bool
	}{
		{"clean directory", false, "0 files, 0 shared/committed, 0 local-only", 0, 0, false},
		{"installed project", true, "shared/committed", -1, -1, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cleanEnv(t)
			root, _ := userProject(t)
			if tc.installed {
				install(t, root)
			}
			code, out, errOut := run(t, doStatus, "--project", root)
			if code != 0 {
				t.Fatalf("exit %d: %s", code, errOut)
			}
			if !strings.Contains(out, tc.wantLine) || !strings.Contains(out, "PATH") {
				t.Fatalf("human output:\n%s", out)
			}
			if tc.installed {
				for _, want := range []string{"AGENTS.md", ".brainhydra/wiki.md", ".mcp.json", "remove block", "Registered: yes", "Version:    2.0.1"} {
					if !strings.Contains(out, want) {
						t.Fatalf("missing %q:\n%s", want, out)
					}
				}
			}

			code, out, errOut = run(t, doStatus, "--project", root, "--json")
			if code != 0 {
				t.Fatalf("json exit %d: %s", code, errOut)
			}
			var doc map[string]any
			if err := json.Unmarshal([]byte(out), &doc); err != nil {
				t.Fatalf("json: %v\n%s", err, out)
			}
			for _, key := range []string{"schema", "version", "registered", "watcher", "footprint", "summary", "root", "claude", "claudeMCP", "freebuff"} {
				if _, ok := doc[key]; !ok {
					t.Fatalf("json lacks %q: %s", key, out)
				}
			}
			if doc["schema"].(float64) != 1 || doc["version"] != "2.0.1" || doc["registered"] != tc.registers || doc["watcher"] != "unchecked" {
				t.Fatalf("json header: %v %v %v %v", doc["schema"], doc["version"], doc["registered"], doc["watcher"])
			}
			rows := doc["footprint"].([]any)
			byPath := map[string]map[string]any{}
			for _, r := range rows {
				row := r.(map[string]any)
				for _, key := range []string{"path", "kind", "shared", "scope", "exists", "sizeBytes", "note", "clean"} {
					if _, ok := row[key]; !ok {
						t.Fatalf("row lacks %q: %v", key, row)
					}
				}
				byPath[row["path"].(string)] = row
			}
			summary := doc["summary"].(map[string]any)
			if tc.installed {
				wiki := byPath[".brainhydra/wiki.md"]
				if wiki["exists"] != true || wiki["scope"] != "shared" || wiki["sizeBytes"].(float64) <= 0 ||
					wiki["clean"].(map[string]any)["action"] != "remove-block" {
					t.Fatalf("wiki row = %v", wiki)
				}
				if st := byPath[".brainhydra/state.json"]; st["scope"] != "local" || st["clean"].(map[string]any)["action"] != "delete" {
					t.Fatalf("state row = %v", st)
				}
				if summary["present"].(float64) < 8 || summary["shared"].(float64) < 3 {
					t.Fatalf("summary = %v", summary)
				}
			} else {
				if summary["present"].(float64) != 0 || byPath["AGENTS.md"]["exists"] != false {
					t.Fatalf("clean dir summary = %v", summary)
				}
			}
		})
	}
}

func TestStatusNotAFolder(t *testing.T) {
	cleanEnv(t)
	code, _, errOut := run(t, doStatus, "--project", t.TempDir()+"/nope")
	if code == 0 || !strings.Contains(errOut, "not a folder") {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
}
