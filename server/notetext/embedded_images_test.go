package notetext

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"strings"
	"testing"
)

func testPNGBytes(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func testAnimGIFBytes(t *testing.T) []byte {
	t.Helper()
	pal := color.Palette{color.Black, color.White}
	f1 := image.NewPaletted(image.Rect(0, 0, 2, 2), pal)
	f2 := image.NewPaletted(image.Rect(0, 0, 2, 2), pal)
	f2.SetColorIndex(0, 0, 1)
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, &gif.GIF{Image: []*image.Paletted{f1, f2}, Delay: []int{5, 5}}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestConvertWithImages_MarkdownPNGAndGIFAndDedup(t *testing.T) {
	pngData := testPNGBytes(t)
	gifData := testAnimGIFBytes(t)
	pngB64 := base64.StdEncoding.EncodeToString(pngData)
	gifB64 := base64.StdEncoding.EncodeToString(gifData)

	md := fmt.Sprintf("# 动图导入测试\n\n![静图](data:image/png;base64,%s)\n\n![动图](data:image/gif;base64,%s)\n\n![重复静图](data:image/png;base64,%s)\n", pngB64, gifB64, pngB64)

	saved := map[string][]byte{}
	seq := 0
	res, err := ConvertWithImages("demo.md", []byte(md), func(ext string, data []byte) (string, string, error) {
		seq++
		fname := fmt.Sprintf("img-%d%s", seq, ext)
		saved[fname] = append([]byte(nil), data...)
		return "/uploads/" + fname, fname, nil
	})
	if err != nil {
		t.Fatalf("ConvertWithImages: %v", err)
	}
	if res.SavedImages != 3 || res.SkippedImages != 0 {
		t.Fatalf("want SavedImages=3 SkippedImages=0, got %+v", res)
	}
	if len(res.SavedFiles) != 2 {
		t.Fatalf("同篇重复 PNG 应按 SHA256 去重仅写盘 2 个文件, got %v", res.SavedFiles)
	}
	if !bytes.Equal(saved["img-1.png"], pngData) || !bytes.Equal(saved["img-2.gif"], gifData) {
		t.Fatalf("解码回写的 PNG/GIF 字节应与原图逐字节一致")
	}
	if !strings.Contains(res.HTML, `src="/uploads/img-1.png"`) || !strings.Contains(res.HTML, `src="/uploads/img-2.gif"`) {
		t.Fatalf("消毒后 HTML 应保留 /uploads/ 图片引用, got: %s", res.HTML)
	}
	if strings.Contains(res.HTML, "data:image/") {
		t.Fatalf("消毒后 HTML 不得残留 data:image/, got: %s", res.HTML)
	}
}

func TestConvertWithImages_SkipInvalidAndSVG(t *testing.T) {
	pngB64 := base64.StdEncoding.EncodeToString(testPNGBytes(t))
	htmlIn := `<p>前</p><img src="data:image/svg+xml;base64,PHN2Zz48L3N2Zz4="><img src="data:image/gif;base64,!!!bad!!!"><img src='data:image/png;base64,` + pngB64 + `'><img src="data:image/webp;base64,` + pngB64 + `">`
	res, err := ConvertWithImages("page.html", []byte(htmlIn), func(ext string, data []byte) (string, string, error) {
		if ext == ".webp" {
			return "", "", errors.New("mime mismatch")
		}
		return "/uploads/ok" + ext, "ok" + ext, nil
	})
	if err != nil {
		t.Fatalf("ConvertWithImages: %v", err)
	}
	if res.SavedImages != 1 || res.SkippedImages != 3 {
		t.Fatalf("want SavedImages=1 SkippedImages=3, got %+v", res)
	}
	if !strings.Contains(res.HTML, `src="/uploads/ok.png"`) {
		t.Fatalf("合法 PNG 应保留: %s", res.HTML)
	}
	if strings.Contains(res.HTML, "svg") || strings.Contains(res.HTML, "data:image") {
		t.Fatalf("SVG 与失败项应被白名单剥离: %s", res.HTML)
	}
}
