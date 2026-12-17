package backup

// manager_keys.go —— 备份凭据加解密与主密钥导出/导入/再生成（TD-014 拆分，零行为变化）。

import (
	"fmt"
	"stickynote/crypto"
	"stickynote/model"
)

// ---- 凭据加解密 ----

func (m *Manager) credKey() ([]byte, error) {
	mk, err := LoadOrCreateMasterKey(m.env.DataDir)
	if err != nil {
		return nil, err
	}
	return crypto.DeriveKey(mk, credentialKeyInfo)
}

// EncryptSecret 加密明文 WebDAV 密码（入库前调）。
func (m *Manager) EncryptSecret(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	k, err := m.credKey()
	if err != nil {
		return "", err
	}
	return crypto.EncryptRaw([]byte(plain), k)
}

// DecryptSecret 解密库里的密码密文（构造客户端时调）。
func (m *Manager) DecryptSecret(enc string) (string, error) {
	if enc == "" {
		return "", nil
	}
	k, err := m.credKey()
	if err != nil {
		return "", err
	}
	b, err := crypto.DecryptRaw(enc, k)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// ---- 主密钥四操作（全局互斥；备份运行中禁止）----

// ExportKey 生成可下载的备份主密钥文本（含 instance_id/kid 供灾难定位）。
func (m *Manager) ExportKey() (string, error) {
	if !m.tryBegin() {
		return "", ErrAlreadyRunning
	}
	defer m.end()
	mk, err := LoadOrCreateMasterKey(m.env.DataDir)
	if err != nil {
		return "", err
	}
	inst, err := LoadOrCreateInstanceID(m.env.DataDir)
	if err != nil {
		return "", err
	}
	return ExportBundle(mk, inst), nil
}

// adoptMaster 用 newMaster 覆盖磁盘主密钥，并把所有已存的 WebDAV 目标凭据从旧主密钥
// 派生的 credential-store 子密钥**重包**到新主密钥，避免换钥后目标密码解不开。
// 调用方须已持运行锁（ImportKey / RegenerateKey 内部调用）。
//
// 真机教训：用户最自然的顺序是"建目标→测通→导入旧主密钥→发现历史备份"，而目标密码是
// 用导入前的主密钥加密的；若换钥不重包凭据，之后 clientFor→DecryptSecret 会
// "message authentication failed"，发现/备份/恢复全部连带失效。
func (m *Manager) adoptMaster(newMaster []byte) error {
	var oldCred []byte
	if om, err := ReadMasterKey(m.env.DataDir); err == nil {
		oldCred, err = crypto.DeriveKey(om, credentialKeyInfo)
		if err != nil {
			return err
		}
	}
	newCred, err := crypto.DeriveKey(newMaster, credentialKeyInfo)
	if err != nil {
		return err
	}
	targets, err := model.ListBackupTargets()
	if err != nil {
		return err
	}
	for _, t := range targets {
		if t.SecretEncrypted == "" {
			continue
		}
		if oldCred == nil {
			return fmt.Errorf("目标 %d 有已存凭据但本机无旧主密钥，无法重包（请重填 WebDAV 密码）", t.ID)
		}
		plain, derr := crypto.DecryptRaw(t.SecretEncrypted, oldCred)
		if derr != nil {
			return fmt.Errorf("重包目标 %d 凭据失败（旧主密钥解不开，可能已换过钥）: %w", t.ID, derr)
		}
		enc, e := crypto.EncryptRaw(plain, newCred)
		if e != nil {
			return e
		}
		t.SecretEncrypted = enc
		if e := model.UpdateBackupTarget(t); e != nil {
			return fmt.Errorf("更新目标 %d 失败: %w", t.ID, e)
		}
	}
	return SetMasterKey(m.env.DataDir, newMaster)
}

// ImportKey 用导出的密钥文本覆盖当前主密钥/instance（同机重建或换盘后接管旧归档）。
// 换钥同时重包已存目标凭据，保证导入后仍能连远端发现/下载/恢复。返回导入后的 kid。
func (m *Manager) ImportKey(text string) (kid string, err error) {
	if !m.tryBegin() {
		return "", ErrAlreadyRunning
	}
	defer m.end()
	mk, inst, err := ParseExportBundle(text)
	if err != nil {
		return "", err
	}
	if err := m.adoptMaster(mk); err != nil {
		return "", err
	}
	if inst != "" {
		if err := SetInstanceID(m.env.DataDir, inst); err != nil {
			return "", err
		}
	}
	return MasterKeyKid(mk), nil
}

// RegenerateKey 生成全新随机主密钥并回写（会令既有归档不可解）。换钥时同样重包目标凭据，
// 保住已存目标可用。破坏性：仅在"明确要废弃历史归档"时使用。
func (m *Manager) RegenerateKey() (kid string, err error) {
	if !m.tryBegin() {
		return "", ErrAlreadyRunning
	}
	defer m.end()
	newKey, err := randomBytes(masterKeyLen)
	if err != nil {
		return "", err
	}
	if err := m.adoptMaster(newKey); err != nil {
		return "", err
	}
	return MasterKeyKid(newKey), nil
}
