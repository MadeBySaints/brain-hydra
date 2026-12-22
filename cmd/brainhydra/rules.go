package main

import (
	"flag"
	"fmt"
	"strings"
	"time"

	"brainhydra/internal/rules"
	"brainhydra/internal/store"
)

// cmdRule manages the learned rules: add one by hand, list them, or retire one.
func cmdRule(args []string) {
	if len(args) == 0 {
		fatal("usage: brainhydra rule add \"text\" | list | retire <id>")
	}
	switch args[0] {
	case "add":
		ruleAdd(args[1:])
	case "list":
		ruleList(args[1:])
	case "retire":
		ruleRetire(args[1:])
	default:
		fatal("unknown rule command %q", args[0])
	}
}

func ruleAdd(args []string) {
	fs := flag.NewFlagSet("rule add", flag.ExitOnError)
	project := fs.String("project", "", "project folder")
	scope := fs.String("scope", "project", "project or global")
	fs.Parse(args)
	text := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if text == "" {
		fatal("usage: brainhydra rule add \"text\"")
	}
	root := projectRoot(*project)
	path := store.Path(root, store.RulesFile)
	existing, err := rules.Load(path)
	if err != nil {
		fatal("%v", err)
	}
	fresh := rules.Extract([]rules.Input{{
		SessionID: "cli",
		Agent:     "cli",
		Text:      "remember: " + text,
		At:        time.Now(),
	}})
	for i := range fresh {
		fresh[i].Scope = *scope
	}
	merged := rules.Merge(existing, fresh)
	if err := rules.Save(path, merged); err != nil {
		fatal("%v", err)
	}
	fmt.Printf("Recorded %d rule(s).\n", len(fresh))
}

func ruleList(args []string) {
	fs := flag.NewFlagSet("rule list", flag.ExitOnError)
	project := fs.String("project", "", "project folder")
	all := fs.Bool("all", false, "include candidates and retired rules")
	jsonOut := fs.Bool("json", false, "print JSON")
	fs.Parse(args)
	root := projectRoot(*project)
	loaded, err := rules.Load(store.Path(root, store.RulesFile))
	if err != nil {
		fatal("%v", err)
	}
	if *jsonOut {
		printJSON(loaded)
		return
	}
	ranked := rules.Rank(loaded)
	for _, rule := range ranked {
		if !*all && rule.Status != "active" {
			continue
		}
		fmt.Printf("%s  %-9s %.2f  %s\n", rule.ID, rule.Status, rule.Confidence, rule.Text)
	}
}

func ruleRetire(args []string) {
	fs := flag.NewFlagSet("rule retire", flag.ExitOnError)
	project := fs.String("project", "", "project folder")
	fs.Parse(args)
	id := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if id == "" {
		fatal("usage: brainhydra rule retire <id>")
	}
	root := projectRoot(*project)
	path := store.Path(root, store.RulesFile)
	loaded, err := rules.Load(path)
	if err != nil {
		fatal("%v", err)
	}
	found := false
	for i := range loaded {
		if loaded[i].ID == id {
			loaded[i].Status = "retired"
			found = true
		}
	}
	if !found {
		fatal("no rule with id %s", id)
	}
	if err := rules.Save(path, loaded); err != nil {
		fatal("%v", err)
	}
	fmt.Printf("Retired %s.\n", id)
}

// cmdRules prints the rules that conflict, so a person can resolve them.
func cmdRules(args []string) {
	fs := flag.NewFlagSet("rules", flag.ExitOnError)
	project := fs.String("project", "", "project folder")
	conflicts := fs.Bool("conflicts", false, "show rules that contradict each other")
	fs.Parse(args)
	if !*conflicts {
		fatal("usage: brainhydra rules --conflicts")
	}
	root := projectRoot(*project)
	loaded, err := rules.Load(store.Path(root, store.RulesFile))
	if err != nil {
		fatal("%v", err)
	}
	pairs := rules.Conflicts(loaded)
	if len(pairs) == 0 {
		fmt.Println("No conflicts.")
		return
	}
	for _, pair := range pairs {
		fmt.Printf("%s  %s\n%s  %s\n\n", pair[0].ID, pair[0].Text, pair[1].ID, pair[1].Text)
	}
}
