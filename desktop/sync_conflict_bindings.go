package main

// sync_conflict_bindings.go —— 桌面冲突中心与挂账队列数据面/处置面绑定（TD-008 拆分，零行为变化）。

import (
	"database/sql"
	"errors"
	"log"
	"stickynote-desktop/synclocal"
	"stickynote/database"
	"stickynote/model"
	"strings"
	"time"
)

// ---- 冲突中心数据面（批次8-Alt 刀1，§137~§139 可见/处置面）----
//
// 三个绑定：ConflictList / OutboxList（只读）+ ConflictResolve（处置）。语义矩阵与允许组合
// 的唯一事实源在 synclocal.allowedResolutions，前端只渲染 allowed_resolutions 里的按钮，
// 服务端仍独立校验（不信任 UI）。红线 1/6：覆盖本机内容的处置必须 confirmed=true。

// ConflictPage 冲突分页结果（Items 按 id 倒序 = 最新在前）。
type ConflictPage struct {
	Items []synclocal.Conflict `json:"items"`
	Total int                  `json:"total"`
}

// OutboxPage 挂账 op 分页结果（Items 按 seq 倒序）+ 按状态全量计数（不受 statuses 过滤影响）。
type OutboxPage struct {
	Items  []synclocal.OutboxOp `json:"items"`
	Counts map[string]int       `json:"counts"`
	Total  int                  `json:"total"`
}

// conflictWorker 冲突处置用的 worker：未登录（worker 未挂载）时也要能处置——便携导入的档案
// 可能带着冲突记录离线打开（批次6 账在物在），此时处置只写本地库、不碰网络。
func (l *LocalService) conflictWorker() *synclocal.Worker {
	if workerPtr() != nil {
		return workerPtr()
	}
	w := synclocal.NewWorker(database.DB, synclocal.NewClient("", "", ""))
	w.AttachDir = l.uploadDir
	return w
}

// ConflictList 读冲突列表；onlyOpen=false 时含已处置项（审计/回顾用）。
func (l *LocalService) ConflictList(onlyOpen bool, limit, offset int) (*ConflictPage, error) {
	return dbReadGuard(func() (*ConflictPage, error) {
		if err := synclocal.EnsureTables(database.DB); err != nil {
			return nil, err
		}
		items, total, err := synclocal.ListConflicts(database.DB, onlyOpen, limit, offset)
		if err != nil {
			return nil, err
		}
		return &ConflictPage{Items: items, Total: total}, nil
	})
}

// OutboxList 读本机挂账列表；statuses 为空串表示不过滤，逗号分隔可多选
// （PENDING,SENDING,FAILED,CONFLICT,ACKED）。
func (l *LocalService) OutboxList(statuses string, limit, offset int) (*OutboxPage, error) {
	return dbReadGuard(func() (*OutboxPage, error) {
		if err := synclocal.EnsureTables(database.DB); err != nil {
			return nil, err
		}
		var list []string
		for _, s := range strings.Split(statuses, ",") {
			if s = strings.TrimSpace(s); s != "" {
				list = append(list, s)
			}
		}
		items, counts, total, err := synclocal.ListOutbox(database.DB, list, limit, offset)
		if err != nil {
			return nil, err
		}
		return &OutboxPage{Items: items, Counts: counts, Total: total}, nil
	})
}

// ConflictResolve 处置一条冲突。resolution ∈ keep-local | keep-remote | drop-local | recreate；
// keep-remote 会覆盖本机未同步修改，必须 confirmed=true，否则拒（错误串可直接上屏）。
func (l *LocalService) ConflictResolve(conflictID int64, resolution string, confirmed bool) (*synclocal.ResolveResult, error) {
	if err := synclocal.EnsureTables(database.DB); err != nil {
		return nil, err
	}
	res, err := l.conflictWorker().ResolveConflict(conflictID, resolution, confirmed)
	if err != nil {
		return nil, err
	}
	// 1.0.218：处置可能产生新的待推 op（重投 / 重建）——顺手敲一轮调度，兑现
	// "处置后自动同步"，而不是让用户等下一个空闲周期或再点一次"立即同步"。
	// 调度器未启动/未登录时 wakeScheduler 静默无害。
	wakeScheduler()
	return res, nil
}

// ConflictCopyResult 另存副本回执（1.0.218）。Note=本机新笔记；
// FolderName=落点文件夹名（""=我的笔记）；FolderFallback=原文件夹已不在本机、回落「我的笔记」。
type ConflictCopyResult struct {
	Note           *model.Note `json:"note"`
	FolderName     string      `json:"folder_name"`
	FolderFallback bool        `json:"folder_fallback"`
}

// ConflictSaveCopy 另存副本（1.0.218，取代原"前端直连 CreateNote(folderID=null)"实现）：
//
//	读冲突行（fail-closed：不存在/已处置/非笔记一律拒）→ 解析本机载荷（synclocal.
//	PlanConflictCopy，加密件/非笔记件拒绝）→ 解析 folder_sync_id 落回**原文件夹**
//	（本地查不到时回落「我的笔记」并如实标记 FolderFallback，不静默）→
//	复用 l.CreateNote 核心：新 sync_id 新建 + 正常入 outbox（红线 27："副本必须换身份"不变）。
func (l *LocalService) ConflictSaveCopy(conflictID int64) (*ConflictCopyResult, error) {
	if err := synclocal.EnsureTables(database.DB); err != nil {
		return nil, err
	}
	var (
		entityType, kind, payload, status, syncID string
	)
	err := database.DB.QueryRow(`SELECT entity_type, kind, local_payload, status, entity_sync_id
		FROM sync_conflicts WHERE id = ?`, conflictID).
		Scan(&entityType, &kind, &payload, &status, &syncID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, synclocal.ErrConflictNotFound
	}
	if err != nil {
		return nil, err
	}
	if status != "open" {
		return nil, synclocal.ErrConflictAlreadyResolved
	}
	if entityType == "" {
		entityType = synclocal.InferEntityType(database.DB, syncID) // 旧库遗留行补型（同 ListConflicts 口径）
	}
	if entityType != "NOTE" {
		return nil, errors.New("仅笔记支持另存副本（文件夹/排序冲突不适用）")
	}
	plan := synclocal.PlanConflictCopy(payload)
	if !plan.OK {
		return nil, errors.New(plan.Reason)
	}
	var (
		folderID   *int64
		folderName string
		fallback   bool
	)
	if plan.FolderSyncID != "" {
		var fid int64
		var name string
		if qerr := database.DB.QueryRow(`SELECT id, name FROM note_folders WHERE sync_id = ? AND user_id = ?`,
			plan.FolderSyncID, l.userID).Scan(&fid, &name); qerr == nil {
			folderID, folderName = &fid, name
		} else {
			// 原文件夹已不在本机（离线期被删等）：fail-soft 落「我的笔记」并标记，不静默。
			fallback = true
		}
	}
	n, err := l.CreateNote(plan.Title, plan.Content, plan.Tags, folderID)
	if err != nil {
		return nil, err
	}
	return &ConflictCopyResult{Note: n, FolderName: folderName, FolderFallback: fallback}, nil
}

// GetVersion 返回桌面构建版本号（注入链：-ldflags "-X main.Version=..."）。
func (l *LocalService) GetVersion() string {
	return Version
}

// ReportJSError 前端全局错误上报通道（v21.194 白屏根治轮）：window.onerror/
// unhandledrejection 钩子经此把 JS 异常写入 Go 日志——白屏类缺陷（页面活着但
// Vue 未挂载、无 console 通道）的永久取证面。摘要由前端裁剪（≤500 字符），仅落日志。
func (l *LocalService) ReportJSError(summary string) {
	s := strings.TrimSpace(summary)
	if s == "" {
		return
	}
	if len(s) > 500 {
		s = s[:500]
	}
	log.Printf("[jserr] %s", s)
}

// maybeAutoBootstrap E4-5 统一触发入口（登录与会话恢复两条路径都挂）：
// 本地 folders 为空 且 本轮会话未自动快照过（sync_state 标记防重复）→ 快照全量同步。
// 背景：服务端旧实体的 CREATE 事件超出 changes 保留窗口后，增量 pull 永远拿不到，
// 必须走快照（新设备 folders 永不落地的根因）。BootstrapNow 内部自带换票与调度暂停。
func (l *LocalService) maybeAutoBootstrap() {
	// v21.152：无可用会话（离线单机 / 凭据已失效）时不尝试——否则每次启动都白跑一次
	// 快照请求并把 ErrNeedRelogin 打成"自动快照失败"日志，噪声掩盖真实状态。
	if !workerHasToken(workerPtr()) && !sessionRestorable() {
		return
	}
	var ff int
	_ = database.DB.QueryRow(`SELECT COUNT(*) FROM note_folders`).Scan(&ff)
	if ff > 0 {
		return
	}
	var marked string
	_ = database.DB.QueryRow(`SELECT value FROM sync_state WHERE key='auto_bootstrapped'`).Scan(&marked)
	if marked == "1" {
		return
	}
	log.Printf("[bootstrap] 本地无文件夹且本轮未自动快照过：执行一次快照全量同步（增量 pull 拉不到窗口外历史实体）")
	// v21.201 A1：登录路径同样受熔断器约束（登录 → 本地空 → 自动快照，
	// 与调度器 auto-bootstrap 是同一类重建风暴的两个入口）。
	if allow, tripped := autoBootstrapAllow(time.Now()); !allow {
		if tripped {
			log.Printf("[bootstrap] 自动重建已熔断（登录后自动快照跳过）：请用【账号与设备 → 强制全量同步】手动恢复")
		} else {
			log.Printf("[bootstrap] 自动快照退避/冷却中（距上次自动重建 %s 内），跳过", autoBootstrapCooldown)
		}
		return
	}
	if _, berr := func() (any, error) {
		withInternalBootstrap()
		defer clearInternalBootstrap()
		// v21.203：进程 ctx —— 关机时这次自动快照能被取消。
		return l.bootstrapNowCtx(appCtx())
	}(); berr != nil {
		// ⭐ v21.218：失败**不写长冷却**，改走短退避（30s~2min 后自动重试）。
		// 原实现走 autoBootstrapDone(now,false) 会写 autoBootLast ⇒ 命中 5 分钟冷却
		// ⇒ 一次网络失败即让自动快照停摆 5 分钟（212 实机「失败一次就一直空白」的机制）。
		autoBootstrapFailed()
		recordNetworkFailure(berr) // P0-3
		log.Printf("[bootstrap] 自动快照失败（将自动重试，也可在账号与设备手动强制全量同步）: %v", berr)
		return
	}
	// A2：换代后自检（不一致才算循环证据）。
	autoBootstrapDone(time.Now(), l.verifyAnchorsAfterTakeover())
	_, _ = database.DB.Exec(`INSERT INTO sync_state(key,value) VALUES('auto_bootstrapped','1')
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`)
}
