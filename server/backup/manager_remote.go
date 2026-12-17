package backup

// manager_remote.go —— 远端归档下载、校验、发现与快照删除（TD-014 拆分，零行为变化）。

import (
	"fmt"
	"os"
	"path/filepath"
	"stickynote/logger"
	"stickynote/model"
	"stickynote/webdav"
	"strings"
	"time"
)

// DownloadArchive 从某备份的一个 VERIFIED 目标把归档 .snbak 全量取回（离线恢复/下载用）。
// V1 全量入内存（受归档帽 256MB 约束）。返回字节 + 建议文件名。
func (m *Manager) DownloadArchive(backupID string) ([]byte, string, error) {
	targetID, remotePath, ok, err := model.GetPlacementForDownload(backupID)
	if err != nil {
		return nil, "", err
	}
	if !ok || remotePath == "" {
		return nil, "", fmt.Errorf("未找到备份 %s 的可下载副本（可能尚未上传成功或已被轮转删除）", backupID)
	}
	t, err := model.GetBackupTarget(targetID)
	if err != nil {
		return nil, "", err
	}
	c, err := m.clientFor(t)
	if err != nil {
		return nil, "", err
	}
	data, err := c.Get(remotePath)
	if err != nil {
		return nil, "", mapWebDAVErr(err)
	}
	return data, backupID + ".snbak", nil
}

// VerifyRemote 从远端取回归档做完整自检（GCM+AAD+逐文件哈希+integrity），确认存储副本仍可信。
func (m *Manager) VerifyRemote(backupID string) error {
	data, _, err := m.DownloadArchive(backupID)
	if err != nil {
		return err
	}
	tmp := filepath.Join(m.env.tmpDir(), "verify-"+backupID+".snbak")
	if err := os.MkdirAll(m.env.tmpDir(), 0700); err != nil {
		return err
	}
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	defer os.Remove(tmp)
	if _, err := VerifyArchive(m.env, tmp); err != nil {
		return err
	}
	return nil
}

// DiscoverRemote 扫描某目标远端目录，把已存在的历史归档（*.index.json + 对应 .snbak）
// 登记进本地快照账本 + placement(VERIFIED)，使「快照与下载 / 校验 / 下载 / 在线恢复」在
// **清空数据或换机重装后**仍能看到并接管历史备份。
//
// 语义：
//   - 发现只需读明文 index + HEAD 归档尺寸，**不需要主密钥**；但之后校验/下载/恢复需已导入正确主密钥。
//   - placement 记 VERIFIED 与 runJob 的 VERIFIED 同义（对象在位 + index 自洽），非"已解密"。
//   - 已存在的本地快照不覆盖（保留更丰富的 stats/status）；只补登本目标 placement。
//   - 孤儿 index（无对应 .snbak）或尺寸不符（损坏）→ 跳过。
func (m *Manager) DiscoverRemote(targetID int64) (int, error) {
	t, err := model.GetBackupTarget(targetID)
	if err != nil {
		return 0, err
	}
	c, err := m.clientFor(t)
	if err != nil {
		return 0, err
	}
	dir := normalizeDir(t.RemotePath)
	names, err := c.ListNames(dir)
	if err != nil {
		return 0, mapWebDAVErr(err)
	}
	added := 0
	for _, name := range names {
		if !strings.HasSuffix(name, ".index.json") {
			continue
		}
		idxBytes, gerr := c.Get(dir + name)
		if gerr != nil {
			continue
		}
		xi, perr := ParseExternalIndex(idxBytes)
		if perr != nil || xi.BackupID == "" {
			continue
		}
		arcRemote := dir + xi.BackupID + ".snbak"
		size, exists, herr := c.Head(arcRemote)
		if herr != nil || !exists {
			continue // ORPHAN：有 index 无归档
		}
		if xi.ArchiveSizeBytes > 0 && size != xi.ArchiveSizeBytes {
			continue // 尺寸不符：归档损坏/被截断
		}
		if ex, _ := model.SnapshotExists(xi.BackupID); !ex {
			ct, _ := time.Parse(time.RFC3339, xi.CreatedAt)
			_ = model.InsertBackupSnapshot(model.BackupSnapshot{
				BackupID:      xi.BackupID,
				CreatedAt:     ct,
				Trigger:       "discovered",
				ArchiveSha256: xi.ArchiveSha256,
				SizeBytes:     xi.ArchiveSizeBytes,
				AppVersion:    xi.AppVersion,
				SchemaVersion: xi.SchemaVersion,
				Status:        "DISCOVERED",
			})
			added++
		}
		_ = model.UpsertBackupPlacement(xi.BackupID, targetID, "VERIFIED", arcRemote, "")
	}
	return added, nil
}

// DiscoverAllEnabled 对所有启用目标做远端发现，返回新登记快照总数（单目标失败不影响其余）。
func (m *Manager) DiscoverAllEnabled() (int, error) {
	targets, err := model.ListBackupTargets()
	if err != nil {
		return 0, err
	}
	total := 0
	var lastErr error
	for _, t := range targets {
		if !t.Enabled {
			continue
		}
		n, derr := m.DiscoverRemote(t.ID)
		if derr != nil {
			lastErr = derr
			logger.Error("backup discover target %d failed: %v", t.ID, derr)
			continue
		}
		total += n
	}
	return total, lastErr
}

// DeleteSnapshot 手动删除一份备份（用户点「删除备份」）。遍历该 backup_id 在**所有目标**
// 上的放置，逐个删远端 .snbak + .index.json（尽力而为：单目标连不上/凭据失效不阻断其余，
// 404 视作幂等成功），最后删本地快照行——placement 经 FK ON DELETE CASCADE 自动清空。
//
// 语义与边界：
//   - 运行互斥：备份/恢复/密钥操作进行中禁止删除（避免与 upload/prune 竞争同一远端对象）。
//   - 本地行必删：即使部分远端删除失败，本地快照行仍删除（用户明确要"从列表移除"）；
//     删不掉的远端对象成为孤儿，下次「从远端发现」可重新登记（可接受，不静默吞错）。
//   - 返回 (deletedRemote, warnings, err)：deletedRemote=成功删除远端归档的目标数，
//     warnings=各目标失败原因（供 handler 透传前端提示），err=本地删行等致命错误。
func (m *Manager) DeleteSnapshot(backupID string) (int, []string, error) {
	if !m.tryBegin() {
		return 0, nil, ErrAlreadyRunning
	}
	defer m.end()

	placements, err := model.ListBackupPlacements(backupID)
	if err != nil {
		return 0, nil, err
	}
	deleted := 0
	var warnings []string
	for _, p := range placements {
		t, gerr := model.GetBackupTarget(p.TargetID)
		if gerr != nil {
			// 目标行已不存在：远端对象无从定位，跳过（placement 随快照行级联清除）。
			warnings = append(warnings, fmt.Sprintf("目标 #%d 已不存在，跳过其远端删除", p.TargetID))
			continue
		}
		c, cerr := m.clientFor(t)
		if cerr != nil {
			warnings = append(warnings, fmt.Sprintf("目标「%s」连接失败：%v", t.Name, cerr))
			continue
		}
		dir := normalizeDir(t.RemotePath)
		arcRemote := dir + backupID + ".snbak"
		idxRemote := dir + backupID + ".index.json"
		aerr := c.Delete(arcRemote)
		ierr := c.Delete(idxRemote)
		// 404 = 对象本就不在，视作已删（幂等）。
		aOK := aerr == nil || webdav.IsNotFound(aerr)
		iOK := ierr == nil || webdav.IsNotFound(ierr)
		if aOK && iOK {
			deleted++
			continue
		}
		msg := fmt.Sprintf("目标「%s」远端删除未完全成功：", t.Name)
		if !aOK {
			msg += fmt.Sprintf("归档(%v)；", aerr)
		}
		if !iOK {
			msg += fmt.Sprintf("索引(%v)；", ierr)
		}
		warnings = append(warnings, msg)
	}
	// 本地行必删（placement 级联清空）。
	if derr := model.DeleteBackupSnapshot(backupID); derr != nil {
		return deleted, warnings, derr
	}
	return deleted, warnings, nil
}
