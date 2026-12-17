package main

// sync_ops_bindings.go —— 桌面手动同步、强制全量同步、诊断与 Bootstrap 换代编排绑定（TD-008 拆分，零行为变化）。

import (
	"context"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"stickynote-desktop/bootstrap"
	"stickynote-desktop/localauth"
	"stickynote-desktop/localstore"
	"stickynote-desktop/synclocal"
	"stickynote/database"
	"time"
)

// SyncNow 手动"立即同步"（§36：唤醒同一 Worker 语义）。刀 3：离线恢复后首触此处换票挂工；
// 服务端吊销（401）→ 登出级降级并原样返回错误（Outbox 不丢，红线 1/6）。
func (l *LocalService) SyncNow() (map[string]any, error) {
	if !workerHasToken(workerPtr()) {
		if _, err := ensureAccess(l.uploadDir); err != nil {
			if errors.Is(err, synclocal.ErrAuthRevoked) {
				l.demoteToRelogin("syncnow-refresh-401")
			}
			// v21.152：凭据失效（NO_REFRESH）与吊销同列——UI 据此把"重登"入口亮出来。
			return map[string]any{"error": err.Error(),
				"relogin_required": errors.Is(err, synclocal.ErrAuthRevoked) || errors.Is(err, ErrNeedRelogin)}, err
		}
	}
	if !workerHasToken(workerPtr()) {
		return nil, errors.New("NOT_LOGGED_IN")
	}
	sum, err := workerPtr().RunOnce(context.Background())
	if err != nil {
		if errors.Is(err, synclocal.ErrAuthRevoked) {
			l.demoteToRelogin("runonce-401")
			return map[string]any{"error": err.Error(), "relogin_required": true}, err
		}
		if errors.Is(err, synclocal.ErrEpochChanged) || errors.Is(err, synclocal.ErrResyncNeeded) {
			// P5 §89：不自动换代（用户显式动作才 Bootstrap），但语义位透出给 UI 引导。
			return map[string]any{"error": err.Error(), "resync_required": true}, err
		}
		return map[string]any{"error": err.Error()}, err
	}
	// 手工同步成功 = 链路确认可用：敲一次调度器把退避/离线/停手三态归零（不叠加轮次）。
	wakeScheduler()
	return map[string]any{
		"applied": sum.Applied, "conflicts": sum.Conflicts,
		"pushed": sum.Pushed, "acked": sum.Acked,
	}, nil
}

// ForceFullResync 强制全量重拉：将 cursor 重置为 0，下次调度轮会从服务端 change_log 头部
// 重新拉取所有变更。适用于"cursor 与服务端实际数据不匹配"（服务端重建/换代/数据修复后）。
// **不会**丢弃 outbox（本机未推送的改动仍在，会在下一轮推送）。
func (l *LocalService) ForceFullResync() (map[string]any, error) {
	if workerPtr() == nil {
		// v21.152：吊销/登出后 worker 可能未挂——先尝试换票挂工；失败时明确引导重登
		//（旧行为抛裸「同步引擎未挂载」，用户无从得知要重新登录）。
		if ok, err := ensureAccess(l.uploadDir); err != nil || !ok {
			msg := "同步引擎未挂载"
			if err != nil {
				msg = err.Error()
			}
			return map[string]any{"error": msg,
				"relogin_required": errors.Is(err, ErrNeedRelogin) || errors.Is(err, synclocal.ErrAuthRevoked)}, errors.New(msg)
		}
	}
	// v21.147：先跑一轮把 outbox 里的本地改动推上服务端，再重置 cursor
	// 否则重置后 pull 覆盖本地，outbox 引用的实体可能已被覆盖 → push 时丢失
	if workerPtr().HasToken() {
		ctx := context.Background()
		if _, perr := workerPtr().RunOnce(ctx); perr != nil {
			log.Printf("[resync] pre-push round failed (non-fatal): %v", perr)
		}
	}
	// 重置 cursor → 下轮RunOnce 从头拉
	if _, err := database.DB.Exec(
		`UPDATE sync_state SET value = '0' WHERE key = 'cursor'`); err != nil {
		return nil, fmt.Errorf("重置 cursor 失败: %w", err)
	}
	// ⭐ v21.213（211b 实机铁证·「自动同步已暂停」的直接成因）：**不再删epoch/instance**。
	//
	// 211b 实机坐实：用户点【强制全量同步】后 `sync_state` 变成
	// `cursor=0` 且 **server_epoch / server_instance_id 双双消失**（本函数第 736 行删的）。
	// 而 g-000002 是刚由快照换代出来的，锚点自检明明是 `epoch=2 cursor=258 instance=215a85a6`。
	// 删锚点后的连锁反应：
	//   ① RunOnce 首跑 `saved==""` → **跳过 §74/§92 代际锚校验**（本该拦住的越界没了）；
	//   ② `cursor(0) < MinAvailableChangeSeq` 极易成立 → `ErrResyncNeeded`；
	//   ③ 但 `auto_bootstrapped=1` 已置位 ⇒ `maybeAutoBootstrap` 直接 return；
	//   ④ ⇒ 调度轮**永久停手**，UI 显示「自动同步已暂停，需要你处理」
	//      +「本机凭据已失效」—— 与211b 实机截图逐字吻合。
	//
	// 正确口径：重置 cursor 的语义是「**增量重新拉一遍**」，而 epoch/instance 恰恰是
	// 「本机数据与服务端是否同代」的**权威锚点**，删它等于把安全网一起拆了。
	// 保留锚点后：cursor=0 会触发一次完整 pull（正是"强制全量"的本意），
	// 而 epoch 校验继续生效—— 若服务端真的换代了，走 `ErrEpochChanged` 的正规路径
	// （auto-bootstrap）重建，而不是撞在「锚点缺失 + 已标记不重建」的夹缝里。
	//
	// v21.201 A1：手动强制同步是用户显式处置 ⇒ 清熔断状态 + 清冷却计时，
	// 否则用户刚点完「强制全量同步」，冷却期内的自动重建仍被挡住。
	resetAutoBootstrap()
	wakeScheduler()
	return map[string]any{"ok": true, "message": "已重置同步游标，后台将重新拉取全部数据"}, nil
}

// SyncDiag 诊断：返回同步全貌，供 UI 展示或远程排查。
func (l *LocalService) SyncDiag() (map[string]any, error) {
	out := map[string]any{}
	if workerPtr() == nil {
		out["worker"] = "nil"
		return out, nil
	}
	st, err := workerPtr().State()
	if err != nil {
		out["state_err"] = err.Error()
		return out, err
	}
	out["server_epoch"] = st.ServerEpoch
	out["server_instance_id"] = st.ServerInstanceID
	out["server_current_change_seq"] = st.CurrentChangeSeq
	out["server_min_available_change_seq"] = st.MinAvailableChangeSeq
	out["worker_has_token"] = workerPtr().HasToken()
	if syncScheduler != nil {
		ss := syncScheduler.State()
		out["sched_rounds"] = ss.Rounds
		out["sched_running"] = ss.Running
		out["sched_need_attention"] = ss.NeedAttention
		out["sched_last_error"] = ss.LastError
		out["sched_last_ok_at"] = ss.LastOKAt.UTC().Format(time.RFC3339)
	}
	// DB 侧
	for _, k := range []string{"cursor", "server_epoch", "server_instance_id", "last_sync_at"} {
		var v string
		database.DB.QueryRow(`SELECT value FROM sync_state WHERE key = ?`, k).Scan(&v)
		out["db_"+k] = v
	}
	var outboxN int
	database.DB.QueryRow(`SELECT COUNT(*) FROM sync_outbox`).Scan(&outboxN)
	out["outbox_count"] = outboxN
	var notesN, notesAlive int
	database.DB.QueryRow(`SELECT COUNT(*) FROM notes`).Scan(&notesN)
	database.DB.QueryRow(`SELECT COUNT(*) FROM notes WHERE deleted_at IS NULL`).Scan(&notesAlive)
	out["notes_total"] = notesN
	out["notes_alive"] = notesAlive
	return out, nil
}

// BootstrapNow P5 显式重建（§89 SERVER_EPOCH_CHANGED / §140 cursor 落后 / 首次装机）：
// 快照下载→双代激活→cursor=watermark→RESYNC Outbox 搬运。失败零破坏（红线 1/6/9/17）。
// 前置：有效 access（登录态或换票成功），否则明确拒绝。
func (l *LocalService) BootstrapNow() (map[string]any, error) {
	return l.bootstrapNowCtx(nil)
}

// bootstrapNowCtx 带取消的换代实现（v21.203 批次 3）。
// ctx 非 nil 时可被取消（关机钩子传 shutdownCtx）；nil = 不可取消（旧语义）。
func (l *LocalService) bootstrapNowCtx(ctx context.Context) (map[string]any, error) {
	if !bootstrapMu.TryLock() {
		return map[string]any{"error": "重建同步已在进行中，请稍候", "bootstrap_busy": true},
			errors.New("重建同步已在进行中，请稍候")
	}
	defer bootstrapMu.Unlock()
	if !workerHasToken(workerPtr()) {
		if ok, err := ensureAccess(l.uploadDir); err != nil || !ok {
			if err != nil {
				return map[string]any{"error": err.Error(),
					"relogin_required": errors.Is(err, ErrNeedRelogin) || errors.Is(err, synclocal.ErrAuthRevoked)}, err
			}
			return map[string]any{"error": "NOT_LOGGED_IN", "relogin_required": true}, errors.New("NOT_LOGGED_IN")
		}
	}
	sess, _, err := localauth.OpenSession(database.DB)
	if err != nil {
		return map[string]any{"error": err.Error()}, err
	}
	sess.AccessToken = workerPtr().AccessToken() // ensureAccess 成功路径必持票；nil 防御性兜底
	if sess.AccessToken == "" {
		return map[string]any{"error": "NO_ACCESS"}, errors.New("NO_ACCESS")
	}
	pauseScheduler() // Run 内含双代激活：调度轮不得插进换库窗口（ADR-005 接线纪律）
	defer resumeScheduler()
	// ⭐ v21.211（210 实机铁证·登录成功但笔记空白·三症状之一）：
	//
	// 定罪（用户实例日志 app-2026-10-13.log 11:04:23→11:04:31）：
	//
	//	[bootstrap] 本地无文件夹且本轮未自动快照过：执行一次快照全量同步
	//	[bootstrap] 在途同步轮未在8s 内收尾，本次换代中止（不强关旧库，避免 database is closed）
	//	[bootstrap] 自动快照失败（可在账号与设备手动强制全量同步重试）
	//
	// 读用户实例 g-000001/notes.db 坐实：notes 0 行、note_folders 0 行、sync_outbox 空，
	// 而 client_profile 有 1 行（refresh_sealed 515 字节在位）⇒「登录态在、数据一条没有」。
	//
	// 机制：登录成功 → mountWorker 唤醒后台轮 → `go maybeAutoBootstrap()` 也发起换代。
	// 两条路径并发。bootstrapNowCtx 先 pauseScheduler（只拦**新**轮），再等
	// **在途**轮；而在途轮 `RunOnce` 要换票 + 拉全量 changes，弱网下收不了。
	//
	// ⚠ v21.212 **修正 211 的错误修法**（211 实机日志 `摘指针后在途轮仍未在 1m0s
	// 内收尾` 已证伪）：211 假设"摘 worker 指针 ⇒ 在途轮读到 nil 即早退"。
	// 实测**无效** —— `scheduledRound` 开头 `w := workerPtr()` 早已把 worker
	// 取进**局部变量**，之后一路 `w.RunOnce(ctx)` 跑完整轮，摘全局指针对它无效。
	// 于是 WaitIdle 实打实等满 60s，而这段等待又因登录同步等待被整段搬到
	// 登录按钮上 ⇒ 用户实机看到「转圈 60+ 秒才进主页面」。
	//
	// ⭐⭐ v21.214（211c 实机铁证·用户选定方案 C）：**换代窗口前先持有换票锁**。
	//
	// 211c 实机：`13:01:06 [sched] 调度器未在预期时限内退出` 与 `13:01:06 新进程启动`
	// **同秒**，紧接着 `13:01:09 凭据被服务端拒绝（AUTH_REVOKED）`。
	// 机制：v21.213 给换票加了 `WithoutCancel`（换票不可被取消）——这对慢网是对的，
	// 但在换代窗口里制造了新的竞态：
	//   ·换代侧：让路 → 摘指针 → `WaitIdle(3s)` 超时但**继续换代**（v21.213 定的"不放弃"）；
	//   · 在途轮侧：它可能**正在 `ensureAccess` 里换票**，而 `WithoutCancel` 使换票
	//     **不会被让路信号打断**（让路只在 `RunOnce` 的分页循环边界检查，换票段无检查点）；
	//   ⇒ 换代切走 `database.DB` 并 `oldDB.Close()`；在途轮换票随后完成，
	//     `SaveRefreshCAS(database.DB, ...)` 写向**已关闭的旧句柄** ⇒ **新票丢失**；
	//     而服务端已轮转作废旧票 ⇒ 下次启动**必然 401**。
	//
	// 为什么 C 能从根上消除：换票全程持 `exchangeMu`。换代侧在进入窗口前
	// **先拿这把锁**，就保证「此刻没有换票在进行」——要么它已结束（票已落盘），
	// 要么它还没开始（换代后才会发起，届时写的是**新代**句柄）。
	// 于是不再依赖「等多久」这种外部时长做同步屏障，这是可设计的。
	//
	// 为什么不靠「超时也不放弃」：那种兜底是在赌在途轮不会碰旧库，而换票段
	// 恰恰会写旧库（SaveRefreshCAS）——赌输了就是必然掉登录。持锁是消除而非兜底。
	if !lockExchange(ctx) {
		// ctx 已取消（关机中）：不换代。这是正确取舍——
		// 换代是可选动作，丢票是不可恢复的，两者不可比。
		log.Printf("[bootstrap] 关机/取消中，跳过本次换代（避免在途换票跨越换代导致丢票）")
		return map[string]any{"error": "正在退出，请稍后重试"}, errors.New("bootstrap skipped: shutting down")
	}
	defer unlockExchange()
	// ⚠ 持锁期间**不得**再调ensureAccess（它自己也要取这把锁 → 死锁）。
	// 此时 worker 已带票（函数开头已校验），换票需求已由调度轮/登录路径满足。

	takeoverDone := false
	if syncScheduler != nil {
		waitCtx := ctx
		if waitCtx == nil {
			waitCtx = l.ctx
		}
		if waitCtx == nil {
			waitCtx = context.Background()
		}
		// ① 先广播让路（在途轮最迟在下一个分页边界返回）
		syncScheduler.YieldInFlight()
		// ② 再摘指针（挡住新轮）。
		// **摘之前先把票取出来** —— 推迟换代要按原票重挂 worker，
		// 否则会退化成空票挂载，把「已在线」误降级为「需惰性换票」，
		// 让用户多等一轮甚至看到「未登录」（access token 只在内存，取完即丢）。
		rebindAccess := ""
		if w := workerPtr(); w != nil {
			rebindAccess = w.AccessToken()
		}
		detached := detachWorkerForSwap()
		// Wave 3 (W3-D1)：引入 takeoverDone 守卫，无论后续 rn.RunCtx / OpenGenDB 等任一步骤失败提前返回，
		// 均自动按原 sess/rebindAccess 重挂已摘除的 worker，彻底杜绝后台同步永久停摆。
		defer func() {
			if !takeoverDone && detached {
				mountWorker(sess, rebindAccess, l.uploadDir)
			}
		}()
		// ③ 最后等它真正退出
		//
		// ⭐ v21.218（212 实机深度核查·**恢复 fail-safe，但保留首登豁免**）：
		//
		// v21.213/214 改成「超时但继续换代」（fail-open）。**该回退已定罪为错误**。
		// 持 exchangeMu 只保证「此刻没有换票在进行」，它**不**保证「在途轮不再触碰旧库」：
		// 在途轮拿的是 `scheduledRound` 开头 `w := workerPtr()` 取进**局部变量**的 worker，
		// 那一路 `w.RunOnce(ctx)` 直读旧代 DB（锚校验 / outbox / 落盘）。
		// 让路信号只在**分页循环边界**检查，轮首锚校验与轮尾落盘都无检查点
		// ⇒ 超时未收尾仍继续换代 ⇒ 换代侧 Close 旧库 ⇒ 在途轮触碰即
		// **`sql: database is closed`**（v21.169 已为此付出实机代价）。
		// 更糟：该错误写进**即将被关闭的日志** ⇒ 故障证据随日志一起丢失。
		//
		// 代价对比（有界 vs 不可恢复）：
		//   超时中止 = 本次换代推迟到下一轮，用户侧见「同步稍后自动重试」，**下一轮会自动重试**；
		//   超时继续 = 可能必现 database is closed + 证据丢失，并持续污染后续轮次。
		//   前者严格更优 —— 因为 `maybeAutoBootstrap` 的触发条件是「folders 为空 且 本轮未快照过」，
		//   推迟后下一轮条件依然成立 ⇒ **会自动重试，不是一次性放弃**。
		//
		// ⚠ 例外（不可省）：**首登待补数据态豁免**。此时 notes/folders 皆空，
		// 数据只能靠换代快照落地；若同样中止，用户会永远停在空白（这正是 210 实机
		// 「反复登录仍空白」的机制）。firstLoginPending 为真时维持 v21.214 的继续换代。
		if syncScheduler.WaitIdle(waitCtx, swapWaitBudget) {
			log.Printf("[bootstrap] 在途轮已让路收尾（worker 摘除=%v），安全进入换代窗口", detached)
		} else if l.firstLoginPending() {
			// 首登态：换代是**必需**动作（数据只能靠它落地），不放弃。
			// 此时已持 exchangeMu（换票不跨越换代），且在途轮已收到让路信号。
			log.Printf("[bootstrap] 首登待补数据且在途轮未在 %s 内收尾：已让路且换票锁在握，继续换代",
				swapWaitBudget)
		} else {
			// fail-safe：超时即中止本次换代。**不强关旧库**（那正是 database is closed 的成因）。
			// 下一轮 maybeAutoBootstrap 条件仍成立 ⇒ 会自动重试，不是永久放弃。
			log.Printf("[bootstrap] 在途同步轮未在 %s 内收尾，本次换代中止（不强关旧库，避免 database is closed；下一轮自动重试）",
				swapWaitBudget)
			return map[string]any{"error": "同步轮尚未结束，全量同步已推迟到下一轮，请稍后重试",
				"bootstrap_deferred": true}, errors.New("bootstrap deferred: scheduler round still in flight")
		}
	}
	// v21.165 修复（桌面首装同步显示缺陷，204 轮走查定罪·真机铁证）：
	//
	// 定罪：此前直接 `oldGen := database.GetDB()` 把**全局句柄**当搬运源传给
	// `bootstrap.Run`。而该句柄的连接池被刻意压到 `MaxOpenConns(2)`（§93 纪律），
	// 且**全进程 61 处生产代码共用它**——UI 每次 `ListNotes`、同步轮、账号卡片都在抢。
	// 登录瞬间的时序是：UI 渲染主视图发起列表查询（占 1 条连接）+ carry 发起
	// `oldDB.Query`（要第 2 条）⇒ 池瞬时耗尽 ⇒ carry 无限等待拿不到连接。
	// `busy_timeout(5000)` 只管 SQLite 文件锁，**管不到 database/sql 的连接池等待** ⇒
	// goroutine 静默卡死（真机日志止于 `step9.1 carryOverOutbox begin`，无 done 无失败），
	// 于是 Run 永不返回 → `database.SetDB(newDB)` 永不执行 → 前端继续读旧代句柄 →
	// 「库里明明有服务端同步来的笔记，UI 却恒显共 0 条笔记」。
	//
	// 修法：搬运源改为**独立打开的专用句柄**（自带独立连接池），与全局池彻底解耦，
	// 不再与 UI/同步轮抢连接。路径经 `localstore.Layout` 从 profile 直接推算
	// （**不依赖 database.DBFilePath()**——桌面换代链走 OpenGenDB 而非 database.Init，
	// 该路径在本进程内从未被设置，用它会静默回落、修复形同虚设）。
	profileDir := filepath.Dir(l.uploadDir)
	lay := localstore.Layout{ProfileDir: profileDir}
	carrySrc := database.GetDB() //nolint:staticcheck // 兜底：推不出路径时沿用全局句柄（旧行为）
	if cur, aerr := lay.Active(); aerr == nil && cur != "" {
		if own, oerr := localstore.OpenGenDB(lay.GenDB(cur)); oerr == nil {
			defer own.Close()
			carrySrc = own
		} else {
			log.Printf("[bootstrap] carry source reopen failed (%v), fallback to global handle", oerr)
		}
	}
	rn := &bootstrap.Runner{ProfileDir: profileDir, AttachDir: l.uploadDir}
	res, err := rn.RunCtx(ctx, sess, carrySrc)
	if err != nil {
		return map[string]any{"error": err.Error()}, err
	}
	// v21.201 A1：BootstrapNow 同时是【强制全量同步】的实现体 ⇒ **仅当由用户
	// 显式触发时**清掉熔断与冷却计数。自动重建路径（scheduledRound /
	// maybeAutoBootstrap）走的是 bootstrapNowInternal，不能在此清零——
	// 否则熔断器会被自己解除，等于没装（无限重建照旧）。
	if !autoBootstrapInternal.Load() {
		resetAutoBootstrap() // 用户显式处置：清熔断 + 清冷却
	}
	// 新代接管全局 + 重挂 worker（token 随迁，锚已由 bootstrap 写入新代）。
	newDB, oerr := localstore.OpenGenDB(filepath.Join(filepath.Dir(l.uploadDir),
		"generations", res.Generation, "notes.db"))
	if oerr != nil {
		return map[string]any{"error": oerr.Error(), "generation": res.Generation}, oerr
	}
	// v21.169（用户实机缺陷·首登「加载文件失败」弹窗）：原顺序是
	//「SetDB → old.Close() → setWorker(新)」，而 setWorker 之前那一瞬，
	//**已在途的同步轮仍握着即将被 Close 的旧库句柄** ⇒ 报 `sql: database is closed`
	//（真机日志：17:53:52 「generation g-000002 sealed+committed」与
	//   「后台同步轮次失败: sql: database is closed」**同秒**）。
	// pauseScheduler 只拦「新轮」，拦不住已开跑的那一轮。
	//
	// 修法（顺序即修复）：**先摘 worker 指针 → 再关旧库 → 最后挂新 worker**。
	// 摘指针后已在途轮的下一次 `workerPtr()` 读到 nil 会走 ErrScheduleNoWorker 早退，
	// 不再触碰已关闭的库；且 setWorker(nil) 已被本文件 L54-56 明确列为
	// 「只有需要确实置空时才允许」的场景，本处正是该场景。
	oldDB := database.SetDB(newDB)
	setWorker(nil) // 关键：先摘，旧库 Close 前不再有 worker 能取到它
	if oldDB != nil && oldDB != newDB {
		// ⭐ v21.216（211e 实机 `14:15:38 sql: database is closed`）：**延迟关旧库**。
		//
		// 原实现此处**立即** Close。让路信号只保证在途轮在**下一个分页边界**返回
		//（RunOnce 内），但一次弱网 Pull 往返本身可超 3s（实机：让路已发、换代
		// 3s 窗口耗尽继续接管，接管后旧轮才撞上已关闭的句柄）。该轮报错退出
		// 虽无害（返回值丢弃），但**连带效应**是本轮被记为失败（退避+1），
		// 且它在 waitFirstRound 期间的失败会被登录链路看到。
		//
		// ⭐⭐ v21.217c（212 实机复测：弹窗**仍在**）：**本进程内不关旧库**。
		//
		// 定罪升级：drain/定时修复只保护了**调度轮**，但弹窗的真正来源是
		// **前端绑定调用**（ListNotes/ListFolders 直读全局 database.DB，
		// 不经过 worker）——换代 8s+ 窗口内前端已登录跳转、loadFolders 反复
		// 调用，撞上 oldDB.Close() ⇒ 弹「sql: database is closed / 加载文件夹
		// 失败」。**任何"等多久再关"都有窗口**（前端调用无引用计数、随时
		// 可能进来）。唯一无窗口方案：不关。
		// 代价=一个空闲 SQLite 连接池（数 MB 内存、零 IO），换代低频；
		// 进程退出由 OS 回收，gracefulShutdown 照常关当前（新代）句柄。
		leftoverOldGen.Store(oldDB) // 关机时统一关闭（gracefulShutdown），测试 cleanup 亦可关
		log.Printf("[bootstrap] 旧代句柄保留不关（防前端绑定调用撞已关闭句柄；关机统一回收）")
	}
	setWorker(synclocal.NewWorker(newDB, synclocal.NewClient(sess.ServerURL, sess.AccessToken, sess.DeviceID)))
	takeoverDone = true
	workerPtr().AttachDir = l.uploadDir
	l.deviceID = sess.DeviceID
	l.sessionRestored = true
	// R-1 诊断（v21.153）：换库收口留痕（代际/搬运数）——与前端通知缺口取证共用时间线。
	log.Printf("[bootstrap] generation %s takeover: carried=%d carry_conflicts=%d worker remounted",
		res.Generation, res.Carried, res.CarryConflict)
	// v21.165（204 轮走查定罪的另一半）：换代完成后**推进换代代数**，
	// 让前端的 installSyncRefreshPolling 能感知「数据所在的库已换」。
	//
	// 此前该轮询只看 `rounds`（后台同步轮次），而 bootstrap 换代**不产生同步轮次**
	// ⇒ 前端在换代前渲染的空列表永远不会被刷新（真机症状：库里已有服务端同步来的笔记，
	// UI 恒显「共 0 条笔记」直到重启）。此处推进 `genEpoch` 后，轮询在同一个
	// SyncScheduleStatus 响应里多带一个 `gen_epoch` 字段，前端零新增绑定即可刷新。
	genEpoch.Add(1)
	// ⭐ v21.212：代数**落进新代库**，使它跨进程单调（见 genEpoch 的定罪）。
	// 必须在 setWorker 之后写——此时 database.DB 已是新代句柄。
	persistGenEpoch(database.DB)
	log.Printf("[bootstrap] 换代代数推进并持久化: gen_epoch=%d", genEpoch.Load())
	return map[string]any{"generation": res.Generation, "epoch": res.Epoch, "watermark": res.Watermark,
		"files": res.Files, "carried": res.Carried, "carry_conflicts": res.CarryConflict,
		"order_dropped": res.CarryDropped}, nil
}
