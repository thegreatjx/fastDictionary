# fastDictionary 交付流程

> **Git 硬红线优先**：`git commit` 与 `git push` 必须等用户明确审查通过并下达指令后才能执行。
> 未获确认前保留工作区 `git diff` 供审查，严禁擅自 commit 或 `git push origin main`。

每次改变程序行为的代码改动，在用户确认提交后完整走完下面四步，不只停在 `go test`。

1. 检查：`gofmt -w` 改动文件，`go vet ./...`，`go build ./...`，`go test ./...`。
2. 用户确认后提交并推送：`git commit` 后 `git push origin main`。
3. 出包并校正快捷方式：`.\build.ps1 -Package`（重新构建 GUI exe、把桌面和开始菜单
   快捷方式指回 `fastDictionary.exe`、在 `dist/` 生成 zip 与 sha256）。
4. 收尾记录：在 `CHANGELOG.md` 写入源码提交、包名、SHA256、测试数；再提交并推送（同样先获用户确认）。
   分发包留在仓库外的 `dist/`，不纳入 Git。

## 验证与发布契约

- **先规范后代码。** 设计规则唯一基准是 `docs/DESIGN.md` 与 `docs/ENGINEERING_CONTRACT.md`；
  旧代码或旧测试断言与已确认的新规范冲突时，先改代码并同步迁移测试到新契约，
  严禁删改测试断言去迁就错误实现。
- **界面改动先取证。** 改桌面 UI（`theme.go`、`grammar*`、`actions.go`、`settings*`、
  `home*`、`vocabulary*`、`popup*`、`selicon.go`、`snip.go`、`ocr_view.go` 等）时，先用
  `.\scripts\ui-evidence.ps1` 抓受影响主题（至少 `sky` 与 `paper`），核对 `manifest.json`
  的 commit、exe SHA256、配置和主题。改 Android UI（`mobile_*.go`、
  `internal/androidlookup/**`）时，先用 `scripts/android-ui-evidence.ps1`（或等价带 manifest
  的 adb 截图 + uiautomator XML 流程）抓真机/模拟器证据。没有 manifest 的截图不算验证；
  `ui.Tester` 不能替代真实原生窗口。
- **协议与优先级改动先补 fixture。** 提示词、解析器、持久化配置同一次升级；
  旧格式、错序、缺字段、整段改写、双来源/回声都要有测试。主题配置迁移（含旧 `dark`→`sky`）
  必须幂等且带测试。
- **同一类问题一次收口，批量出包。** 不按单个微修复出包；一个包对应一个已验证
  的类别。行为变化时递增版本号，不重复用同一个版本号发不同行为。
- **只改测试、文档、脚本且不改变二进制行为时，不重新出包。** 在 `CHANGELOG` 记为工程变更，
  不分发新 zip；提交同样需用户确认。
- **出包前确认旧进程已停止。** `build.ps1` 已负责停进程、校正快捷方式和生成
  SHA256；不要手工 `go build -o` 绕过它。
- **主动向工人追问（主脑不得照抄 summary 交差）**：主脑收到施工或审查工人自报摘要后，不准直接照抄转述当验收结论。对 P0 目标、测试数异常或含糊表述，必须至少发 1–2 个针对性追问；可直接用 `t3_thread_send`（传工人子线程 ID，`mode:"queue"`）向已交卷的工人线程追问（它会带原始上下文醒来回答，成本远低于主脑从头重读代码），要求它贴出关键函数 `git diff` 片段、说明边界处理或补测试。追问答复 + `verify-gate.py` 机器门禁 + 独立复核工人 diff 审查三者齐全才算验收。
- **API 速查表先行**：派 UI 子代理时任务书必须要求先读 `docs/MYGO_API_CHEATSHEET.md`（已从 mygo v0.10.0 源码自动提取的真实签名），严禁去 Go module cache 通读源码查 API；表内确实没有的符号只允许精确 grep 查定义（≤5 次）。
- **验收防作弊与防空转纪律**：施工工人自报的“测试通过”一律不算数，主脑必须复核 `python scripts/verify-gate.py --expect-tests <工人声称的测试>`（机器核验真实 run+pass、禁止未经批准的基线测试函数删除与新增 Skip）。允许工人在给定测试白名单内按新规范迁移旧断言并注释（防工人因测试锁旧文案不敢下笔），但事后必须过 verify-gate 门禁。单个工人任务书要窄（一次 4–8 个目标），开工只读工具调用 ≤20 次内必须先落第一处代码改动，禁止无限调研空转。
- **多代理并行纪律。** 子代理按互不重叠文件白名单写代码，严禁子代理各自运行
  `go build`/`go test`/Gradle 构建；编译、测试、打包与截图取证统一由主线程串行执行。

详细边界契约见 `docs/ENGINEERING_CONTRACT.md`，这些规则的来由见
`docs/RETROSPECTIVE_2026-11.md`，原生 UI 验证流程见
`.claude/skills/fastdictionary-ui-verify/SKILL.md`。

### UI 施工分工与汇报格式规则（用户指定）

- **UI 施工与视觉精修归 Kimi**：凡前端 UI、审美、视觉还原、布局层级、交互手感的代码施工与截图视觉精修，优先交给 **Kimi K3.2 Flash（`thinking: "max"`）**（由主脑 Kimi 亲自改或派 Kimi 子代理）执行；其他模型（如 Gemini Helium、DeepSeek-V4.1-Flash、MiniMax-M4）只承接边界写死的非 UI 逻辑模块、攻坚排障或自动化测试脚本，不主导 UI 视觉决策。
- **主脑与并发**：同一时刻同一工作区只允许多代理团队的一个主脑派活（严禁两个新线程同时往同一工作区派施工代理）；并行施工子代理控制在 **2–3 个**，编译/测试/取证由主线程串行执行。
- **反重力模型按当前绑定账号动态确定（严禁擅自换号）**：派反重力子代理前，确认 T3 当前绑定的 Google 账号（`antigravity-acp/antigravity-oauth-token` 的 `id_token_email` 或最新 ACP 日志 `authenticated successfully as`）。**当前绑小号 `jeffjangaqua@gmail.com` 时只用 `gemini-helium`（`thought_level: "high"`）**；若以后用户明确切回大号并告知有大号额度（或主脑核验已绑大号且下发模型含 Neon），即可正常使用 `gemini-4-neon` 等大号模型，不受小号阶段限制。未经用户明确授权，任何 AI 严禁擅自修改 token/凭据换绑账号。
- **编号汇报格式**：提及子代理/任务编号时，用 `编号（Harness · 模型 · 思考档位）` 格式（如 `M2（Pi · Kimi K3.2 Flash · Max）`、`A（反重力 ACP · Gemini Helium · High）`）。

## 原生 UI 硬禁令与平台契约（桌面 / 手机 / 悬浮卡片修改前必检）

### 全端通用红线（Windows、Android mygo、Kotlin 悬浮层都适用）

1. **禁止暗色模式**：全端只有白昼浅色主题，彻底移除 `dark` 色板、`Theme.Dark` 分支与暗色设置入口；旧配置 `dark` 迁移为 `sky`。
2. **禁止多层套框**：画布 `Canvas` 上最多一层纸面（`Surface` / `ListPane`），纸面内部不再套圆角描边卡，只用 `1px BorderHairline` 发丝线、淡底（`AccentSoft`/`SurfaceSubtle`）与左侧 `3px` 竖线分层；全屏同时带投影的元素不超过 1 个；单屏/单卡实心主按钮不超过 1 个。
3. **禁止横向宽度错位**：同一纵向流内顶栏、输入区、纸面、底栏共享左右外缘网格，不允许顶栏与下方内容宽、中间插窄悬浮盒的沙漏排版。
4. **禁止暖灰底叠纯白块 / 跨端配色分裂**：常规浅色主面统一 `Surface`（`#FFFFFF`）；`paper` 暖纸模式下全端（含 Kotlin 微标/胶囊/tooltip）禁止出现 `#FFFFFF`。色板唯一事实源在 Go `theme.go`，Kotlin 只消费 `OverlayConfig` 下发的色值。
5. **禁止 Windows 糊字与违规字阶**：字号主阶只用 `12 / 13 / 14 / 15 / 20 / 24 / 26` 整数档，`11px` 仅限纯 ASCII 等宽键帽 `FontKeycap`；禁止其他 `<12` 字号与 `x.5` 半像素字号；中文正文与列表统一 `FontWeight(400)`（Kotlin `Typeface.NORMAL`）；词性用 `12px/400` 衬线或 UI 常规体，禁用粗体等宽代码字；主窗口词头 ≥ `26px` 衬线，窄弹窗与悬浮卡片词头 `24px` 衬线；英文词头用负字距、纯大写 ASCII 小徽标用正字距，中文保持 `0`。
6. **禁止状态断链与假成功**：报错通道必须真实渲染；所有联网模式失败都有可读原因与「重试」按钮；`error` 返回值禁止丢弃后仍报成功；离线词库加载失败必须显示未就绪原因而非「已就绪 0 词条」；删除/清空需二次确认或撤销，原地替换需检查返回值并提供「撤销」；被动触发展示不得无条件 `Focus()` 抢键盘焦点。
7. **禁止 mygo 框架误用**：禁止在 `RichText` 内联链式调用不支持的修饰方法（需要底色/留白/圆角时改用外层 `ui.Box` 或自绘层）；禁止 `ui.List` 嵌套在不限高的外层 `ui.Scroll` 里破坏虚拟化；禁止按钮套按钮（如整卡 `ButtonBase` 里嵌套朗读按钮）。

### 平台布局契约（不要跨平台硬套）

- **桌面主窗口（宽屏 ≥960 DIP）**：翻译/句法/润色采用左右双栏并排对照；词典查词采用「左词表（272px）+ 右纸面精读」。长难句在主窗口、笔记页、划词弹窗**一律默认「① 主干」**，不默认全览。
- **桌面划词弹窗（窄窗 `< SplitPaneMinWidth` 720 DIP）**：翻译/句法/OCR 对照采用上下流式（原文折叠摘要 + 译文主舞台），**禁止在 360–680px 宽度硬切左右双栏**；宽度拉大到 ≥720 才允许左右双栏。
- **手机主界面（窄屏 mygo）**：底部主导航 + 单列纵向流；词典用全宽联想列表 + 全宽详情切换，翻译/句法/写作上下流式，**不适用桌面左右双栏规则**。必须处理系统 Back 栈（先关 Sheet/面板再退页）、状态栏/手势条安全区与键盘 IME 避让；可点击热区 ≥44dp（目标 48dp）。
- **Android 悬浮球与悬浮卡片**：优先提供无常驻模式（系统长按 `PROCESS_TEXT` + 快捷磁贴单次弹卡片、关闭后不留球），常驻球仅用户显式选择。卡片外部点击收起、全局单实例互斥不叠窗、`addView` 异常必须回滚状态；热区目标 ≥48×48dp；键盘弹起时输入框与底部固定动作栏不被遮挡；缓存只在原文、目标语言、引擎三者一致时命中，切换语言/引擎立即同步并清缓存。

详细字段、色值、字阶、断点与状态机定义以 `docs/DESIGN.md` 为准。
