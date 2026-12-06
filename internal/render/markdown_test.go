package render

import (
	"strings"
	"testing"
)

func TestRenderStripsScriptKeepsHeadingID(t *testing.T) {
	m := New()
	got, err := m.Render("## 背景\n\n你好 <script>alert(1)</script>\n")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got.HTML, "<script>") {
		t.Fatalf("脚本没被消毒: %s", got.HTML)
	}
	if !strings.Contains(got.HTML, `id="`) {
		t.Fatalf("标题 id 丢了: %s", got.HTML)
	}
	if len(got.TOC) != 1 || got.TOC[0].Text != "背景" {
		t.Fatalf("目录 = %+v", got.TOC)
	}
}

func TestReadingMinutesCountsHanWordsAndCode(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 350; i++ {
		b.WriteRune('中')
	}
	b.WriteString("\n\nhello world\n\n```\nline1\nline2\n```\n")
	got := ReadingMinutes(b.String())
	// 350 字 = 1 分钟，两个英文词可忽略，两行代码 3 秒，四舍五入仍是 1。
	if got != 1 {
		t.Fatalf("阅读分钟 = %d，想要 1", got)
	}
	if ReadingMinutes("") != 1 {
		t.Fatal("空正文也至少 1 分钟")
	}
}
