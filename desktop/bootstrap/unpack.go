package bootstrap

// unpack.go —— Bootstrap 快照解包与附件增量合并（TD-011 拆分，零行为变化）。

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"stickynote-desktop/localstore"
	"strings"
)

// unpack zip → staging（notes.db 改名 <snapID>.db 供 Activate 消费；meta 解析；路径穿越拒绝）。
func unpack(zipPath, stagingDir, upDir string) (*Meta, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	var meta *Meta
	dbDone := false
	for _, f := range zr.File {
		rel := filepath.ToSlash(f.Name)
		// v21.152 P0 修复：上传件条目 = `uploads/<文件名>`（服务端 add("uploads/"+r) 平铺写出）。
		// 旧判据 `filepath.Base(rel) == rel` 对任何 "uploads/x" 恒为假 → 整包被判非法
		// （含附件的快照一律 unpack 失败 → 首装 folders/历史实体永远拉不到；
		// 真机实证：`snapshot zip invalid: "uploads/2426b163-….png"`）。
		uploadName := strings.TrimPrefix(rel, "uploads/")
		safe := rel == "notes.db" || rel == "meta.json" ||
			(strings.HasPrefix(rel, "uploads/") && uploadName != "" && !strings.Contains(uploadName, "/"))
		if !safe || strings.Contains(rel, "..") {
			return nil, fmt.Errorf("%w: %q", ErrBadZip, f.Name)
		}
		src, err := f.Open()
		if err != nil {
			return nil, err
		}
		switch {
		case rel == "meta.json":
			b, _ := io.ReadAll(src)
			src.Close()
			meta = &Meta{}
			if err := json.Unmarshal(b, meta); err != nil {
				return nil, fmt.Errorf("%w: meta: %v", ErrBadZip, err)
			}
		case rel == "notes.db":
			tmp := filepath.Join(stagingDir, "notes.db.in")
			out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
			if err != nil {
				src.Close()
				return nil, err
			}
			if _, err := io.Copy(out, src); err != nil {
				out.Close()
				src.Close()
				return nil, err
			}
			_ = out.Sync()
			out.Close()
			src.Close()
			dbDone = true
		default: // uploads/<name>
			if err := os.MkdirAll(filepath.Join(upDir, "uploads"), 0700); err != nil {
				src.Close()
				return nil, err
			}
			dst := filepath.Join(upDir, rel)
			out, err := os.OpenFile(dst+".part", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
			if err != nil {
				src.Close()
				return nil, err
			}
			if _, err := io.Copy(out, src); err != nil {
				out.Close()
				src.Close()
				return nil, err
			}
			_ = out.Sync()
			out.Close()
			src.Close()
			if err := os.Rename(dst+".part", dst); err != nil {
				return nil, err
			}
		}
	}
	if meta == nil || !dbDone {
		return nil, fmt.Errorf("%w: missing meta.json or notes.db", ErrBadZip)
	}
	snapDB := filepath.Join(stagingDir, meta.SnapshotID+".db")
	if err := os.Rename(filepath.Join(stagingDir, "notes.db.in"), snapDB); err != nil {
		return nil, err
	}
	// 冻结库完整性（Activate 内还会再验一次——双保险，早失败少干活）
	if err := localstore.IntegrityCheckFile(snapDB); err != nil {
		return nil, err
	}
	return meta, nil
}

// mergeAttachments 只增不删合并；返回复制数。同名异内容保留本地（sha 自愈轮处理）。
func mergeAttachments(srcDir, dstDir string) (int, error) {
	if srcDir == "" {
		return 0, nil
	}
	ents, err := os.ReadDir(srcDir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	if err := os.MkdirAll(dstDir, 0700); err != nil {
		return 0, err
	}
	copied := 0
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		dst := filepath.Join(dstDir, e.Name())
		if _, err := os.Stat(dst); err == nil {
			continue // 已有即不动（含同名异内容——留给校验轮）
		}
		src, err := os.Open(filepath.Join(srcDir, e.Name()))
		if err != nil {
			return copied, err
		}
		tmp := dst + ".boot-part"
		out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
		if err != nil {
			src.Close()
			return copied, err
		}
		if _, err := io.Copy(out, src); err != nil {
			src.Close()
			out.Close()
			_ = os.Remove(tmp)
			return copied, err
		}
		_ = out.Sync()
		src.Close()
		out.Close()
		if err := os.Rename(tmp, dst); err != nil {
			_ = os.Remove(tmp)
			return copied, err
		}
		copied++
	}
	return copied, nil
}

// MergeAttachments 是 mergeAttachments 的导出面（portable 导入共用"只增不删、
// 同名异内容留给 sha256 自愈轮"语义），返回复制文件数。
func MergeAttachments(srcDir, dstDir string) (int, error) {
	return mergeAttachments(srcDir, dstDir)
}
