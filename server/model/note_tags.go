package model

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// MaxTagNameLen 单个标签名称最大长度（按 rune 计）。
const MaxTagNameLen = 50

// ErrInvalidTag 标签名称非法哨兵错误。
var ErrInvalidTag = errors.New("invalid tag")

// ValidateTagName 校验并归一单个标签名（去除首尾空白、禁止空串与逗号、限制长度）。
func ValidateTagName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", fmt.Errorf("%w: 标签名称不能为空", ErrInvalidTag)
	}
	if strings.ContainsAny(name, ",，") {
		return "", fmt.Errorf("%w: 标签名称不能包含逗号", ErrInvalidTag)
	}
	if utf8.RuneCountInString(name) > MaxTagNameLen {
		return "", fmt.Errorf("%w: 标签名称不能超过 %d 个字", ErrInvalidTag, MaxTagNameLen)
	}
	return name, nil
}

// ReplaceTagInCSV 在逗号分隔的 tags 字符串中重命名或删除目标标签，并保持去重与原有顺序。
// newTag 为空串表示删除 oldTag；返回更新后的字符串及是否发生变化。
func ReplaceTagInCSV(csv, oldTag, newTag string) (string, bool) {
	if strings.TrimSpace(csv) == "" || strings.TrimSpace(oldTag) == "" {
		return csv, false
	}
	parts := splitTags(csv)
	out := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	changed := false
	for _, p := range parts {
		target := p
		if p == oldTag {
			changed = true
			if newTag == "" {
				continue
			}
			target = newTag
		}
		if _, dup := seen[target]; dup {
			if target == newTag {
				changed = true
			}
			continue
		}
		seen[target] = struct{}{}
		out = append(out, target)
	}
	if !changed {
		return csv, false
	}
	return strings.Join(out, ", "), true
}

type noteTagRow struct {
	id   int64
	tags string
}

// listVisibleNotesWithTagTx 在事务内查询当前会话可见（未删除且非锁定未解锁文件夹）且包含指定标签的笔记。
// 遵循连接池防死锁纪律：先完整读完并关闭 rows，再执行后续 UPDATE。
func listVisibleNotesWithTagTx(tx *sql.Tx, userID int64, tag string, grant map[int64]struct{}) ([]noteTagRow, error) {
	lockCond, lockArgs := FolderLockCondition("n.", userID, grant)
	likeArg := "%," + strings.ReplaceAll(tag, " ", "") + ",%"
	query := "SELECT n.id, n.tags FROM notes n WHERE n.user_id = ? AND n.deleted_at IS NULL" +
		lockCond +
		" AND (n.id IN (SELECT note_id FROM note_tags WHERE tag = ?) OR (',' || REPLACE(n.tags, ' ', '') || ',') LIKE ?)"
	args := make([]interface{}, 0, 3+len(lockArgs))
	args = append(args, userID)
	args = append(args, lockArgs...)
	args = append(args, tag, likeArg)

	rows, err := tx.Query(query, args...)
	if err != nil {
		return nil, err
	}
	var list []noteTagRow
	for rows.Next() {
		var r noteTagRow
		if err := rows.Scan(&r.id, &r.tags); err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

// RenameTagTx 事务内重命名当前会话可见笔记中的指定标签（若目标标签已存在于同篇笔记则自动去重合并）。
// 不修改 updated_at；返回实际发生变更的笔记 ID 列表。
func RenameTagTx(tx *sql.Tx, userID int64, oldTag, newTag string, granted ...map[int64]struct{}) ([]int64, error) {
	oldClean, err := ValidateTagName(oldTag)
	if err != nil {
		return nil, err
	}
	newClean, err := ValidateTagName(newTag)
	if err != nil {
		return nil, err
	}
	if oldClean == newClean {
		return nil, nil
	}
	grant := firstGranted(granted)
	list, err := listVisibleNotesWithTagTx(tx, userID, oldClean, grant)
	if err != nil {
		return nil, err
	}
	var affected []int64
	for _, row := range list {
		nextCSV, changed := ReplaceTagInCSV(row.tags, oldClean, newClean)
		if !changed {
			continue
		}
		if _, err := ensureNoteSyncIDTx(tx, row.id); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(
			"UPDATE notes SET tags = ? WHERE id = ? AND user_id = ? AND deleted_at IS NULL",
			nextCSV, row.id, userID,
		); err != nil {
			return nil, err
		}
		if err := syncNoteTagsTx(tx, row.id, nextCSV); err != nil {
			return nil, err
		}
		affected = append(affected, row.id)
	}
	if err := syncUserTagOnRenameTx(tx, userID, oldClean, newClean); err != nil {
		return nil, err
	}
	return affected, nil
}

// DeleteTagTx 事务内从当前会话可见笔记中移除指定标签（不删除笔记本身，不修改 updated_at）。
// 返回实际发生变更的笔记 ID 列表。
func DeleteTagTx(tx *sql.Tx, userID int64, tag string, granted ...map[int64]struct{}) ([]int64, error) {
	clean, err := ValidateTagName(tag)
	if err != nil {
		return nil, err
	}
	grant := firstGranted(granted)
	list, err := listVisibleNotesWithTagTx(tx, userID, clean, grant)
	if err != nil {
		return nil, err
	}
	var affected []int64
	for _, row := range list {
		nextCSV, changed := ReplaceTagInCSV(row.tags, clean, "")
		if !changed {
			continue
		}
		if _, err := ensureNoteSyncIDTx(tx, row.id); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(
			"UPDATE notes SET tags = ? WHERE id = ? AND user_id = ? AND deleted_at IS NULL",
			nextCSV, row.id, userID,
		); err != nil {
			return nil, err
		}
		if err := syncNoteTagsTx(tx, row.id, nextCSV); err != nil {
			return nil, err
		}
		affected = append(affected, row.id)
	}
	if err := syncUserTagOnDeleteTx(tx, userID, clean); err != nil {
		return nil, err
	}
	return affected, nil
}
