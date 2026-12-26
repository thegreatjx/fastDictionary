# 更新日志

## 1.10.1 — 2026-12-26（全端排版系统精修 · `FontKeycap` 11px 契约校准）

### 变更

- **设计规范与 Token 层收敛（`docs/DESIGN.md`、`AGENTS.md`、`theme.go`、`cross_platform_guard_test.go`、`design_system_test.go`）**：
  - 新增 `MeasureProse = 660`、`TrackWordHead = -0.5`、`TrackPopupHead = -0.48`、`TrackBadge = 0.7` 与 `headwordTracking`（含 CJK 自动归零，避免中文负字距发挤）。
  - 收紧标题行高（`PageTitle` `1.25`、`SectionTitle` `1.35`）；`buttonLabel` 与 `LongField` 标签字重统一为 `400`（并在 `DESIGN.md` 注明保留 Windows 非可变字体 `Microsoft YaHei UI` 中文 `400` 约束的原因）；`Keycap` 高度增至 `24` 防止降部贴边。
  - 放开纯 ASCII 等宽键帽例外 `FontKeycap = 11`（仅限 `Keycap` 与 tooltip 快捷键微标），校准等宽字体偏大的 x-height；同步更新 `docs/DESIGN.md`、`AGENTS.md` 与 `TestCrossPlatform_GoFontSizeLiteralsAreIntegerAtLeast12`、`TestDesignSystemScale`。
- **桌面端、移动端与悬浮卡片排版统一（`home.go`、`home_split.go`、`popup_translation.go`、`popup_view.go`、`actions.go`、`settings_*.go`、`mobile_*.go`、`OverlayCardView.kt`）**：
  - 消除 `home.go`（`28`/`15`/`14`/`13`）、`popup_view.go`（`13`）、`actions.go`（`13`）、`settings_notebook.go`（`13`）、`settings_vocab.go`（`15`/`18`/`13`）中的散落硬编码字号，全部收敛至 `FontWordHead` / `FontSection` / `FontBody` / `FontControl`。
  - 清理 `FontMicro` / `FontHelper` / `FontControl` 上的冗余 `500/600/700` 字重；移除含中文文案、日期和列表序号上的 `fontMono`，统一改为 `fontUI` + `FontFeatures("tnum")`。
  - 长文译文、AI 详释、生词释义与笔记原文补齐 `MaxWidth(MeasureProse)` 与 `.Pretty()` 减少末尾孤字；英文词头（含 Kotlin `OverlayCardView` 非 CJK 词头）启用 `-0.02em` 负字距与紧凑行高；纯大写 ASCII 小徽标（`UK` / `US` / CEFR）启用正字距 `TrackBadge`；移动端与健康探针数值补齐 `tnum`。

### 验证

- `gofmt` / `go vet ./...` / `go build ./...`：全部通过。
- 全量测试 `go test ./... -count=1`：`TOTAL=844 PASS=833 FAIL=0 SKIP=11`。
- 桌面原生取证：`build/ui-evidence/v1.10.1-{home-sky,word-sky,home-paper,settings-sky}`（4 个视图人工核查通过，词头字距、`UK/US` 徽标正字距、暖纸底色与 400 字重层次清晰，无降部裁切）。
- Android `arm64` 构建：`.\scripts\build-android.ps1 -Platform android/arm64` 编译打包通过（`1m 27s`）。

### 分发

- 源码提交：`4926fd7`
- Windows 桌面端：`fastDictionary-v2026.12.26-win64.zip`（`71,537,037 bytes`；内含 `fastDictionary.exe` `18,736,128 bytes`，GUI 子系统已校验，桌面与开始菜单快捷方式已核对并启动）
  - SHA256：`56D093490CF24619AA5F1315B56EAB9A8C169B7F59B0EBF6FA439EA4D4E80041`
- Android 移动端：`fastdictionary-1.10.1.apk`（`35,820,561 bytes`，arm64，debug 签名；同步产物 `fastdictionary-1.10.1.aab` `24.2 MB`）
  - SHA256：`4DD3E4F3A227AF26734ED6B40FAA72034D2763E134BEC67FC2C98115F0B98F2F`

## 1.10.0 — 2026-12-25（跨端 UI/UX 全面重构 · Phosphor 图标 · 清透暖纸 · 移除常驻悬浮球）

### 变更

- **全端统一设计系统与主题（`theme.go`、`mobile_theme.go`、`config.go`、`docs/DESIGN.md`、`docs/ENGINEERING_CONTRACT.md`）**：
  - 全端彻底移除暗色模式（旧配置 `dark` 自动迁移为 `sky`），保留 5 套名实相符的浅色主题：霁蓝（`sky`）、松青（`mint`）、墨堇（`violet` `#5B4BA6`）、暖陶（`coral`）、暖纸（`paper`）。
  - 暖纸（`paper`）重调为清透象牙棉纸（`#F4F3EE` 画布 / `#F8F7F2` 左栏 / `#FDFCF9` 纸面，全屏零纯白 `#FFFFFF`）；Android 悬浮卡片改由 Go `OverlayConfig` 下发色板，不再维护独立色表。
  - 清零全端 `<12px` / `<12sp` 与 `.5` 半像素字号，中文正文统一常规字重；新增 `cross_platform_guard_test.go` 守卫。
- **官方 Phosphor Icons 图标体系（`icons.go`、`resources/icons/`、`settings.go`、`mobile_*.go`、`OverlayTheme.kt`、`OverlayCardView.kt`）**：
  - 参考 Folio 方案，全端换装 `@phosphor-icons/core@2.1.1`（MIT）：常规按钮 `Regular`、关闭/箭头/对勾 `Bold`、导航选中态切换 `Fill` 实心图标；「笔记」替换 `¶` 为 `notebook`、「排版」替换 `rows`；清理手机端与悬浮卡片 `×`/`⇄` 纯字符按钮。
  - Android 悬浮卡片以零依赖 `Canvas + Path` 绘制官方 Phosphor 矢量路径（规避运行时 `VectorDrawable.inflate` 解析文本 XML 崩溃），底栏 `朗读`/`复制`/`生词本` 改为图标紧贴文字居中对齐。
- **桌面工作台、数据诚实与设置精修（`home.go`、`home_split.go`、`vocabulary.go`、`actions.go`、`settings*.go`、`vocab_review_view.go`、`grammar_*.go`、`popup*.go`、`selicon.go`、`snip.go`、`ocr.go`）**：
  - 打通 `errText` 与 `wordDetailErr` 可见错误行与重试入口，新增 `errKind` 区分请求重试与保存重试，避免保存失败误触发 AI 重跑；输入改动时保留旧结果并在顶部显示更新提示，删空输入回空态。
  - `VocabularyStore.Add` 移除同步联网与 `estimateCEFR`/`generateSampleSentence`/`generateMemoryTip` 伪造数据；`Clear()` 失败时带 `version` CAS 保护恢复内存快照；统一入库音标格式。
  - 写作润色新增 `writingOriginSource` 原稿快照保护与 10 秒撤销窗口；全入口长难句默认「① 主干」；窄窗 `<720` 划词弹窗改上下流式；划词图标先定位后显示。
  - 设置页移除重复的通用自动发音开关，改用 5 张主题纸面小景预览卡与 `212px` 紧凑标签列；统一「AI 服务」「自定义指令」「智能竞速」「腾讯混元」文案；拆解生词/笔记嵌套滚动与复习闪卡按钮套按钮；收敛复制入口为 2 秒轻量反馈；删除失败时不再残留撤销状态。
- **Android 移动端与无常驻球体验（`mobile_*.go`、`internal/androidlookup/`）**：
  - **彻底移除「常驻悬浮球」档位**，只保留「快捷磁贴单次卡片」（默认，关卡片即停止服务）与「仅系统长按翻译」（`PROCESS_TEXT`），旧 `ball` 配置自动迁回 `tile`。
  - 禁用根视图与控件默认焦点高亮（消除系统黄绿描边，带 API 26 守卫）；英/美音标改为两行 `60×48dp` 对齐按钮；去重离线词库未就绪文案；完善键盘 IME 避让与 `startForegroundSafe` 失败安全退出；6 个场景热区全部 ≥48dp。

### 验证

- `gofmt` / `go vet ./...` / `go build ./...`：全部通过（退出码 `0`）。
- 桌面端门禁 `scripts/verify-gate.py`：**PASS**（真实运行顶层测试 `844` 个：`PASS=833, FAIL=0, SKIP=11`；未批准删除 `0`，Skip 调用 `23 -> 23`）。
- 桌面原生取证：`build/ui-evidence/`（`sky` 与 `paper` 多视图，含 Phosphor 图标与新暖纸）。
- Android 模拟器无头取证：`build/android-ui-evidence/`（`app-home`、`app-word-deeplink`、`card-word`、`card-sentence`、`card-keyboard`、`card-outside-dismiss` 全部 `ok`、`0` 闪退、`under48dp` 清零）。

### 分发

- 源码提交：`700643c`（含本条 `CHANGELOG.md` / `README.md` 与截图更新）
- Windows 桌面端：`fastDictionary-v2026.12.25-win64.zip`（`71,529,410 bytes`；内含 `fastDictionary.exe` `18,727,424 bytes`）
  - SHA256：`D0769B78A53B4B9054D726E349074DF88416F8740102895C9372CDEF4264A5D1`
- Android 移动端：`fastdictionary-1.10.0.apk`（`35,811,857 bytes`，arm64，本机 debug 签名）
  - SHA256：`ACE3F55F6D93B7F3CC4F6C3F05B84C68D25DDE3A5122546C67D14CE036AAA172`

## 1.9.0（续） — 2026-12-23（桌面端译文划词复制修复 · Android 悬浮翻译球 · 非 Windows 编译桩补齐）

### 变更

- **桌面端译文划词与复制交互（`0770f60`：`home.go`、`home_split.go`、`popup_translation.go`、`popup_view.go`）**：
  - 译文与词典正文支持划词选中，右侧译文栏补齐复制控件并展示实际解析后的目标语言。
- **Android 悬浮翻译球与原生浮窗（`a4aa874`：`internal/androidlookup/`、`mobile_android.go`、`mobile_overlay_logic.go`、`mobile_settings_android.go`）**：
  - 新增悬浮翻译球服务、原生浮窗卡片、快捷设置磁贴与原地 `ProcessText` 划词弹窗。
- **跨平台构建修复（`platform_other.go`）**：
  - 补齐 `!windows` 平台缺失的 `snipCacheDir`、`neverSimulateCopy` 与 `preferCopyCapture` 桩函数，修复 Android 交叉编译未定义符号报错。

### 验证

- `gofmt -w platform_other.go` / `go vet ./...` / `go build ./...`：全部通过（退出码 `0`）。
- `go test -v -count=1 ./...`：`800` 项顶层测试通过，`10` 项跳过，`0` 失败。
- `.\build.ps1 -Package`：桌面端构建、快捷方式校验、分发包生成与自启全部通过。
- `.\scripts\build-android.ps1`：构建 `fastdictionary-1.9.0.apk` 成功，并通过 `adb install -r` 保留数据覆盖安装至实机。

### 分发

- 桌面构建源码提交：`0770f60`
- Windows 桌面端：`fastDictionary-v2026.12.23-win64.zip`（`71,468,429 bytes`；内含 `fastDictionary.exe` `18,677,248 bytes`）
  - SHA256：`EC920661F2F6DA7EA444CD7C5365B32C2765464286A62A264A8AEBEA23450ADB`
- Android 移动端：`build/android/fastdictionary-1.9.0.apk`（`34.0 MB`，沿用本机 debug 签名）

## 1.9.0 — 2026-12-21（桌面工作台视觉与交互重构 · 翻译历史 · 核心运行时加固 · 左移守卫）

### 变更

- **桌面工作台、分层句法与翻译历史（`settings.go`、`settings_pages.go`、`home.go`、`home_split.go`、`grammar_render.go`、`actions.go`、`settings_vocab.go`、`settings_notebook.go`、`translate_history.go`、`theme.go`、`naming.go`）**：
  - 左侧竖栏导航收拢为统一短标签，设置页改用「常规 / 翻译与 AI / 其他」三组目录与 `760px` 阅读窄栏；主面采用单层 `PaperPane` 纸面布局，写作结果去多层套框并支持 5 秒定时失效的原地替换撤销条。
  - 新增持久化翻译历史 `translate_history.json`（上限 100 条、去重提顶、损坏 `.bak` 恢复、按本地日历日格式化时间、命中缓存同步记入历史），并完善翻译 / 句法 / 写作 / 生词本 / 笔记的引导空态。
  - 长难句拆解引入「① 主干 / ② 从句 / ③ 全览」三级分层并统一接入主工作台、划词弹窗与句法笔记；控制栏「折叠从句」与分层名称解耦，图例字号与字重符合 Windows 清晰显示约束；设置页主题卡由 `accentChoices` 单一驱动，完整呈现全部 5 套主题。
- **核心安全与稳定性加固（`uia.go`、`capture.go`、`main.go`、`config.go`、`services.go`、`hook.go`、`update.go`、`ai_client.go`、`ocr.go`、`atomic_save.go`、`logging.go`）**：
  - UIA 识别密码框（`IsPassword`）改为返回专用 `ErrPasswordProtected`，阻断模拟 `Ctrl+C` 回退穿透；`sendCtrlC`/`sendCtrlV` 换用 `SendInput` 单次原子注入；`snapshotClipboard` 先通过 `Clipboard.Formats()` 过滤安全格式再 `Read`，配合 `restoreClipboard` 体积上限避免拉取重型 OLE 载荷。
  - 桌面端将 `acquireSingleInstanceLock` 与 `setupLogging()` 提前至配置加载与数据迁移之前，管理员接管超时直接退出避免双实例并存；DPAPI 瞬时解密失败时保留磁盘密文防止下次保存误抹。
  - Google 翻译与词典将原文 `q` 移至 `POST` 表单体并对 `*url.Error` 查询串脱敏，`shouldRecordBreaker` 排除 HTTP `400`/`414`；键盘钩子改用 32 容量缓冲队列防丢键；更新检查校验 `https://github.com` 跳转并兼容大写 `V` 版本号；SSE 顶层 `message` 仅在无 `choices` 时判错；用户数据、备份与日志权限统一收紧为 `0o600`；切换截图与退出时自动清理 `snipCacheDir()` 临时截图。
- **左移守卫与发布门禁（`shift_left_guard_test.go`、`review_fixes_test.go`、`review_fixes_windows_test.go`、`build.ps1`、`.github/workflows/ci.yml`）**：
  - 收口唯一入口 `app.setSelectionTrigger`、`Config.SetAIKey`/`ClearAIKey`/`SetTTSKey` 与 `resolveTargetLang`；新增 9 项基于 Go AST 与属性测试的左移守卫，覆盖全仓 UI 禁硬编码色、单写路径、剪贴板过滤、0600 权限、锁顺序、句法分层接入、主题/版本同步与 `from != to` 不变量。
  - `build.ps1 -Package` 出包前强制执行 `go test ./... -count=1`，CI 新增 `go build -tags mygo_nowebview ./...` 生产标签编译检查。

### 验证

- `gofmt -l .` / `go vet ./...` / `go build -tags mygo_nowebview ./...`：全部通过（退出码 `0`）。
- `go test -v -count=1 ./...`：`1133` 项测试及子测试通过，`10` 项跳过，`0` 失败。
- `go test -race -count=1 .`：0 竞态通过。

### 分发

- 源码提交：`85e2542`
- Windows 桌面端：`fastDictionary-v2026.12.21-win64.zip`（`71,466,640 bytes`；内含 `fastDictionary.exe` `18,676,224 bytes`）
  - SHA256：`E39B0C8742D1BE6BC179A79C4031CAE045734E9FC95118AF5BDA1B98AB38AB42`

## 1.8.1 — 2026-12-17（第一性原理划词防误触：全屏/游戏静默 · DPI 自适应手势 · 文本表面前置校验）

### 变更

- **DPI 缩放自适应手势与指针光标采样（`selection_policy.go`、`hook.go`）**：
  - 将最小拖选门槛从固定 `14` 物理像素与 `45ms` 调整为按指针所在显示器 DPI 换算的 `16` 逻辑像素（如 175% 缩放屏下为 `28` 物理像素）与 `75ms` 最短拖选时长，消除高分屏普通点击伴随微动被误判为拖选的问题。
  - 在 `lowLevelMouseProc` 按下、拖动（25ms 节流）及抬起阶段无锁采样系统 `IDC_IBEAM` 光标状态（`SawIBeam`），并随 `selectionGesture` 传递起止坐标、DPI 与目标窗口句柄 `HWND`。
- **Windows 原生环境静默护栏（`selection_guard_windows.go`、`selection_policy.go`、`selicon.go`、`popup.go`、`platform_other.go`）**：
  - 取词前校验 `SHQueryUserNotificationState`（拦截 D3D 独占全屏、演示模式、锁屏与全屏/非 I-beam 场景下的 `QUNS_BUSY`）、`GetCursorInfo`（隐藏光标）、`GetClipCursor`（游戏锁鼠）、`GetGUIThreadInfo`（窗口拖拽/菜单状态）、无边框全屏非文本窗口及非客户区标题栏拖拽，保留 `Shift+方向键` 键盘选词与显式快捷键触发。
- **UIA 树能力识别与受控 `Ctrl+C` 兜底（`uia.go`、`capture.go`）**：
  - `queryUIAOnce` 为带指针坐标的鼠标划词优先检索 `ElementFromPoint` 并通过 `ControlViewWalker` 向上追溯最多 5 层父节点，遇到滚动条/滑块/标题栏/菜单/标签页等 UI 控件时阻止回退读取旧焦点选区。
  - 默认自动取词模式（`captureAuto`）在 UIA 未取到选区时，不再对未知或非文本应用盲发 `Ctrl+C`，仅当满足「指针出现过 `IDC_IBEAM`」「UIA 命中文本/编辑/超链接/文档或 `TextPattern` 表面」「已知浏览器清单（`preferCopyCapture`）」或「键盘选词」之一时才允许回退模拟复制，彻底消除游戏内点击注入 `Ctrl+C` 及误读游戏悬停复制文本导致的误唤醒。

### 验证

- `gofmt -l .` / `go vet ./...` / `go build ./...` / `go build -tags mygo_nowebview ./...`：全部通过（退出码 `0`）。
- `go test -v -count=1 ./...`：`1114` 项测试及子测试通过，`10` 项跳过，`0` 失败。
- `go test -race -count=1 -run "TestDragIsSelection|TestSelection|TestOnSelectionGesture|TestWindows|TestGesture|TestHook|TestCapture" .`：0 竞态通过。

### 分发

- 源码提交：`d954c8f`
- Windows 桌面端：`fastDictionary-v2026.12.17-win64.zip`（`71,419,162 bytes`；内含 `fastDictionary.exe` `18,575,360 bytes`）
  - SHA256：`55B84C2F8DD347B31B7A69EA2327ADE08914ADE3ACBF71D8FA991A6DC0065673`

## 1.8.0 — 2026-12-13（全链路并发竞态收口 · Windows Hook/OCR/截屏加固 · Android 移动版与双端 UI 精修）

### 变更

- **翻译竞速、熔断器、有道/腾讯引擎与代理竞态修复（`services.go`、`youdao.go`、`tencent.go`、`internal/proxy/proxy.go`、`config.go`、`diagnostics.go`）**：
  - `TranslateRace` 补全候选协程 panic 兜底回写防止死锁、所有 `select` 补齐 `<-ctx2.Done()` 即时退出、通用化阶梯补位逻辑并将 `hedgeDelay` 迁移为原子变量；`shouldRecordBreaker` 仅忽略明确取消错误，`engineBreaker.record` 合并单锁并在冷却过期后清空 `lastErr`；`googleTranslate` 重试及时响应取消与单引擎超时。
  - 腾讯混元 `127.0.0.1:3425`（Magpie）仅在明确启用 Magpie 时加入默认竞速，否则默认按「有道 → 微软 → 谷歌」阶梯兜底；`tencentTranslate` 补全 HTTP 200 JSON 解析错误检查。
  - `youdaoKeyCache` 接入代际校验与单飞合并（`inflight`），仅在使用缓存密钥且触发鉴权类错误时刷新重试；`internal/proxy` 改为动态 `httpproxy.FromEnvironment()` 消除环境变量 `sync.Once` 冻结；`activeStore` 全面迁移至 `atomic.Pointer[store]`；诊断页补充有道引擎连通性测速。
- **AI 流式分析、离线词典 `.fdix` 索引与生词本 FSRS/学习计划加固（`popup_actions.go`、`ai_client.go`、`home.go`、`internal/offline/*`、`vocabulary.go`、`vocab_review.go`、`vocab_plan.go`、`vocab_session.go`）**：
  - `a.grammarResult` 在预填与流式增量写入时全部改为 Copy-on-Write，彻底消除与 UI 快照读取的指针数据竞争；`prefillActionTranslation` 绑定调用方 `ctx`；`refineWithAI` 重试可取消并前置校验视觉权限；`ai_client.go` 细分流中途 SSE 限流/服务端错误与平台动态 User-Agent；`homeState` 新增 `transCancel` 与 `recentVer`。
  - `internal/offline` 为 `.fdix` mmap 补齐失败解映射与 `Store.Close()`，以 64 位无符号校验修复 32 位端负数 `lemmaCount` 越界风险，写入增加 `f.Sync()` 与 Windows 重命名重试，Android 索引改落 `UserConfigDir()` 防缓存淘汰触发 `SIGBUS`，新增非阻塞 `LookupIfReady` 与 `ScanWordsByTag`。
  - `VocabularyStore` / `StudyPlanStore` 分离 `saveMu`、版本自增并入写锁防止缓存倒退，补齐 `AddLocal`/`DeleteByTerm` 消除背词入库 3 秒 UI 卡顿及撤销误删既有生词；限制 FSRS `Stability` 上限与遗忘后上限（`<= 3.0`）；修复同轮重现卡片重复膨胀间隔、考纲词书计数截断及打卡连胜撤销回滚。
- **Windows 桌面端 Hook / 取词 / Indra OCR / 截屏 / 生命周期加固（`hook.go`、`capture.go`、`elevation.go`、`selicon.go`、`snip.go`、`uia.go`、`indra_ocr.go`、`internal/ocr/indra.go`、`popup.go`、`main.go`）**：
  - `hook.go` 过滤 `LLKHF_INJECTED` 注入键、把 `windowAt`/`isOwnProcess` 移出低级钩子回调防止系统摘钩、新增 `inputEpoch` 防止过期划词抢占、修复 Shift+方向键释放时机、启动调用 `PeekMessageW` 消除消息队列竞态并支持 `stopHookThread()` 优雅退出。
  - `capture.go` 在原地替换与复制取词中补齐前台窗口核验、自进程防护与剪贴板序列号校验；`elevation.go` 将跨进程 `ERROR_ACCESS_DENIED` 正确识别为提权目标；`selicon.go` 为浮层创建加锁、防竞态定时器与逐帧命中区原子替换。
  - `snip.go` 补全 `LockOSThread` 与桌面句柄恢复、先占位再分配 GDI、`defer EndPaint`、唯一截屏文件（`writeUniqueSnipPNG`）与退出关闭遮罩；`indra_ocr.go` / `internal/ocr/indra.go` 引入 `idleSeq` 与 `loadMu` 串行防止空闲卸载竞态并异步释放；`popup.go`/`ocr.go` 用 UI 线程草稿镜像隔离文本编辑与锁保护窗口几何；`quitApp`/`flushOnBeforeQuit` 统一收尾清理。
- **桌面端与 Android 移动端双端 UI、主题与交互精修（`theme.go`、`mobile_theme.go`、`popup_translation.go`、`settings_pages.go`、`actions.go`、`home_split.go`、`vocab_review_view.go`、`mobile_*_android.go`、`internal/androidlookup/*`、`mygo.json`、`scripts/build-android.ps1`）**：
  - **桌面端**：暖纸主题 `AccentText` 去纯白（`#FCFBF8`）、`PrimaryButton` 去投影、CEFR 徽标改为中性墨阶、`SurfaceSubtle` 与 `AccentSoft` 分离；词卡主词头统一 `26px`、底部引擎按钮紧凑化、设置页引擎分段控件改为 5 项单行紧凑布局、工作台长难句与写作切换无框左右双栏、生词复习接入 FSRS 预测间隔提示。
  - **Android 端**：独立 `mobile_theme.go` 实现完整深色模式（通过 WCAG AA >= 4.5:1 对比度校验）并消除状态栏接缝，软键盘弹出自动隐藏底栏，全面支持系统返回键分层回退与 Toast 反馈；重构 `ProcessTextActivity.kt` 线程安全 TTS（失败正确回调 Go 兜底）与冷启动 URL 缓存去重；查词页采用 `LookupIfReady` 零阻塞、支持联想/历史/收藏切换与联网双语例句；翻译页以原生 `mobile.Sheet` 替代桌面菜单并补齐语言互换、朗读、字数与重试；背词页修复退出空指针崩溃、拆分各子页滚动状态、修复筛词分页与撤销上词、词库管理新增搜索/分页加载与二次删词确认；构建脚本排除桌面资源与 `onnxruntime`/`spell_en.txt`，APK 体积缩减约 1.9 MB。

### 验证

- `gofmt -l .` / `go vet ./...` / `go build -tags mygo_nowebview ./...`：全部通过（退出码 `0`）。
- `go test -v -count=1 ./...`：`1088` 项测试及子测试通过，`10` 项跳过，`0` 失败。
- `go test -race -count=1 ./...` 与 3 轮高频竞态回归压测（`go test -race -count=3 -run "..." ./...`）：全仓 5 个有测试包均 0 竞态、0 失败通过。
- 原生界面截图：`build/ui-evidence/20261213-152919-home-light-sky`（主工作台）、`build/ui-evidence/20261213-152921-word-light-sky`（词卡弹窗）、`build/ui-evidence/20261213-152922-grammar-light-sky`（长难句分析）、`build/ui-evidence/20261213-152923-settings-light-sky`（设置 → 翻译引擎），manifest 记录 e2e exe SHA256 `EA2B8FBEB2CE127A…`、主题 `light / sky`。
- Android NDK + Gradle 真机包构建：`.\scripts\build-android.ps1 -Platform android/arm64` 一次编过，产出 `build/android/fastdictionary-1.8.0.apk` 与 `.aab`。

### 分发

- 源码提交：`ab2f3e6`
- Windows 桌面端：`fastDictionary-v2026.12.13-win64.zip`（`71,412,202 bytes`；内含 `fastDictionary.exe` `18,556,416 bytes`）
  - SHA256：`0B0F5714E78EC8FF8D4E2A8414EDF9EB11BFA4193E370C40F6701C1DDF76526E`
- Android 移动端（包名保持 `com.example.fastdictionary`）：
  - APK：`build/android/fastdictionary-1.8.0.apk`（`35,580,864 bytes`），SHA256：`5494EC8BB64D1FCC83567841D1EBE9984CD0993EE476638939055465B3F012AF`
  - AAB：`build/android/fastdictionary-1.8.0.aab`（`25,266,720 bytes`），SHA256：`3E369D64470DF15C882412EAD85A1AECDDD5413C8FC8A8C8AD74739F4EF39757`

## 1.7.0 — 2026-11-30（MyGo 原生架构 · 白昼轻纸面提示气泡 · 跨平台音频/OCR/密钥 · 分栏工作台）

### 变更

- **MyGo 原生架构解耦（核心业务跨平台化，保留 Windows 底层划词/截屏高性能）**：
  - **音频播放纯 MyGo 化（`audio.go`、`audio_tts_windows.go`、`audio_tts_other.go`）**：移除 `winmm.dll` MCI、`LockOSThread` 线程队列及 `golang.org/x/sys/windows` / `syscall` 依赖，全面切换至 `github.com/egoist/mygo/audio` + `github.com/egoist/mygo/audio/mp3` 跨平台流式播放与 48kHz 自动重采样；断网本地 TTS 兜底按构建标签隔离为 Windows SAPI 与非 Windows（macOS `say` / Linux `spd-say` / `espeak-ng`）。
  - **OCR 跨平台解耦（`internal/ocr/indra.go`、`ocr.go`、`ocr_fallback_windows.go`、`ocr_fallback_other.go`）**：`RuntimeCandidates` 按 `runtime.GOOS` 自动匹配 `onnxruntime.dll` / `libonnxruntime.dylib` / `libonnxruntime.so`（保持禁止当前目录加载与生产包禁用 env 覆盖）；Windows.Media.Ocr PowerShell 兜底隔离至 `ocr_fallback_windows.go`，`ocr.go` 移除 `os/exec` 与 `syscall`。
  - **跨平台密钥保险库（`secret_vault.go`、`secret_other.go`、`secret_vault_test.go`）**：非 Windows 平台接入 `mygo.Secrets` 托管 32 字节随机主密钥，配合 AES-256-GCM 随机 Nonce 封装 `v2:` 密文安全落盘；Windows 平台保持既有 DPAPI 密文零迁移成本向后兼容。
- **划词悬浮条与全应用「白昼轻纸面 + 独立键帽」纯 MyGo 提示重构**：
  - **告别黑底反色（`theme.go`、`selicon.go`、`popup_view.go`、`docs/DESIGN.md`）**：新增 `chipTipPalette`、`splitTooltipTitleShortcut` 与基于 `ui.TooltipBase` 的纯 MyGo `AppTooltip`，`IconButton`、`renderIconButton` 与划词条气泡统一采用 `SurfaceElev` 轻纸面 + `1px BorderWindow` 描边 + 原生轻柔投影（`Shadow: true`、`RadiusTrack(8)`、`28px` 高度、`FontWeight(400)`），自动拆出右侧独立等宽快捷键键帽，暖纸主题零纯白渗漏。
  - **精准定位与一键复制**：`raiseChipTip` 改传按钮真实矩形 `Anchor` 交由 MyGo 原生居中与屏幕顶边自动翻转；划词悬浮条新增「复制选中文字」一键操作并精简悬停标题。
- **原生分栏工作台与白昼辞书视觉收口（`6f66c8d`、`39c17ac`、`3f1e233`）**：
  - 完成 `internal/` 模块化（离线 ECDICT 词典、语法、OCR、系统代理）、原生分栏词典与实时前缀联想、窄侧栏工作台、全套 SVG 图标精修、写作原地替换与自定义 OpenAI 兼容 TTS。

### 验证

- `gofmt -l .` / `go vet ./...` / `go build -tags mygo_nowebview ./...`：全部通过（退出码 `0`）；`GOOS=linux` 与 `GOOS=darwin` 交叉编译 `./internal/...` 全部通过。
- `go test -v -count=1 ./...`：`1045` 项测试及子测试通过，`9` 项跳过，`0` 失败（总耗时 `10.27s`）。
- `go test -race -count=1 ./...`：5 个包全部 0 竞态通过。
- 原生界面截图：`build/ui-evidence/20261130-170825-chip-light-sky`（划词条）、`build/ui-evidence/20261130-170827-home-light-sky`（主工作台）、`build/ui-evidence/20261130-170830-word-light-sky`（词卡弹窗），manifest 记录 e2e exe SHA256 `182895B5DBFFC6C4…`、主题 `light / sky`。

### 分发

- 源码提交：`3f1e233`（标签：`v1.7.0-mygo` · MyGo 原生架构）
- 包名：`fastDictionary-v2026.11.30-win64.zip`（`44,086,576 bytes`；内含 `fastDictionary.exe` `18,240,512 bytes`）
- SHA256：`069680E9552E74B79BC5CF327AD9CE6FACD0DB5E5F68AA7F20391A4481572608`

## 1.6.5 — 2026-11-29（安全加固 · Windows 系统代理 · ONNX 空闲回收 · 复习撤回与诊断工具）

### 变更

- **安全与 Windows 提权边界加固**：
  - 将全部 13 处 `syscall.NewLazyDLL` 替换为 `golang.org/x/sys/windows.NewLazySystemDLL`，消除系统 DLL 搜索路径劫持风险。
  - `indra_ocr.go` 移除 `os.Getwd()` 候选路径，并在正式构建或提权进程中禁用环境变量覆盖。
  - `ai_client.go` 强制公网 AI 地址使用 `https://`（保留 `localhost` / 回环 / RFC1918 局域网 `http://` 兼容本地模型）。
- **生命周期、PE 元数据与工程收口**：
  - 修复提权重启绕过单实例锁与 800ms 热键竞态；提权失败在 UI 给出明确提示。
  - `logging.go` 升级为带锁运行时日志轮转（`rotatingLogWriter`），`OnBeforeQuit` 补全 `flushOnBeforeQuit` 优雅落盘与钩子清理。
  - 新增 `resources/app.rc` 并自动编译 `rsrc_windows_amd64.syso`，为 `fastDictionary.exe` 注入完整 `VS_VERSIONINFO`（版本号、产品名、公司名、描述）；`build.ps1` 从 `update.go` 读取单一版本号真相源并将签名时间戳改为 HTTPS；删除遗留 `builddev-preview.exe` 并同步清理文档中过时的暗色检查项。
- **Windows 系统代理、性能与流式超时**：
  - 新增 `proxy.go` / `proxy_windows.go` 支持「跟随系统（环境变量优先 + Windows 注册表 2 秒缓存热感知 + 兼容 `socks=` + `ProxyOverride`）/ 直连 / 自定义」，本机与局域网始终直连，全仓 6 个 HTTP 客户端统一接入 TLS 1.2+ 共享传输层。
  - `indra_ocr.go` 新增 5 分钟空闲自动卸载 ONNX 会话释放后台常驻内存；`ai_client.go` 移除 120s 硬切改用响应头超时 + 45s 分块空闲超时。
- **体验与稳定性细审收口**：
  - `hook.go` 适配系统 `SM_CXDOUBLECLK`/`SM_CYDOUBLECLK` 解决高 DPI 双击容差过窄，并新增 `gestureSeq` 防连续手势并发竞态；`tray.go` 统一 `closeTrayFlyout` 锁保护。
  - `vocabulary.go` / `notebook_store.go` 主文件损坏时自动从 `.bak` 恢复；桌面端与网页版导出全部原子写盘并补齐 RFC 4180 转义与 Excel 公式注入防护；`audio.go` 有道音频缓存加哈希去重并记录 SAPI 失败日志；`ai_vision.go` 解码前校验大图尺寸防 OOM；`update.go` 支持 SemVer 预发布比较。
  - 生词复习新增单步撤回（`Ctrl+Z` /「撤回上一词」）；弹窗固定/刷新按钮补齐快捷键 Tooltip；翻译设置页新增「网络代理」与「一键连通性测速 + 代理出口透视」；关于页新增「导出脱敏诊断」。

### 验证

- `gofmt -l .` / `go vet ./...` / `go build -tags mygo_nowebview ./...`：全部通过（退出码 `0`）。
- `go test -v -count=1 ./...`：`1000` 项测试及子测试通过，`10` 项跳过，`0` 失败（总耗时 `18.031s`）。
- 原生界面截图：`build/ui-evidence/20261129-143104-settings-light-sky`（设置 → 翻译代理/测速）、`build/ui-evidence/20261129-143106-settings-light-sky`（设置 → 关于诊断），manifest 记录 e2e exe SHA256 `1DAE6E03F7FF4919…`、主题 `light / sky`。

### 分发

- 源码提交：`5fa05b1`
- 包名：`fastDictionary-v2026.11.29-r2-win64.zip`（`27,701,546 bytes`；内含 `fastDictionary.exe` `17,396,736 bytes`）
- SHA256：`44035DE11FA4BAB65631111D68E76CB803BC90CD3A238DEFA77DC3D2021D3CBE`

## 1.6.4 — 2026-11-29（全模块深度审计收口 · 暗底 OCR 优化 · TTS/音频/缓存/词库加固 · 截图与配置生命周期修复）

### 变更

- **核心 UI、状态与纯白昼收口（`0224d1d`，详列于 `docs/AUDIT_2026-11-28.md` §1–§3-B）**：
  - 修复 `GoogleDict` 参数覆盖与解析错位、`indraEngine` 退出 UAF 与 `quitApp` 清理遗漏、`listProcessWindows` Windows 回调泄漏、生词保存错误吞没与多处无锁读写竞态。
  - 修复中文短句误判词卡、截图/划词胶囊高 DPI 换算、0% 静音滑块回弹、工作台切 Tab 假死、禁用模式重跑越界与词典例句高亮；完成保存路径异步乐观更新、钩子离锁单 worker、暗色模式彻底移除、`app` 状态分域拆解与裸控件原语收口。
- **划词捕获与 OCR 专项修复（`90ab4c1`，详列于 `docs/AUDIT_2026-11-28.md` §4）**：
  - 修复 `uia.go` Win64 COM `[propget]` 输出指针 ABI 缺陷、恢复 UIA 无痕取词并合并多段选区；为 `captureByCopy` 增加互斥串行、终端拦截、修饰键检查与 `GetClipboardSequenceNumber` 防污染；修复空图越界、`indra_ocr` 空行解码与暗底检测反色及视觉行聚类排序。
- **暗底 OCR、语音/TTS、缓存/词库、服务层、截图与配置生命周期加固（`ffb9d33`，详列于 `docs/AUDIT_2026-11-28.md` §5）**：
  - **暗底 OCR 优化**：改用 98% 分位 `distanceMapToPaper` 柔和映射、收紧未知词重试阈值、消除深灰底补边断层，并为 Windows OCR 自动反色暗底截图。
  - **TTS / 音频 / 缓存 / 存储**：`speakWithSAPI` 改用 Base64 Stdin + 环境变量防 PowerShell 注入并支持静音；新增单线程 `LockOSThread` MCI worker 与 `speakCancel`；并发下载改用 `os.CreateTemp` + 大小上下限校验；Edge TTS 补齐 401/403 令牌刷新重试、`crypto/rand`、region 校验、非英语拉丁词过滤、静音早退与启动自动清理超期音频缓存；`queryCache` 升级为真 LRU + 单写者串行落盘；生词本/笔记本修复并发保存竞态、导出刷盘校验、UTF-8 BOM 剥离与 HTML/CSS 注入防护。
  - **翻译引擎 / AI / 截图 / 语法 / 配置**：单引擎模式经 `shouldRecordBreaker` 过滤取消错误；`isWord` 拦截纯符号；`streamAI` 提取非 SSE JSON 错误体并脱敏；`snip.go` 补全遮罩黑底初始化、越界钳位、`WM_CAPTURECHANGED` 复位、裁剪错误上报与原子落盘；`config.go` 修复 DPAPI 加密失败误抹密文、补全 BOM 剥离与范围钳位；`quitApp` 补齐全局热键反注册与 `trayFlyout` 锁保护。

### 验证

- `gofmt -l .` / `go vet ./...` / `go build ./...`：全部通过（退出码 `0`）。
- `go test -v -count=1 ./...`：`981` 项测试及子测试通过，`9` 项跳过，`0` 失败（总耗时 `10.832s`）。
- 原生界面截图：`build/ui-evidence/20261129-024102-home-light-sky`、`20261129-024116-grammar-light-sky`、`20261129-024117-word-light-sky`、`20261129-024118-settings-light-sky` 共 4 个证据目录，manifest 记录 commit `ffb9d33`、e2e exe SHA256 `0E27E330CDBE750C…`、主题 `light / sky`。

### 分发

- 源码提交：`ffb9d33`
- 包名：`fastDictionary-v2026.11.29-win64.zip`（`27,961,442 bytes`；内含 `fastDictionary.exe` `17,271,296 bytes`）
- SHA256：`EC161CF7CDAD831AA74164CD7E3FE71AAACE87E1A1A5FF50ADD6458D548D7052`

## 1.6.3 — 2026-11-27（GitHub 介绍页重制 · 最新界面截图 · MyGo v0.10.0 版本复核）

### 变更

- **GitHub 仓库介绍与 README 重制（`README.md` / `docs/screenshots/`）**：按当前白昼纸墨界面与 1.6.2 功能现状重写产品介绍、核心能力、快捷键、构建说明与数据路径，替换为工作台、翻译弹窗、词典、长难句、写作、设置等 8 张当前版本真实窗口截图，并补充「当前状态」表与设计说明；仓库 About 描述与 Topics 同步更新。
- **MyGo 框架版本复核（`go.mod` / `go.sum`）**：`github.com/egoist/mygo v0.10.0` 是当前最新稳定版（2026-11-17 发布），`go.mod`、`go.sum` 与发布二进制均已锁定该版本，本次无需升级；随包 `BUILD_INFO.txt` 与「关于」页显示该版本。
- **版本号更新（`update.go` / `build.ps1`）**：`appVersion` 与打包脚本默认版本更新为 `1.6.3`。

### 验证

- `gofmt -w` / `go vet ./...` / `go build -tags mygo_nowebview ./...`：全部通过（退出码 `0`）。
- `go test -v -count=1 ./...`：`600` 项测试及子测试通过，`9` 项跳过，`0` 失败（总耗时 `10.227s`）。
- 原生界面截图：`build/ui-evidence/20261127-150744-settings-light-sky` 等 6 个证据目录，manifest 记录 commit `55ca551`、e2e exe SHA256 `AB43734C…`、主题 `light / sky`；工作台与翻译弹窗由同一 e2e 二进制独立采集。

### 分发

- 源码提交：`55ca551`
- 包名：`fastDictionary-v2026.11.27-win64.zip`（`27,917,204 bytes`；内含 `fastDictionary.exe` `17,210,368 bytes`）
- SHA256：`58586EE09D25B65A5DFC8FF7B86CCF4C28C62B36A349FD4A061832D056E43C88`

### 工程

- **GitHub Release 工作流修复（`scripts/ocr-deps.json` / `scripts/fetch-ocr-deps.ps1`）**：tag 自动发布在 `fetch-ocr-deps.ps1` 下载 ONNX Runtime 时命中失效的 `microsoft/onnxruntime` v1.25.1 GitHub 地址（404），导致 Release job 在打包前失败。现改用 NuGet 官方 `Microsoft.ML.OnnxRuntime 1.25.1` 包作为固定下载源（DLL SHA256 与现有依赖清单一致），并让下载优先走 `curl.exe`，避免 PowerShell `Invoke-WebRequest` 在大文件传输中断。已用 `.\scripts\fetch-ocr-deps.ps1 -Force` 完整验证 NuGet 包与 5 个 Indra 模型下载、SHA256 校验全部通过；该修复不改变程序二进制行为，不影响已发布的 v1.6.3 资产。

## 1.6.2 — 2026-11-21（白昼纸墨编辑态重设 · 单词弹窗重构 · 悬浮胶囊菜单定位修正 · 单栏工作台与设置页）

### 变更

- **弹窗单词卡与禁用能力联动过滤（`popup_translation.go` / `popup_view.go` / `popup_layout.go` / `popup.go`）**：
  - 单词查词重构为编辑式白卡：`22px Bold` 衬线词头居左、右上角收口为复制与保存生词按钮，紧接可点击 `UK`/`US` 音标胶囊（`renderHomePhonePill`）与 `42px` 固定宽词性前缀对齐释义；提升原文折叠阈值至 `180`；顶部标签、`Ctrl/Alt+1..3` 快捷键与切模式逻辑按开关状态过滤已禁用的 AI 功能（如关闭写作后不再露出相关标签）。
  - 补足有道与词典释义行高的动态估算并抬高 `popupMaxAutoHeight` 至 `680`（配合 `+2` DIP 高度安全边距），避免词典卡片默认截断需手动拖拽展开。
- **悬浮条三点菜单与控件排版修复（`selicon.go`）**：记录 `moreBtnRect` 作为锚点并启用 `PlacementBottomEnd` 与 `FitContent`，将悬浮条右侧三点菜单整理为「复制选中文字 / 生词本 / AI 指令 / 设置」四项紧凑弹出菜单。
- **白昼四套墨水主题色与主窗口单栏重构（`theme.go` / `settings.go` / `home.go` / `settings_vocab.go` / `settings_pages.go` / `docs/DESIGN.md`）**：
  - 将四套强调色调整为面向白昼纸面阅读的四套低刺眼墨水色：霁蓝 `#2B56B5`（默认 `sky`）、松青 `#1A6B63`（`mint`）、墨堇 `#5B4BA6`（`violet`）、暖陶 `#B5492B`（`coral`），通用页以轻量胶囊按钮替代裸圆点展示。
  - 收敛主窗口侧栏为 `212px` 白底三分组（「工作台 / 偏好设置 / AI 能力」+「关于」）与 `1px` 竖线分隔，设置页主栏放宽至最大 `760px` 单栏流；移除「查词与翻译」右侧空占位栏与「通用」页冗余实时预览栏，将「今日待复习」提醒移回「生词本」顶部横幅；同步调整 `--demo-action word` 演示参数、`ui-evidence.ps1` 与单元测试。

### 验证

- `gofmt -w .` / `go vet ./...` / `go build -tags mygo_nowebview ./...`：全部通过（退出码 `0`）。
- `go test -v -count=1 ./...`：`601` 项测试及子测试通过，`8` 项跳过，`0` 失败（总耗时 `18.135s`）。
- 原生视觉与布局自检：`ui-evidence.ps1` 验证单栏「查词与翻译」「通用 / 快捷键 / 翻译」与四套主题色单词弹窗，Live `mygo-automation` 验证悬浮条三点弹出菜单定位。

### 分发

- 源码提交：`5d9a130`
- 包名：`fastDictionary-v2026.11.21-win64.zip`（`27,612,234 bytes`；内含 `fastDictionary.exe` `17,210,368 bytes`）
- SHA256：`5F56BC1CCBBE047B00F0B1A6F906C1092D15170475F5D927AB63609973554651`

## 1.6.1 — 2026-11-19（括号法和谐多色体系 · 括号排版修正 · V6 精度提示词 · 全局原生加载进度）

### 变更

- **三组低饱和和谐短语配色与自动防撞色（`theme.go` / `grammar.go`）**：通过 `grammarPhrasePalette` 按语法家族为短语括号法与缩进结构树同步着色（双主题均通过 WCAG AA `>= 4.5:1` 对比度校验）——`介短`采用青绿鼠尾草色（`mint` 主题下自动让位为靛青蓝）；`分词 / 不定式 / 动名`采用暖琥珀赭石色并配彩色虚线底纹（`coral` 主题下切换为橄榄松绿）；`同位 / 插入`采用柔和梅紫（`violet` 主题下切换为玫瑰岩红）。缩进结构树同步用对应家族色渲染左导引竖线、角色微标与文字，并拆分主谓宾相邻主干段。
- **括号空格与嵌套括号排版修正 + 显著切换器（`grammar.go` / `config.go`）**：修复了此前短语末尾空格落在闭括号内侧导致 `)here.` / `)gets` 黏连的问题，并在渲染前自动检测原文是否已自带圆括号（如 `($19.99/month)`）以避免 `((...))` 双重括号与徽章粘字；控制栏升级为 `SegmentedControlCompact`（「括号标注 | 结构树」）配合「只看主干」「断句」及六色图例；默认长难句分析升级为 `grammarSystemPromptV6`（支持从 V1–V5 自动迁移），禁止把主句主/宾语错标成「同位」或把普通形容词错标成「分词」，同时要求纯中文译文不加前缀；同步更新 [docs/DESIGN.md](docs/DESIGN.md) 与 [docs/screenshots/grammar.png](docs/screenshots/grammar.png)。
- **全局统一的 MyGo 原生加载状态体系（`theme.go` / `grammar.go` / `popup_view.go` / `popup_translation.go` / `ocr.go` / `home.go` / `settings_pages.go` / `vocab_job.go` / `settings_vocab.go`）**：
  - 在「长难句」机翻预填（prefill）等待阶段，卡片下方展示主题色 `ui.Spinner` + 不定长进度条 `IndeterminateBar`（`ui.Progress(c, -1)`），顶部操作栏显示 `Spinner` +「句法分析中…」并隐藏可点击保存，分析未完成时不误露出「存入句法笔记」；新增 `--demo-action grammar-loading`（及 `ui-evidence.ps1 -View grammar-loading`）复现该状态。
  - 新增共用按钮与进度条原语 `LoadingSecondaryButton` 与 `IndeterminateBar`，全面接入弹窗流式卡片、划词翻译、截图 OCR、工作台 AI 精翻/长难句/写作以及设置页「获取模型」「测试连接」「检查更新」「生词导入 / 导出 CSV / 导出 Anki / 补全」后台任务，并保持无障碍文本不重复播报。

### 验证

- `gofmt -w .` / `go vet ./...` / `go build -tags mygo_nowebview ./...` / `go test -v -count=1 ./...`：587 项顶层用例 + 355 项子测试全部通过（0 失败；8 项依赖外网或系统独占环境的用例跳过：`TestChipStateStrip`、`TestLiveDirectProvider`、`TestLiveProvidersRejectBadKey`、`TestLiveRaceIncludesGoogle`、`TestChipPaletteStrip`、`TestShortcutRegistration`、`TestLiveMicrosoftSplitIsRepaired`、`TestEdgeTTSLive`）。
- 原生截图与控件树证据（基于最终 Go 源码二进制 `7E67CAB668BAE294…` 采集并逐一核对，`docs/DESIGN.md` 与示例截图随后更新）：
  - `build/ui-evidence/20261119-214610-grammar-news-light-sky`（37 词零从句新闻长难句：青靛 `介短` + 琥珀 `分词` 虚线 + 括号外置空格 + 六色图例）
  - `build/ui-evidence/20261119-214611-grammar-tree-dark-mint`（深色薄荷下自动切换靛青蓝 `介短` + 琥珀 `分词` 缩进结构树）
  - `build/ui-evidence/20261119-214612-grammar-loading-light-sky`（机翻预填阶段 `Spinner` + 不定长 `ui.Progress` + 顶部「句法分析中…」）
  - `build/ui-evidence/20261119-214614-grammar-light-coral`（暖珊瑚主题下从句、介短与橄榄松绿图例协同对比）
  - `build/ui-evidence/20261119-214615-settings-light-sky`（主窗口「句法笔记」列表页与左侧栏计数对齐）

### 分发

- 源码提交：`8d48c68`
- 包名：`fastDictionary-v2026.11.19-r3-win64.zip`（`27,550,507 bytes`；内含 `fastDictionary.exe` `17,063,936 bytes`）
- SHA256：`D4DFED1CD2C9A1042F7D03CC571F45DF710D01823424A60EACA5A986A7C4A2C7`

## 1.6.0 — 2026-11-19（持久化查询缓存 · 句法笔记独立 · V5 括号法与结构树 · 瘦身发布）

### 变更

- **持久化统一查询缓存（`cache.go`）**：将翻译结果、有道/谷歌词典、未过滤 `DismissedNoteWords` 的「猜你想存」原始生词列表与 `AI 精翻 / 长难句 / 写作` 结果按有界 LRU（每类 `64` 条）异步原子落盘至缓存目录 `query_cache.json`（先持有 `saveMu` 再序列化状态，避免并发写入旧快照覆盖新结果）；未钉住弹窗关闭或再次选中相同文本直接命中缓存零等待、不额外消耗 Token，点击「重新翻译 / 重新生成」主动绕过缓存。
- **「生词本」与「句法笔记」分库管理（`notebook_store.go` / `settings_notebook.go`）**：主窗口侧栏在「生词本」下方新增「句法笔记」独立入口（写入 `notebook.json`），支持分类过滤（全部 / 长难句 / 写作）、搜索、展开卡片继续交互切换主干/断句/结构树或复盘写作批注、二次确认删除及撤销；首次启动无损将旧版 `vocabulary.json` 中的 `grammar`、`writing` 条目迁移分流，并保留「生词本」专注生词与例句的间隔复习及导入导出；全站保存按钮与文案清晰区分为「存入生词本」「存入句法笔记」「存入写作笔记」，清理 `renderNotesBlock` 残留阴影与「笔记本」旧文案。
- **英语教学 V5 句法拆解（`config.go` / `grammar.go`）**：升级 `default-sentence-analysis` 默认系统提示词并自动迁移 V1–V4 旧默认提示词；新增 `phrases` 结构，即便句子不含从句，也能对链式介词短语、分词/不定式/动名词、同位语与插入语按层级括号法标注（`(...)` + `介短` / `分词` / `不定式` / `动名` / `同位` / `插入` 微标，非谓语加点状虚线底纹），「只看主干」同时折叠从句 `[短标 …]` 与短语 `(<短标> …)`；新增「结构树」视图，按 `ParentID` 层级缩进展开主干、从句与短语并标明 `↳ 修饰目标`；新增 `--demo-action grammar-news` / `grammar-tree` 典型 37 词零从句新闻长难句演示场景。
- **弹窗高度防抖与二进制构建瘦身（`autofit_loop.go` / `build.ps1`）**：为 `autofitLoop` 增加 `24` DIP 内容高度稳定阈值与方向反转收敛判断，阻断滚动条出现/消失引起的 `585↔602` 循环拉伸；正式构建启用 `-s -w -H=windowsgui` 剥离调试符号，`fastDictionary.exe` 体积降至 `17,026,048 bytes`，`win64` 分发包体积较 `1.5.0` 的 `33,377,762 B` 降至 `27,533,621 bytes`（同步定位冷启动十余秒原因主要来自安全软件 `HipsDaemon` 首次查杀未签名新版 exe，Go 主程序本地初始化为毫秒级）。

### 验证

- `gofmt -w .` / `go vet ./...` / `go build -tags mygo_nowebview ./...` / `go test -v -count=1 ./...`：584 项顶层用例 + 354 项子测试全部通过（0 失败；8 项依赖外网或系统独占环境的用例跳过：`TestChipStateStrip`、`TestLiveDirectProvider`、`TestLiveProvidersRejectBadKey`、`TestLiveRaceIncludesGoogle`、`TestChipPaletteStrip`、`TestShortcutRegistration`、`TestLiveMicrosoftSplitIsRepaired`、`TestEdgeTTSLive`）。
- 原生截图与控件树证据：
  - `build/ui-evidence/20261119-211646-grammar-news-light-sky`、`20261119-211648-grammar-tree-dark-mint`、`20261119-211649-grammar-light-sky`、`20261119-211650-writing-light-coral`、`20261119-211651-settings-light-sky`（exe `E86D3FC4330838D7…`）
  - `build/ui-evidence/20261119-211851-settings-light-violet`（修正「生词本」副标题单行收口后的最终 Go 二进制 `6A6250CD1AE5D437…`）

### 分发

- 源码提交：`9039831`
- 包名：`fastDictionary-v2026.11.19-r2-win64.zip`（`27,533,621 bytes`；内含 `fastDictionary.exe` `17,026,048 bytes`）
- SHA256：`B6C811AD10D7977D7F3036C026B4EEB37EED5A864E09EA5EADAC17154A9DD58D`

## 1.5.0 — 2026-11-19（MyGo v0.10.0 与全界面 UI/UX 体验升级）

### 变更

- **框架与无 WebView 构建升级**：`github.com/egoist/mygo` 升级至 `v0.10.0`，迁移自动化工具至 `plugins/automation/cmd/mygo-automation@v0.10.0`；`build.ps1`、`scripts/ui-evidence.ps1` 默认启用 `-tags mygo_nowebview`，应用版本升级至 `1.5.0`，关于页从 `debug.ReadBuildInfo()` 动态读取 MyGo 版本。
- **WCAG AA 对比度与设计系统收口**：调整深浅双主题次要/辅助文本色阶，升级 `mint`、`coral` 强调色对比度；`SettingCard` 统一构建器消除设置项底部双细线；清除高频率卡片冗余硬阴影与硬编码色彩；统一音标字体 `fontIPA`。
- **高频浮层与划词工具条优化**：
  - **长难句卡片**：移除重复角标，将「存入生词本」收拢进顶部紧凑标题栏避免长文溢出视口；主干提示栏支持多行完整展示；弹窗自动适配高度上限提升至 `640` DIP（工作区上限 `0.72`）。
  - **写作润色卡片**：改用行内 `ui.RichText` 混排替换三列布局，消除长改动串换行与挤压问题；暖珊瑚强调色下删去原文采用中性灰划线，避免与珊瑚新增文本双红冲突；保存文案全站统一为「存入生词本 / 已存入生词本」。
  - **划词胶囊与翻译底栏**：重绘三层句法树图标 `grammar.svg` 区分截图图标，将「截图翻译」移至已启用 AI 指令之后；引擎标注收敛到弹出底栏，腾出中部操作区空间。
- **主工作台、生词本与托盘修复**：
  - 侧边栏加入「工作台 / 常规」分隔线，划词状态点按 `Accent / Warning / TextMuted` 区分监听、暂停与仅快捷键；首页增加待复习卡片提醒及空态「快速试一试」示例与动态快捷键提示；修复首页保存后重复弹 Toast 问题。
  - 生词本改用 `SegmentedControlCompact`、中文搜索占位、合并 CSV / Anki / 网页版至「导出」菜单并在空库时禁用导出与补全，设置 `ListState.Key` 与行位移动画；修复自定义 AI 指令「恢复默认提示词」未同步到当前草稿，以及 `rebuildTray` 重写托盘菜单导致左键点击被劫持的问题。
  - 同步刷新 `docs/DESIGN.md`、`docs/screenshots/` 与 `README.md`。

### 验证

- `gofmt -w .` / `go vet ./...` / `go build -tags mygo_nowebview ./...` / `go test -v -count=1 ./...`：581 项顶层用例 + 353 项子测试全部通过（0 失败；8 项依赖外网/真实系统环境用例条件跳过）。
- 原生截图与控件树证据（基于最终 Go 源码二进制 `4EB48D0E83C565C2…` 采集并核对，随后仅刷新 `docs/screenshots/` 与 `README.md`）：
  - `build/ui-evidence/20261119-195414-home-light-sky`、`20261119-195416-home-dark-sky`
  - `build/ui-evidence/20261119-195515-grammar-light-sky`、`20261119-195517-grammar-dark-mint`
  - `build/ui-evidence/20261119-195518-writing-light-coral`、`20261119-195519-writing-dark-violet`
  - `build/ui-evidence/20261119-195520-settings-light-sky`、`20261119-195521-settings-dark-sky`、`20261119-195522-settings-light-violet`、`20261119-195523-settings-light-sky`
  - `build/ui-evidence/20261119-195524-chip-light-sky`、`20261119-195525-chip-dark-sky`

### 分发

- 源码提交：`11df1f7`
- 包名：`fastDictionary-v2026.11.19-win64.zip`（33,377,762 B）
- SHA256：`DA879D5A4C8E739C2C0B92BAD5A3C87409CA8AFAC72FBC32F12EC010269705F7`

## 1.4.11 — 2026-11-18（截图框选遮罩对齐 PowerToys · r1 分发包）

截图框选进入时只把桌面压暗 14%，要拖动到一定程度才到 35%。调查了 8 个主流
工具后发现，会压暗的那一档（Windows `Win+Shift+S`、Snipaste、微信、ShareX、
Flameshot）都是一进入就给足，PowerToys 的文字提取直接写死 40%；我们那个
13.7% 夹在中间，既没有形成“已进入截图模式”的信号，又让整个桌面发灰。

### 变更

- **整屏遮罩统一到 40%**：新增 `snipMaskAlpha = 102`，未按下时的整屏压暗从
  35/255 提到 102/255，拖动时框外从 90/255 也收到 102/255，与 PowerToys 文字
  提取的 `Color.FromArgb(102, Color.Black)` 一致。
- 选区内仍从快照贴回原亮度，2px 蓝色选框、十字光标、最小 10px 选取都不变；
  没有引入放大镜、尺寸读数或窗口吸附，PowerToys 同样没有。

### 验证

- `gofmt` / `go vet` / `go build` / `go test ./...`：851 项通过。
- 原生证据 `build/ui-evidence/20261118-151502-snip-overlay`（manifest 绑定
  提交 `c60eeec`、exe SHA256 `DA57D7DB…`）：发布版 exe 实测进入态整屏
  `dim/base=0.600`，拖动时框内 `drag/base=1.000`、框外 `drag/base=0.600`。
- 抓屏脚本必须是 per-monitor DPI aware。175% 缩放下，非 aware 进程的
  `BitBlt(GetDC(0))` 会拿到 DWM 虚拟化的旧帧，框内看起来也是暗的，不能用来
  判断这一项。

### 分发

- 源码提交：`c60eeec`
- 包名：`fastDictionary-v2026.11.18-win64.zip`（33,682,900 B）
- SHA256：`9726DAAE9415D5AD6BA0B5CFDA802C61413041C5A41DA8C686191F0DD5340E02`

## 1.4.10 — 2026-11-17（划词条窗口不再比胶囊大一分 · r7 分发包）

1.4.8 和 1.4.9 给划词窗口留了透明边距来装外投影。窗口一旦比胶囊大，
“胶囊之外”就成了这个窗口的一部分：任何一次窗口截图、任何一次合成路径
变化，看到的都是悬浮条背后多出一块底板。这个边距和投影都是当初为了让
悬浮条“浮起来”自己加的，需求里没有。

### 修复

- **窗口尺寸就是胶囊尺寸**：`chipWindowWidth`/`chipWindowHeight` 直接返回
  胶囊宽高，窗口从 213×60 DIP 回到 189×36 DIP。
- **删掉外投影**：`selIconView` 不再调用 `Shadow`，`chipShadows` 一并删除；
  胶囊靠 1px 描边和底色与页面区分。
- **删掉输入区**：窗口不再需要“边距区域点击穿透”，`SetInputRegion` 调用
  移除，窗口也不再被置为 layered。
- 胶囊定位、命中测试、悬停提示锚点同步去掉边距偏移。

### 验证

- `gofmt` / `go vet` / `go build` / `go test ./...`：851 项通过。
- 原生证据 `build/ui-evidence/20261117-111432-chip-light-sky`、
  `20261117-111447-chip-dark-sky`：截图中只有胶囊本身，没有底板。
- 桌面实拍：窗口矩形 331×64 物理像素（189×36 DIP @175%），胶囊外的
  像素与背景逐点一致。

### 分发

- 源码提交：`6e1766b`
- 包名：`fastDictionary-v2026.11.17-r7-win64.zip`（33,830,038 B）
- SHA256：`B8F5030D7647411A11615C475C78DA08601A962F3F1F240DF79C980126142833`

## 1.4.9 — 2026-11-17（划词条不再露出窗口边框与大块投影 · r6 分发包）

1.4.8 去掉角标关闭键后，把划词窗口的透明边距加到 26 DIP。Windows 11 会给
每个顶层窗口画一圈 1px 的 DWM 边框；窗口一大，这圈边框就变成一个 241×88
DIP 的圆角描边，加上 20px 模糊的投影，看起来像悬浮条下面垫了一整块半透明
面板。

### 修复

- **关掉划词窗口的 DWM 边框**：`clearChipFrame` 调用
  `DwmSetWindowAttribute(DWMWA_BORDER_COLOR, DWMWA_COLOR_NONE)`，每次显示
  胶囊时执行。Windows 10 不支持该属性，调用失败也不需要处理。
- **投影收紧**：`Shadow(0,6,20)` 改为 `Shadow(0,3,8)`，另保留
  `Shadow(0,1,2)` 的贴合阴影；投影侧向 8 DIP、下方 11 DIP，不再有悬浮条
  那么高的一片灰。
- **边距从 26 DIP 收回 12 DIP**：窗口回到 213×60 DIP，只保留装得下投影的
  透明边；胶囊位置、命中区和悬停提示的换算不变。

### 检查

- `gofmt` 无输出，`go vet ./...`、`go build ./...` 通过。
- `go test ./...` 通过（851 项）。
- 原生证据（浅色/深色各一份，manifest `git_commit=fa87858`、
  `git_dirty=false`，e2e exe SHA256 前缀 `C16FA2383DBF`）：
  `build/ui-evidence/20261117-033954-chip-light-sky/`、
  `build/ui-evidence/20261117-033958-chip-dark-sky/`。
  截图窗口 373×105 物理像素（213×60 DIP），控件树 6 个按钮位于 y=16，
  四周只剩胶囊投影，没有窗框或面板。
- 桌面实拍：同一位置隐藏胶囊前后对比，透明边距内的像素与背景一致；
  投影最外缘 alpha 在浅色为 0、深色为 1/255，没有被窗口边界裁出硬边。

### 发布

- 源码提交：`fa87858`。
- 分发包：`fastDictionary-v2026.11.17-r6-win64.zip`（33,836,143 B），
  SHA256 `0C9030646060CDC6F7F91C0CA9A7B68900FEA446686BC7E91D2D6C2791AF5FA7`。
- 程序已用新包重启：pid 24500，日志 build `2026-11-17T03:40`。

## 1.4.8 — 2026-11-17（划词条去掉角标关闭键 · r5 分发包）

划词条的关闭键原先是一个 18px 圆盘，圆心压在胶囊右上角，一半悬在胶囊外。
它既打破了胶囊的圆角轮廓，也逼着窗口只为上/右留 9px：胶囊左侧与底部的
投影被窗口边界裁掉，悬空的那一半更像贴错了位置。

### 修复

- **关闭键移除**：瞬时选区工具条不设关闭键，和 Google Docs、Notion、Medium
  的选区气泡一致；点击胶囊外任意位置、滚轮、Esc 或重新划词都会收起它，
  打开后的翻译卡片自带关闭。常驻的关闭入口因此不再重复出现。
- **对称阴影边距**：窗口四周改为 26 DIP 透明边距（实测大阴影侧向 20、
  上方 14、下方 25 DIP），两枚 painted shadow 完整落在窗口内，胶囊四周
  不再有一侧被裁平。
- **命中框原点修正**：按钮 box 是窗口坐标，旧代码按胶囊原点换算，纵向
  整体偏了原先角标的 9px 留白；改为窗口原点后，悬停提示与按钮一一对应。
- **悬停提示贴回胶囊**：提示锚点改用按钮顶边，不再以窗口顶边为基准；
  留白加大后仍保持约 4 DIP 的间距。

### 检查

- `gofmt` 无输出，`go vet ./...`、`go build ./...` 通过。
- `go test ./...` 通过（851 项；删除两条只针对角标关闭键的旧测试）。
- 原生证据（浅色/深色各一份，manifest `git_commit=96235dc`、
  `git_dirty=false`，e2e exe SHA256 前缀 `86D31D9F7F7E`）：
  `build/ui-evidence/20261117-032716-chip-light-sky/`、
  `build/ui-evidence/20261117-032723-chip-dark-sky/`。
  控件树只剩 6 个按钮（划词翻译、朗读、截图、长难句分析、写作改进、更多），
  窗口 241×88 DIP，胶囊在四边各内缩 26 DIP；截图确认右上角不再有圆盘。
- 证据脚本新增 `-View chip`，用隔离配置直接启动划词条并生成带 manifest 的
  截图、控件树与窗口列表。
- 悬停提示窗口实测 `(765,488 158x39)`，底边 527 对胶囊顶边 534（175%
  物理像素），约 4 DIP 间距，不再悬高。

### 发布

- 源码提交：`96235dc`。
- 分发包：`fastDictionary-v2026.11.17-r5-win64.zip`（33,833,687 B），
  SHA256 `EFC3001BE25668C6B8D2440830989A172D793408E742FCE11026F5F238D95402`。
- 程序已用新包重启：pid 40164，日志 build `2026-11-17T03:27`。

## 1.4.7 — 2026-11-17（浮窗底边不再裁切 · r4 分发包）

浮窗正文最后一行是操作栏，「AI 精翻」与「猜你想存」按钮的 1px（DIP）
底边框和两端圆角被正文 Scroll 的视口底边裁掉，看起来像描边缺了一段。
根因是窗口自适应把「内容比视口高 4 DIP 以内」和「下方多出空白」当成
同一种噪声一起忽略，最后一行正好停在视口外的 1 DIP 里，永远不会被修正。

### 修复

- **自适应改为不对称容差**：`autofitHeight` 遇到内容高于视口时向上取整
  撑开窗口，哪怕只差不到 1 DIP；只有内容比视口矮时才保留 4 DIP 死区，
  吸收窗口整数高度与布局小数之间的取整抖动。窗口只向覆盖内容的方向
  收敛，不会再停在「差一点」的状态。
- 复现条件：460 宽、示例译文下测得 `content=165.00`、`viewport=164.00`、
  `delta=1.00`；旧逻辑判为死区，按钮底边框与圆角被裁平。修复后同一状态
  下窗口增高到视口包住内容，原生截图中底边与圆角完整。

### 检查

- `gofmt` 无输出，`go vet ./...`、`go build ./...` 通过。
- `go test ./...` 通过（853 项）。
- 原生证据：`build/ui-evidence/20261117-024756-popup-translate-light-sky/`
  （manifest `git_commit=b4b983c`、`git_dirty=false`、浅色 sky、460 宽，
  e2e exe SHA256 前缀 `98D7E61D89DD`）。对比修复前截图：按钮填充直接
  接到画布；修复后在 `(600,505)` 一行出现 `AccentRing` 边框色，下一行
  才是画布，随后是分隔线。

### 发布

- 源码提交：`b4b983c`。
- 分发包：`fastDictionary-v2026.11.17-r4-win64.zip`（33,835,232 B），
  SHA256 `E84F4EB086C4920E6CAF0E0CF4D7C8FC8B5C7246755F307C9510705EAA95AA22`。
- 程序已用新包重启：pid 25408，日志 build `2026-11-17T02:48`。

## 1.4.6 — 2026-11-17（工程契约与返工根因收口 · r3 分发包）

这一版不再逐条修补界面症状，而是把最近四天反复返工的边界收口成可执行
契约：颜色角色、模型协议、验证证据和发布批次各有唯一真相与自动检查。
用户能直接看到的变化是：长难句从句徽章不再断成“宾 / 从”两半，小字对
比度达到 4.5:1；暗色「语法难点」说明文字不再过灰；旧版 V3 长难句指令
迁移时，设置页的输出字段也同步升级。

### 修复

- **从句徽章不再断行**：内联 `RichText` 会在任意两个汉字之间断行，两个
  字的从句标签因此被拆到两行。徽章内加入 U+2060 WORD JOINER，标签保
  持一个整体；徽章文字按明暗分别混入正文墨色/白色，四套强调色下都通
  过 10px 小字对比度。
- **从句色板改为具名结构**：`grammarClausePalette` 从 `grammar.go` 移入
  `theme.go`，返回值改为 `grammarClauseColors{wash, badgeBg, badgeText}`。
  1.4.5 的 30% 徽章色误铺整段从句，正是调用点取错位置返回值；具名字段
  让同类错误无法再写出来。
- **语法难点彻底中性**：新增 `grammarDifficultyPalette`，卡面、标题、
  胶囊、圆点、说明各归语义角色；测试禁止难点色等于 `Warning`/`Danger`。
  11px 说明从 `TextMuted` 改为 `TextSecondary`，暗色下不再低于 4.5:1。
- **旧 V3 指令迁移补齐输出字段**：提示词从 V3 升级到 V4 时，
  `OutputSchema` 同步从 `segments/clauses/translation` 升级为
  `segments/clauses/difficulties/translation`；用户自己配的 V4 提示词
  与 schema 不受影响，迁移保持幂等。

### 工程

- 新增 `docs/RETROSPECTIVE_2026-11.md`：复盘 11-14 至 11-17 的 60 个提交、
  24 个分发包与 16 个仍标 `1.1.0` 的发布，归因到设计、模型协议、构建
  验证、操作结果四个边界的“两份真相”，而不是继续统计症状。
- 新增 `docs/ENGINEERING_CONTRACT.md`：边界唯一真相、设计角色、协议成
  对升级、结果后置条件、证据身份与批量发布的具体检查。
- 新增 `.claude/skills/fastdictionary-ui-verify/SKILL.md` 与
  `scripts/ui-evidence.ps1`：隔离 `%APPDATA%\fastDictionary-uiverify` 与
  独立 exe，抓原生截图、控件树和 `manifest.json`（commit / exe SHA256 /
  配置 / 主题 / 强调色），避免截到旧进程、旧配置或另一套主题。
- 新增 `theme_contract_test.go` 与 `grammar_protocol_test.go`：四套强调色
  × 明暗的对比度与角色契约；错序分段、伪造主句、半截从句、整段改写与
  V2/V3/旧 `annotations` 指令迁移 fixture。
- `AGENTS.md` 改为按已验证类别批量出包；纯文档、测试、脚本且不改变二
  进制行为时不再重新出包，减少“每个微修复一个包”的重复成本。

### 检查

- `gofmt -l .` 无输出，`go vet ./...`、`go build ./...` 通过。
- `go test ./...` 通过（853 项）。
- 原生证据：语法卡四套强调色 × 明暗共 8 份，写作卡浅色、工作台浅色、
  通用设置暗色薄荷各 1 份；manifest 均为 `git_commit=06e2b96`、
  `git_dirty=false`，e2e exe SHA256 前缀 `235B7EB399E79933`。
- 控件树确认空输入「翻译」按钮为 `disabled` 且无 `press`；长难句卡的
  「只看主干 / 断句 / 保存到长难句本」均可见、可聚焦。

### 发布

- 源码提交：`06e2b96`。
- 分发包：`fastDictionary-v2026.11.17-r3-win64.zip`（33,833,406 B），
  SHA256 `426373E392DDB8DC7366B0D77EA2FB24FD0B3BAF95D552B507D6D0FD3AA3A76A`。
- 程序已用新包重启：pid 19748，日志 build `2026-11-17T01:47`。

## 1.4.5 — 2026-11-17（长难句配色重做与全局配色收敛 · r2 分发包）

这一版按反馈重做长难句卡的配色：去掉“语法难点”里的琥珀棕，把从句
内容从灰字提到正文墨色，恢复按从句类型分层的淡色底，并收敛写作批改、
主题色样本、快捷键预设和禁用按钮的用色。

### 改进

- **长难句阅读纸改中性**：原文区从主题柔底改为 `SurfaceHover` +
  `BorderSubtle`，从句淡色块不再叠在第二层主题色上；提示条改白底中性
  描边，只在句首保留一个主题色圆点。
- **从句色块与徽章分层**：修复分段误用徽章底色（30%）的问题，恢复
  状从 11% / 定从·同位 14% / 宾从·主从·表从 17% 的三段色深；徽章
  9px/700 改为 10px/600，底色 30%，文字用深一档 `AccentPress`。
  从句内主干文字用 `Text`，只有修饰语降为 `TextSecondary`。
- **语法难点不再像警告**：去掉 `Warning` 琥珀标题与胶囊，改为中性卡面
  + info 图标 + 4px 主题色圆点 + 白底中性标题胶囊。
- **写作批改降刺激**：删除标记由高饱和纯红改为 `Danger` 混入
  `TextSecondary`（浅色 28% / 深色 18%），新增标记用 `AccentPress`，
  字重 700→600。
- **禁用主按钮**：空输入时改为 `SurfaceHover` + `BorderSubtle` +
  `TextDisabled`，关闭框架自动半透明，不再出现淡色主题底 + 白字。
- **主题色样本**：28px 圆点，选中态 2px `TextSecondary` 圆环 + 对勾，
  未选中 1px `BorderCtrl`，去掉近黑粗环。
- **快捷键推荐预设**：由整行实心主题色改为 `AccentSoft` + `AccentRing`
  + `AccentPress` 的柔和推荐样式。
- **Danger 语义**：浅色 `#DC2626` → `#B42318`，深色 `#F87171` →
  `#F97066`。
- 同步更新 `docs/DESIGN.md` 的长难句、写作卡、按钮与语义色契约。

### 检查

- `gofmt`、`go vet ./...`、`go build ./...` 通过。
- `go test ./...` 通过（843 项）。
- 真实原生窗口截图：浅色长难句卡、写作卡、通用设置（主题样本）、
  快捷键页、空输入工作台；深色长难句卡、写作卡与工作台（mint 主题，
  临时配置验证后已删除）。
- `mygo-automation` 真实控件树：长难句卡的“只看主干 / 断句 / 保存”按钮、
  空输入“翻译”按钮的 `disabled` 状态；自动化截图为原生
  DirectComposition 渲染。

### 发布

- 源码提交：`1bbb708`。
- 分发包：`fastDictionary-v2026.11.17-r2-win64.zip`（33,819,864 B），
  SHA256 `E467FE2C839292AE87EA38DED0D1DA467B486DD276FE55765FE790BAD93D97F3`。
- 桌面与开始菜单快捷方式已校正到 `fastDictionary.exe`。

## 1.4.4 — 2026-11-17（角落关闭键与长难句错序回填 · 分发包）

这一版把划词条的关闭键改成窗口内常驻的原生按钮，不再依赖悬停或独立
flyout；同时修掉长难句模型分段顺序错位时整卡退回「原句 + 译文」的问题。

### 修复

- **关闭键常驻右上角**：关闭键是 18px 圆形按钮，圆心落在胶囊右上角，
  一半在胶囊外。划词窗口向上、向右各留 9px 透明边，并把这些区域设为
  可点击；窗口其余透明处继续点击穿透。关闭键不再随「更多」按钮出现或
  消失，也不占行宽、不遮住圆点。点击只收起胶囊，不改变选区。
- **长难句错序分段回填**：模型偶尔把 `will visit` 放到 `first` 前面，
  或把破折号、引号换成别的写法，旧的逐字符对齐会拒绝整份结果。新增
  词元级模糊对齐：按词元把原文映射回模型分段，再按原文顺序输出连续
  区间，原文覆盖完整，仍只使用原文文字，不采用模型改写后的词。
- **过滤伪造主句**：模型把主句也列进 `clauses`（`type` 含「主句」）时，
  不再给整句刷从句底色；该条从句被丢弃，子从句重新挂到根。
- **从句底色连续**：模型只标出从句开头几个词时，把未闭合的从句延续到
  后续非主干、非标点分段，直到主干或句末，色块不再半途而废。

### 检查

- `gofmt -l .`、`go vet ./...`、`go build ./...` 均通过。
- `go test ./...` 通过（843 项）。
- 真实模型响应留档验证：Trump 长句解析为 `structured`，16 段、2 处从句，
  分段拼接与原文完全一致；`before jetting ...` 与 `where he will hold ...`
  各自连续着色，主干不着色。
- 视觉：`ui.Tester` 浅色/深色状态条；真实原生窗口截图确认关闭键完整显示。
- 原生交互：`mygo-automation` 在真实划词窗口的胶囊外悬空区
  （窗口坐标 195,3）按下并抬起，关闭键命中，窗口随即隐藏。

### 发布

- 源码提交：`fea137b`。
- 分发包：`fastDictionary-v2026.11.17-win64.zip`（33,814,881 B），
  SHA256 `111331688AADB416EA86B69548B04B25B10F885C2C202EA482E62AE8AD8E95D1`。
- 桌面与开始菜单快捷方式已校正到 `fastDictionary.exe`。

## 1.4.3 — 2026-11-16（整段长难句与关闭键修复 · r6 分发包）

这一版按反馈重做划词长难句卡：一次选中整段，卡片一次返回全部句子的结构
分析，不再逐句翻页；从句色块收口到当前主题色，跟着浅蓝主题走。

### 改进

- **整段一次分析**：卡片只发一次模型请求。`grammarAnalysisText` 把选区里
  的硬换行重排、句子以单空格连接，请求、缓存、机器译文预填、朗读和生词本
  保存都使用同一份整段文本。去掉「第 1 / 3 句」分页器和上下句按钮，卡片
  头部改为显示「3 句 · 3 处从句」。
- **结构更细**：V4 指令要求每句的主语、谓语、宾语/表语、引导词、从句和
  修饰短语分别成段，引导词不得吞掉整个从句。真实模型探针一次返回约
  11~13 段/句，而不是整句或整个从句一段。
- **同色系从句底色**：从句底色只取当前主题 Accent，按宾从/主从/表从 16%、
  定从/同位 13%、状从 10% 的同一色深区分；不再用紫/橙/绿三套色相，浅蓝
  主题下更统一。卡片内原文区改用主题柔和底与柔边框。
- **划词关闭键常驻**：鼠标停在划词条任意按钮上时，右上角关闭键都保持可见，
  不再只跟着三个点按钮出现；点击仍只收起胶囊，不改变选区。

### 兼容

- 旧版 V1/V2/V3 与 `annotations` 格式的长难句指令会在启动时自动迁移到
  V4；用户改过的自定义指令不动。真实配置启动后 `system_prompt` 已迁移为
  V4（1385 字符，`v4=true`、`v3=false`）。

### 检查

- `gofmt -l .`、`go vet ./...`、`go build ./...` 均通过。
- `go test ./...` 通过（843 项）。
- 真实模型探针：MiniMax-M3.1-Flash + V4 对两句话返回 structured，23 段、
  4 处从句（约 102 秒）；deepseek-v4.1-flash + V4 对三句话返回 structured，
  39 段、3 处从句（约 7 秒）。响应时间取决于模型。
- 视觉：`ui.Tester` 用真实主题渲染整段卡片，浅色与深色各检查一次。

### 发布

- 源码提交：`b4988a0`。
- 分发包：`fastDictionary-v2026.11.16-r6-win64.zip`（33,809,292 B），
  SHA256 `606840D61B4D22BF2F970EECAEBD982A7D3381DA51EAC893350F91B0A2A177CE`。
- 桌面与开始菜单快捷方式已校正到 `fastDictionary.exe`。

## 1.4.2 — 2026-11-16（长难句旧指令迁移 · r5 分发包）

这一版修长难句卡退化成“原句 + 译文”的问题：模型返回了从句标注，但保
存的长难句指令仍是旧版 `annotations` 格式，新版解析器只认 `segments`，
于是标注被整段丢掉，分段颜色和句内成分自然都不见了。

### 修复

- **旧版长难句指令自动升级**：`ensureDefaultActions` 现在识别输出
  `annotations` 的旧指令（含 `"annotations"`、不含 `"segments"`、含
  `"translation"`），一次性迁移到 V3 分段指令，并保留仍在使用 V3 的
  自定义指令。迁移后模型重新返回 `segments`、`clauses`、
  `difficulties`，卡片恢复主干加粗、从句底色/徽章、悬停聚焦和
  「只看主干 / 断句」开关。
- 已用当前配置的 `minimax-code/MiniMax-M3.1-Flash` 实测：同一句在 V3
  指令下返回完整 `segments`；真实配置启动后已从旧指令迁移为 1230 字符
  的 V3 指令。

### 说明

- 多句选中仍按句分页，一次只分析一句：这是为了避免不同句子的从句混在
  同一张卡片里，也让单次模型请求更短。截图里的“第 1 / 2 句”说明选区
  本身包含两句，第二句在下一页，不是本周新丢的功能。
- 这次没有改渲染器或分句器，只修了“指令格式与解析器不一致”的入口。

### 检查

- `gofmt -l .`、`go vet ./...`、`go build ./...` 均通过。
- `go test ./...` 通过（844 项）。
- 真实模型探针：MiniMax-M3.1-Flash + V3 指令返回 `segments`；旧配置
  迁移后 `system_prompt` 为 V3，`has_segments=true`、`has_annotations=false`。

### 发布

- 源码提交：`aea4c0c`。
- 分发包：`fastDictionary-v2026.11.16-r5-win64.zip`（33,807,742 B），
  SHA256 `D37841639EBAC2EE5737EAF2F2A6572E7DA2A5CB8BD08637458CB357EFCFC32D`。
- 桌面与开始菜单快捷方式已校正到 `fastDictionary.exe`。

## 1.4.1 — 2026-11-16（钉住与词典显示修复 · r4 分发包）

这一版修两处显示问题：固定窗口按钮不再变成一整块主题色，单词释义也不
再被 Google 词典里一个生僻义项盖掉。

### 修复

- **钉住按钮**：之前选中态调用 `Selected(true)`，MyGo 会把背景强制刷成
  主题色，图标又用同色，结果整块蓝、图标看不见。现在只把钉子图标染成
  主题色并换成实心钉形，背景保持透明；悬停显示中性底，选中语义仍保留给
  辅助技术。
- **词典释义优先级**：主窗口和划词浮窗同时请求有道词典与 Google 词典，
  原逻辑优先渲染 Google 词条。Google 对 `resilient` 只返回「仡」这类单个
  生僻义项时，会把有道完整的「对困境有承受力的，有复原力的；有弹性的」
  整段盖掉。现在改为有道释义优先，Google 仅在有道缺失时兜底。
- 主窗口在只有 Google 词典数据时补显音标，与浮窗保持一致。

### 说明

- 当前释义来自有道词典接口与 Google 词典接口，不内置离线词库；界面上的
  「微软 / 谷歌 / 腾讯」只标识译文引擎。内置离线词典的取舍见本次回复，
  暂未引入新依赖。

### 检查

- `gofmt -l .`、`go vet ./...`、`go build ./...` 均通过。
- `go test ./...` 通过（844 项）。
- 实际查词 `resilient` 已显示完整有道释义；钉住状态在真实窗口中核验为
  蓝色实心钉图标、无实心色块。

### 发布

- 源码提交：`571dc41`。
- 分发包：`fastDictionary-v2026.11.16-r4-win64.zip`（33,806,398 B），
  SHA256 `CA3450A5DEC3C3ADB7DFB36EE0F8D49017E0AA7F4639C09188837468168B50BB`。
- 桌面与开始菜单快捷方式已校正到 `fastDictionary.exe`。

## 1.4.0 — 2026-11-16（长难句重构 · r3 分发包）

这一版重做长难句分析：模型不再输出位置偏移量，而是把原句切成首尾相接的
连续片段；Go 侧校验所有片段拼接后必须与原文一致，卡片再按片段逐段排版。

### 数据协议

- 新结果结构改为扁平 `segments`：每段带原文 `text`、语法角色、是否主干、
  是否在段前断句、所属从句和可选的短注释。另用扁平 `clauses` 描述从句的
  父子关系、类型、短标签和修饰目标，`difficulties` 最多三条。
- 模型只负责切分和标注，不计算字符下标。所有 `segments[].text` 依次拼接
  必须等于原句；Go 比对非空白字符后，可自动修复纯空白差异（补回丢失的
  空格），其余错位则放弃结构化卡片，先显示原句和译文，并给出重试提示。
- 译文兼容模型偶尔返回的字符串数组，解析时统一拍平为一段。

### 提示词与输入

- 系统提示词升级到 V3：要求按短语/意群切分（整句通常 8–16 段），主干只
  标主句，从句用固定 ID 挂在主句或上层从句下，断句标记控制在 3–7 处，
  每段注释不超过 18 字。
- 旧配置里未被用户改过的 V2 提示词与旧输出字段会自动迁移到 V3；用户自己
  写过的提示词保持不动。默认输出字段改为 `segments`、`clauses`、
  `difficulties`、`translation`。
- 英文段落内的 OCR 硬换行先合并再分句，空行仍作为段落边界，避免一句被
  拆成多句。

### 卡片视觉

- 句子改为单一的 `RichText` 容器，每个片段一个内联元素：主干用正文墨色
  加粗，主谓语再用主题色和一条细下划线标出，修饰语降为灰色；从句使用约
  10% 透明度的主题色底块和微型徽章，不再叠六色下划线。
- 悬停任一片段时，其余文字、斜杠和徽章降到 35% 不透明度，顶部说明栏同步
  显示该段的角色、从句类型和注释；移开后恢复。
- 句子下方保留一行提示栏，默认显示主干摘要，悬停时切换为当前片段说明。
- 「只看主干」把从句折叠成 `[宾从 …]` 形式，保留断句斜杠与原有空格；
  「断句」在片段边界插入斜杠。两个开关只影响当前卡片。
- 译文左侧增加主题色竖条；语法难点压缩为最多三行标题加说明。复制句子时
  徽章和斜杠不进入选区。
- 删除旧的角色筛选、悬停知识卡和手绘下划线渲染器，减少卡片上的重复信息。

### 检查

- `gofmt -l .`、`go vet ./...`、`go build ./...` 均通过。
- `go test ./...` 通过（844 项）。
- 已用真实模型跑通一次完整分析，确认新协议可解析、卡片可渲染。

### 发布

- 源码提交：`c100674`。
- 分发包：`fastDictionary-v2026.11.16-r3-win64.zip`（33,805,521 B），
  SHA256 `9C40DD31FCDC9F0B182AE63C026B89F9ED1B3B31581044886CD0875B442E1E68`。
- 桌面与开始菜单快捷方式已校正到 `fastDictionary.exe`。

## 1.3.0 — 2026-11-16（晴空微蓝 · r2 分发包）

这一版把整套视觉从纸墨系统切换为「晴空微蓝」：冷白通透的表面、四套一眼可分
的主题色，以及跟随主题联动的原文区淡色底。设置页、词卡、长难句、写作卡和
划词悬浮条同步换色。

### 视觉系统

- **浅色表面**：窗口底 `#F7F9FC`、卡片 `#FFFFFF`、悬停 `#F1F5F9`、细描边
  `#E5EAF2`；文字阶梯 `#0F172A` / `#475569` / `#64748B`。
- **深色表面**：窗口底 `#111622`、卡片 `#192030`、细描边 `#263147`；文字
  `#F1F5F9` / `#94A3B8` / `#64748B`。
- **四套主题色**：晴空蓝（默认 `#2563EB`）、薄荷青 `#0D9488`、薰衣紫
  `#7C3AED`、暖珊瑚 `#EA580C`，深色各有一套亮色取值。
- **联动微底**：切换主题会同时改变 `AccentSoftBg` 原文区/选中胶囊底色与
  `SoftBorder` 焦点边框，不再只换按钮颜色。
- **旧配置兼容**：`slate`/`indigo`/`graphite` 归入晴空蓝，`plum` 归入薰衣紫。

### 长难句

- 放弃六色下划线与多种线型：主干加粗 `#0F172A`，谓语核心用当前主题色和
  一条极细柔和底线，修饰语降灰 `#64748B`。
- 从句只用 10% 透明度的主题色柔和圆角底块 + 微型徽章区分；嵌套从句按覆盖
  范围并集连续着色，不再把内部空隙误判成结尾。

### 反馈与组件

- 复制成功的图标在 2 秒内换成青绿 `#10B981` 小勾，随后恢复；不弹顶部绿色
  横幅。保存失败仍只用陶红文字说明。
- 主按钮、保存按钮改用当前主题色；写作卡的删除/新增分别用陶红与主题色。
- 划词悬浮条改为冷白 / 深海蓝表面，图标墨色与主题主图标同步更新。
- `docs/DESIGN.md` 整份重写为「晴空微蓝设计系统」，旧纸墨规范作废。

### 发布

- 源码提交：`0fb7c63`。
- 分发包：`fastDictionary-v2026.11.16-r2-win64.zip`（33,823,962 B），
  SHA256 `ED775A9EF3B445E02B77E96AC60E368DEA51CB479ED5140ACEE8395E2B71D84E`。
- `go test ./...` 通过（846 项）。
- 桌面与开始菜单快捷方式已校正到 `fastDictionary.exe`。

## 1.2.0 — 2026-11-16（r6 构建）

这一版重做了整个配色系统：界面回到中性纸面与墨色，成功状态不再占用绿色；
同时加入四套可选主题色，保存和复制也不再弹重复通知。

### 视觉重做

- **纸墨色板**：浅色底改为 `#F2F2EF` 纸面、深色底 `#121316`，卡片与文字使用
  中性墨阶；原文条、提示卡、写作卡不再有浅蓝、浅绿或琥珀底色。
- **成功不再用绿色**：「已保存」改为 12px 中性勾 + 11px `TextMuted` 文字，无
  底色、无描边；写作卡、长难句卡、生词本、工作台共用这一状态。
- **删掉重复通知**：保存成功不再在卡片顶部弹绿色横幅，复制成功也不再弹浅蓝
  横幅。复制图标在 3 秒内换成勾，提示改为「译文已复制」；保存按钮直接变成
  「已保存」。只有保存失败仍显示一行陶红原因。
- **语义色收口**：危险色陶红 `#A34A3E` / `#D98B80`，警告色赭石 `#8A6A3A` /
  `#D2B078`，只染文字与图标，不再用整块底色。
- **中性悬浮条**：划词条从冰蓝底改为纸白 / 石墨底，只有主图标使用强调色。
- **划词胶囊关闭按钮**：最右侧新增 20px 圆形 X，28px 命中区，与「更多」之间用发丝线分隔；点击只收起胶囊，不改变选区。
- **CEFR 徽章**：去掉绿/蓝/紫三色，改用中性底色和墨阶区分难度。
- **写作卡**：改后版本保持中性纸面，删除用陶红、新增用当前强调色；修复「得体」
  标签被挤成两行的问题。
- **长难句**：卡面保持中性，六个语法角色仍用低饱和功能色和不同线型区分；修复
  单词之间空格丢失、句子粘成一串的问题。
- **卡片节奏**：词卡、语法卡、写作卡的内边距统一到 12 / 16 DIP，间距统一到
  8 DIP，长卡片的保存按钮不再被挤到可视区外。

### 主题色

- 设置 → 通用 → 主题色新增四个选项：**黛青（默认）/ 靛蓝 / 紫檀 / 石墨**。
  浅色与深色各有一套取值，只影响焦点、链接、选中态、开关、滑块和主交互按钮。
- 主题色写入 `accent_theme`，旧配置没有该字段时回落到黛青。
- 不再跟随 Windows 系统强调色：系统色可能是荧光绿或高饱和蓝，会破坏纸面。
- 设置页每个色块都有可访问名称与 tooltip，右侧显示当前主题色名称。

### 设计规范

- `docs/DESIGN.md` 整份重写为「纸墨设计系统」，记录新的纸面/墨阶、四套主题色、
  组件契约、禁止项和验证方法。
- 明确禁用：绿色成功态、琥珀保存按钮、金书签、浅蓝原文条、重复成功通知、
  跟随系统强调色。

### 发布

- 源码提交：`0e2f96a`（划词胶囊关闭按钮；配色重做 `dcc0f4e`，主题色文档 `f25daaf`）。
- 分发包：`fastDictionary-v2026.11.16-win64.zip`（33,820,460 B），
  SHA256 `68C99290E8C20F943C7BF8EAB98FBC33DB795CB49463A500CB004FDE4A905637`。
- `go test ./...` 通过（819 项）。
- 桌面与开始菜单快捷方式均已校正，程序已用新构建重启。

## 1.1.0 — 2026-11-16（r5 构建）

这一版处理划词与截图卡片的排版：段落之间不再用一个完整空行撑高度，原文和
译文可以按「紧凑 / 智能 / 保留换行」三档显示。

### 新增

- **排版三档**：设置 → 翻译 → 原文与译文排版。紧凑把全部内容并成一段，浮窗
  最矮；智能合并段内折行、保留段落间隔；保留换行按原文或截图的每次换行显示，
  适合代码、列表和逐行对照。旧配置没有这项时按智能处理。
- **卡片内快速切换**：译文下方的段落标记图标（¶）可直接切换三档并保存。机器
  译文按新排版重新取一次结果；AI 精翻的结果就地重排，不重新请求模型。
- **段落间距渲染**：原文框与译文按空行拆成段落，段间用 8 DIP 间距绘制，
  `\n\n` 不再占一整行；复制的文本仍保留原始空行。
- **收起态原文预览压成一段**：折叠的原文框先合并段落再截断，三段落推文不会
  在预览里留下空带。

### 视觉收口

- **保存按钮去掉琥珀棕**：改成中性墨色主按钮，浅色主题近黑、深色主题近白，
  图标与文字使用同一个前景色；hover / 按下各自再深一档。保存成功后的状态
  改为安静的描边胶囊，不再和主按钮抢视线。
- **语义色降饱和**：成功改为低饱和松绿，危险改为陶红，警告改为赭石；成功
  提示、复制确认和监听状态点不再出现荧光绿。提示条与「记忆技巧」卡改用冷
  灰蓝微底，不再用大面积琥珀。
- **写作卡去色块**：「改后版本」从整块浅绿改为中性蓝灰卡；批注的原句/改写
  使用陶红/松绿，分类标签回归中性描边，红绿只保留在真正需要对照的字上。
- **长难句标注**：六类语法角色换成低饱和的青、蓝、梅、紫、橄榄、陶土色，
  保留线型区分，不再用高饱和色块。
- **图标按钮统一**：静止用 TextSec，hover 用 SurfaceHover，选中态用
  AccentSoft；发音按钮去掉框架默认描边，排版按钮改用段落标记图标，避免和
  「更多」菜单混淆。
- **辅助文字对比度**：暗色 Muted 文字从 `#64748B` 提到 `#8895A7`（在 SurfaceElev
  上 4.67:1），浅色改为 `#5B697A`；语法卡的弱化词同步加深，小字不再掉到 4.5:1
  以下。
- **图标状态语义**：图标按钮通过 `.Selected(active)` 暴露选中态，键盘焦点仍由
  框架焦点环承担；设置页、写作页、词卡和浮窗共用同一套按钮状态。
- **设计规范同步**：`docs/DESIGN.md` 更新为新色板与排版契约，明确禁用大面积
  浅绿、荧光绿、琥珀保存按钮和金书签填充，防止旧配色回潮。

### 发布

- 源码提交：`5aa4108`（最终视觉与设计规范提交；视觉收口提交为 `386912f`，
  排版功能提交为 `cebecab`）。
- 分发包：`fastDictionary-v2026.11.16-win64.zip`（33,815,012 B），
  SHA256 `A318BBF8AA0B158A46B19A6017C5CDB9EF26576574C95E57782F15DBA095C2A5`。
- `go test ./...` 通过（844 项）。
- 桌面与开始菜单快捷方式均已校正，程序已用新构建重启。

## 1.1.0 — 2026-11-15（r4 构建）

这一版没有新功能，只把划词链路上几处拖累手感的缺陷、两处并发问题和一批视觉
不一致收口。全部条目来自一次源码级审查。

### 修复

- **悬浮条四角露出方角**：`CreateRoundRectRgn` 收的是圆角椭圆的宽高，不是半径。
  原来传 11 得到的是 5.5 DIP 的物理圆角，与内层 `.Radius(11)` 的药丸对不上，
  四个角各漏一条缝。现在传 22。
- **提示牌扫过按钮缝隙时闪灭**：按钮之间 2px 的 `chipRowGap` 命中不到任何按钮，
  提示牌随即 `Hide()`。现在两侧各放半格容差，横向扫一排按钮不再闪。
- **三击选整段被吞**：三击的第 2 击已经在同一个像素弹出过单词卡，第 3 击落在
  1 秒同点冷却窗口里，被当成「重复手势」丢掉。新增 `gestureTripleClick`，只对
  这一种手势跳过冷却，记录照旧。
- **窗口下半屏时弹窗越缩越远**：光标在下半屏时弹窗向上翻转，但后续高度自适应
  仍然顶边固定、向下伸缩——变矮就远离光标，变高就压回原文上。现在上翻时按
  底边锚定伸缩，用户一拖动窗口即解除锚定。
- **猜你想存的复选框数据竞争**：`snap()` 对 `a.notes` 只做切片头浅拷贝，视图把
  `&s.notes[i].Checked` 直接交给复选框原地写，与 `dismissNoteWord` 复用同一数组。
  现在快照深拷贝，勾选经 `setNoteChecked` 在锁内回写。
- **「更多」飞菜单点击可能失效**：点击菜单会触发 `hideSelIcon`，只要那里改成真正
  关闭窗口，菜单项就点不动。现在按主线程缓存的 DIP 矩形豁免菜单内的点击与
  滚轮，并在三项导航里主动收起悬浮条；菜单矩形在 `OnShow` 时记录，不在钩子
  线程上同步等主线程。
- **主窗口复制译文没有提示**：文案写进了 `actionSavedMsg`，但没触发重绘，提示要
  等到下一次指针移动才出现，像死按钮。
- **主窗口单引擎回显原文没有兜底**：弹窗有 `pickEchoAnswer`，主窗口没有，同一个
  词两处结果不一致。
- **生词本操作行在 700px 窄窗溢出**：一行六个按钮加撤销条冲出右边界，改成换行。
- **重聚焦主窗口会冲掉现场**：每次点托盘都清掉展开的词条和没保存的快捷键草稿。
  现在只清两步删除确认（`resetVocabularyConfirmations`），展开态和草稿保留。
- **快捷键页有个完全重复的按钮**：「恢复默认：Alt+D/Alt+C/Alt+Q」与第一个预设、
  以及下方「恢复默认」三处等价，删掉一个。

### 性能

- **UIA 取词改为常驻 COM worker**：原来每次划词都新建线程、`LockOSThread`、
  `CoInitializeEx`、`CoCreateInstance`，几十毫秒一步不少；provider 卡住时那条
  锁定线程永久泄漏。现在常驻一个 worker 复用 `IUIAutomation`，超时即退休，
  8 秒冷却、僵尸线程封顶 4 条，另加 `doneCh` 让 worker 意外退出时立刻放行调用方。
  `ElementFromPoint` 同样过滤本进程，自己的弹窗不会再被当成取词目标。
- **流式回答 O(N²)**：`a.aiText += chunk` 在锁内逐片拼接，长回答越写越慢。改成
  `strings.Builder` 累积，只在 40ms 节拍发布快照。
- **截图框选闪烁**：叠加层直接画在窗口 DC 上，暗化带和边框会先于底图到达屏幕。
  现在合成到后台缓冲 DC 再一次性 BitBlt，并让 `WM_ERASEBKGND` 直接返回 1（没有
  需要擦的背景）。
- **截图到 OCR 的落盘等待**：临时 PNG 只为读回一次，改用 `png.BestSpeed`。
- **剪贴板轮询固定 15ms**：原生应用 3–6ms 就回，改成 3→5→8→15ms 渐进步进；
  修饰键等待从 8ms 收到 4ms。
- 弹窗开窗由 `SetSize` + `SetPosition` 两次移动合并为一次 `SetBounds`；悬浮条
  窗口样式没变时不再重复 `SetWindowPos` 并重建裁切区域。

### 交互与设计系统

- 弹窗新增 `Ctrl+Shift+C`（复制当前主结果）、`Ctrl+L`（朗读外文）、`Ctrl+P`
  （置顶）。置顶走与按钮同一个 `togglePopupPin`，尊重「全局总是置顶」。
- 生词复习补全键盘流：`Space`/`Enter` 翻牌、`1`/`2`/`3` 评分、`R` 朗读。
- 滚轮滚动时收起悬浮条（原来只有点击和打字会收）。
- 「保存到生词本」按钮的琥珀底从 `#EAB308`（亮）/`#CA8A04`（暗）统一加深为
  `#B45309`：旧配色配白字的对比度只有 1.9:1 和 2.9:1，两套主题都远低于 AA，
  现在是 5.0:1。词卡、生词本、复习页的硬编码 `#FFFFFF` 一并改用 `t.AccentText`。
- 词卡、生词本、复习页里的 Emoji 换成 `icons.go` 的 Lucide 图标（💡/💬/📥/📊/
  📇/🌐/🎉）；新增 `TestCleanedCardsHaveNoEmoji` 把这三个文件钉在 Emoji 黑名单里。

### 发布

- 源码提交：`3c074dae470d4a951a83c3835f2b306710daf9f0`（`3c074da`）。
- 分发包：`fastDictionary-v2026.11.15-r4-win64.zip`（33,794,825 B），
  SHA256 `7EE4C44A300887E81F44693EEBF5C3BD2EBCE215C7B32773C6834EC12347D622`。
- `go test ./...` 通过（844 项），`go test -race ./...` 通过（844 项）。
- 桌面与开始菜单快捷方式均已校正，程序已用新构建重启。

## 1.1.0 — 2026-11-15（r3 构建）

### 修复

- **收起「猜你想存」不再留下空白，也不再裁掉译文**：旧的 `autofitDecision`
  把高度修正的方向反转当成两高度震荡，一反转就锁死。用户折叠面板时内容突然
  变矮，delta 从正变负，于是被判成震荡：窗口停在展开时的高度，下方留一整块
  空白；再点一次又压到 410，视口只剩 159，译文与按钮被裁。日志里能看到
  280ms 内 23 次重复的 `delta=+141.5`（窗口已到 580 上限无法应用，却每帧
  重试），随后在 580 和 294 之间来回跳。
- **新的收敛条件**：`autofitLoop` 只看「上次请求有没有真的改变窗口」——
  窗口跟着变了就允许下一轮（方向不论）；窗口没变（被上限或下限夹住）则锁定，
  不每帧刷同一个请求；内容自己变了则解锁重来。这正是 Web 那边 `ResizeObserver`
  的行为：内容变了量一次，量完设置，设置后没变化就停。
- 顺带删掉三个只写不读的测量字段；旧测试里断言「方向反转必须丢弃」的那条
  把 bug 当成了规格，已按新规则改写。

### 发布

- 源码提交：`10949278586cb06ad9456f2d75577b93a98f482b`（`1094927`）。
- 分发包：`fastDictionary-v2026.11.15-r3-win64.zip`（33,781,070 B），
  SHA256 `2620B0BD12D5DC9D3559BA746E064E454BD53E542931FDCBEAE4A094E154C801`。
- `go test ./...` 通过，`go test -race ./...` 通过。
- 桌面与开始菜单快捷方式均已校正，程序已用新包重启。

## 1.1.0 — 2026-11-15（r2 构建）

### 修复

- **收起「猜你想存」不再留下一整块空白**：`fitHeight` 在内容变矮时本该缩小
  窗口，但 `busy / aiBusy / notesBusy` 会挡住它，避免流式回答还在长的时候
  抖。生词推荐是例外：面板收起后它不可见，后台还在译推荐词时把展开时的
  尺寸留在窗口上，就是那块空白。日志里能看到收起后 `content` 从 719.6 掉
  到 316.5，`autofit` 算出该缩 156，却因方向从 +246 反转为负被判成震荡
  锁住，窗口卡在 580。判据收进 `heightHeldWhileBusy`：`notesBusy` 只在
  面板展开时挡住缩小。

### 发布

- 源码提交：`35dd7171374510e6aeb21ff4555642aea47825c1`（`35dd717`）。
- 分发包：`fastDictionary-v2026.11.15-r2-win64.zip`（33,779,189 B），
  SHA256 `1412835CF81A30B313D21F5D7D7C75BE8B2D9F65762204BDA32F3AA2A2BC15E6`。
- `go test ./...` 835 项通过，`go test -race ./...` 通过。
- 桌面与开始菜单快捷方式均已校正，程序已用新包重启。

## 1.1.0 — 2026-11-15（r14 构建）

### 修复

- **中英混排的中文句子现在能检测出中文**：`detectLocal` 用 `han > latin`
  判中文，中文句子夹英文术语时（「Claude 这个 Building Always on Agents」
  拉丁字母 41 个、汉字 14 个）条件不成立，源语言返回空；`translateLangs`
  的同语言回退因此被跳过，目标语言仍是中文，引擎把原文退回来，用户看到
  「微软没有给出译文」。判据改成汉字达到拉丁字母的三分之一 —— 中文夹英文
  是常态，英文夹汉字很少见；英文句子里夹一两个汉字仍交给引擎判断。
  两条回归测试分别钉在 `detectLocal` 与 `translateLangs` 两层。

### 发布

- 源码提交：`f808a9ab03788248b892583d581fbf6d3f7872c3`（`f808a9a`）。
- 分发包：`fastDictionary-v2026.11.15-win64.zip`（33,778,224 B），
  SHA256 `BF05E6CF1133BE106F6E03EF1BB23E115D0E4F70A5599ECD4CDEA603A6F49B31`。
- `go test ./...` 834 项通过，`go test -race ./...` 通过。
- 桌面与开始菜单快捷方式均已校正，程序已用新包重启。

## 1.1.0 — 2026-11-14（r13 构建）

### 加固

- **后台回调的 panic 不再带走整个托盘进程**：`recoverLog` 早写在 `logging.go`
  里，但没有机制守住它。这次用 AST 扫了全部 54 个 goroutine，补上六处缺口：
  钩子命令队列、三个热键回调、鼠标与按键全局回调（每次点击都跑）、托盘重建
  （跑在主线程闭包里，崩的是整个事件循环）、chip 指针采样。
- **钩子消息改成每条单独 recover**：一条坏消息原来会让钩子线程退出，取词随即
  失效到重启。现在 `dispatchMessage` 逐条兜住，循环继续。
- **契约测试**：`goroutine_recover_test.go` 把这条约定变成可执行检查，未知调用
  一律报错而不是静默跳过；`hook_panic_test.go` 先红后绿证明队列里一次 panic
  会带走测试进程。验证方式：拆掉 `sampleChipPointer` 的 defer，测试精确报出
  `selicon.go:272`。
- **CI 补上 `-race`**：54 个 goroutine 共享状态，此前完全没检测。

### 发布

- 源码提交：`b109cfdfcfd8200f3731e97a2e16e1da97438555`（`b109cfd`）。
- 分发包：`fastDictionary-v2026.11.14-r13-win64.zip`（33,777,502 B），
  SHA256 `8FD8EBCE204A2A6EA9EC7DD6335B62F79D27FA945B5D0C22FEBB04AAE41170D1`。
- `go test ./...` 833 项通过，`go test -race ./...` 通过。
- 桌面与开始菜单快捷方式均已校正，程序已用新包重启。

## 1.1.0 — 2026-11-14（r12 构建）

### 修复

- **填充版固定图标补回针脚**：`pinned.svg` 的针脚原是一条零面积的线，放在
  填充图标里不显示，整个图形因此比描边版上移 2.5 个单位（cy 9.5，其余
  图标都在 12），固定与取消固定切换时图形会跳。换成 1.5×5 的圆角矩形后
  两版同高同中心。

### 发布

- 源码提交：`bc935d6d52ea0c41a78122b673eb5e39bdc3c3dd`（`bc935d6`）。
- 分发包：`fastDictionary-v2026.11.14-r12-win64.zip`（33,776,608 B），
  SHA256 `F6A069F1DAED50B2FE7F203871218C0130699FEE484F5A0701C2BD81F45BE9C8`。
- `go test ./...` 831 项通过。
- 桌面与开始菜单快捷方式均已校正，程序已用新包重启。

## 1.1.0 — 2026-11-14（r11 构建）

### 修复

- **AI 精翻不再把原文译回去**：目标语言与原文同语言时（中文输入 + 目标中文），
  精翻提示词现在和机器翻译一样回退到第二语言，不再把模型逼成“把中文再译成
  中文”、结果把已有译文换成用户自己输入的字。浮窗与工作台两处都盖到。
- 模型就算把原文原样退回，也不会写进译文：报「模型把原文原样返回了，换个
  目标语言再试」，保留机器译文。
- 语言对判定收成 `translateLangs`，机器翻译、长难句机翻预填、AI 精翻三处共用，
  不再各写一份（精翻那一份漏了回退，就是这次的根因）。

### 发布

- 源码提交：`8fc5a1c70e639cc4e0e53a317f527ef8b06dfa4a`（`8fc5a1c`）。
- 分发包：`fastDictionary-v2026.11.14-r11-win64.zip`（33,776,118 B），
  SHA256 `0DE359F665C0B8B80FDBB7F55A3DBAC668D6A8377B3D2E3C34AFF21A4F985B99`。
- 桌面与开始菜单快捷方式均已校正，程序已用新包重启。
- 验证：gofmt / go vet / go build；`go test ./...` 831 passed。

## 1.1.0 — 2026-11-14（r10 构建）

### 语言选择器

- 目标语言菜单不再平铺 34 种语言：一级只有简体中文 / 繁体中文 / 英语 /
  日语 / 韩语，其余按区域分组进「更多语言」二级菜单，选一次不用再翻一屏。
- 当前语言在二级菜单时，父项显示为「更多语言（德语）」，不展开也知道正在用的
  是哪门。首页、浮窗标题栏与设置页的取值来源统一走同一份构建逻辑。

### 发布

- 源码提交：`7e388b0c763c9a4ff24b1ebb72f771febee3ad42`（`7e388b0`）。
- 分发包：`fastDictionary-v2026.11.14-r10-win64.zip`（33,774,407 B），
  SHA256 `F235A80D5172AA6B71CEE201851C5871FDE6EE73F714EFB177EC3ED70E69A934`。
- 桌面与开始菜单快捷方式均已校正，程序已用新包重启。
- 验证：gofmt / go vet / go build；`go test ./...` 828 passed；
  `go test -race ./...` 828 passed。

## 1.1.0 — 2026-11-14（r9 构建）

### 修复

- 长难句的单句序号跟着 Tab 快照一起存、一起恢复：切走再切回时，分页器的
  句号与卡片内容不再错位。
- `hideSelIcon` 改为以窗口为准隐藏：标志与窗口不一致时，chip 以前会留在
  屏幕上且再也关不掉。
- 首页新查询会清掉上一次的「已保存 / 已复制」横幅，重译时复位收藏状态。

### 清理与文档

- 删除只写不读的 `autofitTarget` / `autofitSteps`（高度收敛实际依据是
  `autofitDir` + `autofitLocked` + 内容高度差）。
- `docs/STATE_MACHINES.md` 新增 U18「主窗口与查词工作台」，并在 U8 标注
  该条实际讲的是浮窗。

### 发布

- 源码提交：`a55bb17110335c77d4824995aee2bd9d5a61874b`（`a55bb17`）。
- 分发包：`fastDictionary-v2026.11.14-r9-win64.zip`（33,773,754 B），
  SHA256 `338F48474B8328B28679934442E1F9416E2AB75290DE0E6490D13F73782C1F89`。
- 桌面与开始菜单快捷方式均已校正，程序已用新包重启。
- 验证：gofmt / go vet / go build；`go test ./...` 824 passed；
  `go test -race ./...` 824 passed。

## 1.1.0 — 2026-11-14（r8 构建）

### 主窗口工作台

- 新一次查询、切换文字或清空会取消在飞的精翻：精翻写回的是上一段原文的
  译文，以前会盖到新卡片上，按钮还停在“精翻中…”。
- 保存生词本按存储结果报告：写盘失败不再显示“已保存 ✓”，改走错误卡片；
  复制/保存的反馈条真正渲染到首页，三秒后自动消失。
- 翻译页签补空态说明，引擎返回空文本时不再留白。
- 启动时传了 `--page` 就打开该页，否则打开工作台。
- README 补「一体化主窗口与查词工作台」一节。

### 发布

- 源码提交：`baf261e38f179d0559125d35ed3fb113ec782cf2`（`baf261e`）。
- 分发包：`fastDictionary-v2026.11.14-r8-win64.zip`（33,771,845 B），
  SHA256 `F818512CF0E8EAB44AA6613FACE3BF0E26C08E5662B85FD99BF63F5348062776`。
- 桌面与开始菜单快捷方式均已校正，程序已用新包重启。
- 验证：gofmt / go vet / go build；`go test ./...` 823 passed；
  `go test -race ./...` 全绿（0 处数据竞争）。

## 1.1.0 — 2026-11-14（r7 构建）

### 主窗口

- 设置窗口升级为一体化主窗口（920×660，可移动、可缩放），新增「查词翻译」
  工作台首页：多行输入回车即查、`Shift+回车`换行、目标语种切换、粘贴并翻译、
  截图翻译，译文/长难句/润色三态切换，AI 精翻、朗读、收藏。
- 左栏按「工作台 → 常规 → 划词与翻译 → AI 与指令 → 其他」分组，生词本带数量；
  底部常驻监听状态胶囊，显示划词是否在监听、是否暂停以及当前快捷键。
- 普通启动直接打开工作台；`--minimized` 与 `--autostart` 静默进托盘；
  再次双击 exe 唤醒主窗口。托盘左键直达主窗口，右键菜单首项为「打开主窗口」。

### 划词

- 双击选词改在按键抬起、且以指针下的窗口判定归属，置顶浮窗在屏时不再吞掉选词。
- 指针移动交给单个合并 worker，悬浮条在屏时不再每移动一像素起一个 goroutine。
- 钩子安装改为等消息循环就绪后再投递，不再在无消息循环的线程里注册。
- 短拖阈值降到 14px / 45ms；取词成功后才记冷却，失败取词不再白烧一秒。

### 浮窗与长难句

- 手动拖出的浮窗尺寸不再被自动增高弹回；主题未变时跳过整树重设，拖拽不再闪。
- 长难句按句切分并加「第 n / N 句」分页，每次只把当前这一句发给模型；
  只有 `form=clause` 才贴从句徽标，非谓语短语需 ≥3 词。
- 分词改为等高行内盒渲染，同一短语的下划线连成一条；左右裁剪与
  `open-` 错位修复，点击主语/谓语/宾语图例的高亮真正生效。
- 新增 `grammarSystemPromptV2`，未定制过的旧默认 Prompt 自动升级。

### 发布

- 源码提交：`d67ca1af6550ea360818954345e7ad7a7a84838e`（`d67ca1a`）。
- 分发包：`fastDictionary-v2026.11.14-r7-win64.zip`（33,768,741 B），
  SHA256 `B85A3AD14E93BA5DD12B5A99BD912368804C9ABE34B300B32D2BC655DF28A557`。
- 桌面与开始菜单快捷方式均已校正，程序已用新包重启。
- 验证：gofmt / go vet / go build；`go test ./...` 819 passed。

## 1.1.0 — 2026-11-14（r6 构建）

### 生词复习

- 复习卡片的音标旁新增朗读按钮；没有保存音标的条目也保留按钮，仍可听发音。

### 发布

- 源码提交：`7d0dd19fb585f9aa92234225b8f0f122227ee54d`（`7d0dd19`）。
- 分发包：`fastDictionary-v2026.11.14-r6-win64.zip`（33,697,420 B），
  SHA256 `168CD48E34CD9CB03A7BF1EEF8202E5A6B5E831EA364D750BDE24CD1341168B1`。
- 桌面与开始菜单快捷方式均已校正，程序已用新包重启。
- 验证：gofmt / go vet / go build；`go test ./...` 805 passed。

## 1.1.0 — 2026-11-14（r5 构建）

### 界面

- AI 设置页的“连通性”结果改为卡片内整行结果条，长模型名与错误详情直接
  换行，不再被 220px 单行省略号截断。
- 成功文案调整为“正常 · 用时 … · 模型 · 返回 …”，耗时始终排在模型名之前。

### 发布

- 源码提交：`d58eceb8b6e980f848654fc8bdf63f07908ea8e4`（`d58eceb`）。
- 分发包：`fastDictionary-v2026.11.14-r5-win64.zip`（33,696,836 B），
  SHA256 `AD3F57682B1F46F763C86D4EFB1C4B97A19D1ED3C75F06354028A281D1083D08`。
- 桌面与开始菜单快捷方式均已校正，程序已用新包重启。
- 验证：gofmt / go vet / go build；`go test ./...` 805 passed。

## 1.1.0 — 2026-11-14（r4 构建）

### 界面

- 浮窗高度统一为 `[260, min(工作区高度 × 62%, 580)]` DIP：折叠、切页和
  结果落地时按内容回落，流式回答期间保持当前高度，超长内容留在正文滚动区。
- 分段控件补 `AlignSelf(Start)` 与滑块 `Shrink(0)`，放进 Column 不再被横向
  拉成空灰条；新增几何测试钉住高度与居中。
- 设置侧栏按“常规 / 划词与翻译 / AI 与学习 / 其他”分 4 组，图标固定列宽
  左对齐，选中态改为圆角淡蓝整行高亮，去掉外置竖条。
- AI 设置页归位：“连通性”移入“模型”，“推理强度”移入“偏好”，临时缓存
  独立为底部“维护”卡片。
- 悬浮条阴影收口到 `theme.go` 的 `chipShadows`，`selicon.go` 不再写散落色值。

### 发布

- 源码提交：`dbe762db824cd83a1d5faf57d193d9817690d241`（`dbe762d`）。
- 分发包：`fastDictionary-v2026.11.14-r4-win64.zip`（33,695,077 B），
  SHA256 `3BDD475698050DAB6024C770763F72A0E2B9D09EDFDC1617CF8618271F282392`。
  包放在仓库外的 `dist/`，不纳入 Git。
- 桌面与开始菜单快捷方式均已校正到 `fastDictionary.exe`。
- 验证：gofmt / go vet / go build；`go test ./...` 804 passed。

## 1.1.0 — 2026-11-14（r3 构建）

### 界面

- 设计系统补齐淡蓝色板（`TintSurface` / `TintBorder`）、`SegmentedControlMapped`
  显式值映射与 `SettingSliderRow`；分段控件精确扣除边框与内边距，白滑块不再
  压住底边。
- 设置中心 6 个页面全部迁出 `ui.Form`，改用 `SettingCard` / `SettingRow` /
  `LongField`；侧栏选中态改为淡蓝底加竖条，滚动区增加底部留白。
- 托盘去掉与 Flyout 重叠的外投影，Logo 加淡蓝底盒，底栏状态文案不再复读
  划词模式。
- 划词浮窗最小高度 260 → 196，Tabs、原文条与空状态统一；清除残余 Emoji、
  `.Opacity(0.85)` 和组件文件里的散落硬编码色值。
- 生词发现改由显式 `notesPhase` 驱动；`requestToken` 继续承担异步代次校验。

### 发布

- 源码提交：`0427668c65eb16199f4e23411d564c648c87cf8a`（`0427668`）。
- 分发包：`fastDictionary-v2026.11.14-r3-win64.zip`（33,693,106 B），
  SHA256 `2A443B7B8E24266F918C1A2589F9FEF4BD970B791C0763BC399940E8693ED1CE`。
  包放在仓库外的 `dist/`，不纳入 Git。
- 验证：出包脚本执行 gofmt / go vet / go build；`go test ./...` 798 passed。

## 1.1.0 — 2026-11-13

### 生词复习

- 生词本加入间隔重复：每个词记录到期时间、当前间隔与复习次数。
- 新保存的词立即进入队列；复习卡片先显示单词，再显示释义、例句与记忆技巧。
- 三档反馈：忘记（10 分钟后回来）、模糊（间隔小幅延长）、记得（间隔翻倍，
  上限 180 天）。
- 生词本页与托盘菜单显示到期数量，托盘可直接开始一轮复习。
- 旧词库与 CSV/TXT 导入的条目没有到期时间，按“已到期”处理，不会被排除。

### 诊断与稳定性

- 日志改为追加写入；启动时超过 2 MB 就轮转为 `.1`，崩溃后重启不再抹掉现场。
- 运行时致命输出（未被 recover 的 panic）通过 `debug.SetCrashOutput` 写入同一个
  日志文件；windowsgui 构建没有 stderr，以前这类退出没有任何记录。
- 所有后台 goroutine 都加了 panic 兜底：单个坏响应只损失一项任务，不再让整个
  托盘进程静默退出。
- 日志默认只记录字符数，不记录选中的原文与 OCR 结果；排查取词问题可在
  「关于 → 诊断日志」临时开启。日志目录可在同一页打开。
- 测试进程把词库指向临时目录，跑测试不会再读写用户的真实生词本。

### 划词与权限

- 检测前台窗口是否以管理员权限运行。普通权限下 Windows 会阻止读取它的选区，
  以前只是“没反应”；现在会说明原因，并在托盘提供「以管理员身份重启」。

### 更新与发布

- 「关于」页新增「检查更新」：只读取 GitHub 最新发布版本并给出下载页链接，
  不自动下载或安装。
- 新增 GitHub Actions：push/PR 跑 gofmt、vet、测试；打 tag 自动拉取固定版本的
  OCR 运行时、出包并上传 Release。
- OCR 运行时改为按固定版本与 SHA256 下载校验
  （`scripts/fetch-ocr-deps.ps1`），不再从构建机的 Python 目录临时复制。
- 发布构建在模型或 DLL 缺失、哈希不符时直接失败，避免出没有本地 OCR 的包。
- `build.ps1` 支持 `-Version` 注入版本号、`-Sign` 调用 signtool（证书与密码走
  环境变量）。
- 新增 `NOTICE`：记录 mygo、ONNX Runtime、Indra OCR 模型（OpenRAIL）等第三方
  组件的许可证。
- 分发包不再携带截图、OCR 基准与归档文档，体积明显减小。

### 清理与文档

- 删除从未被读取的 `history_enabled` 配置项（没有对应的历史记录界面）。
- 修正 `docs/HANDOFF_INDRA.md` 中过期的 mygo 版本（v0.6.4 → v0.8.3）。
- README 补充复习、诊断日志、依赖拉取与签名说明。
