// Package render 把 Markdown 渲染成可以放进页面的 HTML，并抽出目录。
package render

import (
	"bytes"
	"strings"
	"unicode"

	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// Heading 是目录里的一节。Children 只放直接子标题。
type Heading struct {
	Level    int
	ID       string
	Text     string
	Children []Heading
}

// Result 是一篇 Markdown 的渲染结果。
type Result struct {
	HTML  string
	TOC   []Heading
	Plain string
}

// Markdown 渲染并消毒。消毒在渲染之后：自己写的正文也当不可信输入。
type Markdown struct {
	md     goldmark.Markdown
	policy *bluemonday.Policy
}

// New 返回一个渲染器。标题 id 用 goldmark 自动生成，目录锚点靠它。
func New() *Markdown {
	md := goldmark.New(
		goldmark.WithExtensions(extension.GFM, extension.Strikethrough),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
	)
	policy := bluemonday.UGCPolicy()
	// 目录要跳到标题，id 得留下来。UGC 策略默认会剥掉。
	policy.AllowAttrs("id").OnElements("h1", "h2", "h3", "h4", "h5", "h6")
	return &Markdown{md: md, policy: policy}
}

// Render 渲染 src。
func (m *Markdown) Render(src string) (Result, error) {
	source := []byte(src)
	reader := text.NewReader(source)
	doc := m.md.Parser().Parse(reader)
	toc := collectTOC(doc, source)

	var buf bytes.Buffer
	if err := m.md.Renderer().Render(&buf, source, doc); err != nil {
		return Result{}, err
	}
	html := m.policy.Sanitize(buf.String())
	return Result{HTML: html, TOC: toc, Plain: plainText(doc, source)}, nil
}

func collectTOC(doc ast.Node, source []byte) []Heading {
	var flat []Heading
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		h, ok := n.(*ast.Heading)
		if !ok || h.Level < 2 || h.Level > 3 {
			return ast.WalkContinue, nil
		}
		flat = append(flat, Heading{
			Level: h.Level,
			ID:    headingID(h),
			Text:  string(nodeText(h, source)),
		})
		return ast.WalkContinue, nil
	})
	return nestTOC(flat)
}

func nestTOC(flat []Heading) []Heading {
	var roots []Heading
	for _, h := range flat {
		if h.Level == 3 && len(roots) > 0 && roots[len(roots)-1].Level == 2 {
			parent := &roots[len(roots)-1]
			parent.Children = append(parent.Children, h)
			continue
		}
		roots = append(roots, h)
	}
	return roots
}

func headingID(h *ast.Heading) string {
	id, ok := h.AttributeString("id")
	if !ok {
		return ""
	}
	switch v := id.(type) {
	case []byte:
		return string(v)
	case string:
		return v
	default:
		return ""
	}
}

func nodeText(n ast.Node, source []byte) []byte {
	var buf bytes.Buffer
	ast.Walk(n, func(child ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		if t, ok := child.(*ast.Text); ok {
			buf.Write(t.Segment.Value(source))
		}
		return ast.WalkContinue, nil
	})
	return buf.Bytes()
}

func plainText(doc ast.Node, source []byte) string {
	var buf bytes.Buffer
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			if n.Kind() == ast.KindParagraph || n.Kind() == ast.KindHeading {
				buf.WriteByte('\n')
			}
			return ast.WalkContinue, nil
		}
		if t, ok := n.(*ast.Text); ok {
			buf.Write(t.Segment.Value(source))
		}
		if c, ok := n.(*ast.CodeSpan); ok {
			buf.Write(c.Text(source))
		}
		return ast.WalkContinue, nil
	})
	return strings.TrimSpace(buf.String())
}

// ReadingMinutes 按正文估算阅读分钟。
// 中文字数 / 350 + 英文词数 / 220 + 代码块行数 × 1.5 / 60，四舍五入，最少 1。
func ReadingMinutes(src string) int {
	codeLines, prose := splitCode(src)
	var han int
	var word bytes.Buffer
	words := 0
	flush := func() {
		if word.Len() > 0 {
			words++
			word.Reset()
		}
	}
	for _, r := range prose {
		switch {
		case unicode.Is(unicode.Han, r):
			flush()
			han++
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			word.WriteRune(r)
		default:
			flush()
		}
	}
	flush()
	minutes := float64(han)/350 + float64(words)/220 + float64(codeLines)*1.5/60
	n := int(minutes + 0.5)
	if n < 1 {
		return 1
	}
	return n
}

func splitCode(src string) (lines int, prose string) {
	var b strings.Builder
	inCode := false
	for _, line := range strings.Split(src, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "```") {
			inCode = !inCode
			continue
		}
		if inCode {
			lines++
			continue
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return lines, b.String()
}
