package sync

import (
	"encoding/json"

	"stickynote/changelog"
	"stickynote/model"
	"stickynote/syncspec"
)

// applyTagCatalogTx 处理客户端推送的 TAG_CATALOG 集合级 op（v2.7.3）：
// 同一事务内完成「校验载荷 → 应用 user_tags 目录与排序 → 产 ChangeLog 事件 → 幂等登记」。
func applyTagCatalogTx(uid int64, deviceID string, op PushOp, reqHash string) OpResult {
	res := OpResult{OpID: op.OpID}
	if op.Operation != syncspec.OperationUpdate {
		res.Code = CodeBatchProtocol
		res.Error = "TAG_CATALOG only supports UPDATE"
		return res
	}
	var payload syncspec.TagCatalogPayload
	if err := json.Unmarshal(op.Payload, &payload); err != nil {
		res.Code = CodeBatchProtocol
		res.Error = "invalid tag catalog payload"
		return res
	}

	tx, err := db().Begin()
	if err != nil {
		res.Code = "INTERNAL"
		res.Error = err.Error()
		return res
	}
	defer tx.Rollback()

	if err := model.ApplyTagCatalogTx(tx, uid, payload.Entries); err != nil {
		res.Code = "INTERNAL"
		res.Error = err.Error()
		return res
	}
	entries, err := model.ExportUserTagCatalogTx(tx, uid)
	if err != nil {
		res.Code = "INTERNAL"
		res.Error = err.Error()
		return res
	}
	seq, err := changelog.AppendTagCatalogChange(tx, uid, entries, deviceID)
	if err != nil {
		res.Code = "INTERNAL"
		res.Error = err.Error()
		return res
	}
	if err := saveOperation(tx, uid, op.OpID, reqHash, CodeAcked, 1, ""); err != nil {
		res.Code = "INTERNAL"
		res.Error = err.Error()
		return res
	}
	if err := tx.Commit(); err != nil {
		res.Code = "INTERNAL"
		res.Error = err.Error()
		return res
	}
	res.Code = CodeAcked
	res.ServerVersion = 0
	res.ChangeSeq = seq
	return res
}
