package app

import (
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// The diff is shown with the colors of an editor. Whole files are read for that, not only what the diff shows:
// a comment or a string may start far above the change.

const maxColored = 500_000

type DiffPart struct {
	Class string `json:"class"` // empty for plain text
	Text  string `json:"text"`
}

type DiffLine struct {
	Kind  string     `json:"kind"` // add | del | hunk | ""
	Parts []DiffPart `json:"parts"`
	Line  int        `json:"line"` // from 1, in the version the line is in: the old one for del; 0 for a hunk
}

var hunkHead = regexp.MustCompile(`^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@`)

// DiffLines returns the diff of one file listed by Changes, without the header; empty when there is no text to compare.
func (a *App) DiffLines(path string) ([]DiffLine, error) {
	if secret(path) {
		return nil, errSecret
	}
	diff, err := a.FileDiff(path)
	if err != nil {
		return nil, err
	}
	var before, after []byte
	if lexers.Match(path) != nil && strings.Contains(diff, "\n@@") {
		before, _ = a.git("show", "HEAD:./"+path)
		if f, err := openIn(a.Project(), path); err == nil {
			after, _ = io.ReadAll(io.LimitReader(f, maxColored+1))
			f.Close()
		}
	}
	return diffLines(diff, colors(path, before), colors(path, after)), nil
}

func diffLines(diff string, before, after [][]DiffPart) []DiffLine {
	out := []DiffLine{}
	was, is := 0, 0 // next line of each version, from 1; 0 before the first hunk
	for _, line := range strings.Split(strings.TrimSuffix(diff, "\n"), "\n") {
		if m := hunkHead.FindStringSubmatch(line); m != nil {
			was, _ = strconv.Atoi(m[1])
			is, _ = strconv.Atoi(m[2])
			out = append(out, DiffLine{Kind: "hunk", Parts: []DiffPart{{"", line}}})
			continue
		}
		if len(out) == 0 {
			continue
		}
		sign, text := "", line
		if line != "" && strings.Contains(" +-", line[:1]) {
			sign, text = line[:1], line[1:]
		}
		// Without the sign: the page shows it as the background.
		g := DiffLine{Parts: []DiffPart{{"", text}}}
		var parts []DiffPart
		switch sign {
		case "+":
			g.Kind, g.Line, parts = "add", is, at(after, is)
			is++
		case "-":
			g.Kind, g.Line, parts = "del", was, at(before, was)
			was++
		case " ":
			g.Line, parts = is, at(after, is)
			was++
			is++
		}
		// The file may have changed since the diff: then the line stays without colors.
		if sign != "" && joined(parts) == strings.TrimSuffix(text, "\r") {
			g.Parts = parts
		}
		out = append(out, g)
	}
	return out
}

func at(lines [][]DiffPart, n int) []DiffPart {
	if n < 1 || n > len(lines) {
		return nil
	}
	return lines[n-1]
}

func joined(parts []DiffPart) string {
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.Text)
	}
	return b.String()
}

// colors splits a file into lines of colored parts. It returns nil for unknown languages and for very large files.
func colors(path string, file []byte) (out [][]DiffPart) {
	// Chroma panics on some errors in its own rules: a diff without colors is better than no app.
	defer func() {
		if recover() != nil {
			out = nil
		}
	}()
	lexer := lexers.Match(path)
	if lexer == nil || len(file) == 0 || len(file) > maxColored {
		return nil
	}
	tokens, err := chroma.Coalesce(lexer).Tokenise(nil, string(file))
	if err != nil {
		return nil
	}
	for _, line := range chroma.SplitTokensIntoLines(tokens.Tokens()) {
		parts := []DiffPart{}
		for _, t := range line {
			text, class := strings.TrimRight(t.Value, "\r\n"), tokenClass(t.Type)
			if n := len(parts); text == "" {
				continue
			} else if n > 0 && parts[n-1].Class == class {
				parts[n-1].Text += text
			} else {
				parts = append(parts, DiffPart{class, text})
			}
		}
		out = append(out, parts)
	}
	return out
}

// tokenClass keeps few groups, as editors do by default; style.css gives each one a color.
func tokenClass(t chroma.TokenType) string {
	switch {
	case t == chroma.CommentPreproc, t == chroma.CommentPreprocFile:
		return "t-key"
	case t.InCategory(chroma.Comment):
		return "t-com"
	case t == chroma.KeywordConstant, t == chroma.NameConstant, t.InSubCategory(chroma.LiteralNumber):
		return "t-num"
	case t == chroma.KeywordType, t == chroma.NameClass, t == chroma.NameException, t == chroma.NameNamespace:
		return "t-type"
	case t.InCategory(chroma.Keyword), t == chroma.OperatorWord:
		return "t-key"
	case t.InSubCategory(chroma.LiteralString):
		return "t-str"
	case t == chroma.NameFunction, t == chroma.NameFunctionMagic, t == chroma.NameBuiltin:
		return "t-fn"
	case t == chroma.NameTag, t == chroma.NameAttribute, t == chroma.NameDecorator, t == chroma.NameProperty:
		return "t-attr"
	}
	return ""
}
