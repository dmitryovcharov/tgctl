package catalog

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode"

	"tgctl/internal/newbot"
	"tgctl/internal/secretsink"
)

// SinkPlan is the canonical normalized sink destination for one row.
type SinkPlan struct {
	Kind    string // secretsink.KindStdoutJSON | secretsink.KindFile
	Spec    string // "stdout-json" or "file:"+AbsFile
	AbsFile string // file only
}

// ExpandTemplate substitutes Exact documented placeholders only.
// {u} = NormalizeUsername(username); {n} = path-safe name.
func ExpandTemplate(tmpl, name, username string) (string, error) {
	t := strings.TrimSpace(tmpl)
	if t == "" {
		return "", refuse(CodeInvalidArgs, "empty sink template")
	}
	u := newbot.NormalizeUsername(username)
	n, err := pathSafeName(name)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	i := 0
	for i < len(t) {
		if t[i] == '{' {
			end := strings.IndexByte(t[i:], '}')
			if end < 0 {
				return "", refuse(CodeSinkTemplateInvalid, "unclosed sink-template placeholder")
			}
			tok := t[i : i+end+1]
			switch tok {
			case PlaceholderU:
				b.WriteString(u)
			case PlaceholderN:
				b.WriteString(n)
			default:
				return "", refuse(CodeSinkTemplateInvalid,
					fmt.Sprintf("undocumented sink-template placeholder %q (Exact {u}|{n} only)", tok))
			}
			i += end + 1
			continue
		}
		b.WriteByte(t[i])
		i++
	}
	out := b.String()
	if strings.Contains(out, "..") {
		return "", refuse(secretsink.CodePathUnsafe, "sink template expansion must not contain ..")
	}
	return out, nil
}

func pathSafeName(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", refuse(CodeNameInvalid, "name required")
	}
	for _, r := range n {
		if r == '/' || r == '\\' || r == 0 {
			return "", refuse(secretsink.CodePathUnsafe, "name must not contain path separators")
		}
		if r == '.' {
			// Allow dots in names, but Deny ".." as a component via Contains check after.
			continue
		}
		if unicode.IsControl(r) {
			return "", refuse(secretsink.CodePathUnsafe, "name must not contain control chars")
		}
	}
	if strings.Contains(n, "..") {
		return "", refuse(secretsink.CodePathUnsafe, "name must not contain ..")
	}
	return n, nil
}

// ResolveRowSink returns the canonical SinkPlan for one row after xor is proven.
func ResolveRowSink(row Row, sinkTemplate string) (SinkPlan, error) {
	tmpl := strings.TrimSpace(sinkTemplate)
	raw := strings.TrimSpace(row.Sink)
	if tmpl != "" {
		expanded, err := ExpandTemplate(tmpl, row.Name, row.Username)
		if err != nil {
			return SinkPlan{}, err
		}
		raw = expanded
	}
	kind, path, err := secretsink.Parse(raw)
	if err != nil {
		return SinkPlan{}, err
	}
	if kind == secretsink.KindStdoutJSON {
		return SinkPlan{Kind: kind, Spec: secretsink.KindStdoutJSON}, nil
	}
	resolved, err := secretsink.ResolvePath(path)
	if err != nil {
		return SinkPlan{}, err
	}
	spec := secretsink.FilePrefix + resolved.AbsFile
	return SinkPlan{Kind: kind, Spec: spec, AbsFile: resolved.AbsFile}, nil
}

// SpecKey returns a comparable identity for duplicate-file checks.
func (p SinkPlan) SpecKey() string {
	if p.Kind == secretsink.KindFile {
		return "file:" + filepath.Clean(p.AbsFile)
	}
	// stdout-json rows do not collide on file identity; each is Distinct.
	return p.Spec
}
