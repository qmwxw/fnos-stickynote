package notetext

import (
	"strings"
	"testing"
)

func TestSanitizeAttachmentCardMetadata(t *testing.T) {
	in := `<a href="/uploads/a.pdf?download=1" class="sn-attachment-card" data-attachment-name="项目 &amp; 报告.pdf" data-attachment-filename="abc.pdf" data-attachment-size="12345" data-attachment-mime="application/pdf">项目报告.pdf</a>`
	out := Content(in)
	for _, want := range []string{
		`class="sn-attachment-card"`,
		`data-attachment-name="项目 &amp; 报告.pdf"`,
		`data-attachment-filename="abc.pdf"`,
		`data-attachment-size="12345"`,
		`data-attachment-mime="application/pdf"`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected attachment metadata %q preserved, got %s", want, out)
		}
	}
}

func TestSanitizeAttachmentCardRejectsUnsafeMetadata(t *testing.T) {
	in := `<a href="javascript:alert(1)" class="sn-attachment-card" onclick="alert(1)"` +
		` data-attachment-name="x<script>alert(1)</script>"` +
		` data-attachment-filename="` + strings.Repeat("a", 256) + `"` +
		` data-attachment-size="1e99999"` +
		` data-attachment-mime="text/html; script"` +
		` data-custom="1">bad</a>` +
		`<a href="/uploads/ok.txt?download=1" class="sn-attachment-card evil" data-attachment-mime="not a mime">ok</a>`
	out := Content(in)
	for _, forbidden := range []string{
		"javascript:", "onclick", "<script", "data-attachment-name=", "data-attachment-filename=",
		"data-attachment-size=", "data-attachment-mime=", `data-custom=`, `class="sn-attachment-card evil"`,
	} {
		if strings.Contains(out, forbidden) {
			t.Fatalf("unsafe attachment markup %q survived sanitization: %s", forbidden, out)
		}
	}
	if !strings.Contains(out, `/uploads/ok.txt?download=1`) || !strings.Contains(out, `class="sn-attachment-card"`) {
		t.Fatalf("safe legacy attachment link should remain a card anchor: %s", out)
	}
}
