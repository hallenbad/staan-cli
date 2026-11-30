package main

import (
	_ "embed"
	"flag"
	"fmt"
	"io"
	"os"
)

//go:embed skills/staan/SKILL.md
var skillMarkdown string

func runSkill(args []string) error {
	return writeSkill(os.Stdout, args)
}

func writeSkill(w io.Writer, args []string) error {
	fs := flag.NewFlagSet("skill", flag.ExitOnError)
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "Usage: staan skill\n\nPrints the SKILL.md guide for AI agents (e.g. staan skill > SKILL.md).\n")
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q (usage: staan skill)", fs.Arg(0))
	}
	_, err := io.WriteString(w, skillMarkdown)
	return err
}
