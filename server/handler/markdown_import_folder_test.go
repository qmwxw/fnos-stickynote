package handler

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"stickynote/database"
	"stickynote/model"
)

// v2.2.1 导入落当前文件夹（Web 端 folder_id 接线）handler 级单测。
// 回针：带 folder_id 导入 → 笔记落选中文件夹（修复前恒落「我的笔记」）。
// 反向对照：不传/传 "0" → 默认文件夹（老客户端零影响）；非法值/负数 → 400；
// 不存在/他人文件夹 → 400（app 层归属校验，同 note.go CreateNote 口径）。

// newImportCtx 构造 multipart 导入请求上下文（file 字段 + 可选 folder_id 字段）。
func newImportCtx(userID int64, folderID string) (*gin.Context, *httptest.ResponseRecorder) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "note.md")
	_, _ = fw.Write([]byte("# 导入标题\n\n正文内容"))
	if folderID != "" {
		_ = mw.WriteField("folder_id", folderID)
	}
	_ = mw.Close()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/api/notes/import", &buf)
	c.Request.Header.Set("Content-Type", mw.FormDataContentType())
	c.Set("userID", userID)
	return c, w
}

func importNoteBody(w *httptest.ResponseRecorder) *model.Note {
	var note model.Note
	_ = json.Unmarshal(w.Body.Bytes(), &note)
	return &note
}

func TestImportFile_Folder(t *testing.T) {
	cleanup := setupNoteDB(t)
	defer cleanup()
	u, _ := model.RegisterUser("imp_folder", "Passw0rd!2026", "q", "a")

	t.Run("回针·带folder_id落选中文件夹", func(t *testing.T) {
		f, err := model.CreateFolder(u.ID, "工作")
		if err != nil {
			t.Fatal(err)
		}
		c, w := newImportCtx(u.ID, strconv.FormatInt(*f.ID, 10))
		ImportFile(c)
		if w.Code != http.StatusCreated {
			t.Fatalf("应 201, got %d body=%s", w.Code, w.Body.String())
		}
		note := importNoteBody(w)
		if note.FolderID == nil || *note.FolderID != *f.ID {
			t.Fatalf("导入应落选中文件夹 %d, got %v（修复前恒落默认=本断言必红）", *f.ID, note.FolderID)
		}
	})

	t.Run("反向·不传folder_id落默认（老客户端兼容）", func(t *testing.T) {
		c, w := newImportCtx(u.ID, "")
		ImportFile(c)
		if w.Code != http.StatusCreated {
			t.Fatalf("应 201, got %d body=%s", w.Code, w.Body.String())
		}
		if note := importNoteBody(w); note.FolderID != nil {
			t.Fatalf("不传 folder_id 应落默认文件夹, got %v", note.FolderID)
		}
	})

	t.Run("反向·folder_id=0归一化为默认", func(t *testing.T) {
		c, w := newImportCtx(u.ID, "0")
		ImportFile(c)
		if w.Code != http.StatusCreated {
			t.Fatalf("应 201, got %d body=%s", w.Code, w.Body.String())
		}
		if note := importNoteBody(w); note.FolderID != nil {
			t.Fatalf("folder_id=0 应归一化为默认文件夹, got %v", note.FolderID)
		}
	})

	t.Run("回针·v2.7.5 folder_id=default归一化为默认", func(t *testing.T) {
		for _, val := range []string{"default", "DEFAULT"} {
			c, w := newImportCtx(u.ID, val)
			ImportFile(c)
			if w.Code != http.StatusCreated {
				t.Fatalf("folder_id=%q 应 201, got %d body=%s", val, w.Code, w.Body.String())
			}
			if note := importNoteBody(w); note.FolderID != nil {
				t.Fatalf("folder_id=%q 应归一化为默认文件夹, got %v", val, note.FolderID)
			}
		}
	})

	t.Run("反向·非法值拒绝400", func(t *testing.T) {
		for _, bad := range []string{"abc", "-1", "1.5"} {
			c, w := newImportCtx(u.ID, bad)
			ImportFile(c)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("folder_id=%q 应 400, got %d body=%s", bad, w.Code, w.Body.String())
			}
		}
	})

	t.Run("反向·不存在/他人文件夹拒绝400", func(t *testing.T) {
		other, _ := model.RegisterUser("imp_other", "Passw0rd!2026", "q", "a")
		f, _ := model.CreateFolder(other.ID, "他人的文件夹")
		// 他人文件夹
		c, w := newImportCtx(u.ID, strconv.FormatInt(*f.ID, 10))
		ImportFile(c)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("他人文件夹应 400, got %d body=%s", w.Code, w.Body.String())
		}
		// 不存在的文件夹
		c2, w2 := newImportCtx(u.ID, "99999")
		ImportFile(c2)
		if w2.Code != http.StatusBadRequest {
			t.Fatalf("不存在文件夹应 400, got %d body=%s", w2.Code, w2.Body.String())
		}
	})
}

func newImportRawCtx(userID int64, filename string, content []byte, folderID string) (*gin.Context, *httptest.ResponseRecorder) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", filename)
	_, _ = fw.Write(content)
	if folderID != "" {
		_ = mw.WriteField("folder_id", folderID)
	}
	_ = mw.Close()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/api/notes/import", &buf)
	c.Request.Header.Set("Content-Type", mw.FormDataContentType())
	c.Set("userID", userID)
	return c, w
}

func TestImportFile_EmbeddedBase64ImagesAndRollback(t *testing.T) {
	cleanup := setupNoteDB(t)
	defer cleanup()
	u, _ := model.RegisterUser("imp_b64", "Passw0rd!2026", "q", "a")

	dir := t.TempDir()
	oldDir := uploadDir
	SetUploadDir(dir)
	defer SetUploadDir(oldDir)

	// 构造真实 PNG 与两帧动态 GIF
	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	pal := color.Palette{color.Black, color.White}
	f1 := image.NewPaletted(image.Rect(0, 0, 4, 4), pal)
	f2 := image.NewPaletted(image.Rect(0, 0, 4, 4), pal)
	f2.SetColorIndex(0, 0, 1)
	var gifBuf bytes.Buffer
	_ = gif.EncodeAll(&gifBuf, &gif.GIF{Image: []*image.Paletted{f1, f2}, Delay: []int{10, 10}})

	md := "# 带图文档\n\n![静图](data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBuf.Bytes()) +
		")\n\n![动图](data:image/gif;base64," + base64.StdEncoding.EncodeToString(gifBuf.Bytes()) + ")\n"

	// 设置 max_note_content_kb = 1KB（故意小于含 Base64 的原始 md，但大于解包后的 HTML）验证不被误杀
	_, _ = database.DB.Exec("INSERT OR REPLACE INTO configs (key, value) VALUES ('max_note_content_kb', '1')")

	c, w := newImportRawCtx(u.ID, "with_imgs.md", []byte(md), "default")
	ImportFile(c)
	if w.Code != http.StatusCreated {
		t.Fatalf("带内嵌图 md 导入应 201, got %d body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		model.Note
		ImportedImages int `json:"imported_images"`
		SkippedImages  int `json:"skipped_images"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.ImportedImages != 2 || resp.SkippedImages != 0 {
		t.Fatalf("want imported_images=2 skipped_images=0, got %d/%d", resp.ImportedImages, resp.SkippedImages)
	}
	if !strings.Contains(resp.Content, "/uploads/") || strings.Contains(resp.Content, "data:image/") {
		t.Fatalf("HTML 应含 /uploads/ 且不含 data:image/: %s", resp.Content)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 2 {
		t.Fatalf("uploadDir 应有 2 个图片文件, got %d", len(entries))
	}
	// 验证 GIF 原字节完整未破坏
	foundGIF := false
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".gif" {
			b, _ := os.ReadFile(filepath.Join(dir, e.Name()))
			if !bytes.Equal(b, gifBuf.Bytes()) {
				t.Fatalf("落盘 GIF 字节与原始动图不一致")
			}
			foundGIF = true
		}
	}
	if !foundGIF {
		t.Fatal("未找到落盘的 .gif 文件")
	}

	// 反向回滚测试：设笔记配额上限 = 1（当前已有 1 篇），再导入带图文档应 403 且不留孤儿文件
	_, _ = database.DB.Exec("INSERT OR REPLACE INTO configs (key, value) VALUES ('max_notes_per_user', '1')")
	c2, w2 := newImportRawCtx(u.ID, "rollback.md", []byte(md), "")
	ImportFile(c2)
	if w2.Code != http.StatusForbidden {
		t.Fatalf("超配额应 403, got %d body=%s", w2.Code, w2.Body.String())
	}
	entries2, _ := os.ReadDir(dir)
	if len(entries2) != 2 {
		t.Fatalf("建笔记失败必须回滚删文件（应维持 2 个）, got %d", len(entries2))
	}
	if cnt, _ := model.CountUploadsByUser(u.ID); cnt != 2 {
		t.Fatalf("建笔记失败必须回滚 uploads 归属行（应维持 2 条）, got %d", cnt)
	}
}
