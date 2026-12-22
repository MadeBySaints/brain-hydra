package main

import (
	"flag"
	"strings"
	"time"

	"brainhydra/internal/ingest"
)

// cmdIngest records one event from a hook-based agent. Capy and Freecode keep
// their sessions outside a transcript file, so their plugins post what happened
// here and the transcript sources read it back.
func cmdIngest(args []string) {
	fs := flag.NewFlagSet("ingest", flag.ExitOnError)
	project := fs.String("project", "", "project folder")
	source := fs.String("source", "", "event source: capy or freecode")
	session := fs.String("session", "", "session id")
	event := fs.String("event", "", "prompt, tool or stop")
	text := fs.String("text", "", "text to record")
	tool := fs.String("tool", "", "tool name")
	files := fs.String("files", "", "comma-separated files")
	fs.Parse(args)

	root := projectRoot(*project)
	var list []string
	for _, name := range strings.Split(*files, ",") {
		if name = strings.TrimSpace(name); name != "" {
			list = append(list, name)
		}
	}
	if err := ingest.Append(root, ingest.Input{
		Source:  *source,
		Session: *session,
		Event:   *event,
		Text:    *text,
		Tool:    *tool,
		Files:   list,
		At:      time.Now(),
	}); err != nil {
		fatal("%v", err)
	}
}
