// Command docgen writes docs/index.md and docs/commands/*.md from the o2 command tree.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/openobserve/o2-cli/v2/internal/commands"
	"github.com/spf13/cobra"
	"github.com/spf13/cobra/doc"
)

// commandRow is one line of the command table in docs/index.md
type commandRow struct {
	Name  string
	Short string
	Link  string
}

func main() {
	docsDir := flag.String("docs", "docs", "documentation directory to write")
	tmplPath := flag.String("template", "templates/index.md.tmpl", "template for docs/index.md")
	flag.Parse()

	if err := run(*docsDir, *tmplPath); err != nil {
		fmt.Fprintf(os.Stderr, "docgen: %v\n", err)
		os.Exit(1)
	}
}

func run(docsDir, tmplPath string) error {
	root := commands.Root()
	root.InitDefaultHelpCmd()
	root.InitDefaultCompletionCmd()
	disableAutoGenTag(root)

	cmdDir := filepath.Join(docsDir, "commands")
	// Removing first drops pages for commands that no longer exist.
	if err := os.RemoveAll(cmdDir); err != nil {
		return err
	}
	if err := os.MkdirAll(cmdDir, 0o755); err != nil {
		return err
	}
	if err := doc.GenMarkdownTreeCustom(root, cmdDir, frontMatter(root), func(name string) string { return name }); err != nil {
		return err
	}
	return writeIndex(root, docsDir, tmplPath)
}

// disableAutoGenTag drops the footer cobra stamps with today's date, so the output only changes with the code
func disableAutoGenTag(cmd *cobra.Command) {
	cmd.DisableAutoGenTag = true
	for _, c := range cmd.Commands() {
		disableAutoGenTag(c)
	}
}

// frontMatter returns the YAML header for a generated page, in the same shape as the Terraform provider's docs
func frontMatter(root *cobra.Command) func(string) string {
	byFile := map[string]*cobra.Command{}
	var walk func(*cobra.Command)
	walk = func(c *cobra.Command) {
		byFile[strings.ReplaceAll(c.CommandPath(), " ", "_")+".md"] = c
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(root)

	return func(path string) string {
		c, ok := byFile[filepath.Base(path)]
		if !ok {
			return ""
		}
		return fmt.Sprintf("---\npage_title: %q\ndescription: |-\n  %s\n---\n\n", c.CommandPath(), c.Short)
	}
}

func writeIndex(root *cobra.Command, docsDir, tmplPath string) error {
	tmpl, err := template.ParseFiles(tmplPath)
	if err != nil {
		return err
	}
	var rows []commandRow
	for _, c := range root.Commands() {
		if !c.IsAvailableCommand() || c.IsAdditionalHelpTopicCommand() {
			continue
		}
		rows = append(rows, commandRow{
			Name:  c.CommandPath(),
			Short: c.Short,
			Link:  "commands/" + strings.ReplaceAll(c.CommandPath(), " ", "_") + ".md",
		})
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, map[string]any{"Commands": rows}); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(docsDir, "index.md"), buf.Bytes(), 0o644)
}
