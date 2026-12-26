# fast词典 · 跨端设计系统契约

> 版本：2026-12-25 全面重订（替代旧版「白昼辞书工坊 4 主题 / 20px 词头 / 弃用暗色」散文契约）。
> 适用范围：**Windows 桌面主窗口与划词弹窗（mygo）、Android 手机主界面（mygo `ui/mobile`）、Android 跨 App 悬浮卡片与系统入口（Kotlin `OverlayCardView` 等）**。
> 本文件是实现契约与验收基准。凡本文标记「目标值」的条款，代表本轮重构方向：代码尚未达标处由静态守卫测试与目标测试锁定后统一改造，不允许以旧实现反推放宽规范。

## 0. 单一事实源（SSOT）铁律

1. **颜色唯一事实源在 Go `theme.go`**：桌面与手机 mygo 直接读 `AppTheme`；Android Kotlin 悬浮层**不再维护独立 hex 色板表**，由 Go 侧在 `OverlayConfig` 中下发当前主题的完整语义色 hex 字段（`canvas`、`surface`、`surfaceSubtle`、`surfacePress`、`text`、`textSec`、`textMuted`、`borderHairline`、`borderSubtle`、`accent`、`accentSoft`、`accentText`、`danger`、`dangerSoft`、`scrim` 等），Kotlin `OverlayTheme.kt` 只负责解析下发色值并构造原生 `Drawable` / `RippleDrawable`。Kotlin 本地仅保留一套与 `sky` 完全一致的冷启动兜底 palette。
2. **Token 名称以 `theme.go` 的 `AppTheme` 字段名为唯一合法名称**（见 §2 表）。禁止在任何文档或代码中另造 `BgCanvas`、`BgSurface`、`BgHover`、`TextPrimary`、`AccentSoftBg`、`SoftBorder` 等代码里不存在的别名。
3. **字号、间距、圆角、高度常量集中在 `theme.go` 的 `const` 块**，Kotlin 侧镜像同一组整数常量（见 §4、§5），组件内禁止散落数值字面量。
4. **全端禁止暗色模式**：桌面、手机 mygo、Kotlin 悬浮卡片一律只提供白昼浅色主题，不提供 `dark` 入口、不响应 `Theme.Dark`、不随系统深色模式切换。旧配置中的 `dark` 一律迁移为 `sky`。

## 1. 设计原则

1. **纸墨阅读，层级靠字阶与留白**：底层画布微冷灰、阅读内衬淡净、卡片纸面澄澈；用 `1px` 发丝线（`BorderHairline`）、左侧 `3px` 竖线（`Accent`）和浅微底（`AccentSoft` / `SurfaceSubtle`）区分层级，不靠多层圆角框叠加。
2. **一套主题语义贯穿全端**：5 套浅色主题在桌面、手机 App、悬浮球/悬浮卡片上同名、同 Accent、同纸面色系，切换后所有表面同步刷新，不出现主 App 与悬浮卡片各穿一套衣服。
3. **默认克制，按需展开**：长难句默认只讲主干，修饰层级由用户逐层点开；设置只显示当前分组；弹窗不一次铺开全部控制项。
4. **不打扰当前阅读与输入**：被动触发的结果展示不抢键盘焦点；跨 App 悬浮层不常驻遮挡屏幕（提供无常驻模式），外部点击即可退回原 App。
5. **状态诚实可见**：成功给 2 秒轻量确认；失败给具体原因与可点的重试入口；离线/资源未就绪如实说明，严禁假就绪、严禁吞错报成功。
6. **原生优先**：桌面与手机主界面使用 `github.com/egoist/mygo/ui`（及 `ui/mobile`），跨 App 悬浮层使用原生 Android `WindowManager` + View；禁止 WebView / HTML / CSS 承载应用界面。

## 2. `AppTheme` 语义 Token 表（与 `theme.go` 一一对应）

| 分组 | `AppTheme` 字段 | 用途 | 非 paper 典型值 | `paper` 暖纸值 |
| --- | --- | --- | --- | --- |
| 表面 | `Canvas` | 窗口/侧栏底层画布 | 各主题微倾向冷灰（如 `sky` `#F3F6FA`） | `#EDE8DC`（暖纸画布） |
| 表面 | `ListPane` | 词典左词表底、长难句阅读纸底 | `#F6F8FB`（随主题微调） | `#F5F0E6` |
| 表面 | `Surface` | 卡片、输入框、浮层主面 | `#FFFFFF` | `#FCFBF8`（暖纸禁纯白） |
| 表面 | `SurfaceSubtle` | 弱分组底、轨道底（= `InputRecessed`） | 同 `InputRecessed` | `#F0ECE2` |
| 表面 | `SurfaceElev` | 弹出的浮层/tooltip/抽屉面 | `#FFFFFF` | `#FCF9F2` |
| 表面 | `SurfaceHover` | 悬停行、次级内衬、阅读纸内衬 | `#EDF1F6`（随主题） | `#EFEAE0` |
| 表面 | `SurfacePress` | 按下态底 | `#E2E8F0`（随主题） | `#E2DBC9` |
| 表面 | `InputRecessed` | 输入框凹槽底 | `#F1F4F9`（随主题） | `#F0ECE2` |
| 文字 | `Text` | 主文字、词头、正文、主干 | `#0F1419`（随主题微调） | `#1F1C18` |
| 文字 | `TextSec` | 次要正文、释义、说明标签 | `#3E4C5E` | `#4A443C` |
| 文字 | `TextMuted` | 音标辅助、非关键元信息 | `#56657A` | `#5E574E` |
| 文字 | `TextDisabled` | 禁用态文字（`Text` 32% Over 表面） | 动态合成 | 动态合成 |
| 描边 | `BorderHairline` | 内部发丝分隔线（首选分隔方式） | `#E6EAF0`（随主题） | `#E5DFD3` |
| 描边 | `BorderSubtle` | 卡片/分组轻外框 | `#DCE3EC` | `#D9D1C1` |
| 描边 | `BorderCtrl` | 输入框、次级按钮控件边 | `#CBD5E1` | `#D4CBB8` |
| 描边 | `BorderHover` | 控件悬停边 | `#94A3B8` | `#BCB099` |
| 描边 | `BorderWindow` | 浮层/弹窗外缘发丝边 | `#CBD5E1` | `#D4CBB8` |
| 描边 | `SheetBorder` | 底部 Sheet / 抽屉顶边 | `#DCE3EC` | `#D9D1C1` |
| 主题 | `Accent` | 主按钮底、选中强调、谓语强调 | 各主题色（见 §3） | `#256155` |
| 主题 | `AccentHover` | 主按钮悬停 | 各主题 Hover | `#1D4E44` |
| 主题 | `AccentPress` | 主按钮按下、强调文字（白底上需 ≥4.5:1） | 各主题 Press | `#163B33` |
| 主题 | `AccentSoft` | 选中项/原文区/改后版本淡底 | 各主题 Soft | `#E6F0ED` |
| 主题 | `AccentRing` | 选中描边、焦点环（= SoftBorder） | 各主题 SoftBorder | `#B7D4CC` |
| 主题 | `AccentText` | 主按钮上的前景文字/图标 | `#FFFFFF` | `#FCFBF8` |
| 反馈 | `Danger` | 错误文字/图标、删除确认、删除线（不铺红底） | `#C23B3B`（白底对比度 ≥4.5:1） | 同左 |
| 反馈 | `DangerHoverBg` | 危险操作悬停淡底（`Danger` 10% Over 真实表面） | 动态合成 | 动态合成 |
| 反馈 | `Success` | 瞬时成功小勾与「已保存/已复制」短文案 | `#1E7A4C`（目标值，替代旧荧光绿与低对比灰绿；白底 ≥4.5:1） | 同左 |
| 反馈 | `SuccessSoft` | 仅用于图标衬底的极浅成功微底（`Success` 12% Over 表面，不铺横幅） | 动态合成 | 动态合成 |
| 反馈 | `Warning` | 真实警告（热键冲突、模型不可用、配置缺失） | `#6F4A03`（深琥珀，白底 ≥7:1） | 同左 |
| 阴影 | `ShadowColor` / `SheetShadow` / `BtnShadow` | 阴影色（桌面同屏带投影的元素 ≤1 个） | `Text` 的 8% / 4.5% / 12% alpha | 同规则 |
| 兼容 | `InsetColor` / `TintSurface` / `TintBorder` | 内衬与弱主题块兼容字段；新代码优先用 `AccentSoft` / `AccentRing` | `Transparent` / `AccentSoft` / `AccentRing` | 同左 |

**表面铁律：**
- 常规主题（`sky` / `mint` / `violet` / `coral`）：`Surface` 与 `SurfaceElev` 统一澄澈 `#FFFFFF`。
- `paper`（暖纸）主题：**全屏禁止出现 `#FFFFFF`**（桌面、手机、悬浮卡片、tooltip、微标底色都不例外），微标/胶囊底色改用 `Surface`（`#FCFBF8`）或 `SurfaceElev`（`#FCF9F2`）。代码中不得在绘制组件里写死 `ui.Hex("#FFFFFF")` 或 `Color.parseColor("#FFFFFF")` 当纸面用，一律读 `at.Surface` / `at.SurfaceElev`。
- 所有半透明色叠加前必须 `Over` 到最终真实底色（`ListPane`、`Surface` 或 `Canvas`）再算对比度，禁止拿未合成的 alpha 值做对比度断言。

## 3. 主题与旧配置迁移

设置 → 通用 → 主题（全端同一组 ID 与显示名，名实必须相符）：

| ID（`AccentTheme`） | 显示名（目标值） | `Accent` / `Hover` / `Press` | `AccentSoft` / `AccentRing` | 色板气质 |
| --- | --- | --- | --- | --- |
| `sky`（默认） | **霁蓝** | `#1E4ED8` / `#163DB0` / `#112F8A` | `#EBF0FD` / `#C7D6FA` | 墨蓝纸白（替代旧名不副实的「纸张银」） |
| `mint` | **松青** | `#1D5E51` / `#154A3F` / `#0E362E` | `#E7F1EF` / `#BDD8D2` | 松绿配冷灰绿画布（替代「松烟墨」易与墨黑混淆之名） |
| `violet` | **墨堇** | `#5B4BA6` / `#4B3C8F` / `#3B2E75` | `#F3F1FB` / `#D6CFF2` | 堇紫 accent（目标值，修正当前代码把 `violet` 配成近黑 `#111827` 的错误） |
| `coral` | **暖陶** | `#B1432C` / `#8D2E1A` / `#6A1A0B` | `#FFE4DE` / `#FEC9BD` | 陶土红配暖白画布 |
| `paper` | **暖纸** | `#256155` / `#1D4E44` / `#163B33` | `#E6F0ED` / `#B7D4CC` | 米黄暖纸 `#FCFBF8` + 松绿 accent |

**主题配置归一（`normalizeAccentTheme` 唯一入口）：**
- `dark` 及任何已废弃暗色别名 → 迁移为 `sky`。
- `slate` / `indigo` / `graphite` / `classic` → 迁移为 `sky`。
- `plum` → 迁移为 `violet`；`""` 或未知值 → `sky`。
- 合法值原样返回：`sky`、`mint`、`violet`、`coral`、`paper`。
- Go 侧 `normalizeAccentTheme` 同时供 `normalizeOverlayTheme` 调用；`OverlayConfig` 下发的色板永远来自这 5 套之一，**Kotlin 侧删除 `classic` 与 `dark` 分支**，确保选中 `mint`/`violet`/`coral` 时悬浮卡片同步变色。

**主题预览卡规则（修旧 F09 四卡一样）：** 设置页主题选择使用「模拟纸面小景」（16dp 高的纸底色块 + 左侧 4dp `Accent` 竖条 + 一条文字线），下方标主题显示名；选中态用 `AccentSoft` 底 + `AccentRing` 描边，不用一条看不出差别的纯色长条。

## 4. 字体、字阶、字重与排版细则（整数档，禁半像素）

字体栈（坚持「西文在前、中文在后」，避免西文和数字落入中文字体内置字形）：
- UI 正文/控件（`fontUI`）：`Segoe UI Variable Text, Segoe UI, Microsoft YaHei UI, Roboto, Noto Sans CJK SC, sans-serif`；Android Kotlin 使用系统默认中文无衬线 `Typeface.DEFAULT`。
- 英文词头衬线（`fontHeadword`）：`Georgia, Sitka Text, Segoe UI Variable Display, Segoe UI, Noto Serif, serif`；Android Kotlin 词头使用 `Typeface.SERIF`（加粗衬线 `Typeface.SERIF_BOLD` 仅用于词头，不用于中文）。
- 音标（`fontIPA`）：`Segoe UI, Lucida Sans Unicode, Arial Unicode MS, Noto Sans, sans-serif`。
- 等宽（`fontMono`）：`Cascadia Mono, Consolas, Roboto Mono, monospace`；**仅限代码块、纯 ASCII 快捷键键帽、端口号/路径片段，禁止用于词性标签、列表序号或含中文的文案**。

统一字阶常量（禁止在组件里写 `10`、`10.5`、`11.5`、`12.5`、`13.5` 等散落字面量；`11` 仅允许通过 `FontKeycap` 用于纯 ASCII 等宽键帽与快捷键微标）：

| 常量 | 字号（DIP / sp） | 字重 | 用途与约束 |
| --- | --- | --- | --- |
| `FontWordHead` | `26` | 700（衬线） | 主窗口与词典详情主词头（硬下限 ≥26px，非 CJK 用 `TrackWordHead` 负字距） |
| `FontPopupHead` | `24` | 700（衬线） | 划词弹窗与 Kotlin 悬浮卡片词头（非 CJK 用 `TrackPopupHead` 负字距） |
| `FontPageTitle` | `20` | 600 | 一级页面标题（LineHeight `1.25`）；标题必须与当前选中项同名（修「通用」页顶写「偏好设置」） |
| `FontSection` | `15` | 600 | 小节标题（LineHeight `1.35`，「双解释义」「例句」「本次修改」等） |
| `FontBody` | `14` | 400 | 长文阅读正文、译文主文本、例句正文（LineHeight `1.55–1.65`，宽屏限制 `MeasureProse`） |
| `FontControl` | `13` | 400（中文强制 400） | 按钮、输入框、列表主文案、导航项 |
| `FontHelper` | `12`（由旧 12.5 改整数） | 400 | 辅助说明、音标、引擎耗时、键帽说明 |
| `FontMicro` | `12` | 400（禁用 600/700 压字） | 徽标、词性标签、CEFR、行间成分标签（所有含中文或可读正文文本的绝对下限） |
| `FontIPASize` | `12` | 400 | 音标专用，紧跟词头左侧/下方 |
| `FontKeycap` | `11` | 400（纯 ASCII 等宽） | **仅限 `Keycap` 与 tooltip 快捷键等纯 ASCII `fontMono` 键帽**，校准等宽字偏大的 x-height（约 `13px` 的 `0.85em`）；禁止用于中文、数字统计或常规标签 |

字重、行宽、字距与数字红线：
- **中文正文、列表、按钮文字一律 `FontWeight(400)`**（Android 对应 `Typeface.NORMAL`）；原因是 Windows 上 `Microsoft YaHei UI` 非可变字体，`450/500` 易回退或直接跳成发闷的 `700` 粗体。只有 `FontPageTitle` / `FontSection` 一级/二级标题与英文词头允许 `600–700`。
- **行宽与断行**：长文正文/译文/释义限制 `MeasureProse`（`660px`，约中文 `40ic` / 英文 `60ch`）；标题启用 `.Balance()`，长文段落启用 `.Pretty()` 减少末尾孤字。
- **动态字距（`LetterSpacing`）**：英文词头使用负字距 `TrackWordHead`（`-0.5` DIP ≈ `-0.02em`）/ `TrackPopupHead`（`-0.48` DIP），Android 词头 `letterSpacing = -0.02f`；纯大写 ASCII 小徽标（如 `UK`、`US`、CEFR `A1–C2`）使用正字距 `TrackBadge`（`0.7` DIP ≈ `+0.06em`）；**含 CJK 的文本一律保持 `0`，不压负字距**。
- **等宽数字**：统计计数、进度、耗时延迟、日期与列表序号统一开启 `FontFeatures("tnum")`（Android `tnum`）。
- **词性标签禁用粗体等宽代码字**：用 `FontMicro`（12px / 400）+ `TextSec`（或主题 `Accent`）呈现，可加中性浅底小胶囊（`SurfaceSubtle` 底、无四边粗框）。

## 5. 间距、圆角与热区

间距模数（DIP/dp）：`Space1=4`、`Space2=8`、`Space3=12`、`Space4=16`、`Space6=24`、`Space8=32`。主布局只用 4 的倍数，图标光学微调允许 ±1–2。

圆角常量：
- `RadiusXS = 4`（徽章、键帽）
- `RadiusSM = 6`（按钮、输入框）
- `RadiusTrack = 8`（分段轨道、小分组）
- `RadiusWindow = 10`（主卡片、弹窗、悬浮卡片外壳）
- `RadiusSheet = 12`（底部 Sheet、圆角胶囊外圈用高度一半）
- **圆角只出现在最外层容器和独立控件上**：容器内部的分区、条目、阅读块一律直角或仅左侧竖线，不叠第二层圆角框。

控件高度与触控热区：
- 桌面紧凑按钮/图标：`HeightCompact=28`、`HeightIconMd=28`（桌面鼠标环境可保留，但纯图标点击热区 ≥28×28，主流程文字按钮 ≥32 高，`HeightControl=32`、搜索框 `HeightSearch=36` 目标整数化）。
- **手机与 Kotlin 悬浮层触控热区：所有可点击控件 ≥48×48dp（硬下限 44×44dp）**。视觉图标可以是 20–24dp，但必须用透明 padding/外层容器把热区撑足 48dp。悬浮球可见直径 52dp，贴边后**露出屏幕内可见宽度 ≥44dp**（修旧贴边只剩 ~35dp 还半透明的问题），闲置透明度不得低于 **0.72**。

## 6. 布局与容器契约（按平台分层，废除“一刀切双栏”）

### 6.1 防套框与对齐通用规则（全端适用）

1. **最多两层背景容器**：`Canvas`（画布）→ `Surface` / `ListPane`（单层纸面）。`PaperPane` / `Surface` 纸面内部**禁止再嵌套四边带圆角+描边的框**。
2. 纸面内部组织层级只用三样东西：`BorderHairline`（1px 发丝横线）、`SurfaceSubtle` / `AccentSoft`（淡底块）、左侧 `3px` 竖线（`Accent` 或 `TextMuted`）。需要内嵌一块淡底时，用**无描边直角或仅上/下圆角的色带**或直接留白分隔，不再画一个带框圆角盒。
3. 同屏带投影的元素 **≤1 个**（只给最外层悬浮窗口/抽屉，内部按钮、卡片、胶囊一律不加投影）。
4. **同一纵向流共享左右边界网格**：顶栏、输入区、正文纸面、底部操作栏的左右外缘必须对齐；严禁顶栏满宽、中间夹一个窄居中小盒的“沙漏”错位。
5. 文字、图标一律不使用 Emoji 充当图标或装饰符号（沿用既有 AST 守卫）。

### 6.2 桌面主窗口（宽屏，可用宽度 ≥960 DIP）

- **词典查词**：「左词表即时联想（`ListPaneWidth` 272px，`ListPane` 底）+ 右纸面精读（`Surface` 纸面）」。右栏词头 `26px` 衬线；`0770f60` 新增的可选中文本与复制按钮收束到词头同行右侧动作区或译文块右上角，采用 Ghost 图标/文字按钮（`TextSec` → `Accent`），不另起一排实心按钮挤压正文。
- **翻译 / 长难句 / 写作**：左右双栏并排对照（左原文、右结果），共享同一内容宽度上限与左右边距，中间只用 `1px BorderHairline` 分隔，不各套一个圆角大卡。三工作台空态契约见 §7.3。
- **写作结果卡**（彻底废除旧多层框与双实心主按钮）：
  - 改后版本：`AccentSoft` 淡底 + 左侧 `3px Accent` 竖线，**不套圆角框**；修改痕迹用 `Danger` 删除线与 `AccentPress` 新增区分，不加灰底/蓝底/绿底块。
  - 修改建议：合并为一张无边框修订表，行间只用 `BorderHairline` 分隔，列为「原词 → 改后词 | 类别小字」。
  - 导师总评：`TextSec` 正文 + 左侧 `3px BorderCtrl` 竖线。
  - 动作层级：**全卡唯一实心主按钮 = 「存入写作笔记」**（未保存时）；「原地替换」「复制」用中性描边次要按钮或文字动作。「原地替换」遵循 §7.4 撤销契约。
- **设置页**：
  - 左侧分组导航（宽 `212px`），分三组配灰色小标题：「常规」（通用、快捷键、划词）、「翻译与词典」（翻译、词典、AI 服务、AI 指令——文案见 §7.2 去黑话）、「关于」。
  - 右侧内容区统一左对齐，内容最大宽度 `ContentMaxWidth`（`760px`）；每行采用「左侧标签+一句说明（固定宽 `LabelColumn` 112–160px）+ 紧邻右侧控件」的紧凑表单网格，**禁止标签在最左、开关甩在 600px 外最右**；`label` 与控件列间距 ≤24px。
  - 顶栏导航按钮必须有可见文字或自解释图标+文字；可见文案与读屏 `Label` 一致（统一用「查词」「句法」「生词」；不用单独的 `¶` 符号代表句法笔记，用「句法笔记」文字按钮或「笔记」图标+文字）。

### 6.3 桌面划词 / 截图弹窗（窄窗，`popup*`）

**断点铁律（替代旧“弹窗截图/多段一律左右平行双栏”）：**
- 定义常量 `SplitPaneMinWidth = 720`（DIP）。
- 弹窗内容可用宽度 `< SplitPaneMinWidth`（默认弹窗宽 560、可调范围 420–960）时，翻译、句法、OCR 多段对照**一律采用纵向流式**（上方原文块限 2–3 行超出折叠「展开全文」，下方译文/解析主舞台 `FontBody` 14px / 400），**禁止在 360–680px 宽度里硬切 50:50 左右双栏**（每列仅 140–220px 挤碎文字）。
- 弹窗宽度被用户拉大到内容宽度 `≥720` 时，才切换为左右双栏并排（中间 `1px BorderHairline`）。
- 弹窗外壳：`Surface` + `1px BorderWindow`，同弹窗唯一一层外框；内边距统一 `20px`，顶栏、内容、底栏严格同宽。弹窗内长难句同样遵循 §6.5 的三层渐进披露与默认「① 主干」。
- 词头区：左 `FontPopupHead`（24px 衬线）+ `FontIPASize` 音标文字（可点击朗读），右侧紧凑动作组（朗读、复制、存生词，图标按钮 ≥28px 且带 tooltip 与 Label）；不叠第二行大胶囊框。

### 6.4 手机主界面（窄屏，`mobile_*_android.go`，mygo `ui/mobile`）

- **单列纵向流 + 底部主导航**：底部 Tab 控制在一级 4 个核心入口（如「查词」「翻译」「生词」「我的/设置」），图标 + 12px 文字标签，选中态用 `Accent` 图标文字 + 顶部或底部短指示条，**不加边框与投影**。各 Tab 切换保留各自输入与滚动状态。
- **窄屏禁止左右并排双栏**：词典为「顶部搜索框 + 全宽联想词列表 → 点击进入全宽词条详情（顶部返回 + 词头动作）」，或「上列表下详情」明确的主从切换，不做左 272px + 右窄条的桌面缩版。翻译/句法/润色在手机窄屏采用**上下流式**（原文卡在上可折叠、译文/结果在下为主舞台）+「原文 / 译文 / 对照」分段切换，严禁手机屏上左右各一半。
- **刘海与手势条安全区**：页面顶部内容避开状态栏 inset，底部按钮/Tab 避开系统导航手势条 inset（滚动内容底部额外预留 ≥24dp + 手势条高度）。
- **键盘 IME 避让**：输入框聚焦时列表与底部主按钮随键盘上移（mygo 侧使用键盘 inset/底部 padding，不靠把输入框顶出屏幕）；输入框多行高度自适应上限不超过屏高 35%。
- **底部 Sheet**（如语言选择）：使用 `mobile.Sheet` 时 `Label` 明确，顶栏标题 15px/600 + 明确「关闭」按钮（热区 ≥44dp）；必须正确处理 Android 系统返回手势：Sheet 打开 → 先关 Sheet；语言面板打开 → 先关面板；详情页 → 退回列表；最后才允许退出 Activity。支持一键「源语言 ⇄ 目标语言」互换按钮（热区 ≥44dp）。
- **手机设置完整性**：手机端必须能配置核心移动能力，不得藏到桌面才有：
  1. 悬浮翻译入口模式：「关闭（推荐配合系统长按翻译）/ 快捷磁贴单次卡片（无常驻悬浮球）/ 常驻悬浮球」；
  2. 默认翻译引擎模式（自动兜底竞速 / 微软 / 有道 / 谷歌）与默认目标语言；
  3. 网络与代理状态如实说明：Android 上 `readSystemProxy()` 非 Windows 平台返回空，**禁止展示「跟随系统代理」并暗示它能读到 Android Wi-Fi/VPN 代理**；手机端提供「直连（随系统 VPN 路由）」与「自定义 HTTP 代理（host:port）」两个明确选项，说明文字写明「未配置自定义代理时由系统 VPN/网络直接接管」。

### 6.5 长难句渐进披露契约（全入口统一，含弹窗）

**层级模型只有三层，默认永远为「① 主干」：**
- `grammarLayerBackbone`（① 主干）：**唯一默认层**。主窗口、句法笔记页、划词弹窗三者零值/未知值/重置值必须全部回落到 `backbone`（修复弹窗 `grammar_render.go` 零值落到 `Full` 的 P0 缺陷）。切换新句子/新查询时重置为 `backbone`；同一句内用户手动切层才保留选择。`grammarLayer` 必须纳入弹窗和页面的状态保存/重置字段。
- `grammarLayerClauses`（② 从句）：在主干基础上展示从句边界与引导词、从句序号胶囊。
- `grammarLayerFull`（③ 全览）：用户主动选择后才展示全部成分划线与标签。

**每层画什么 / 不画什么（硬约束）：**

| 元素 | ① 主干（默认） | ② 从句 | ③ 全览 |
| --- | --- | --- | --- |
| 主句主语 | `Text` 400/500 + `markUnderline`（2px） | 同左 | 同左 |
| 主句谓语 | `Accent` 波浪线 `markWavy` + `Accent` 文字色 | 同左 | 同左 |
| 非主干修饰成分文字 | `TextSec` 正常可读墨色（不褪到 0.34 灰） | `TextSec` | `TextSec` |
| 从句边界/序号 | 不画 | 细边界线 + 序号（`12px`） | 画 |
| 成分胶囊微标（定从/介短等） | **不画** | 仅从句类别（`12px/400`，`Surface` 底 + 1px `AccentRing`） | 画全部，`12px/400` |
| 行间微标签（Sub-line tags） | **不画** | 仅从句标签 | 画，`12px/400`（严禁 9.2 / 10 / 11px） |
| 连接词椭圆圈 / 五角星 / 弯括号 | **不画** | **不画**（仅全览保留简化手绘括号，**删除双圈绿椭圆与红五角星装饰噪音**） | 仅保留与当前线型一致的简化符号 |
| 修饰弯箭头 | **不画** | **不画**（保留给全览，右缘超界时裁剪或省略箭头） | 允许，受右边界裁剪约束 |
| 底部图例条 | **只解释主干两条线（主语线、谓语线）** | 只解释当前出现的图例项 | 只解释全览实际使用的线型；结构树视图不显示划线型图例 |

**其他长难句细则：**
- 阅读纸底色统一 `at.ListPane`（或 `Surface`），**不铺从句彩色背景块**，靠线型与文字墨色承担层级。
- 行高不再写死 `LineHeight(2.68)`：主干层保持自然紧凑阅读行距（约 `1.75–1.9`）；含行间标签的层按实际标签通道高度计算行距（上限 `2.15`），保证行间 `12px` 标签与上下行文字之间净间距均 `≥4px` 不贴字。
- 同行标签水平碰撞避让放不下时，**省略次要标签（保留词内下划线区分）**，不允许标签互相压叠或溢出窗口右缘。
- **色彩与对比度（修 M3 P0）**：`grammarInkFor`、从句主/宾/谓语色、介短/非谓语线色全部收敛为具名语义角色（在 `theme.go` 统一计算，组件只读字段）；在 `ListPane` 与 `Surface` 两种实际阅读底色上，`Over` 合成后**文字对比度必须 ≥4.5:1、划线/线条/图形对比度必须 ≥3:1**（现值 3.44–3.78:1 的文字与 2.09–2.34:1 的划线均判定为不达标，必须调深）。`coral` 等浅色主题下琥珀/青绿线色自动换成对比度达标的深色替代。
- **悬停聚光灯**：悬停某词块时非关联词段透明度最多降到 `0.55`（不低于 0.5），移开恢复，不叠荧光底色块。
- **框架红线（`RichText`）**：`RichText` 内联文本子元素上**严禁链式调用 `.Padding()`、`.Radius()`、`.Border()`、`.Background()`**（mygo 不支持，属于无效或错位写法，如 `grammar_render.go:1225,1234` 必须移除）；背景块、胶囊留白、圆角框需求一律由外层 `ui.Box` 或自绘层（`drawMark`）承担。

### 6.6 Android 跨 App 悬浮球与悬浮卡片（Kotlin `OverlayCardView` / `FloatingOverlayService`）

**定位与三档模式（解决与手机系统自带翻译重复、屏幕长期挂球碍眼）：**
- 手机复制时系统会弹自带的「翻译」按钮；我们不走后台监听剪贴板（Android 10+ 后台读剪贴板被系统禁止），改走用户主动触发的三条互补路径：
  1. **长按菜单优先（默认推荐）**：不启动常驻悬浮球；用户在 X/浏览器等 App 长按选中文字 → 系统菜单 `PROCESS_TEXT`（或分享 `ACTION_SEND`）→ 弹出我们的 `OverlayCardView`。该模式下设置页提供「如何找到长按翻译入口」的简短引导与跳系统默认打开方式说明。
  2. **快捷磁贴单次卡片（无常驻球，用完即走）**：下拉通知栏点击「fast悬浮译」磁贴（`FloatingTileService`）→ 直接打开一次 `OverlayCardView` 读当前剪贴板翻译（`ACTION_OPEN_CARD` 带 `extra_no_ball = true`）→ **用户关闭卡片后直接 `stopSelf()` 停止前台服务，不在屏幕上留下悬浮球**。磁贴图标副标题如实显示当前模式（如「弹一次」/「开悬浮球」），不再只是“开关常驻球”。
  3. **常驻悬浮球模式**：用户明确喜欢悬浮球时开启；球贴边可见宽 ≥44dp、不透明度 ≥0.72，点击球弹卡片，卡片关闭后球归位；拖到底部 `X` 松手停止服务。底部磁吸关闭区避开系统导航手势区上沿 ≥16dp。

**悬浮卡片 Window 与交互契约：**
- **窗口尺寸**：外层 scrim 容器可 `MATCH_PARENT` 用于拦截外部点击，但 scrim 背景只用低刺激半透明（`Color.argb(48, 15, 20, 25)` 左右，避免像锁屏死机）；**点击 scrim（卡片外部）必须触发 `dismissAnimated()` 关闭卡片退回原 App**，点击 `cardContainer` 内部拦截触摸不穿透。
- **卡片尺寸**：宽 `min(屏宽 - 32dp, 400dp)`；最大高度 ≤ 屏幕可用高度（扣除状态栏与底部导航栏）的 **78%**；内容区 `ScrollView` 可滚动，**底部动作栏固定在 `ScrollView` 之外**，保证「朗读」「+ 生词本」「重试/关闭」永远贴底可见。
- **IME 键盘适配**：`TYPE_APPLICATION_OVERLAY` 下 `SOFT_INPUT_ADJUST_RESIZE` 不可靠，必须额外通过 `OnGlobalLayoutListener` 或 `WindowInsets` 监听 IME 高度，动态给卡片容器底部加 padding/平移，确保手动输入时 EditText 与底部按钮均不被键盘盖住。
- **单实例互斥，禁止叠窗**：全局同一时刻只允许存在一个 `OverlayCardView` Window。常驻服务、快捷磁贴、`ProcessTextActivity` 任一入口要弹新卡片前：若已有卡片正在显示，先关闭旧卡片（或通过共享回调把新原文送进现有卡片刷新），绝不叠加两个全屏 Window。`ProcessTextActivity` 在 Manifest 中加 `android:launchMode="singleTop"` 并实现 `onNewIntent` 处理新文本；`ACTION_SEND` 用 `getCharSequenceExtra(Intent.EXTRA_TEXT)`（兼容 `Spanned` 转纯文本）而非只读 `getStringExtra`。
- **异常不静默、不锁死（修 M4 P0）**：`WindowManager.addView` 的 `runCatching` / `try-catch` 必须捕获异常并执行恢复分支（`cardView = null`、恢复 `ballView` 可见、记录日志并提示失败或停止服务），严禁吞掉异常后留下“球隐藏 + `cardView` 非空”的死锁状态；同理所有涉及落盘与网络回调的 catch 块禁止空实现。
- **卡片内部信息层级（对应 mygo 字阶，全部整数 sp）**：
  - 顶栏：左侧来源引擎/模式短标签（`FontMicro` 12sp / 400，`TextMuted`），右侧关闭图标按钮（热区 48×48dp）。
  - 词头：`FontPopupHead`（24sp，`Typeface.SERIF_BOLD`）+ 音标（12sp，`TextMuted`）；右侧朗读小图标（热区 48×48dp）。
  - 词性：12sp / 400（`Typeface.NORMAL`，禁用 `DEFAULT_BOLD` 与等宽），用「·」分隔或浅底小标签。
  - 释义与译文正文：`FontBody`（14sp / 400，`Text`），行距 1.5；例句/补充说明 13sp / 400（`TextSec`）。
  - 底部固定动作栏（栏高 ≥56dp，按钮热区 ≥48dp 高，禁止 34/38dp 小按钮）：次要文字按钮「朗读」（`TextSec`）+ 次要描边按钮「重试」（仅失败态或长按/更多里常规提供）+ 主操作「+ 生词本 / ✓ 已存」（保存态用 `AccentSoft` + `Accent` 文字，不堆两个实心按钮）。
- **卡片四态与数据一致性**：
  - 加载态：显示当前正在翻译的原文摘要（2 行截断）+「正在翻译…」轻量文案或 Spinner，不白屏干等。
  - 空剪贴板态：明确文案「剪贴板为空，复制英文后点此粘贴」+ 手动输入 `EditText` + 主按钮「翻译」（热区 ≥48dp）。
  - 错误/超时态：9 秒超时或网络失败时显示真实可读原因 + 主按钮「重试翻译」；单词查询离线命中时不进入联网错误态。
  - 缓存一致性（修 M4 实证）：`OverlayBridge.lastClipResult` 仅在 `cached.source == 当前待查原文` **且** `cached.targetLang == cfg.targetLang` **且** `cached.engineMode == cfg.engineMode` 时才允许直接回显；手机端切换目标语言、切换引擎、修改主题时必须立即调用 `SyncConfig`（`OverlayBridge.updateConfig`）并**清空 `lastClipResult`**，杜绝切换语言后悬浮卡片仍弹旧语言译文。
- **离线词典诚实状态（修 M4 P1）**：`Store.load()` 只有在词典资源真实加载且词条数 >0 时才能置 `ready = true`；资源缺失、解压失败、文件损坏一律置 `ready = false` 并保存可读原因。手机查词页如实显示「离线词库未就绪（原因），当前使用在线翻译」，**严禁显示「已就绪，共收录 0 词条」**。加载中状态与未就绪状态分开显示。

### 6.7 划词图标与 OCR 截图交互（`selicon.go` / `snip.go`）

- **划词图标不闪跳**：禁止先 `ShowInactive()` 把窗口显示在旧坐标/原点、再异步移动到目标位置；必须先计算好目标屏幕坐标（多显示器虚拟屏幕坐标，含负坐标 X 时统一用 `math.Round` 避免偏 1px），在隐藏状态下 `SetPos` 到位后再显示。
- **自定义 AI 指令触发**：点击划词图标上的自定义 AI 动作时，直接发起对应 AI 请求，不预先触发一次无用的普通机翻（修 `selicon.go:1089` 双重请求浪费）。
- **触发误触防护**：拖选空白、双击、非文本控件选区、鼠标点击选中既有文字但未形成新选区等场景遵循 `selection_policy.go` 阈值；连续快速划词只保留最后一次有效请求（旧请求取消并更新到对应 UI 代次，不回填过期结果）。
- **OCR 截图遮罩（`snip.go`）**：选区描边颜色走当前主题 `Accent`（禁止硬编码 BGR 蓝框如 `0x00EB6325`）；选区上方显示像素尺寸提示（如 `640 × 180`，12px/400）与「Esc 取消 · Enter 确认」键帽提示；识别中给出明确状态，无文字时提示「未识别到文字，可重选区域」，识别失败在可见界面显示原因与「重试截图」（严禁只写日志不通知用户，`ocr.go:180` 类静默失败必须修）；取消/退出时同步调用 `win.Update` 立即清屏。

## 7. 组件、状态与文案契约

### 7.1 按钮五态（`normal / hover / pressed / selected / disabled` 全部走语义 Token）

| 类型 | normal | hover | pressed | selected | disabled |
| --- | --- | --- | --- | --- | --- |
| 主操作（实心，每屏/每卡最多 1 个） | `Accent` 底 + `AccentText` 字 | `AccentHover` 底 | `AccentPress` 底 | 保持 `Accent`（主操作不需 selected） | `SurfaceHover` 底 + `TextDisabled` 字，关闭框架自动二次降透明度 |
| 柔和推荐（预设等长文案，非唯一主操作） | `AccentSoft` 底 + `AccentPress` 字 | `AccentRing` 30% Over `Surface` | `AccentRing` | `AccentRing` 边 | `SurfaceSubtle` + `TextDisabled` |
| 次要描边 | `Surface` 底 + `BorderCtrl` 边 + `Text` 字 | `SurfaceHover` 底 + `BorderHover` 边 | `SurfacePress` 底 | `AccentSoft` 底 + `AccentRing` 边 + `Accent` 字 | `SurfaceSubtle` 底 + `TextDisabled` 字 |
| Ghost 图标/文字按钮 | `TextSec`（透明底） | `SurfaceHover` 底 | `SurfacePress` 底 | `AccentSoft` 底 + `Accent` 字 | `TextDisabled` |

- 禁用态**显式指定颜色角色并关闭框架默认 Alpha 叠加**（`Disabled` 自动改透明度会导致字色不可控），并在语义色测试里覆盖五态。
- 纯图标按钮必须有 tooltip（说明功能+快捷键）与 `Label`；复制成功 2 秒内图标变 `Success` 小勾并附「已复制」tooltip/文字，2 秒后恢复。

### 7.2 文案去开发者黑话

- 「自动兜底」→ 界面显示 **「智能竞速」**（说明：「有道 / 微软 / 谷歌多引擎同时请求，最快返回者优先」），状态栏显示实际命中引擎名（如「微软 · 0.6s」），不写笼统「极速引擎」。
- 「腾讯 HY」→ **「腾讯混元」**。
- 「AI 精翻」「AI 指令」边界混淆 → 设置分组重命名为「AI 服务」（模型接入、Key、端点与模型选择）与「自定义指令」（划词弹窗里的自定义 AI 动作管理）。
- 报错文案说人话：不裸显超长英文堆栈或完整内部模型 ID（模型 ID 放到设置页「查看详情/复制诊断信息」里，卡片主错误行写「模型服务暂时不可用（鉴权失败/超时/限流）」）。
- 标点统一：中文文案括号统一全角「（）」，快捷键组合或代码参数统一半角，不混用「（Alt+D)」。
- 隐私路径脱敏：界面展示数据文件位置时显示「本地数据目录」或末级文件名（如 `vocabulary.json`），**不在主界面直接暴露含 Windows 用户名的完整 `C:\Users\<name>\...` 路径**（复制诊断信息功能可另提供）。

### 7.3 空 / 错 / 载 / 成功 / 部分失败 五态模板（全端统一）

1. **空态（首次进入无数据）**：
   - 不给 90% 纯白大空房间，也不给三组「全部 (0) 生词 (0) 例句 (0)」。
   - 结构：一句明确的状态说明（14px `TextSec`）+ **2–3 条可点击示例/最近记录胶囊**（如「试一句：The quick brown fox…」或真实最近查询，有历史优先显示最近 2–3 条，无历史显示内置示例）+ 一行键帽操作提示（如 `Ctrl+V` 粘贴、`Enter` 翻译键帽样式 `SurfaceSubtle` 底 `BorderSubtle` 边 12px）。
   - 不生造额外圆角大卡片，直接落在纸面留白区，左对齐当前内容网格。
2. **加载态**：
   - `<150ms` 的本地离线查询不显示任何 loading，直接出结果。
   - 普通机翻 / OCR：轻量文字「翻译中…」「识别中…」+ 保留原文可见，不用大块转圈遮罩。
   - 长耗时 AI（AI 长难句分析、AI 精翻、写作批改、词库联网导入）：`ui.Spinner`（主题色）+ 明确阶段短文案，加载期间禁用并隐藏「保存笔记/生词」主按钮。
3. **错误/超时态（所有联网模式通用）**：
   - 行内或结果区内显示 `Danger` 小图标 + 可读原因（1–2 行）+ 紧邻「重试」按钮（热区达标）；**机翻、AI 词典、AI 精翻、长难句、写作全部都要有重试入口**（修 `popup_view.go:146` 只给 `modeTranslate` 重试的缺陷）。
   - 用户输入原文与已成功的部分内容不清空；截图/识别失败必须在可见窗口反馈（禁止只 `log.Printf`）。
4. **成功态**：2 秒瞬时 `Success` 小勾或短文字（「已复制」「已保存」），不弹顶部绿横幅、不铺绿底块。保存失败立即显示 `Danger` 原因，不显示成功。
5. **部分失败/降级态（竞速多引擎、在线词典部分超时、离线词库未就绪）**：正常展示已拿到的结果，在状态行用 `TextMuted`/`Warning` 小字如实标注「离线词库未就绪，当前为在线释义」「部分引擎超时，已采用微软结果」，不整屏报错也不隐瞒降级。

### 7.4 危险与不可逆操作契约

- **「原地替换」（`replaceSelectionFunc`）**：
  - 执行前把当前选中文本/原文快照到内存撤销槽；检查替换函数返回值（修 `popup.go:562` 丢弃返回值），失败在界面显示 `Danger` 原因（如「目标输入框不支持替换，已为你复制到剪贴板」并提供复制兜底按钮），绝不静默无反应。
  - 替换成功后 10 秒内在原按钮位置显示「已替换 · 撤销」（`Accent` 文字按钮），点击恢复原快照并再提示一次结果。
- **删除与清空**（生词单条/批量删除、清空生词本、清空翻译历史、删除自定义指令）：
  - 单条删除：执行后立即在列表原位或底部显示 5 秒「已删除 · 撤销」条（内存暂存被删项，撤销时原位插回）。
  - 批量清空 / `Clear()`：必须弹二次确认（说明会删除多少条、不可批量恢复则明示），确认后调用存储层并**检查 `error` 返回值**；只有返回 `nil` 才更新界面并提示成功，返回 error 时保留列表数据并显示失败原因（修 M4 报的 `Clear()` 丢 error 报成功问题）。

### 7.5 读屏与可访问名称（`Label` / `accessibility`）

- 可见文字与控件 `Label` 严格使用同一套短词（如可见「查词」→ `Label("查词")`，可见「句法」→ `Label("句法")`），不再出现界面写「查词」读屏念「词典」的错位。
- 图标按钮 `Label` 写动作全称（如「朗读单词」「复制译文」「收起弹窗」），不重复粘贴可见装饰符号。
- 长难句色线与线型并行编码：每种线型在 12px 图例文字中有对应名称，不单靠颜色传递从句类别。

## 8. 间距微反馈与动效

- 阅读面与弹窗只做 120–180ms 的颜色/透明度过渡（Android `OverlayCardView` 入场 160–190ms 可保留，出场 ≤140ms）；拖动悬浮球/窗口位置时不做插值延迟跟手，拖动松手后的贴边归位动画 ≤220ms。
- 不使用弹跳、发光、呼吸、无限循环自动播放装饰动画；`applyTheme` / `SyncConfig` 在主题与配置未变化时直接返回，避免拖动或状态刷新时整棵树重建。

## 9. 禁止项汇总（红线清单）

1. 禁止暗色模式与 `dark` 分支残留（桌面 `newDarkAppTheme`、`resolveMobileDarkTheme`、手机 `dark` 选项、`OverlayPalette.dark` 全部移除）。
2. 禁止多层套框：圆角纸面内再套圆角框、卡片内套带框修订卡、空态套双层描边盒；禁止同屏 >1 个投影元素。
3. 禁止横向错位沙漏排版；桌面宽屏（≥960）禁纵向堆叠长文对照，窄弹窗（<720）与手机窄屏禁硬塞 50:50 左右双栏。
4. 常规浅色主题禁暖灰底叠脏白块；`paper` 主题全屏禁出现任何 `#FFFFFF`（含 Kotlin 胶囊、微标、图标衬底）。
5. 禁止除纯 ASCII 等宽键帽 `FontKeycap`（11px）外的任何 `<12px` / `<12sp` 字号、禁止任何 `x.5` 半像素字号、中文正文非 400 字重、词性粗体等宽字、词头 <26px（主窗口）或 <24px（窄弹窗/悬浮卡片）非衬线字。
6. 禁止在 `RichText` 内联子元素上调 `.Padding` / `.Radius` / `.Border` / `.Background`。
7. 禁止组件内硬编码颜色（hex / `Color.parseColor` / `0x00...` 色值，允许白名单仅限 `theme.go`、Go `OverlayConfig` 默认兜底与 Kotlin `OverlayTheme.kt` 冷启动兜底色板——三处色值必须一致）。
8. 禁止顶层符号 `¶` 充当导航图标、无文字无 tooltip 的图标按钮、可见文案与 `Label` 不一致。
9. 禁止空 catch / `runCatching` 吞异常不回滚状态、丢弃存储/替换 `error` 返回值仍报成功、失败不显示重试入口、离线假就绪。
10. 禁止被动划词/自动弹窗无条件 `win.Focus()` 抢键盘焦点；禁止先 `Show` 后移位的图标闪烁；禁止同一时刻叠两个跨 App 翻译全屏 Window。
11. 禁止跟手机系统自带剪贴板翻译气泡硬抢：默认推荐无球长按/单次磁贴模式，常驻球必须用户显式选择才出现。

## 10. 可执行守卫与验收门禁

规范必须能被执行器抓到，不能只靠人读散文。以下检查纳入仓库测试与交付脚本：

### 10.1 静态守卫测试（扩展 `shift_left_guard_test.go` 等，覆盖 Go 全量 + Kotlin）

1. **扫描范围**：根目录全部非测试 `.go`（**不再跳过 `mobile_theme.go` 或任何 `mobile_*.go`**）+ `internal/androidlookup/android/*.kt`。
2. **硬编码颜色守卫**：AST/正则检测非白名单文件中的 `ui.Hex("#` / `Color.parseColor("#` / `Color.rgb(` / 绘制用 `0x00` BGR 常量；`theme.go` 白名单内检查 `dark` 色值（`#0D1117`、`#161B22` 等）已清零；校验 `theme.go` 与 Kotlin 冷启动兜底 palette 的关键色值完全一致（防止两份兜底表漂移）。
3. **字号与字重守卫**：AST 解析所有 `FontSize(...)` 常量实参（含常量引用解析）与 Kotlin `setTextSize(..., Nf)`，断言 **`12 <= N` 且 `N` 为整数**（仅 `FontKeycap = 11` 例外，限纯 ASCII 等宽键帽/快捷键微标）；检查 `FontWeight` 在正文/列表组件中不为 500+（标题/词头组件白名单豁免并注释理由）。
4. **框架契约守卫**：AST 链式调用检查 `RichText` 子节点（含链式 `.Text(...)` 构造表达式）不出现 `.Padding(`、`.Radius(`、`.Border(`、`.Background(`。
5. **暗色守卫**：断言 `AccentTheme == "dark"` 经 `normalizeAccentTheme` 后必为 `"sky"`；源码中不存在 `newDarkAppTheme` 调用与 `OverlayThemes` 的 `dark` 分支。
6. **长难句默认层守卫**：测试 `effectiveGrammarLayer` 对主窗口、笔记页、弹窗三种入口及零值/未知值输入一律返回 `grammarLayerBackbone`；测试弹窗 reset/save 流程包含 `grammarLayer` 字段；测试 `grammarInkFor` 全部角色在 `ListPane` 与 `Surface` 两底色上 `Over` 后文字 ≥4.5:1、线型 ≥3:1。
7. **状态诚实守卫/单测**：离线词典 `Store.load()` 在缺失文件/损坏文件时 `ready == false`；`OverlayBridge` 缓存命中测试覆盖「原文不同 / 目标语言不同 / 引擎不同均不命中旧结果」；生词清空失败路径测试断言返回错误且界面数据未清空。

### 10.2 真实窗口与真机取证（截图必须带身份 manifest）

- **桌面**：`.\scripts\ui-evidence.ps1` 覆盖关键状态与至少 `sky` + `paper` 两套主题（`paper` 额外做画面纯白像素扫描或控件树背景断言）。每个目录含 `manifest.json`（commit、`git_dirty`、exe SHA256、配置、主题）、`screenshot.png`、`control-tree.txt`。manifest 与当前 HEAD / exe 对不上的一律不算证据。重点核对：主工作台空态、词典双栏、长难句默认主干（主窗口与弹窗一致）、写作单主按钮、设置分组与 ≤760px 行宽、弹窗默认单列。
- **手机端**：新增 `.\scripts\android-ui-evidence.ps1`（本轮落地），通过 `adb` 连接已授权真机/模拟器，逐场景抓取 `screenshot.png` + `uiautomator dump` XML（`window_dump.xml`）并生成 `manifest.json`（commit、APK SHA256、设备型号、分辨率/density、配置、`accentTheme`）。覆盖场景清单：
  - 查词（空态、词条结果、离线未就绪降级态）、翻译（空态、结果态、失败重试态、语言 Sheet、键盘弹起态）、生词（列表、复习卡片、空态、删除撤销条）、设置（悬浮窗三档模式与主题 5 卡）；
  - 悬浮球（非贴边、贴边露出宽度断言）；
  - 悬浮卡片（单词结果、整句结果、空剪贴板、9s 超时/失败重试、键盘弹起不被遮、外部点击收起、磁贴单次卡片关闭后无球残留、与 `ProcessTextActivity` 连续触发不叠窗）。
  - 从 `uiautomator` XML 自动断言可点击节点 `bounds` 宽高（目标 ≥48dp 换算像素，硬底线 44dp）。

### 10.3 提交前检查与交付纪律

- 代码改动先跑：`gofmt -w`（全部改动 `.go` 文件）、`go vet ./...`、`go build ./...`、`go test ./...`。子代理并行施工时严禁各自跑构建/测试，统一由主线程串行验收。
- 行为发生变化时递增版本号，一个分发包对应一类已验证改动；执行 `.\build.ps1 -Package` 重新构建 exe、校正快捷方式并生成 `dist/` zip 与 sha256。
- `git commit` 与 `git push` 必须等用户明确审查确认后再执行（用户全局硬红线，高于自动推送惯例）。
