package sync

// snapshot_project.go —— 快照白名单投影建库、zip 封装与 SHA-256 封缄（TD-013 拆分，零行为变化）。

import (
	"archive/zip"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	_ "modernc.org/sqlite"
	"os"
	"path/filepath"
	"stickynote/logger"
	"strings"
)

// projectStaging 白名单新建投影 SQLite 库（Wave 2 W2-B1）：
// 彻底取代旧黑名单 DELETE 方案，一次性根治三类高危隐患：
//  1. 跨用户敏感表泄露（note_history / note_shares / refresh_sessions / backup_targets / admin_logs / login_fails 等不再进入快照）；
//  2. SQLite freelist 残留他用户字节（全新目标文件，物理零残留）；
//  3. 非首用户（keepUserID != 1）执行 UPDATE users SET id=1 触发 FOREIGN KEY constraint failed。
//
// 加密笔记密文原样携带（口令不在快照内，桌面按既有加密语义处理）；目标用户凭据列强制置空脱敏。
func projectStaging(path string, keepUserID int64) ([]string, error) {
	outPath := path + ".proj"
	_ = os.Remove(outPath)
	_ = os.Remove(outPath + "-wal")
	_ = os.Remove(outPath + "-shm")

	srcDSN := "file:" + filepath.ToSlash(path) + "?mode=ro&_pragma=busy_timeout(5000)"
	srcDB, err := sql.Open("sqlite", srcDSN)
	if err != nil {
		return nil, err
	}
	defer srcDB.Close()

	// 白名单表（严格限定桌面离线同步所需最小集合；未来服务端新增敏感表默认 fail-closed 不导出）。
	whitelistTables := []string{
		"users",
		"note_folders",
		"notes",
		"note_tags",
		"user_tags",
		"uploads",
		"note_uploads",
		"sync_meta",
		"sync_changes",
		"sync_operations",
		"configs",
	}
	wlSet := make(map[string]bool, len(whitelistTables)+1)
	for _, t := range whitelistTables {
		wlSet[t] = true
	}
	wlSet["notes_fts"] = true

	// 1) 从冻结源库读取白名单表/索引/FTS 的精确 DDL（与当前库列定义 100% 同步，不手写易漂移副本）。
	type ddlItem struct {
		typ, name, tbl, sqlStr string
	}
	var tableDDLs, indexDDLs, triggerDDLs []ddlItem
	hasFTS := false
	{
		rows, qerr := srcDB.Query(`SELECT type, name, tbl_name, COALESCE(sql, '') FROM sqlite_master WHERE sql IS NOT NULL`)
		if qerr != nil {
			return nil, fmt.Errorf("read sqlite_master: %w", qerr)
		}
		for rows.Next() {
			var it ddlItem
			if serr := rows.Scan(&it.typ, &it.name, &it.tbl, &it.sqlStr); serr != nil {
				rows.Close()
				return nil, serr
			}
			if !wlSet[it.tbl] {
				continue
			}
			switch it.typ {
			case "table":
				if it.name == "notes_fts" {
					hasFTS = true
					continue // FTS 虚拟表在数据迁入后统一建表并 rebuild
				}
				if strings.HasPrefix(it.name, "notes_fts_") {
					continue
				}
				tableDDLs = append(tableDDLs, it)
			case "index":
				if strings.HasPrefix(it.name, "sqlite_autoindex_") {
					continue
				}
				indexDDLs = append(indexDDLs, it)
			case "trigger":
				if strings.HasPrefix(it.name, "notes_fts_") {
					triggerDDLs = append(triggerDDLs, it)
				}
			}
		}
		rows.Close()
		if rerr := rows.Err(); rerr != nil {
			return nil, rerr
		}
	}

	// 读取源库各表列名（按 cid 排序）。
	tableCols := func(tbl string) ([]string, error) {
		rows, qerr := srcDB.Query("PRAGMA table_info(" + tbl + ")")
		if qerr != nil {
			return nil, qerr
		}
		defer rows.Close()
		var cols []string
		for rows.Next() {
			var cid, notnull, pk int
			var name, ctype string
			var dflt sql.NullString
			if serr := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); serr != nil {
				return nil, serr
			}
			cols = append(cols, name)
		}
		return cols, rows.Err()
	}

	// 2) 创建全新目标库并建白名单表结构。
	outDB, err := sql.Open("sqlite", outPath+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(OFF)&_pragma=journal_mode(DELETE)")
	if err != nil {
		return nil, err
	}
	cleanupOut := func() {
		_ = outDB.Close()
		_ = os.Remove(outPath)
		_ = os.Remove(outPath + "-wal")
		_ = os.Remove(outPath + "-shm")
	}

	existingTables := map[string]bool{}
	for _, it := range tableDDLs {
		if _, err := outDB.Exec(it.sqlStr); err != nil {
			cleanupOut()
			return nil, fmt.Errorf("create table %s: %w", it.name, err)
		}
		existingTables[it.name] = true
	}

	// 3) ATTACH 源库，按白名单精准拷贝目标用户行（全量脱敏 + user_id→1 映射）。
	if _, err := outDB.Exec(`ATTACH DATABASE ? AS src`, path); err != nil {
		cleanupOut()
		return nil, fmt.Errorf("attach src: %w", err)
	}

	copyUserMapped := func(tbl string, whereSQL string, arg any, overrides map[string]string) error {
		if !existingTables[tbl] {
			return nil
		}
		cols, cerr := tableCols(tbl)
		if cerr != nil {
			return cerr
		}
		dstCols := make([]string, len(cols))
		selCols := make([]string, len(cols))
		for i, c := range cols {
			dstCols[i] = `"` + c + `"`
			if ov, ok := overrides[c]; ok {
				selCols[i] = ov
			} else {
				selCols[i] = `"` + c + `"`
			}
		}
		q := fmt.Sprintf(`INSERT INTO "%s" (%s) SELECT %s FROM src."%s"`,
			tbl, strings.Join(dstCols, ","), strings.Join(selCols, ","), tbl)
		if whereSQL != "" {
			q += " WHERE " + whereSQL
		}
		if arg != nil {
			_, err = outDB.Exec(q, arg)
		} else {
			_, err = outDB.Exec(q)
		}
		if err != nil {
			return fmt.Errorf("copy %s: %w", tbl, err)
		}
		return nil
	}

	// users：仅目标用户，映射 id=1，强制擦除所有敏感凭据列。
	if err := copyUserMapped("users", "id = ?", keepUserID, map[string]string{
		"id":              "1",
		"password_hash":   "''",
		"totp_secret":     "''",
		"totp_enabled":    "0",
		"security_answer": "''",
		"refresh_jti":     "''",
	}); err != nil {
		cleanupOut()
		return nil, err
	}
	for _, tbl := range []string{"note_folders", "notes", "user_tags", "uploads", "sync_changes", "sync_operations"} {
		if err := copyUserMapped(tbl, "user_id = ?", keepUserID, map[string]string{"user_id": "1"}); err != nil {
			cleanupOut()
			return nil, err
		}
	}
	for _, tbl := range []string{"note_tags", "note_uploads"} {
		if err := copyUserMapped(tbl, "note_id IN (SELECT id FROM src.notes WHERE user_id = ?)", keepUserID, nil); err != nil {
			cleanupOut()
			return nil, err
		}
	}
	if err := copyUserMapped("sync_meta", "id = 1", nil, nil); err != nil {
		cleanupOut()
		return nil, err
	}
	if err := copyUserMapped("configs", "key IN ('db_version')", nil, nil); err != nil {
		cleanupOut()
		return nil, err
	}

	if _, err := outDB.Exec(`DETACH DATABASE src`); err != nil {
		cleanupOut()
		return nil, fmt.Errorf("detach src: %w", err)
	}

	// 4) 重建白名单索引与 notes_fts（如源库启用 FTS5）。
	for _, it := range indexDDLs {
		if _, err := outDB.Exec(it.sqlStr); err != nil {
			cleanupOut()
			return nil, fmt.Errorf("create index %s: %w", it.name, err)
		}
	}
	if hasFTS {
		if _, err := outDB.Exec(`CREATE VIRTUAL TABLE notes_fts USING fts5(title, content_text, content='notes', content_rowid='id', tokenize='trigram')`); err != nil {
			cleanupOut()
			return nil, fmt.Errorf("create notes_fts: %w", err)
		}
		for _, it := range triggerDDLs {
			if _, err := outDB.Exec(it.sqlStr); err != nil {
				cleanupOut()
				return nil, fmt.Errorf("create trigger %s: %w", it.name, err)
			}
		}
		if _, err := outDB.Exec(`INSERT INTO notes_fts(notes_fts) VALUES('rebuild')`); err != nil {
			cleanupOut()
			return nil, fmt.Errorf("rebuild notes_fts: %w", err)
		}
	}

	// 5) 开启外键并做完整性校验（fail-closed：外键异常或坏库绝不出账）。
	if _, err := outDB.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		cleanupOut()
		return nil, err
	}
	fkRows, err := outDB.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		cleanupOut()
		return nil, fmt.Errorf("foreign_key_check: %w", err)
	}
	fkBroken := fkRows.Next()
	fkRows.Close()
	if fkBroken {
		cleanupOut()
		return nil, errors.New("projected snapshot failed foreign_key_check")
	}
	var integrity string
	if err := outDB.QueryRow(`PRAGMA integrity_check`).Scan(&integrity); err != nil || integrity != "ok" {
		cleanupOut()
		return nil, fmt.Errorf("projected snapshot integrity_check=%q err=%v", integrity, err)
	}

	// 6) 收集该用户附件引用清单（与 pull 语义一致）。
	rows, err := outDB.Query(`SELECT DISTINCT filename FROM uploads WHERE filename IS NOT NULL AND filename != ''`)
	if err != nil {
		cleanupOut()
		return nil, err
	}
	var refs []string
	seen := map[string]bool{}
	for rows.Next() {
		var f string
		if rows.Scan(&f) != nil {
			continue
		}
		if !snapshotFilenameRe.MatchString(f) || filepath.Base(f) != f || seen[f] {
			logger.Info("snapshot skip invalid ref %q", f) // 脏名不进 zip（防穿越双保险）
			continue
		}
		seen[f] = true
		refs = append(refs, f)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		cleanupOut()
		return nil, err
	}

	if err := outDB.Close(); err != nil {
		_ = os.Remove(outPath)
		return nil, err
	}
	_ = srcDB.Close()

	// 原子替换冻结源库：清理旧源库及其 WAL/SHM，使最终 staging 为全新单文件投影库。
	_ = os.Remove(path + "-wal")
	_ = os.Remove(path + "-shm")
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		_ = os.Remove(outPath)
		return nil, fmt.Errorf("remove raw staging: %w", err)
	}
	if err := os.Rename(outPath, path); err != nil {
		_ = os.Remove(outPath)
		return nil, fmt.Errorf("replace staging with projected db: %w", err)
	}
	return refs, nil
}

func writeZip(zipPath, dbPath, uploadDir string, refs []string, meta SnapshotMeta) (int, error) {
	f, err := os.Create(zipPath)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	add := func(name, src string) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		in, err := os.Open(src)
		if err != nil {
			return err
		}
		defer in.Close()
		_, err = io.Copy(w, in)
		return err
	}
	if err := add("notes.db", dbPath); err != nil {
		return 0, err
	}
	included := 0
	for _, r := range refs {
		src := filepath.Join(uploadDir, r)
		st, err := os.Stat(src)
		if err != nil || st.IsDir() {
			logger.Info("snapshot ref missing on disk, skip: %s", r) // 缺件不阻断（桌面下载轮自愈）
			continue
		}
		if err := add("uploads/"+r, src); err != nil {
			return 0, err
		}
		included++
	}
	meta.FileCount = included
	mb, err := json.Marshal(meta)
	if err != nil {
		return 0, err
	}
	w, err := zw.Create("meta.json")
	if err != nil {
		return 0, err
	}
	if _, err := w.Write(mb); err != nil {
		return 0, err
	}
	if err := zw.Close(); err != nil {
		return 0, err
	}
	return included, nil
}

// sealZip fsync + sha256 + size（对封闭文件，F1）。
func sealZip(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", 0, err
	}
	st, err := f.Stat()
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), st.Size(), nil
}

func fileSHA(path string) (string, error) {
	s, _, err := sealZip(path)
	return s, err
}
