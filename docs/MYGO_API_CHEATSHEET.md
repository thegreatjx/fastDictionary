# MyGo v0.10.0 与 fastDictionary UI API 速查表（Cheatsheet）

> **用途**：给 UI 施工工人直接查阅的真实 API 签名，杜绝每个子代理反复去 Go module cache 翻源码查 API。
> 本表所有签名与 struct 字段于 2026-12-25 从本机 `github.com/egoist/mygo@v0.10.0` 源码与项目源码**自动提取**，可直接信任使用。
> 若本表确实没有你要的符号：只允许用 `rg "func .*符号名"` **精确查单个符号定义（最多 5 次查询）**，严禁 `Get-Content` / `Read` 通读 `api_gen.go` 等大文件。

框架版本锁定：`github.com/egoist/mygo v0.10.0`、`github.com/lobehub/lobe-mygo v0.0.0-20261116124832-d88b4ad7f238`（见 `go.mod`）。

## 1. 核心构造器（`ui` 包，返回 `ui.Element`）

- `ui.Column(c *Context) Element`
- `ui.Row(c *Context) Element`
- `ui.Box(c *Context) Element`
- `ui.Button(c *Context, label string) Element`
- `ui.ButtonBase(c *Context) Element`
- `ui.Switch(c *Context, on *bool) Element`
- `ui.Checkbox(c *Context, checked *bool, label string) Element`
- `ui.Slider(c *Context, value *float64, lo float64, hi float64) Element`
- `ui.Spinner(c *Context) Element`
- `ui.TextInput(c *Context, value *string) Element`
- `ui.Text(c *Context, s string) Element`
- `ui.RichText(c *Context, spans ...Span) Element`
- `ui.Scroll(c *Context) Element`
- `ui.Divider(c *Context) Element`
- `ui.List(c *Context, s *ListState, n int, row ...func(int)) Element`（**第 2 个参数是 `*ListState`**，需持有 `var s ui.ListState` 并给列表容器明确高度或 `FillHeight()`）

## 2. `Element` 链式方法（签名全部来自 `api_gen.go`）

子元素填充真实签名（定义于 `frame.go`）：`Children(fn func()) Element` → 标准写法：`ui.Column(c).FillWidth().Children(func() { ... })`。

- **尺寸与填充**：`Width(v float32) Element`；`Height(v float32) Element`；`MinWidth(v float32) Element`；`MaxWidth(v float32) Element`；`MinHeight(v float32) Element`；`MaxHeight(v float32) Element`；`FillWidth() Element`；`FillHeight() Element`；`Grow(f float32) Element`。
- **内外边距与间距**：`Padding(v ...float32) Element`；`PaddingX(v float32) Element`；`PaddingY(v float32) Element`；`PaddingStart(v float32) Element`；`PaddingEnd(v float32) Element`；`Margin(v ...float32) Element`；`MarginX(v float32) Element`；`MarginY(v float32) Element`；`Gap(v float32) Element`。
- **对齐与排布**：`AlignItems(a Align) Element`；`AlignSelf(a Align) Element`；`Center() Element`；`Dividers(width float32, c Color) Element`。
- **字体与颜色**：`Font(family string) Element`；`FontSize(v float32) Element`；`FontWeight(w int) Element`；`LineHeight(m float32) Element`；`TextColor(c Color) Element`；`SingleLine() Element`。
- **背景边框圆角**：`Background(c Color) Element`；`Border(width float32, c Color) Element`；`BorderColor(c Color) Element`；`Radius(r ...float32) Element`。
- **状态与交互**：`Clicked() bool`；`Changed() bool`；`Disabled(d bool) Element`；`Selected(on bool) Element`；`Hovered() bool`；`Focused() bool`；`Focusable() Element`。
- **无障碍与标识**：`Label(s string) Element`；`Description(s string) Element`；`LabelledBy(label Element) Element`；`Tooltip(s string) Element`；`Role(r Role) Element`；`Unselectable() Element`；`Selectable() Element`。
- **滚动与挂载**：`TrackScroll(s *ScrollState) Element`；`AttachTo(target Element, at Anchor, self Anchor) Element`。

## 3. `Context`（`c *ui.Context`）与窗口重绘

- `Theme() *Theme`
- `SetTheme(t *Theme)`
- `SafeArea() (float32, float32, float32, float32)`
- `Size() (float32, float32)`
- `Shortcut(mods Modifiers, key Key) bool`
- `ShortcutRepeated() bool`
- `OnShortcut(mods Modifiers, key Key, fn func())`
- `ReadClipboard() string`
- `WriteClipboard(s string)`
- `After(d time.Duration)`
- `Invalidate()`
- `OpenURL(url string)`
- `MeasureText(width float32, spans ...Span) (float32, float32)`

**窗口重绘 `win.Update`**：签名是 `Window.Update(fn func())`，调用写法：`win.Update(func() { ... })`；纯触发重绘写 `win.Update(func() {})`。禁止写无参 `win.Update()`（编译失败）。

`Window` 常用方法（来自 mygo 根包）：

- `Show() { onMain(w.show) }`
- `ShowInactive() { onMain(w.showInactive) }`
- `Hide()`
- `Focus() { w.do(platform.Window.Focus) }`
- `Blur() { w.do(platform.Window.Blur) }`
- `Close() { onMain(func() { w.close() }) }`
- `SetPosition(x, y int)`
- `Position() (x, y int)`
- `SetSize(width, height int)`
- `Size() (width, height int)`
- `SetBounds(r Rectangle)`
- `Bounds() Rectangle`
- `Update(fn func())`
- `Invalidate()`
- `IsFocused() bool { return get(w, platform.Window.IsFocused) }`

## 4. `ui.RichText` 与 `ui.Span` 真实结构

`ui.RichText(c *ui.Context, spans ...Span) Element`：变参传的是 **`ui.Span` 结构体**。`Span` 字段：

- `Text            string`
- `Font            string // a family, as for Element.Font`
- `Size            float32`
- `Weight          int`
- `Italic          bool`
- `Color           Color`
- `Underline       bool`
- `WavyUnderline   bool`
- `DottedUnderline bool`
- `Strikethrough   bool`
- `DecorationColor     Color`
- `DecorationThickness float32`
- `UnderlineOffset float32`
- `Background Color`
- `Radius float32`
- `PaddingX, PaddingY float32`
- `PaddingStart  float32`
- `LetterSpacing float32`
- `NoLetterSpacing bool`
- `Features        string // as for Element.FontFeatures, comma separated`
- `Lang            string // the language, as for Element.Lang`
- `ObjectWidth, ObjectHeight, ObjectDescent float32`
- `BaselineShift float32`
- `Shadow TextShadow`
- `solid bool`
- `offsetSet bool`
- `strokeWidth float32`
- `strokeColor Color`
- `strokeSet   bool`
- `shadowSet bool`
- `colorSet, decoColorSet bool`

**注意**：链式 `.Padding()/.Radius()/.Border()` 只作用于外层 `Element`，不要指望在 `RichText` 内联子文本上挂胶囊圆角与内边距——需要胶囊底/留白用外层 `ui.Box` 包一层再挂 `Background`/`Padding`/`Radius`（项目 `DESIGN.md` §6.5 已要求）。

## 5. `ui/mobile` 包真实 API（import `"github.com/egoist/mygo/ui/mobile"`）

- `func TopBar(c *ui.Context, o TopBarOptions) ui.Element`
- `func BottomBar(c *ui.Context, selected *int, buttons ...BarButton) ui.Element`
- `func Drawer(c *ui.Context, open *bool, o DrawerOptions, content func())`
- `func FloatingButton(c *ui.Context, label string, icon func(p *ui.Painter, r ui.Rect, color ui.Color)) ui.Element`
- `func Switch(c *ui.Context, on *bool) ui.Element`
- `func Ink(e ui.Element) ui.Element`
- `func ListRow(c *ui.Context, o RowOptions) ui.Element`
- `func Section(c *ui.Context, header string, rows func()) ui.Element`
- `func SetLook(l Look) { look = l }`
- `func Current() Look`
- `func PageView(c *ui.Context, s *PageState, count int, page func(i int)) ui.Element`
- `func PageDots(c *ui.Context, page, count int) ui.Element`
- `func Sheet(c *ui.Context, open *bool, o SheetOptions, content func())`
- `func ActionSheet(c *ui.Context, open *bool, o ActionSheetOptions, actions ...Action)`
- `func SwipeRow(c *ui.Context, s *SwipeState, o SwipeOptions, content func()) ui.Element`
- `func Wheel(c *ui.Context, value *int, items []string) ui.Element`
- `func TimePicker(c *ui.Context, value *time.Time) ui.Element`
- `func DatePicker(c *ui.Context, value *time.Time) ui.Element`
- `func Zoomable(c *ui.Context, z *ZoomState, o ZoomOptions, content func()) ui.Element`

**`mobile.TopBarOptions`** 字段：`Title string`；`Leading, Trailing func()`；`Large bool`；`Background *ui.Color`
**`mobile.BarButton`** 字段：`Label string`；`Icon func(p *ui.Painter, r ui.Rect, color ui.Color)`；`Badge string`
**`mobile.DrawerOptions`** 字段：`Width float32`；`End bool`
**`mobile.RowOptions`** 字段：`Title, Subtitle string`；`Leading, Trailing func()`；`Disclosure bool`
**`mobile.PageState`** 字段：`Page int`；`offset ui.Point`；`width  float32`；`last   int`
**`mobile.SheetOptions`** 字段：`Detents []float32`；`NoGrabber bool`；`NoDismiss bool`；`Background *ui.Color`；`Label string`
**`mobile.ActionSheetOptions`** 字段：`Title, Message string`；`Cancel string`
**`mobile.SwipeAction`** 字段：`Label string`；`Color       *ui.Color`；`Destructive bool`；`OnTap       func()`
**`mobile.SwipeState`** 字段：`offset ui.Point`；`open   bool`
**`mobile.SwipeOptions`** 字段：`Leading, Trailing []SwipeAction`
**`mobile.ZoomState`** 字段：`Scale, X, Y, Rotation float32`
**`mobile.ZoomOptions`** 字段：`Min, Max float32`；`DoubleTap float32`；`Rotate bool`

## 6. fastDictionary 自有共享组件与测试工具（优先复用，不要重造）

- `func HelperText(c *ui.Context, t *ui.Theme, text string) ui.Element  // 定义于 theme.go`
- `func PageTitle(c *ui.Context, t *ui.Theme, title, sub string)  // 定义于 theme.go`
- `func SectionTitle(c *ui.Context, t *ui.Theme, text string) ui.Element  // 定义于 theme.go`
- `func PrimaryButton(c *ui.Context, t *ui.Theme, label string, disabled ...bool) ui.Element  // 定义于 theme.go`
- `func SecondaryButton(c *ui.Context, t *ui.Theme, label string, icon ...*ui.SVG) ui.Element  // 定义于 theme.go`
- `func LoadingSecondaryButton(c *ui.Context, t *ui.Theme, idleLabel, busyLabel string, busy bool, icon ...*ui.SVG) ui.Element  // 定义于 theme.go`
- `func GhostButton(c *ui.Context, t *ui.Theme, label string) ui.Element  // 定义于 theme.go`
- `func AccentSoftButton(c *ui.Context, t *ui.Theme, label string) ui.Element  // 定义于 theme.go`
- `func DangerGhostButton(c *ui.Context, t *ui.Theme, label string) ui.Element  // 定义于 theme.go`
- `func DangerConfirmButton(c *ui.Context, t *ui.Theme, label string) ui.Element  // 定义于 theme.go`
- `func IconButton(c *ui.Context, t *ui.Theme, icon *ui.SVG, tip string) ui.Element  // 定义于 theme.go`
- `func SurfaceCard(c *ui.Context, t *ui.Theme) ui.Element  // 定义于 theme.go`
- `func PaperPane(c *ui.Context, t *ui.Theme) ui.Element  // 定义于 theme.go`
- `func Keycap(c *ui.Context, at AppTheme, label string) ui.Element  // 定义于 theme.go`
- `func SettingCard(c *ui.Context, t *ui.Theme, title string, fn func(*settingCard))  // 定义于 theme.go`
- `func SettingRow(c *ui.Context, t *ui.Theme, label, desc string, control func())  // 定义于 theme.go`
- `func SettingSliderRow(c *ui.Context, t *ui.Theme, label, desc, valueText string, buildSlider func())  // 定义于 theme.go`
- `func LongField(c *ui.Context, t *ui.Theme, label, desc string, control func() ui.Element)  // 定义于 theme.go`
- `func SegmentedControl(c *ui.Context, selected *int, labels ...string) ui.Element  // 定义于 theme.go`
- `func SegmentedControlCompact(c *ui.Context, selected *int, labels ...string) ui.Element  // 定义于 theme.go`
- `func AppTooltip(c *ui.Context, anchor ui.Element, tip string)  // 定义于 theme.go`
- `func CleanSelectionText(s string) string  // 定义于 helpers.go`
- `func CleanOcrText(s string) string  // 定义于 helpers.go`
- `func TruncateEllipsis(s string, maxChars int) string  // 定义于 helpers.go`

- 测试 App 构造：`func newTestApp() *app  // 定义于 main_test.go`
- 测试器构造：`func NewTester(view func(c *Context), width int, height int) *Tester`（用法：`tt := ui.NewTester(func(c *ui.Context) { ... }, 880, 720); tt.Frame()`）
- `Tester` 常用方法（真实签名；`NewTester` 宽高为 `int`、`Click` 返回 `error`）：
- `SetSize(width, height int)`
- `Frame()`
- `Find(s string) (Rect, bool)`
- `Texts() []string`
- `HasText(s string) bool`
- `Click(s string) error`
- `Key(mods Modifiers, key Key)`
- `KeyDown(key Key)`
- `KeyUp(key Key)`
- `Type(s string)`
- `Focused(s string) bool`

## 7. 字阶常量（`theme.go` 当前真实值，禁止写 `<12` 或 `.5` 字面量）
```go
const (
	FontPageTitle     float32 = 20
	FontWordHead      float32 = 26
	FontPopupHead     float32 = 24
	FontSection       float32 = 15
	FontBody          float32 = 14
	FontControl       float32 = 13
	FontHelper        float32 = 12
	FontMicro         float32 = 12
	FontIPASize       float32 = 12
	SplitPaneMinWidth float32 = 720
	IconSize          float32 = 16

	LabelColumn     float32 = 112
	ControlColumn   float32 = 520
	InputWidth      float32 = 240
	ContentMaxWidth float32 = 760
	NavWidth                = 72
	ListPaneWidth           = 272

	fieldGap      float32 = 16
	fieldRowGap   float32 = 24
	controlGap    float32 = 8
	buttonPadding float32 = 12
)
```

## 8. 防返工与防空转硬规则（写代码前看一遍就够）

1. **颜色只能用 `AppTheme` 字段**（`Canvas`、`ListPane`、`Surface`、`SurfaceSubtle`、`SurfaceElev`、`SurfaceHover`、`SurfacePress`、`InputRecessed`、`Text`、`TextSec`、`TextMuted`、`TextDisabled`、`BorderHairline`、`BorderSubtle`、`BorderCtrl`、`BorderHover`、`BorderWindow`、`SheetBorder`、`Accent`、`AccentHover`、`AccentPress`、`AccentSoft`、`AccentRing`、`AccentText`、`Danger`、`DangerHoverBg`、`Success`、`SuccessSoft`、`Warning`、`TintSurface`、`TintBorder`），禁止在组件里写 `ui.Hex(...)` / `ui.RGBA(...)`。全端无 dark，`paper` 主题下禁止出现纯白 `#FFFFFF`（用 `at.Surface` / `at.SurfaceElev`）。
2. **字阶只用上面的 `Font*` 常量或整数 12–26**，中文正文/按钮 `FontWeight(400)`；词性 12px/400，词头 `FontWordHead`(26) 或 `FontPopupHead`(24) + `fontHeadword`。
3. **不要按钮套按钮**（外层 `ButtonBase` 里不要放可点按钮，拆成普通容器 + 独立按钮行）；**不要把 `ui.List` 塞进不限高的外层 `ui.Scroll`**（列表给 `FillHeight()` 或明确高度，外层不再套滚动容器）。
4. **遇到既有 `*_test.go` 硬断言了旧文案/旧尺寸与新规范冲突**：不要卡住不写代码！在主脑给定的测试文件白名单内同步迁移断言，并在测试函数上方写 `// Contract updated per docs/DESIGN.md: ...`，**绝不加 `t.Skip`、绝不删测试函数、绝不弱化断言**。主脑事后用 `python scripts/verify-gate.py` 机器比对基线 811 个测试函数与 Skip 数，任何未批准删除都会拦截——所以你有权改断言，但必须诚实改、不许删测试。
5. **防空转**：先读本文档（第 1–8 节足够写大部分代码）+ 任务书指定文件，直接照项目现有相邻组件的写法改。**只读工具调用不超过 20 次必须先落第一处代码修改**，剩余问题边写边核对，禁止无上限通读源码。
