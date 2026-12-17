package model

import (
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"

	"stickynote/syncspec"
)

// 标签目录业务错误哨兵（handler/app 用 errors.Is 判定，不匹配文案）。
var (
	ErrTagExists   = errors.New("tag already exists")
	ErrTagNotFound = errors.New("tag not found")
)

type dbQuerier interface {
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

func userTagsTableExists(q dbQuerier) bool {
	var cnt int
	if err := q.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='user_tags'`).Scan(&cnt); err != nil {
		return false
	}
	return cnt > 0
}

// listVisibleNoteTagSet 查询当前会话可见活跃笔记中出现的所有标签集合（自动排除锁定未解锁文件夹）。
// 严格遵循连接池防死锁纪律：先完整读完并关闭 rows 再返回。
func listVisibleNoteTagSet(q dbQuerier, userID int64, grant map[int64]struct{}) (map[string]bool, error) {
	lockCond, lockArgs := FolderLockCondition("n.", userID, grant)
	rows, err := q.Query(
		"SELECT DISTINCT nt.tag FROM note_tags nt JOIN notes n ON n.id = nt.note_id WHERE n.user_id = ? AND n.deleted_at IS NULL"+lockCond+" ORDER BY nt.tag",
		append([]any{userID}, lockArgs...)...,
	)
	singleTagMode := err == nil
	if err != nil {
		lockCond, lockArgs = FolderLockCondition("", userID, grant)
		rows, err = q.Query(
			"SELECT DISTINCT tags FROM notes WHERE user_id = ? AND tags != '' AND deleted_at IS NULL"+lockCond,
			append([]any{userID}, lockArgs...)...,
		)
	}
	if err != nil {
		return nil, err
	}
	tagSet := make(map[string]bool)
	for rows.Next() {
		var val string
		if err := rows.Scan(&val); err != nil {
			rows.Close()
			return nil, err
		}
		if singleTagMode {
			val = strings.TrimSpace(val)
			if val != "" {
				tagSet[val] = true
			}
		} else {
			for _, tag := range splitTags(val) {
				if tag != "" {
					tagSet[tag] = true
				}
			}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return tagSet, nil
}

type userTagMeta struct {
	name       string
	sortOrder  int
	isExplicit bool
}

func listUserTagRows(q dbQuerier, userID int64) ([]userTagMeta, error) {
	if !userTagsTableExists(q) {
		return nil, nil
	}
	rows, err := q.Query(
		`SELECT name, sort_order, is_explicit FROM user_tags WHERE user_id = ? ORDER BY sort_order ASC, id ASC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	var out []userTagMeta
	for rows.Next() {
		var m userTagMeta
		var exp int
		if err := rows.Scan(&m.name, &m.sortOrder, &exp); err != nil {
			rows.Close()
			return nil, err
		}
		m.name = strings.TrimSpace(m.name)
		m.isExplicit = exp != 0
		if m.name != "" {
			out = append(out, m)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// getAllTagsQuery 统一实现「按 user_tags.sort_order 排序 + 显式空标签可见 + 锁夹隐式标签隔离」。
func getAllTagsQuery(q dbQuerier, userID int64, grant map[int64]struct{}) ([]string, error) {
	visibleSet, err := listVisibleNoteTagSet(q, userID, grant)
	if err != nil {
		return nil, err
	}
	catalog, err := listUserTagRows(q, userID)
	if err != nil {
		return nil, err
	}

	var result []string
	added := make(map[string]bool, len(visibleSet)+len(catalog))
	for _, m := range catalog {
		if visibleSet[m.name] || m.isExplicit {
			if !added[m.name] {
				result = append(result, m.name)
				added[m.name] = true
			}
		}
	}
	var extras []string
	for tag := range visibleSet {
		if !added[tag] {
			extras = append(extras, tag)
		}
	}
	sort.Strings(extras)
	result = append(result, extras...)
	return result, nil
}

// EnsureUserTagsForNoteTx 在笔记创建/更新事务内为涉及的标签补齐 user_tags 目录行（is_explicit=0）。
func EnsureUserTagsForNoteTx(tx *sql.Tx, userID int64, tagsCSV string) error {
	if !userTagsTableExists(tx) {
		return nil
	}
	parts := splitTags(tagsCSV)
	if len(parts) == 0 {
		return nil
	}
	var maxOrder int
	if err := tx.QueryRow(`SELECT COALESCE(MAX(sort_order), -1) FROM user_tags WHERE user_id = ?`, userID).Scan(&maxOrder); err != nil {
		return err
	}
	seen := make(map[string]bool, len(parts))
	for _, t := range parts {
		if seen[t] {
			continue
		}
		seen[t] = true
		var exists int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM user_tags WHERE user_id = ? AND name = ?`, userID, t).Scan(&exists); err != nil {
			return err
		}
		if exists > 0 {
			continue
		}
		maxOrder++
		if _, err := tx.Exec(
			`INSERT OR IGNORE INTO user_tags (user_id, name, sort_order, is_explicit) VALUES (?, ?, ?, 0)`,
			userID, t, maxOrder,
		); err != nil {
			return err
		}
	}
	return nil
}

// CreateTagTx 事务内新建独立标签（is_explicit=1，追加到目录末尾）。
// 若同名标签已在当前会话可见（活跃可见笔记或显式目录中），返回 ErrTagExists。
func CreateTagTx(tx *sql.Tx, userID int64, rawName string, granted ...map[int64]struct{}) (string, error) {
	name, err := ValidateTagName(rawName)
	if err != nil {
		return "", err
	}
	if !userTagsTableExists(tx) {
		return "", fmt.Errorf("user_tags table not ready")
	}
	grant := firstGranted(granted)
	visibleSet, err := listVisibleNoteTagSet(tx, userID, grant)
	if err != nil {
		return "", err
	}
	if visibleSet[name] {
		return "", ErrTagExists
	}
	var existExplicit int
	rowErr := tx.QueryRow(`SELECT is_explicit FROM user_tags WHERE user_id = ? AND name = ?`, userID, name).Scan(&existExplicit)
	if rowErr == nil && existExplicit != 0 {
		return "", ErrTagExists
	}
	if rowErr != nil && !errors.Is(rowErr, sql.ErrNoRows) {
		return "", rowErr
	}
	var maxOrder int
	if err := tx.QueryRow(`SELECT COALESCE(MAX(sort_order), -1) FROM user_tags WHERE user_id = ?`, userID).Scan(&maxOrder); err != nil {
		return "", err
	}
	nextOrder := maxOrder + 1
	if rowErr == nil {
		if _, err := tx.Exec(
			`UPDATE user_tags SET is_explicit = 1, sort_order = ? WHERE user_id = ? AND name = ?`,
			nextOrder, userID, name,
		); err != nil {
			return "", err
		}
		return name, nil
	}
	if _, err := tx.Exec(
		`INSERT INTO user_tags (user_id, name, sort_order, is_explicit) VALUES (?, ?, ?, 1)`,
		userID, name, nextOrder,
	); err != nil {
		return "", err
	}
	return name, nil
}

// MoveTagTx 事务内调整标签排序位置（up / down / top / bottom），返回调整后的可见标签顺序。
func MoveTagTx(tx *sql.Tx, userID int64, rawTag, position string, granted ...map[int64]struct{}) ([]string, error) {
	clean, err := ValidateTagName(rawTag)
	if err != nil {
		return nil, err
	}
	switch position {
	case "up", "down", "top", "bottom":
	default:
		return nil, fmt.Errorf("%w: 不支持的排序位置", ErrInvalidTag)
	}
	if !userTagsTableExists(tx) {
		return nil, fmt.Errorf("user_tags table not ready")
	}
	grant := firstGranted(granted)
	visible, err := getAllTagsQuery(tx, userID, grant)
	if err != nil {
		return nil, err
	}
	idx := -1
	for i, t := range visible {
		if t == clean {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, ErrTagNotFound
	}
	target := idx
	switch position {
	case "up":
		if idx > 0 {
			target = idx - 1
		}
	case "down":
		if idx < len(visible)-1 {
			target = idx + 1
		}
	case "top":
		target = 0
	case "bottom":
		target = len(visible) - 1
	}
	if target != idx {
		item := visible[idx]
		reordered := make([]string, 0, len(visible))
		for i, t := range visible {
			if i != idx {
				reordered = append(reordered, t)
			}
		}
		out := make([]string, 0, len(visible))
		out = append(out, reordered[:target]...)
		out = append(out, item)
		out = append(out, reordered[target:]...)
		visible = out
	}

	// 读取现有全部目录行（含不可见的锁夹隐式标签），把它们排在可见标签之后，保持完整连续 sort_order。
	catalog, err := listUserTagRows(tx, userID)
	if err != nil {
		return nil, err
	}
	visibleMap := make(map[string]bool, len(visible))
	for i, name := range visible {
		visibleMap[name] = true
		if _, err := tx.Exec(`INSERT INTO user_tags (user_id, name, sort_order, is_explicit)
			VALUES (?, ?, ?, 0)
			ON CONFLICT(user_id, name) DO UPDATE SET sort_order = excluded.sort_order`,
			userID, name, i,
		); err != nil {
			return nil, err
		}
	}
	nextOrd := len(visible)
	for _, m := range catalog {
		if visibleMap[m.name] {
			continue
		}
		if _, err := tx.Exec(`UPDATE user_tags SET sort_order = ? WHERE user_id = ? AND name = ?`, nextOrd, userID, m.name); err != nil {
			return nil, err
		}
		nextOrd++
	}
	return visible, nil
}

// countActiveNotesWithTagTx 统计用户所有活跃笔记（含锁夹）中仍引用指定标签的篇数。
func countActiveNotesWithTagTx(tx *sql.Tx, userID int64, tag string) (int, error) {
	var cnt int
	err := tx.QueryRow(
		`SELECT COUNT(*) FROM note_tags nt JOIN notes n ON n.id = nt.note_id WHERE n.user_id = ? AND n.deleted_at IS NULL AND nt.tag = ?`,
		userID, tag,
	).Scan(&cnt)
	return cnt, err
}

// syncUserTagOnRenameTx 在 RenameTagTx 内同步维护 user_tags（含空显式标签重命名与锁夹隔离）。
func syncUserTagOnRenameTx(tx *sql.Tx, userID int64, oldClean, newClean string) error {
	if !userTagsTableExists(tx) {
		return nil
	}
	var oldOrd, oldExp int
	oldErr := tx.QueryRow(`SELECT sort_order, is_explicit FROM user_tags WHERE user_id = ? AND name = ?`, userID, oldClean).Scan(&oldOrd, &oldExp)
	hasOld := oldErr == nil
	if oldErr != nil && !errors.Is(oldErr, sql.ErrNoRows) {
		return oldErr
	}
	var newOrd, newExp int
	newErr := tx.QueryRow(`SELECT sort_order, is_explicit FROM user_tags WHERE user_id = ? AND name = ?`, userID, newClean).Scan(&newOrd, &newExp)
	hasNew := newErr == nil
	if newErr != nil && !errors.Is(newErr, sql.ErrNoRows) {
		return newErr
	}
	remOld, err := countActiveNotesWithTagTx(tx, userID, oldClean)
	if err != nil {
		return err
	}

	if hasOld && hasNew {
		mergedExp := newExp
		if oldExp != 0 {
			mergedExp = 1
		}
		if _, err := tx.Exec(`UPDATE user_tags SET is_explicit = ? WHERE user_id = ? AND name = ?`, mergedExp, userID, newClean); err != nil {
			return err
		}
		if remOld == 0 {
			if _, err := tx.Exec(`DELETE FROM user_tags WHERE user_id = ? AND name = ?`, userID, oldClean); err != nil {
				return err
			}
		} else {
			if _, err := tx.Exec(`UPDATE user_tags SET is_explicit = 0 WHERE user_id = ? AND name = ?`, userID, oldClean); err != nil {
				return err
			}
		}
		return nil
	}
	if hasOld && !hasNew {
		if remOld == 0 {
			if _, err := tx.Exec(`UPDATE user_tags SET name = ? WHERE user_id = ? AND name = ?`, newClean, userID, oldClean); err != nil {
				return err
			}
			return nil
		}
		if _, err := tx.Exec(`UPDATE user_tags SET is_explicit = 0 WHERE user_id = ? AND name = ?`, userID, oldClean); err != nil {
			return err
		}
		if _, err := tx.Exec(
			`INSERT OR IGNORE INTO user_tags (user_id, name, sort_order, is_explicit) VALUES (?, ?, ?, ?)`,
			userID, newClean, oldOrd, oldExp,
		); err != nil {
			return err
		}
		return nil
	}
	if !hasOld && !hasNew {
		// 老库或仅笔记上存在但尚未进入目录的标签
		return EnsureUserTagsForNoteTx(tx, userID, newClean)
	}
	return nil
}

// syncUserTagOnDeleteTx 在 DeleteTagTx 内同步维护 user_tags（含空显式标签删除与锁夹隔离）。
func syncUserTagOnDeleteTx(tx *sql.Tx, userID int64, clean string) error {
	if !userTagsTableExists(tx) {
		return nil
	}
	rem, err := countActiveNotesWithTagTx(tx, userID, clean)
	if err != nil {
		return err
	}
	if rem == 0 {
		_, err = tx.Exec(`DELETE FROM user_tags WHERE user_id = ? AND name = ?`, userID, clean)
		return err
	}
	_, err = tx.Exec(`UPDATE user_tags SET is_explicit = 0 WHERE user_id = ? AND name = ?`, userID, clean)
	return err
}

// ExportUserTagCatalogTx 导出用户完整标签目录与排序，用于 TAG_CATALOG 同步事件。
func ExportUserTagCatalogTx(tx *sql.Tx, userID int64) ([]syncspec.TagCatalogEntry, error) {
	rows, err := listUserTagRows(tx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]syncspec.TagCatalogEntry, 0, len(rows))
	for i, m := range rows {
		out = append(out, syncspec.TagCatalogEntry{
			Name:       m.name,
			SortOrder:  i,
			IsExplicit: m.isExplicit,
		})
	}
	return out, nil
}

// ApplyTagCatalogTx 在同步接收端（服务端 push 或桌面 pull）应用完整标签目录与排序。
func ApplyTagCatalogTx(tx *sql.Tx, userID int64, entries []syncspec.TagCatalogEntry) error {
	if !userTagsTableExists(tx) {
		return nil
	}
	if _, err := tx.Exec(`DELETE FROM user_tags WHERE user_id = ?`, userID); err != nil {
		return err
	}
	seen := make(map[string]bool, len(entries))
	ord := 0
	for _, e := range entries {
		name, err := ValidateTagName(e.Name)
		if err != nil || seen[name] {
			continue
		}
		seen[name] = true
		exp := 0
		if e.IsExplicit {
			exp = 1
		}
		if _, err := tx.Exec(
			`INSERT INTO user_tags (user_id, name, sort_order, is_explicit) VALUES (?, ?, ?, ?)`,
			userID, name, ord, exp,
		); err != nil {
			return err
		}
		ord++
	}
	return nil
}
