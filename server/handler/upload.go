package handler

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"stickynote/app"
	"stickynote/logger"
	"stickynote/model"
)

var uploadDir string

func SetUploadDir(dir string) {
	uploadDir = dir
}

// uploadLocks per-user 上传互斥锁（v21.58 F-06）：消除「检查配额→写文件→落库」
// 之间的并发竞态——两个并发上传同时读到剩余配额、双双放行会突破配额上限。
// v21.70 P3-01：改 sync.Map（免显式锁）+ 提供 releaseUserUploadLock 供删除用户时回收。
var uploadLocks sync.Map // map[int64]*sync.Mutex

func userUploadLock(uid int64) *sync.Mutex {
	v, _ := uploadLocks.LoadOrStore(uid, &sync.Mutex{})
	return v.(*sync.Mutex)
}

// releaseUserUploadLock 删除用户后回收其上传锁（v21.70 P3-01），避免 map 项永久累积。
func releaseUserUploadLock(uid int64) {
	uploadLocks.Delete(uid)
}

func Upload(c *gin.Context) {
	maxMB := envInt("UPLOAD_MAX_MB", 30)
	file, err := c.FormFile("file")
	if err != nil {
		// v21.107 P1-13：区分「body 超网关上限被截断」与「未发文件」——
		// 此前两类混报「未选择文件」，大文件用户看到莫名其妙的文案。
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{
				"error": fmt.Sprintf("文件过大：超过服务器接收上限（单文件最大 %dMB），请压缩后再上传", maxMB),
			})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "未选择文件"})
		return
	}

	// 大小上限（v18）：默认 30MB，UPLOAD_MAX_MB 可调（冒烟用小阈值验证，防磁盘被恶意占满）
	if file.Size > int64(maxMB)*1024*1024 {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("文件超过大小限制（%dMB）", maxMB)})
		return
	}

	// 扩展名白名单（共享单一事实源 app.AllowedUploadExts）
	ext := strings.ToLower(filepath.Ext(file.Filename))
	_, isImage := app.AllowedUploadExts[ext]
	if !isImage && !app.AllowedAttachmentExts[ext] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "不支持该文件类型"})
		return
	}

	// magic number + 零重编码尺寸头校验（防伪装脚本、截断文件与超高分辨率像素炸弹）
	fh, err := file.Open()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "文件读取失败"})
		return
	}
	// defer 兜底：未来在本函数内新增提前 return 也不会泄漏句柄（v18.3）
	defer fh.Close()
	mimeType := app.AttachmentMIME(ext)
	if isImage {
		if detected, verr := app.ValidateImageStream(ext, fh); verr != nil {
			switch {
			case errors.Is(verr, app.ErrImageTooLargeDim):
				c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("图片分辨率过大（单边上限 %dpx），已拒绝", app.MaxImageDimension)})
			case errors.Is(verr, app.ErrImageCorrupt):
				c.JSON(http.StatusBadRequest, gin.H{"error": "图片文件已损坏或格式异常，已拒绝"})
			default:
				c.JSON(http.StatusBadRequest, gin.H{"error": "文件内容与图片格式不符，已拒绝"})
			}
			return
		} else {
			mimeType = detected
		}

	}

	// 生成唯一文件名
	filename := uuid.New().String() + ext
	savePath := filepath.Join(uploadDir, filename)

	// v21.58 F-06：per-user 互斥锁串行化「配额检查→写文件→落库」，
	// 消除两个并发上传同时读到剩余配额、双双放行突破配额的竞态。
	var unlock func()
	if userID, exists := c.Get("userID"); exists {
		mu := userUploadLock(userID.(int64))
		mu.Lock()
		unlock = mu.Unlock
	}
	if unlock != nil {
		defer unlock()
	}

	// 每用户存储总配额（v18.7）：configs.max_storage_mb_per_user（默认 1024MB，0=不限）。
	// v18.5 的 uploads 归属表让 SUM(size) 成为可能——单文件限大小，总量限配额。
	if userID, exists := c.Get("userID"); exists {
		limitMB := 1024
		if v, err := model.GetConfig("max_storage_mb_per_user"); err == nil {
			if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 0 {
				limitMB = n
			}
		}
		if limitMB > 0 {
			if used, err := model.SumUploadSizeByUser(userID.(int64)); err == nil && used+file.Size > int64(limitMB)*1024*1024 {
				c.JSON(http.StatusForbidden, gin.H{"error": fmt.Sprintf("存储空间不足：每用户上限 %dMB，请先在笔记中清理不再需要的图片", limitMB)})
				return
			}
		}
	}

	// P1 批次3（ADR-003 R2）：落盘即流式计算服务端权威 sha256（图片级成本毫秒）。
	// file.Open() 返回全新只读流（magic 嗅探消耗的 512B 不影响此处全量拷贝）。
	src2, err := file.Open()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "文件读取失败"})
		return
	}
	defer src2.Close()
	dst, err := os.OpenFile(savePath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "文件保存失败"})
		return
	}
	hasher := sha256.New()
	_, cpErr := io.Copy(io.MultiWriter(dst, hasher), src2)
	closeErr := dst.Close()
	if cpErr != nil || closeErr != nil {
		_ = os.Remove(savePath)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "文件保存失败"})
		return
	}
	contentSHA := hex.EncodeToString(hasher.Sum(nil))

	originalName := sanitizeOriginalFilename(file.Filename, filename)

	// 落库归属记录（v18.5）：删用户时按表物理清理文件。
	// v21.58 F-08：落库失败必须回滚——删文件 + 返回 500，否则产生无归属孤儿文件。
	if userID, exists := c.Get("userID"); exists {
		if err := model.RecordUploadWithMeta(filename, userID.(int64), file.Size, contentSHA, originalName, mimeType); err != nil {
			logger.Error("Upload: record upload failed for %s: %v", filename, err)
			_ = os.Remove(savePath)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "记录上传文件失败"})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"url":           "/uploads/" + filename,
		"filename":      filename,
		"original_name": originalName,
		"size":          file.Size,
		"mime":          mimeType,
		"sha256":        contentSHA,
	})
	logger.Info("Upload: saved as %s", filename)
}

// SaveUploadedImageBytes 将内存中已解码的图片字节按与 Upload 完全一致的安全链与配额落盘。
// 供 Markdown/HTML 导入提取内嵌 Base64 图片复用（含动图 GIF/WebP/APNG）。
func SaveUploadedImageBytes(userID int64, ext string, data []byte) (filename, url string, err error) {
	if uploadDir == "" {
		return "", "", errors.New("upload dir not configured")
	}
	maxMB := envInt("UPLOAD_MAX_MB", 30)
	if maxMB > 0 && int64(len(data)) > int64(maxMB)*1024*1024 {
		return "", "", fmt.Errorf("文件超过大小限制（%dMB）", maxMB)
	}
	ext = strings.ToLower(ext)
	imageMIME, err := app.ValidateImageBytes(ext, data)
	if err != nil {
		return "", "", err
	}

	mu := userUploadLock(userID)
	mu.Lock()
	defer mu.Unlock()

	limitMB := 1024
	if v, cerr := model.GetConfig("max_storage_mb_per_user"); cerr == nil {
		if n, perr := strconv.Atoi(strings.TrimSpace(v)); perr == nil && n >= 0 {
			limitMB = n
		}
	}
	if limitMB > 0 {
		if used, uerr := model.SumUploadSizeByUser(userID); uerr == nil && used+int64(len(data)) > int64(limitMB)*1024*1024 {
			return "", "", model.ErrQuotaExceeded
		}
	}

	if err := os.MkdirAll(uploadDir, 0700); err != nil {
		return "", "", err
	}
	filename = uuid.New().String() + ext
	savePath := filepath.Join(uploadDir, filename)
	if err := os.WriteFile(savePath, data, 0600); err != nil {
		return "", "", err
	}
	sum := sha256.Sum256(data)
	contentSHA := hex.EncodeToString(sum[:])
	if err := model.RecordUploadWithMeta(filename, userID, int64(len(data)), contentSHA, filename, imageMIME); err != nil {
		_ = os.Remove(savePath)
		return "", "", err
	}
	return filename, "/uploads/" + filename, nil
}

// RollbackUploadedFiles 在导入建笔记失败时清理本次已落盘的附件文件与 uploads 归属行，杜绝孤儿残留。
func RollbackUploadedFiles(userID int64, filenames []string) {
	for _, name := range filenames {
		safe := filepath.Base(name)
		if safe == "" || safe == "." || safe == ".." {
			continue
		}
		if uploadDir != "" {
			_ = os.Remove(filepath.Join(uploadDir, safe))
		}
		_ = model.DeleteUploadByFilename(safe, userID)
	}
}

// sanitizeOriginalFilename keeps a displayable original name with no path or control characters.
func sanitizeOriginalFilename(name, fallback string) string {
	name = strings.TrimSpace(name)
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == '/' || r == '\\' {
			return -1
		}
		return r
	}, name)
	name = strings.Trim(name, ". ")
	if name == "" || name == "." || name == ".." {
		name = fallback
	}
	if len(name) > 255 {
		name = truncateUTF8(name, 255)
	}
	return name
}

func truncateUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	for maxBytes > 0 && !utf8.RuneStart(s[maxBytes]) {
		maxBytes--
	}
	return s[:maxBytes]
}

func uploadDisplayName(u *model.Upload, filename string) string {
	if u != nil && strings.TrimSpace(u.OriginalName) != "" {
		return sanitizeOriginalFilename(u.OriginalName, filename)
	}
	return filename
}

func uploadMime(u *model.Upload, filename string) string {
	if u != nil && strings.TrimSpace(u.Mime) != "" {
		return strings.TrimSpace(u.Mime)
	}
	ext := strings.ToLower(filepath.Ext(filename))
	if m, ok := app.AllowedUploadExts[ext]; ok {
		return m
	}
	return app.AttachmentMIME(ext)
}

func isInlineTextMIME(m string) bool {
	m = strings.ToLower(strings.TrimSpace(strings.Split(m, ";")[0]))
	return strings.HasPrefix(m, "text/") || m == "application/json" || m == "application/xml" ||
		m == "application/yaml" || m == "application/toml"
}

// ServeUpload 受保护的文件访问（v20.7），替代旧 /uploads 公开静态路由。
func ServeUpload(c *gin.Context) {
	name := c.Param("name")
	// 防路径穿越：拒绝含路径分隔符的请求
	if strings.Contains(name, "/") || strings.Contains(name, "\\") || name == "" || name == "." || name == ".." {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	path := filepath.Join(uploadDir, name)

	// 符号链接攻击防护（v20.8 审计修复）：拒绝符号链接文件，
	// 防止攻击者通过 symlink 读取 uploadDir 之外的系统文件。
	info, err := os.Lstat(path)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	if !info.Mode().IsRegular() {
		logger.Info("ServeUpload: symlink refused for %s", name)
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}

	// 二次确认真实路径仍在 uploadDir 内（Wave 3 W3-B1 / X12：uploadDir 对称 EvalSymlinks + filepath.Rel，
	// 避免 Windows 盘符大小写或 fnOS 软链数据卷上 HasPrefix 误拒合法附件）
	realPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	realPath, err = filepath.Abs(realPath)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	uploadReal, err := filepath.EvalSymlinks(uploadDir)
	if err != nil {
		uploadReal = uploadDir
	}
	uploadAbs, err := filepath.Abs(uploadReal)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	rel, err := filepath.Rel(uploadAbs, realPath)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		logger.Info("ServeUpload: path escape refused for %s (resolved: %s)", name, realPath)
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}

	meta, exists, metaErr := model.GetUploadInfo(name)
	if metaErr != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "not found"})
		return
	}
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}

	// 文件归属校验（fail-closed）：无归属记录同样拒绝，管理员可跨用户排查。
	uid, hasUser := c.Get("userID")
	if !hasUser {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "未登录"})
		return
	}
	isAdmin := false
	if role, ok := c.Get("role"); ok && role.(string) == "admin" {
		isAdmin = true
	}
	if !isAdmin && (meta.UserID == 0 || meta.UserID != uid.(int64)) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}

	ext := strings.ToLower(filepath.Ext(name))
	isImage := false
	if _, ok := app.AllowedUploadExts[ext]; ok {
		isImage = true
	}
	mimeType := uploadMime(meta, name)
	originalName := uploadDisplayName(meta, name)
	preview := c.Query("preview") == "1"
	forceDownload := c.Query("download") == "1"

	setPrivateCache := func() {
		c.Header("Cache-Control", "private, max-age=3600")
		c.Header("Vary", "Authorization")
	}

	setAttachment := func() {
		c.Header("Content-Type", "application/octet-stream")
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": originalName}))
		setPrivateCache()
	}

	mediaMIME := ""
	switch ext {
	case ".mp3":
		mediaMIME = "audio/mpeg"
	case ".wav":
		mediaMIME = "audio/wav"
	case ".m4a":
		mediaMIME = "audio/mp4"
	case ".mp4":
		mediaMIME = "video/mp4"
	case ".mov":
		mediaMIME = "video/quicktime"
	case ".webm":
		mediaMIME = "video/webm"
	}

	switch {
	case isImage && !forceDownload:
		// 图片保持内联供笔记编辑器渲染；magic number 在入库时已校验。
		c.Header("Content-Type", app.AllowedUploadExts[ext])
		c.Header("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": originalName}))
		c.Header("X-Content-Type-Options", "nosniff")
		setPrivateCache()
		c.File(realPath)
		return
	case preview && mediaMIME != "" && !forceDownload:
		// 音视频内联播放：按扩展名强制规范 MIME，交由 ServeFile 支持 Range/206 与断点续播。
		c.Header("Content-Type", mediaMIME)
		c.Header("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": originalName}))
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Accept-Ranges", "bytes")
		setPrivateCache()
		c.File(realPath)
		return
	case preview && mimeType == "application/pdf" && !forceDownload:
		// PDF 仅以隔离方式内联预览，禁止脚本与同源权限。
		c.Header("Content-Type", "application/pdf")
		c.Header("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": originalName}))
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Content-Security-Policy", "sandbox; default-src 'none'; object-src 'none'")
		c.Header("Accept-Ranges", "bytes")
		setPrivateCache()
		c.File(realPath)
		return
	case preview && isInlineTextMIME(mimeType) && !forceDownload && !isImage:
		baseMime := strings.TrimSpace(strings.Split(mimeType, ";")[0])
		if baseMime == "" || strings.Contains(baseMime, "html") || strings.Contains(baseMime, "svg") || strings.Contains(baseMime, "javascript") {
			baseMime = "text/plain"
		}
		if strings.HasPrefix(baseMime, "text/") || baseMime == "application/json" || baseMime == "application/xml" || baseMime == "application/yaml" || baseMime == "application/toml" {
			if strings.HasPrefix(baseMime, "text/") && baseMime != "text/plain" && baseMime != "text/markdown" && baseMime != "text/csv" {
				baseMime = "text/plain"
			}
		} else {
			baseMime = "text/plain"
		}
		c.Header("Content-Type", baseMime+"; charset=utf-8")
		c.Header("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": originalName}))
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Content-Security-Policy", "sandbox; default-src 'none'")
		c.Header("Accept-Ranges", "bytes")
		setPrivateCache()
		c.File(realPath)
		return
	default:
		setAttachment()
		c.File(realPath)
	}
}
