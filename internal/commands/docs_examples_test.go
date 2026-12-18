package commands

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// docExample is one `o2 ...` invocation found in documentation or in a command's Example text
type docExample struct {
	where string
	line  string
	// strict examples must also pass the command's argument and required-flag checks
	strict bool
}

// inlineO2 matches `o2 ...` inside backticks in prose
var inlineO2 = regexp.MustCompile("`(o2 [^`]+)`")

// TestDocumentedExamplesMatchCommands runs every documented o2 command line through cobra's parser
func TestDocumentedExamplesMatchCommands(t *testing.T) {
	rootCmd.InitDefaultCompletionCmd()
	examples := commandExamples(rootCmd)
	examples = append(examples, markdownExamples(t, filepath.Join("..", ".."))...)
	if len(examples) < 50 {
		t.Fatalf("found only %d examples; the scan is broken", len(examples))
	}
	t.Cleanup(func() { resetFlags(rootCmd) })
	for _, ex := range examples {
		if msg := checkExample(ex); msg != "" {
			t.Errorf("%s: %q: %s", ex.where, ex.line, msg)
		}
	}
}

// commandExamples collects the lines of every command's Example field
func commandExamples(cmd *cobra.Command) []docExample {
	var out []docExample
	for _, line := range strings.Split(cmd.Example, "\n") {
		if l := strings.TrimSpace(line); strings.HasPrefix(l, "o2 ") {
			out = append(out, docExample{where: cmd.CommandPath() + " Example", line: l, strict: true})
		}
	}
	for _, c := range cmd.Commands() {
		out = append(out, commandExamples(c)...)
	}
	return out
}

// markdownExamples collects o2 lines from fenced code blocks and inline code in the hand-written markdown
func markdownExamples(t *testing.T, root string) []docExample {
	t.Helper()
	var out []docExample
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if d.IsDir() {
			// docs/commands is generated from the Example fields checked above.
			if rel == ".git" || rel == "bin" || rel == "dist" || rel == filepath.Join("docs", "commands") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".md") && !strings.HasSuffix(path, ".tmpl") {
			return nil
		}
		out = append(out, scanMarkdown(t, path, rel)...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func scanMarkdown(t *testing.T, path, rel string) []docExample {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()

	var out []docExample
	inFence, pending := false, ""
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			continue
		}
		where := rel + ":" + strconv.Itoa(n)
		if !inFence {
			for _, m := range inlineO2.FindAllStringSubmatch(line, -1) {
				out = append(out, docExample{where: where, line: m[1]})
			}
			continue
		}
		if strings.HasSuffix(trimmed, "\\") {
			pending += strings.TrimSuffix(trimmed, "\\") + " "
			continue
		}
		trimmed, pending = pending+trimmed, ""
		if cmdLine := o2Invocation(trimmed); cmdLine != "" {
			out = append(out, docExample{where: where, line: cmdLine, strict: true})
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// o2Invocation returns the o2 command in a shell line, skipping a prompt and leading VAR=value assignments
func o2Invocation(line string) string {
	line = strings.TrimPrefix(line, "$ ")
	for {
		word, rest, _ := strings.Cut(line, " ")
		if !strings.Contains(word, "=") || strings.HasPrefix(word, "-") {
			break
		}
		line = strings.TrimSpace(rest)
	}
	if strings.HasPrefix(line, "o2 ") {
		return line
	}
	return ""
}

// checkExample parses one example the way cobra would and returns why it fails, or ""
func checkExample(ex docExample) string {
	resetFlags(rootCmd)
	args := shellWords(ex.line)[1:]
	cmd, rest, err := rootCmd.Find(args)
	if err != nil {
		if isPlaceholderCommand(err.Error()) {
			return ""
		}
		return err.Error()
	}
	if !cmd.Runnable() && hasPlaceholder(rest) {
		return ""
	}
	cmd.InitDefaultHelpFlag()
	cmd.InitDefaultVersionFlag()
	if err := cmd.ParseFlags(rest); err != nil {
		if errors.Is(err, pflag.ErrHelp) {
			return ""
		}
		return err.Error()
	}
	if v, _ := cmd.Flags().GetBool("version"); v {
		return ""
	}
	positional := cmd.Flags().Args()
	if !cmd.Runnable() {
		if len(positional) > 0 && !strings.HasPrefix(positional[0], "<") {
			return "unknown command " + positional[0] + " for " + cmd.CommandPath()
		}
		return ""
	}
	if !ex.strict {
		return ""
	}
	if err := cmd.ValidateArgs(positional); err != nil {
		return err.Error()
	}
	if err := cmd.ValidateRequiredFlags(); err != nil {
		return err.Error()
	}
	return ""
}

// hasPlaceholder reports a word such as <resource> or ... standing in for a subcommand
func hasPlaceholder(args []string) bool {
	for _, a := range args {
		if strings.HasPrefix(a, "<") || a == "..." {
			return true
		}
	}
	return false
}

// isPlaceholderCommand reports a generic syntax line such as "o2 <verb> <resource>", which names no command
func isPlaceholderCommand(msg string) bool {
	return strings.Contains(msg, `unknown command "<`) || strings.Contains(msg, `unknown command "..."`)
}

// shellWords splits a line into words, honouring quotes and stopping at a comment, pipe, redirect or separator
func shellWords(line string) []string {
	var words []string
	var cur strings.Builder
	inWord := false
	var quote rune
	flush := func() {
		if inWord {
			words = append(words, cur.String())
		}
		cur.Reset()
		inWord = false
	}
	for _, r := range line {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote, inWord = r, true
		case r == ' ' || r == '\t':
			flush()
		case r == '>' && strings.HasPrefix(cur.String(), "<"):
			cur.WriteRune(r)
		case (r == '#' || r == '|' || r == ';' || r == '&' || r == '>') && !inWord:
			return words
		case r == '>' || r == '|':
			flush()
			return trimRedirect(words)
		default:
			cur.WriteRune(r)
			inWord = true
		}
	}
	flush()
	return words
}

// trimRedirect drops a trailing file-descriptor number left by a redirect such as 2>
func trimRedirect(words []string) []string {
	if n := len(words); n > 0 && (words[n-1] == "2" || words[n-1] == "1") {
		return words[:n-1]
	}
	return words
}
