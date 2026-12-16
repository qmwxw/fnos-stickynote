package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/pquerna/otp/totp"
	"stickynote/auth"
	"stickynote/database"
	"stickynote/model"
)

func TestAdminDisableTOTPAndConfirmTOTP(t *testing.T) {
	cleanup := setupNoteDB(t)
	defer cleanup()
	resetGuard(t)
	auth.Init("unit-test-jwt-secret-coverage-gaps")

	adminUser, err := model.RegisterUser("adm_totp", "Passw0rd!2026", "", "")
	if err != nil {
		t.Fatal(err)
	}
	targetUser, err := model.RegisterUser("usr_totp", "Passw0rd!2026", "", "")
	if err != nil {
		t.Fatal(err)
	}

	r := gin.New()
	userGrp := r.Group("/api", func(c *gin.Context) {
		c.Set("userID", targetUser.ID)
		c.Set("username", targetUser.Username)
		c.Set("role", "user")
		c.Next()
	})
	userGrp.POST("/auth/enable-totp", EnableTOTP)
	userGrp.POST("/auth/confirm-totp", ConfirmTOTP)

	adminGrp := r.Group("/api", func(c *gin.Context) {
		c.Set("userID", adminUser.ID)
		c.Set("username", adminUser.Username)
		c.Set("role", "admin")
		c.Next()
	})
	adminGrp.POST("/users/:id/disable-totp", AdminDisableTOTP)

	// 1. 启用 TOTP 并获取 secret
	wEn := doJSON(t, r, "POST", "/api/auth/enable-totp", nil)
	if wEn.Code != http.StatusOK {
		t.Fatalf("enable-totp got %d: %s", wEn.Code, wEn.Body.String())
	}
	var enResp struct {
		Secret string `json:"secret"`
	}
	if err := json.Unmarshal(wEn.Body.Bytes(), &enResp); err != nil || enResp.Secret == "" {
		t.Fatalf("enable-totp secret missing: %s", wEn.Body.String())
	}

	// 2. ConfirmTOTP 错码拒绝 400
	wBad := doJSON(t, r, "POST", "/api/auth/confirm-totp", gin.H{"code": "000000"})
	if wBad.Code != http.StatusBadRequest {
		t.Fatalf("confirm-totp bad code got %d, want 400: %s", wBad.Code, wBad.Body.String())
	}

	// 3. ConfirmTOTP 正确动态码激活并返回 8 条恢复码
	code, err := totp.GenerateCode(enResp.Secret, time.Now())
	if err != nil {
		t.Fatalf("GenerateCode: %v", err)
	}
	wOk := doJSON(t, r, "POST", "/api/auth/confirm-totp", gin.H{"code": code})
	if wOk.Code != http.StatusOK {
		t.Fatalf("confirm-totp valid got %d: %s", wOk.Code, wOk.Body.String())
	}
	var cfResp struct {
		RecoveryCodes []string `json:"recovery_codes"`
	}
	if err := json.Unmarshal(wOk.Body.Bytes(), &cfResp); err != nil || len(cfResp.RecoveryCodes) != 8 {
		t.Fatalf("confirm-totp recovery codes unexpected: %s", wOk.Body.String())
	}
	if !isTotpEnabled(t, targetUser.ID) {
		t.Fatal("confirm-totp 后 totp_enabled 应为 1")
	}

	// 4. AdminDisableTOTP：无效 ID → 400，不存在用户 → 404
	wInv := doJSON(t, r, "POST", "/api/users/not-a-num/disable-totp", nil)
	if wInv.Code != http.StatusBadRequest {
		t.Fatalf("invalid id got %d, want 400", wInv.Code)
	}
	wMiss := doJSON(t, r, "POST", "/api/users/999999/disable-totp", nil)
	if wMiss.Code != http.StatusNotFound {
		t.Fatalf("missing user got %d, want 404", wMiss.Code)
	}

	// 5. AdminDisableTOTP 正常关闭：totp_enabled=0、恢复码清空、token_version 递增、写审计日志
	var tvBefore int
	_ = database.DB.QueryRow("SELECT token_version FROM users WHERE id = ?", targetUser.ID).Scan(&tvBefore)
	wDis := doJSON(t, r, "POST", "/api/users/"+strconv.FormatInt(targetUser.ID, 10)+"/disable-totp", nil)
	if wDis.Code != http.StatusOK {
		t.Fatalf("admin disable-totp got %d: %s", wDis.Code, wDis.Body.String())
	}
	if isTotpEnabled(t, targetUser.ID) {
		t.Fatal("admin disable-totp 后 totp_enabled 应置 0")
	}
	var tvAfter, recCnt, logCnt int
	_ = database.DB.QueryRow("SELECT token_version FROM users WHERE id = ?", targetUser.ID).Scan(&tvAfter)
	_ = database.DB.QueryRow("SELECT COUNT(*) FROM totp_recovery WHERE user_id = ?", targetUser.ID).Scan(&recCnt)
	_ = database.DB.QueryRow("SELECT COUNT(*) FROM admin_logs WHERE action = '关闭TOTP' AND target = ?", strconv.FormatInt(targetUser.ID, 10)).Scan(&logCnt)
	if tvAfter != tvBefore+1 {
		t.Fatalf("token_version before=%d after=%d, want +1", tvBefore, tvAfter)
	}
	if recCnt != 0 {
		t.Fatalf("totp_recovery count=%d, want 0", recCnt)
	}
	if logCnt != 1 {
		t.Fatalf("admin_logs count=%d, want 1", logCnt)
	}
}

func TestBackupAllManagementEndpoints(t *testing.T) {
	r, _, _ := setupBackupHandler(t)
	// 注册真实管理员账号（username="root" 与 setupBackupHandler 中间件注入的 username 一致）
	if _, err := model.RegisterUser("root", "RootPass!2026", "", ""); err != nil {
		t.Fatalf("register root: %v", err)
	}
	// 挂载其余备份管理端点
	authGrp := r.Group("/api", func(c *gin.Context) {
		c.Set("userID", int64(1))
		c.Set("username", "root")
		c.Set("role", "admin")
		c.Next()
	})
	authGrp.GET("/backup/jobs", ListBackupJobs)
	authGrp.DELETE("/backup/jobs", ClearBackupJobs)
	authGrp.POST("/backup/discover", DiscoverSnapshots)
	authGrp.POST("/backup/snapshots/:backup_id/verify", VerifyBackupSnapshot)
	authGrp.GET("/backup/download/:backup_id", DownloadBackup)
	authGrp.POST("/backup/key/import", KeyImport)
	authGrp.POST("/backup/key/regenerate", KeyRegenerate)

	// 1. Create + Update target (PUT /api/backup/targets/:id)
	wC := doJSON(t, r, "POST", "/api/backup/targets", gin.H{
		"name": "t1", "base_url": "https://dav.example.com/dav/", "username": "u",
		"password": "p", "remote_path": "/bk/", "enabled": false,
		"retention_count": 5, "schedule_interval": "24h",
	})
	if wC.Code != http.StatusCreated {
		t.Fatalf("create target got %d: %s", wC.Code, wC.Body.String())
	}
	var cResp struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(wC.Body.Bytes(), &cResp)
	wU := doJSON(t, r, "PUT", "/api/backup/targets/"+i64toa(cResp.ID), gin.H{
		"name": "t1-renamed", "base_url": "https://dav.example.com/dav/", "username": "u",
		"remote_path": "/bk/", "enabled": false, "retention_count": 3, "schedule_interval": "6h",
	})
	if wU.Code != http.StatusOK {
		t.Fatalf("update target got %d: %s", wU.Code, wU.Body.String())
	}

	// 2. Jobs 列表与清除（保留 RUNNING、只清终态 SUCCESS/FAILED）
	doneJobID, err := model.CreateBackupJob("backup", cResp.ID, "")
	if err != nil {
		t.Fatalf("CreateBackupJob done: %v", err)
	}
	if err := model.FinishJob(doneJobID, "SUCCESS", "", ""); err != nil {
		t.Fatalf("FinishJob: %v", err)
	}
	runJobID, err := model.CreateBackupJob("backup", cResp.ID, "")
	if err != nil {
		t.Fatalf("CreateBackupJob running: %v", err)
	}
	if err := model.UpdateJobPhase(runJobID, "RUNNING", "UPLOAD"); err != nil {
		t.Fatalf("UpdateJobPhase: %v", err)
	}
	wJobs := doJSON(t, r, "GET", "/api/backup/jobs", nil)
	if wJobs.Code != http.StatusOK || !strings.Contains(wJobs.Body.String(), `"jobs"`) {
		t.Fatalf("list jobs got %d: %s", wJobs.Code, wJobs.Body.String())
	}
	wClr := doJSON(t, r, "DELETE", "/api/backup/jobs", nil)
	if wClr.Code != http.StatusOK {
		t.Fatalf("clear jobs got %d: %s", wClr.Code, wClr.Body.String())
	}
	var clrResp struct {
		Deleted int64 `json:"deleted"`
	}
	_ = json.Unmarshal(wClr.Body.Bytes(), &clrResp)
	if clrResp.Deleted != 1 {
		t.Fatalf("clear jobs deleted=%d, want 1 (RUNNING must stay)", clrResp.Deleted)
	}
	var remainRunning int
	_ = database.DB.QueryRow(`SELECT COUNT(*) FROM backup_jobs WHERE status='RUNNING'`).Scan(&remainRunning)
	if remainRunning != 1 {
		t.Fatalf("RUNNING job should remain, got %d", remainRunning)
	}

	// 3. Discover / Verify / Download（无启用目标与缺失快照的 fail-closed 契约）
	wDisc := doJSON(t, r, "POST", "/api/backup/discover", nil)
	if wDisc.Code != http.StatusOK || !strings.Contains(wDisc.Body.String(), `"added":0`) {
		t.Fatalf("discover got %d: %s", wDisc.Code, wDisc.Body.String())
	}
	wVer := doJSON(t, r, "POST", "/api/backup/snapshots/missing-id/verify", nil)
	if wVer.Code != http.StatusOK || !strings.Contains(wVer.Body.String(), `"ok":false`) {
		t.Fatalf("verify missing got %d: %s", wVer.Code, wVer.Body.String())
	}
	wDl := doJSON(t, r, "GET", "/api/backup/download/missing-id", nil)
	if wDl.Code != http.StatusInternalServerError {
		t.Fatalf("download missing got %d, want 500: %s", wDl.Code, wDl.Body.String())
	}

	// 4. KeyExport → KeyImport（错口令 403 / 合法密钥 200）→ KeyRegenerate（未确认 400 / 错口令 403 / 成功 200 且新 kid）
	wExp := doJSON(t, r, "POST", "/api/backup/key/export", gin.H{"password": "RootPass!2026"})
	if wExp.Code != http.StatusOK || strings.TrimSpace(wExp.Body.String()) == "" {
		t.Fatalf("key export got %d: %s", wExp.Code, wExp.Body.String())
	}
	exportedKey := wExp.Body.String()

	wImpBad := doJSON(t, r, "POST", "/api/backup/key/import", gin.H{"content": exportedKey, "password": "wrong"})
	if wImpBad.Code != http.StatusForbidden {
		t.Fatalf("key import bad pw got %d, want 403", wImpBad.Code)
	}
	wImpOk := doJSON(t, r, "POST", "/api/backup/key/import", gin.H{"content": exportedKey, "password": "RootPass!2026"})
	if wImpOk.Code != http.StatusOK {
		t.Fatalf("key import ok got %d: %s", wImpOk.Code, wImpOk.Body.String())
	}
	var impResp struct {
		KID string `json:"kid"`
	}
	_ = json.Unmarshal(wImpOk.Body.Bytes(), &impResp)
	if impResp.KID == "" {
		t.Fatalf("key import returned empty kid: %s", wImpOk.Body.String())
	}

	wRegNoConfirm := doJSON(t, r, "POST", "/api/backup/key/regenerate", gin.H{"password": "RootPass!2026", "confirm": false})
	if wRegNoConfirm.Code != http.StatusBadRequest {
		t.Fatalf("key regen no confirm got %d, want 400", wRegNoConfirm.Code)
	}
	wRegBadPw := doJSON(t, r, "POST", "/api/backup/key/regenerate", gin.H{"password": "wrong", "confirm": true})
	if wRegBadPw.Code != http.StatusForbidden {
		t.Fatalf("key regen bad pw got %d, want 403", wRegBadPw.Code)
	}
	wRegOk := doJSON(t, r, "POST", "/api/backup/key/regenerate", gin.H{"password": "RootPass!2026", "confirm": true})
	if wRegOk.Code != http.StatusOK {
		t.Fatalf("key regen ok got %d: %s", wRegOk.Code, wRegOk.Body.String())
	}
	var regResp struct {
		KID string `json:"kid"`
	}
	_ = json.Unmarshal(wRegOk.Body.Bytes(), &regResp)
	if regResp.KID == "" || regResp.KID == impResp.KID {
		t.Fatalf("key regen should rotate kid: old=%q new=%q", impResp.KID, regResp.KID)
	}
}
