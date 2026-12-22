package handler

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"net/http"
	"stickynote/backup"
	"stickynote/database"
	"stickynote/model"
)

// ListAttachments returns paginated upload metadata owned by the current account.
func ListAttachments(c *gin.Context) {
	userID, _ := c.Get("userID")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	var noteID *int64
	if v := strings.TrimSpace(c.Query("note_id")); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			noteID = &n
		}
	}
	items, total, err := model.ListUploadsPage(userID.(int64), page, pageSize, noteID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取附件列表失败"})
		return
	}
	out := make([]gin.H, 0, len(items))
	for i := range items {
		u := &items[i]
		notes, _ := model.ListUploadNoteRefs(u.Filename)
		out = append(out, gin.H{
			"id":            u.ID,
			"filename":      u.Filename,
			"url":           "/uploads/" + u.Filename,
			"original_name": uploadDisplayName(u, u.Filename),
			"size":          u.Size,
			"mime":          uploadMime(u, u.Filename),
			"sha256":        u.Sha256,
			"status":        u.Status,
			"created_at":    u.CreatedAt,
			"notes":         notes,
		})
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	c.JSON(http.StatusOK, gin.H{"items": out, "total": total, "page": page, "page_size": pageSize})
}

// DeleteAttachment removes an unreferenced upload owned by the current account.
func DeleteAttachment(c *gin.Context) {
	userID, _ := c.Get("userID")
	uid := userID.(int64)
	name := c.Param("filename")
	if name == "" || name == "." || name == ".." || filepath.Base(name) != name || strings.ContainsAny(name, "/\\") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的附件名"})
		return
	}
	mu := userUploadLock(uid)
	mu.Lock()
	defer mu.Unlock()

	meta, exists, err := model.GetUploadInfo(name)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取附件失败"})
		return
	}
	if !exists || meta.UserID != uid {
		c.JSON(http.StatusNotFound, gin.H{"error": "附件不存在"})
		return
	}
	inUse, err := model.UploadInUse(name)
	if err != nil || inUse {
		c.JSON(http.StatusConflict, gin.H{"error": "附件仍被笔记、回收站或历史版本引用，无法删除", "code": "ATTACHMENT_IN_USE"})
		return
	}
	var removeErr error
	busy := false
	held := false
	refused := false
	if !backup.TryRunGC(func() {
		if database.UploadHeldBySnapshot(name) {
			held = true
			return
		}
		if stillUsed, err := model.UploadInUse(name); err != nil || stillUsed {
			refused = true
			return
		}
		path := filepath.Join(uploadDir, name)
		if info, statErr := os.Lstat(path); statErr == nil {
			if !info.Mode().IsRegular() {
				removeErr = os.ErrInvalid
				return
			}
			if rmErr := os.Remove(path); rmErr != nil && !os.IsNotExist(rmErr) {
				removeErr = rmErr
				return
			}
		} else if !os.IsNotExist(statErr) {
			removeErr = statErr
			return
		}
		database.DeleteOrphanUploadFiles(uploadDir, []string{name}, uid)
	}) {
		busy = true
	}
	if busy {
		c.JSON(http.StatusConflict, gin.H{"error": "备份进行中，请稍后重试", "code": "BACKUP_RUNNING"})
		return
	}
	if held {
		c.JSON(http.StatusConflict, gin.H{"error": "附件被备份快照引用，暂时无法删除", "code": "ATTACHMENT_HELD_BY_BACKUP"})
		return
	}
	if refused {
		c.JSON(http.StatusConflict, gin.H{"error": "附件仍被笔记、回收站或历史版本引用，无法删除", "code": "ATTACHMENT_IN_USE"})
		return
	}
	if removeErr != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除附件失败"})
		return
	}
	// Belt-and-braces: ensure row is gone even if the file was absent on disk.
	if err := model.DeleteUploadRecord(name, uid); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除附件记录失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "已删除"})
}
