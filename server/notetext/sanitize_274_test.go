package notetext

import (
	"strings"
	"testing"
)

func TestSanitizeContent_274_LineHeightAndTableSpans(t *testing.T) {
	in := `<p style="margin-left: 2em; text-align: center; line-height: 2.0">段落</p>` +
		`<h2 style="line-height: 1.5">标题</h2>` +
		`<blockquote style="line-height: 2.5"><p>引用</p></blockquote>` +
		`<table><tbody>` +
		`<tr><th colspan="2" rowspan="1" style="line-height: 1.0">合表头</th></tr>` +
		`<tr><td colspan="1" rowspan="2">左</td><td>右</td></tr>` +
		`</tbody></table>`

	out := Content(in)

	for _, want := range []string{
		`line-height: 2.0`,
		`margin-left: 2em`,
		`text-align: center`,
		`line-height: 1.5`,
		`line-height: 2.5`,
		`line-height: 1.0`,
		`colspan="2"`,
		`rowspan="1"`,
		`rowspan="2"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("expected sanitized HTML to contain %q, got:\n%s", want, out)
		}
	}
}

func TestSanitizeContent_274_RejectsInvalidLineHeightAndSpans(t *testing.T) {
	in := `<p style="line-height: 99">过大</p>` +
		`<p style="line-height: 0.5">过小</p>` +
		`<p style="line-height: 24px">像素</p>` +
		`<p style="line-height: expression(alert(1))">注入</p>` +
		`<div colspan="2" rowspan="3">非单元格</div>` +
		`<table><tbody><tr><td colspan="0" rowspan="100">越界</td><td colspan="2;alert(1)">非法</td></tr></tbody></table>`

	out := Content(in)

	for _, forbidden := range []string{
		`line-height`,
		`expression`,
		`colspan`,
		`rowspan`,
	} {
		if strings.Contains(out, forbidden) {
			t.Errorf("expected sanitized HTML NOT to contain %q, got:\n%s", forbidden, out)
		}
	}
}
