package commands

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	neturl "net/url"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/openobserve/o2-cli/v2/internal/config"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	o2plan "github.com/openobserve/o2-k8s-operator/v2/pkg/plan"
)

// scrubbedError is err with credential values and URL credentials removed from its text, still unwrapping to err
type scrubbedError struct {
	err     error
	secrets []string
}

func (e scrubbedError) Error() string {
	return scrubSecrets(e.err.Error(), e.secrets)
}

func (e scrubbedError) Unwrap() error {
	return e.err
}

// Format prints the scrubbed message with every verb, %#v included, never the wrapped error or the credentials themselves
func (e scrubbedError) Format(f fmt.State, verb rune) {
	if verb == 'q' {
		fmt.Fprint(f, strconv.Quote(e.Error()))
		return
	}
	fmt.Fprint(f, e.Error())
}

// shownEndpoint is an endpoint as it may be printed: without user, password, query or fragment, or a placeholder when it does not parse
func shownEndpoint(endpoint string) string {
	return config.ShownEndpoint(endpoint)
}

// scrubSecrets replaces every listed credential in msg, in each form a server may echo it in, then URL credentials
func scrubSecrets(msg string, secrets []string) string {
	var forms []string
	for _, s := range secrets {
		if s != "" && s != openobserve.SecretPlaceholder {
			forms = append(forms, secretForms(s)...)
		}
	}
	sort.Slice(forms, func(i, j int) bool { return len(forms[i]) > len(forms[j]) })
	for _, f := range forms {
		msg = replacePiece(msg, f, openobserve.SecretPlaceholder)
	}
	return o2plan.RedactURLs(msg)
}

// secretForms is s as sent and as a reply may carry it: JSON- or Go-quoted, with escaped slashes or \u escapes, URL-encoded, base64
func secretForms(s string) []string {
	plain, _ := json.Marshal(s)
	var noHTML bytes.Buffer
	enc := json.NewEncoder(&noHTML)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	quoted := []string{s, unquoted(string(plain)), unquoted(strings.TrimSpace(noHTML.String())), quotedInner(s),
		unquoted(strconv.QuoteToASCII(s)), unicodeEscaped(s, "%04x"), unicodeEscaped(s, "%04X")}
	raw := []byte(s)
	forms := append(quoted, neturl.QueryEscape(s), neturl.PathEscape(s), base64.StdEncoding.EncodeToString(raw),
		base64.URLEncoding.EncodeToString(raw), base64.RawStdEncoding.EncodeToString(raw), base64.RawURLEncoding.EncodeToString(raw))
	for _, f := range quoted {
		forms = append(forms, strings.ReplaceAll(f, "/", `\/`))
	}
	seen := map[string]bool{}
	var out []string
	for _, f := range forms {
		if f != "" && !seen[f] {
			seen[f] = true
			out = append(out, f)
		}
	}
	return out
}

// unquoted drops the quotes around a quoted string
func unquoted(q string) string {
	if len(q) < 2 {
		return q
	}
	return q[1 : len(q)-1]
}

// unicodeEscaped is s with every character written as a JSON \u escape in hex digits of format, as some serializers echo strings
func unicodeEscaped(s, format string) string {
	var b strings.Builder
	for _, r := range s {
		units := []rune{r}
		if r > 0xFFFF {
			r1, r2 := utf16.EncodeRune(r)
			units = []rune{r1, r2}
		}
		for _, u := range units {
			b.WriteString(`\u` + fmt.Sprintf(format, u))
		}
	}
	return b.String()
}

// replacePiece replaces piece in msg with repl; a short piece only where it is a whole word, so it cannot garble other words
func replacePiece(msg, piece, repl string) string {
	at := pieceIndexes(msg, piece)
	if len(at) == 0 {
		return msg
	}
	var b strings.Builder
	last := 0
	for _, i := range at {
		if i < last {
			continue
		}
		b.WriteString(msg[last:i])
		b.WriteString(repl)
		last = i + len(piece)
	}
	b.WriteString(msg[last:])
	return b.String()
}
