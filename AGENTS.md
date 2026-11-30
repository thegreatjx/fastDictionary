# fastDictionary 交付流程

每次改变程序行为的代码改动，都要完整走完下面四步，不只停在 `go test`。

1. 检查：`gofmt -w` 改动文件，`go vet ./...`，`go build ./...`，`go test ./...`。
2. 提交并推送：`git push origin main`。
3. 出包并校正快捷方式：`.\build.ps1 -Package`（重新构建 GUI exe、把桌面和开始菜单
   快捷方式指回 `fastDictionary.exe`、在 `dist/` 生成 zip 与 sha256）。
4. 收尾记录：在 `CHANGELOG.md` 写入源码提交、包名、SHA256、测试数；再提交并推送。
   分发包留在仓库外的 `dist/`，不纳入 Git。

## 验证与发布契约

- **界面改动先取证。** 改 `theme.go`、`grammar.go`、`actions.go`、`settings*`、
  `home.go`、`popup*`、`selicon.go` 时，先用 `.\scripts\ui-evidence.ps1` 抓受影响的
  强调色，核对 `manifest.json` 的 commit、exe SHA256、配置和主题。
  没有 manifest 的截图不算验证；`ui.Tester` 不能替代真实原生窗口。
- **协议与优先级改动先补 fixture。** 提示词、解析器、持久化配置同一次升级；
  旧格式、错序、缺字段、整段改写、双来源/回声都要有测试。
- **同一类问题一次收口，批量出包。** 不按单个微修复出包；一个包对应一个已验证
  的类别。行为变化时递增版本号，不重复用同一个版本号发不同行为。
- **只改测试、文档、脚本且不改变二进制行为时，不重新出包。** 跑完第 1 步检查后
  直接提交；`CHANGELOG` 记为工程变更，不分发新 zip。
- **出包前确认旧进程已停止。** `build.ps1` 已负责停进程、校正快捷方式和生成
  SHA256；不要手工 `go build -o` 绕过它。

详细边界契约见 `docs/ENGINEERING_CONTRACT.md`，这些规则的来由见
`docs/RETROSPECTIVE_2026-11.md`，原生 UI 验证流程见
`.claude/skills/fastdictionary-ui-verify/SKILL.md`。

## 原生桌面 UI 硬禁令（修改界面前必检）

1. **禁止盒子套盒子**：阅读主面不套 `SurfaceCard`，优先用无框分栏 + `1px` 发丝线（`BorderHairline`）+ 留白阶梯组织层级；全屏同时带投影的元素不超过 1 个。
2. **禁止横向宽度错位**：同一纵向流内所有模块共享统一对齐网格，不允许顶栏与下方内容宽、中间插窄悬浮盒的沙漏排版。
3. **禁止暖灰底叠加纯白块**：浅色主面统一澄澈 `#FFFFFF`；暖纸（`paper`）模式下全屏禁止出现 `#FFFFFF`。
4. **禁止 Web 后台装饰噪音**：侧栏左上角不放黑底方块 Logo 和版本号胶囊；主页不放无意义的日期问候和装饰性统计仪表盘；侧栏选中项不加边框与投影。
5. **禁止 Windows 糊字写法**：中文正文与列表统一 `FontWeight(400)`、最小 `12px`；词性用衬线体禁用粗体等宽代码字；主词头 ≥ `26px` 衬线体。
6. **禁止纵向堆叠长文对照**：翻译/句法/润色一律采用左右双栏并排对照，词典查词一律采用「左词表即时联想 + 右纸面精读」。
