# bill-cleaner 1/1 DONE

## 当前进度

Windows 原生桌面和兼容 Web 已完成双语升级。简体中文为默认语言，可切换到 English。两个入口共用本机报告目录下的 `ui-settings.json`。界面文字与用户输入分开处理，账单原文、报告协议、导出内容和计算口径保持不变。应用可离线使用。

中文首页保留为默认入口，英文首页见 [README.en.md](README.en.md)。两页首屏各有六枚可点击徽章。Stars 由 Shields 根据公开仓库更新，其余五枚 SVG 随仓库提供。Stars 链接到公开仓库首页，分支链接到 main 的提交记录。构建、语言和许可链接指向对应说明、`go.mod` 与 `LICENSE`。未声明未经验证的发布版本或 CI 状态。

## 已改文件

- `internal/i18n/`、`cmd/bill-cleaner/` 增加界面词条、语言读取与原子保存、设置 API、Win32 切换和回归测试。英文 OCR 草稿支持英文收支方向，保留原始识别结果。
- `internal/review/` 的页面、语言脚本、导入与复核交互支持中英文。动态字段单独传入，保留用户填写的账户标签、商户名和备注。两个验证脚本覆盖前端语言回归。`.gitignore` 排除本机界面和审计配置。
- 两份首页、`docs/`、解析与导出模块说明构成 10 对文档，涵盖使用、开发、CLI、隐私、架构和统计口径。`DESKTOP_REQUIREMENTS.md` 作为历史需求存档。四张指定图片保持原文件，五枚本地徽章为 SVG。
- 历史交接中的机器绝对路径已改成通用说明。临时验收文件、配置、账单、报告、成品及备份均不纳入提交。

## 验证结果

- 构建使用 `GOPROXY=off`、`GOSUMDB=off`、`GOVCS=*:off`、`GOTOOLCHAIN=local` 和 `CGO_ENABLED=0`。测试在隔离目录中使用合成样本。上轮 `scripts/check.ps1 -Benchmark` 已通过，Linux amd64 与 macOS arm64 的 CLI 交叉构建成功，未在对应系统运行。
- CLI 和精简桌面各 8 个 Go 包全量测试与 vet 通过。启用本机 OCR 测试后，`scripts/relay-gate.ps1 -Release` 和 `-VerifyRelease` 均通过，含默认 Go 测试、静态检查、前端语法检查和 15 项 Node 测试。Windows GUI 子系统为 2，暂存版与根目录成品的 SHA-256 相同，`bill-cleaner.exe~` 与原始基线一致。
- 正式单文件在隔离目录启动三次，验证中英切换、导入、分类、导出界面、详情、历史重开与语言持久化，未发现监听端口。上轮浏览器已验证两个 Web 入口、损坏配置回退、窄屏布局、原始字段保留及五格式导出。
- CLI 三份样本合计导入 7 笔、排除 1 笔、待核 4 笔、有效 6 笔，净消费 185.00 元。自定义规则、两个解析样例和五种导出结构通过。
- 20 份双语文档和需求存档共 193 处链接与图片引用，已核对仓库路径、大小写、锚点、公开网址和双语代码块。四张图片无 EXIF。两版首页本地预览在桌面宽度显示一排徽章，窄屏换行，无横向溢出。
- GitHub 实测 48 个仓库页面或目录均返回 HTTP 200，涵盖上述 47 个不同的仓库目标和需求存档。中英文首页各加载六枚徽章和一张横幅，桌面宽度一排，390 像素宽度两排，均无横向溢出。已验证首页、开发指南、语言切换和解析文档的锚点。Stars 数据与公开仓库一致。
- 逐项核对 72 个变更文件、敏感信息、文件模式和暂存内容，工作区及暂存区的 `git diff --check` 均通过。四张指定图片是本次提交仅有的二进制资源。

## 发布状态

双语升级提交 `ca94bdd` 已经通过干净工作树的发布门禁和原生烟测，并推送至 GitHub。推送后通过 `git ls-remote origin refs/heads/main` 确认远端与本地一致。随后仅更新本交接记录。最终交付以包含本记录的 `main` 提交为准，根目录 EXE 的 `vcs.revision` 应与该提交相同，`vcs.modified` 应为 `false`。成品哈希随提交变化，以对应版本的 `-VerifyRelease` 输出为准。

## 下一步清单

本轮无待开发事项。未创建 GitHub Release，未修改仓库设置。后续维护可按开发指南复验。以下是旧版本记录，仅作追溯。

--- 以下保留历史交接说明 ---

# bill-cleaner 1/1 DONE

## 当前进度

本窗口已读取 `HANDOFF.md` 和工作区状态，完成交接清单中的代码评审。多笔商户组合的确认、撤销、报告校验和队列索引在 1 至 4 笔付款下保持一致，未复现需要修改生产逻辑的状态缺陷。已核对复核队列回滚、日志重放、日期闭区间、整数溢出防护、HTTP 方法与本机访问控制、导入边界和五种导出异常路径。

## 已改文件

- `internal/review/settlement_test.go` 增加 `TestSettlementGroupLengthsRoundTrip`，覆盖 1、2、3、4 笔付款的有差额组合，确认、撤销、持久化回调、报告校验和调整统计。
- `HANDOFF.md` 更新本窗口状态，保留历史交接说明供追溯。
- 未修改业务实现、生产配置、用户数据、`bill-cleaner.exe` 或 `bill-cleaner.exe~`。
- 已清理 `build/verify-local-cli.exe` 与 `build/verify-local-native.exe`。保留 `build/relay-gui.exe` 作为门禁暂存副本，并保留 `build/before-release-*.exe` 作为旧版本回滚备份。

## 验证结果

- `go test -count=1 ./...` 通过。
- `go vet ./...` 通过。
- `go test -tags desktop -count=1 ./...` 通过。
- 全部前端脚本 `node --check` 与 `node --test internal/review/statement-pdf.test.mjs` 通过，12 项测试全部通过。
- `gofmt -l .` 和 `git diff --check` 通过。Git 仅报告既有 README / relay 配置的 LF/CRLF 提示。
- `go build -ldflags "-H=windowsgui" -o build/review-check.exe ./cmd/bill-cleaner` 通过，临时检查成品 9,722,368 字节，随后已移除临时检查文件，未替换正式成品。
- `go test -run '^$' -bench '100K' -benchtime=1x -benchmem ./...` 通过。本窗口未运行 `-race`，此前环境在启用 cgo 前退出，未形成代码失败证据。
- `node relay.mjs check` 已执行但被现有 `relay.config.json` 拒绝，脚本要求交接首行 `3/2`，本窗口按用户指令使用 `1/1 DONE`。未修改协调文件。
- `node relay.mjs status` 显示接力状态为 `complete`，当前阶段为 2/2，窗口 6，无待启动阶段。基于此保持旧配置和接力状态不变。
- 收尾核查确认没有运行中的 `bill-cleaner` 进程，`tmp/` 匿名验收目录按历史交接保留。
- 未接触真实账单、运行中的程序或外部网络服务。

## 下一步清单

1. 本轮交接清单已完成，没有待接力的代码阶段。
2. 如继续维护，先读取本文件和历史说明。生产逻辑未因本轮评审修改，正式 `bill-cleaner.exe` 仍沿用上一窗口的发布成品。

--- 以下保留历史交接说明 ---

## 当前进度

第 6 窗已执行 `node "relay.mjs" bind 6` 并成功完成项目阶段 3/3 的同窗验收。Windows 默认 GUI 构建、原生隔离 EXE、兼容 Web 回环服务和发布门禁均已完成。未添加依赖，未触碰真实账单、实际配置或运行中的非本轮实例。
本轮收到收尾提醒后不再启动任何新任务，保留 DONE 状态和下方既有验证记录。

## 已改文件

- 本阶段沿用工作区中已完成的 Windows 原生界面、账户标签、个人经营商户 / 收款主体别名、本机持久化、商户双边提现、立减金 / 商户差额组合、确认与撤销、导出和统计实现。
- `README.md` 与 `internal/exporter/README.md` 已保留并说明默认 GUI 入口、账户和商户配置优先级、组合限制、差额语义、确认 / 撤销、HTTP 契约和导出统计。
- `bill-cleaner.exe` 由 `scripts/relay-gate.ps1 -Release` 重新生成。`relay.config.json`、`scripts/relay-gate.ps1` 和 `bill-cleaner.exe~` 未修改。
- `tmp/release-w5-8f1da392/` 仅存放匿名合成 CSV、隔离配置、测试报告和本轮临时 CLI。临时 Web 重启脚本已移除。

## 验证结果

- 绑定成功。所有 Go 命令均使用 `GOPROXY=off`、`GOSUMDB=off`、`GOVCS=*:off`、`GOTOOLCHAIN=local`。
- `gofmt -l .` 通过。`go test -tags desktop -count=1 ./...` 通过。`go test -run '^$' -bench '100K' -benchtime=1x -benchmem ./...` 通过。
- `pwsh -NoProfile -File scripts/relay-gate.ps1 -Release` 通过，包含 `go vet ./...`、`go test -count=1 ./...`、Node 前端语法检查、12 项 PDF / 扫描前端测试、默认 GUI 构建和 PE 检查。发布 PE subsystem 为 2。暂存与根目录成品 SHA-256 相同，哈希为 `9A0C87419093D6168D48401B61167730194981DB9EDC98A97627BB5574E1E394`。成品大小为 9,722,368 字节。
- `python -X utf8 tmp/release-w5-8f1da392/native-test.py .\\bill-cleaner.exe` 通过。隔离原生窗口验证了最小尺寸、账户标签、商户预览、冲突候选、默认未勾选、明确确认、导出、重启、规则、撤销、同额提现、单笔转账、无控制台和无 TCP 监听。工作集约 14.4 至 18.1 MiB。
- 隔离 CLI Web 回环服务验证了首页与复核页 200、四文件导入和账户标签、商户名单 204 保存、两组商户组合预览、19.50 + 29.50 → 50.00、`+1.00` 立减金净收益、冲突提示、确认 204、重复确认 409、7 条源记录、8 条导出记录、重启后配置和配对持久化。浏览器自动化宿主在本窗不可用，因此页面点击复核沿用上一窗口 Orca 回环验收记录，本窗补充了隔离 HTTP 契约复核。
- 已关闭本轮隔离 Web 服务，两个测试 PID 均已退出。`git diff --check` 通过，只有既有 LF / CRLF 提示。

## 下一步清单

本阶段无待执行代码工作。保留现有历史交接说明供追溯。后续如需维护，请在新绑定会话先读取本文件并按用户指令执行，不要自行启动接力。

--- 以下保留历史交接说明 ---

## 当前进度

第 5 窗已先 bind 5 成功。收到用户明确收尾指令后仅收取已启动的验证结果，停止开发和发布。本节优先于以下历史。已修正交易类型与商户号分列导致的误配、渠道掩盖收款主体导致的漏配，原生草稿复用收款主体，已更新两份 README 并复核本机 Web。本窗尚未执行 -Release，根目录 bill-cleaner.exe 仍是旧版，不能作为本次交付。没有新增依赖、修改两份协调文件或已有 exe~，未重置未提交改动，未新开接力。仅使用本目录隔离合成样本及回环测试服务。

## 已改文件

- internal/parser/{headers,account}.go 为独立的收款主体列保留带字段名的来源证据。internal/engine/{settlement,merchant}.go 识别交易类型拼在第一个字段前的商户号和收款主体，候选、提交校验与条件提取共用证据。cmd/bill-cleaner/merchant_windows.go 在「我的商户提现」优先填入渠道背后的具体收款主体。
- testdata/merchant.go 与 internal/integration/import_test.go 新增合成跨包测试，覆盖同号、异号、显式收款主体、无商户号提现、不同主体、普通备注。
- README.md、internal/exporter/README.md 更新账户标签优先级、独立配置、原生及 Web 操作、组合限制和差额、撤销、HTTP 契约、统计与五格式字段、指定默认 GUI 构建说明。
- tmp/release-w5-8f1da392/ 是本窗隔离目录。samples.py 生成四个匿名 CSV，native-test.py 是前窗隔离 Win32 测试脚本的副本，本窗尚未跑该脚本。compat.exe 为临时 cli 构建，web/ 为隔离测试配置及历史，web-after.json 为导出验证，app/、temp/、gocache/ 为隔离环境。前窗改动与说明保留在下方。

## 验证结果

- 所有 Go 命令设置 GOPROXY=off、GOSUMDB=off、GOVCS=*:off、GOTOOLCHAIN=local。先用新增测试复现商户号不同仍可匹配及提交、渠道掩盖明确收款主体。修改后 gofmt 已改 Go 文件，go test -count=1 ./internal/integration ./internal/engine ./internal/review ./internal/parser ./cmd/bill-cleaner -run 'Settlement|Merchant|Legacy|GroupJournal|NativeWindow|Transfer|AccountLabel' 五包通过，临时 -tags cli 构建通过。git diff --check 通过，仅已有换行提示。
- Orca 实际回环页面从四文件导入 7 笔，手填主号覆盖文件名，确认无效渠道别名提示、限定条件草稿只读、2 组多解、未勾禁用、切换清勾、Esc 返回焦点及取消不改账。375×812 首页及组合弹窗无横向溢出。1366×820 确认 19.50 + 29.50 → 50.00，7 笔源记录、8 行导出、+1.00 收益一次、净结余仍为 -60.00，竞争方案消失。JSON 核实主号、副号、经营卡和 payment/receipt/benefit 原金额。重新打开历史报告可见配置和配对，整组撤销恢复 7 行和 2 组，再单笔转账只调整 50.00。已关闭本窗页签，隔离服务退出 HTTP 204、进程退出 0。
- go test -tags desktop -count=1 ./... 与 go test -run '^$' -bench '100K' -benchtime=1x -benchmem ./... 均通过。以下为同一次单轮采样，非性能保证。
- BenchmarkPipeline100K-20 1 1205004900 ns/op 344217504 B/op 3007285 allocs/op
- BenchmarkDesktop100K/import-20 1 348188500 ns/op 80607000 B/op 403965 allocs/op
- BenchmarkDesktop100K/syncedEdit-20 1 5242200 ns/op 163272 B/op 1035 allocs/op
- BenchmarkNative100K-20 1 369334000 ns/op 80431704 B/op 403771 allocs/op
- BenchmarkClean100K/unique-20 1 260463800 ns/op 128891952 B/op 1425174 allocs/op
- BenchmarkClean100K/dense-20 1 296550100 ns/op 128282904 B/op 1350086 allocs/op
- BenchmarkMerchant100K-20 1 128013700 ns/op 52505200 B/op 1300140 allocs/op
- BenchmarkMerchantGroups100K-20 1 29808300 ns/op 11677168 B/op 320540 allocs/op
- BenchmarkReview100K/lastPage-20 1 631400 ns/op 150104 B/op 773 allocs/op
- BenchmarkReview100K/edit-20 1 224028600 ns/op 85135064 B/op 1025840 allocs/op
- 尚未运行本窗 pwsh -NoProfile -File scripts/relay-gate.ps1 -Release，未验证正式 PE GUI 与 SHA-256，未实测本次正式 Win32 成品。旧窗或临时结果不能替代本次发布。

## 下一步清单

1. 收到下一绑定指令先执行指定 bind，勿复用序号或自行启动接力。仅 当前仓库，严格离线，保持上述四项 Go 环境，用新的隔离 LOCALAPPDATA、APPDATA 和临时目录，勿触碰真实历史、配置、运行实例、已有 exe~、relay.config.json 或 scripts/relay-gate.ps1。按本节为准，旧记录中「README 未更新」「组合仅 Windows」已过时。
2. 为满足同窗验收，在下一绑定窗口复核上述 desktop 全测与 100K 基准。在同一绑定窗口执行 pwsh -NoProfile -File scripts/relay-gate.ps1 -Release。仅通过该脚本发布。检查 gofmt -l .、go vet ./...、go test -count=1 ./...、Node、go build -ldflags "-H=windowsgui" -o bill-cleaner.exe ./cmd/bill-cleaner，核实 PE GUI 子系统 2、build/relay-gui.exe 与根目录 SHA-256 相同并报告哈希。
3. 使用 python -X utf8 tmp/release-w5-8f1da392/native-test.py ./bill-cleaner.exe 在单独临时配置下复核正式 GUI 的标签、草稿、确认、重启、撤销、单笔转账、工作集和无控制台或监听。可再验证渠道和独立收款主体分列的条件填入。完成后写四节 DONE，执行 relay.mjs check，简报成品路径与验证结果。不要自行启动新会话。

---


# bill-cleaner 2/2 CONTINUE

## 当前进度

第 4 窗先 bind 4 成功。按用户收尾指令已停止开发、补测和构建，本节优先于以下历史。已补齐兼容 Web 商户组合和草稿预览，修正不同商户号合并与普通钱包提现，原生与 Web 独立合成交互均已通过。尚未更新两份 README、执行本窗完整门禁和发布，根目录 bill-cleaner.exe 仍是旧版，不可作为本次交付。本窗未重置原工作树，未修改 relay.config.json、scripts/relay-gate.ps1、已有 exe~，未启动新接力。全程离线，仅回环、合成文件、隔离目录与本次新进程，未加依赖。

## 已改文件

- internal/engine/{merchant,settlement,settlement_test}.go 排除常见钱包通用名称，到账无商户号时仍逐笔核对各支出的商户号，候选搜索及提交均拒绝同名异号混合。增加两类回归。
- internal/review/{http,settlement,settlement_http_test}.go 增加 POST api/reviews/settlements，日期查询与 JSON draft、page 参数，25 组分页，跨页冲突判定，沿用原生组合生成、确认和撤销。测试覆盖草稿不改账、手续费、冲突、重复提交与撤销。
- internal/review/web/{settlements.js,index.html,app.css,app.js,transfers.js} 嵌入组合面板、草稿预览、逐笔依据与方向、勾选后提交、切换清勾、空态及反馈。cmd/bill-cleaner/{settlement_windows,reviews_windows,controls_windows}.go 保留选中组、空列表焦点和按钮禁用、差额右对齐。
- tmp/release-w4-df1b982d/ 为本窗隔离临时目录，samples.py 生成四份匿名合成 CSV，native-test.py 仅操作其自行启动的 PID、隔离 APPDATA 和 LOCALAPPDATA。native4.exe 和 web4.exe 仅验证用。Web 服务和本次 Orca 页签已关闭，原生测试进程已退出。此前窗口改动全部保留，详见下方。

## 验证结果

Go 命令设置 GOPROXY=off、GOSUMDB=off、GOVCS=*:off、GOTOOLCHAIN=local。修改的 Go 文件已 gofmt，node --check internal/review/web/settlements.js 通过。go test -count=1 ./internal/engine ./internal/review ./cmd/bill-cleaner -run 'Settlement|Merchant|Legacy|GroupJournal|NativeWindow|Transfer' 三包通过。默认 GUI 临时构建和 -tags cli 临时构建通过。git diff --check 通过，仅原有换行提示。
- 真实 Orca 页访问独立 127.0.0.1 测试服务，四文件七笔，手填主号覆盖文件名，限定条件合成经营甲店|商户提现|M001。草稿只读，保存不改账，2 组冲突提示，默认未选，切换清勾，Esc 取消回焦，375×812 无横向溢出。19.50 + 29.50 → 50.00，确认后 7 源行、8 导出、1.00 收益仅一次，竞争候选消失。重启后名单与配对保留，JSON 导出核实主号/副号/经营卡、payment/receipt/benefit 及金额，点击撤销回到 7 笔、2 组。另验证 100.00 → 101.00 一对一提示、取消和单笔转账。
- python -X utf8 tmp/release-w4-df1b982d/native-test.py tmp/release-w4-df1b982d/native4.exe 通过。独立临时 Win32 EXE 916×624 小窗、四文件标签、空列表、我的商户提现提取及草稿、冲突、未勾拦截、取消日志零写入、合并确认、导出页统计、重启及撤销、双边等额提现确认撤销、单笔转账均通过。未发现控制台窗口或该 PID 的 IPv4/IPv6 TCP 监听，工作集启动约 14.6 MiB，操作约 18.1 MiB。五格式通过定向 Go 测试，未操作系统保存对话框。
- 未执行本窗 desktop 全测、100K 基准、-Release 门禁，未核验本次正式成品 PE 或哈希。旧窗口结果和临时程序均不能替代正式交付。

## 下一步清单

1. 按协调指令先执行新 bind，再读本节。仅 当前仓库，离线，保持四项 Go 环境和配置隔离，不触碰实际账单、设置、运行实例、exe~ 和两份协调文件。不要重复派发。
2. 优先更新 README.md 和 internal/exporter/README.md，说明标签优先级、独立商户配置、限定条件、0 至 72 小时、组合搜索上限、正负差额、确认撤销、五种导出字段与统计公式、Web 组合接口及用户指定的默认 GUI 入口。历史旧说明中“组合发现仅 Windows”已过时。前序交接含具体规则和上限。
3. 在新绑定窗口同窗完成 go test -tags desktop -count=1 ./...、go test -run '^$' -bench '100K' -benchtime=1x -benchmem ./... 及 pwsh -NoProfile -File scripts/relay-gate.ps1 -Release。核实 gofmt、vet、全测、Node、go build -ldflags "-H=windowsgui" -o bill-cleaner.exe ./cmd/bill-cleaner、PE GUI 2 与暂存/根目录 SHA-256 一致。只用该脚本发布。可直接用 python -X utf8 tmp/release-w4-df1b982d/native-test.py ./bill-cleaner.exe 隔离复核成品并记录体积、工作集、无控制台与监听。完成后按约定写 DONE 和四节，执行 relay.mjs check 并汇报哈希。

---

# bill-cleaner 2/2 CONTINUE

## 当前进度

本窗口先执行 bind 3 成功，继续项目阶段 3/3。用户要求立即收尾，已停止开发，只收取正在进行的 Web 验证结果并写交接。尚未发布，根目录 bill-cleaner.exe 仍是旧版，不能当作本次交付。未启动新接力、未改 relay.config.json、scripts/relay-gate.ps1 或已有 exe~，未重置工作树。以本节为准，下面保留上窗口与更早记录。未加入依赖，仅离线、回环和隔离合成测试。

## 已改文件

- internal/engine/{merchant,merchant_index,settlement,booking}.go 统一摘要店名提取与重放，保护普通转账、红包、不同商户号及非银行提现，允许商户侧和银行侧用相同关键词和独立标识证明归属。修复部分金额已等于到账时漏掉反向手续费组合。组合预览携带限定条件。
- internal/parser/{headers,account}.go 保留收款主体与商户号线索，商户号写入摘要，和用于退款的商户订单号分开。internal/review/settlement.go 传递匹配条件。
- cmd/bill-cleaner/{merchant,settlement,detail,settings}_windows.go 从「我的商户提现」展示当前流水和提取条件，允许填入草稿，组合明细显示依据和统计影响，改善空列表焦点、返回、确认后定位和已锁定备注查看。
- testdata/merchant.go、internal/parser/label_test.go、internal/engine/settlement_test.go 增加合成回归。tmp/release-w3-fe2edd8335/samples.py 生成四份合成 CSV，web/ 为独立数据目录，build/verify-local-{cli,native}.exe 是本轮验证临时文件。此前大量未提交修改均保留。README.md 和 internal/exporter/README.md 仍需更新。

## 验证结果

全部 Go 命令设置 GOPROXY=off、GOSUMDB=off、GOVCS=*:off、GOTOOLCHAIN=local。仅使用合成数据和临时报告目录。
- go test -count=1 ./internal/engine ./internal/review ./cmd/bill-cleaner -run 'Merchant|Settlement|GroupJournal|Legacy|Transfer' 通过。随后补了双边标识和商户号解析，go test -count=1 ./internal/engine ./internal/parser ./internal/review -run 'Merchant|Settlement|Legacy|Transfer|GroupJournal' 通过，包括新增反例、摘要重放和组合手续费。最后的原生 UI、组合条件展示改动仅 gofmt 和两种临时构建通过，须再跑全测。
- 独立 -tags cli 程序 ui -no-open，LOCALAPPDATA 和 APPDATA 均指向上述 web/，仅访问 127.0.0.1:9357。Orca 真实页面三文件导入，375×812 首页无横向溢出，1366×850 操作商户配置、保存反馈、可抵消和确认弹窗。付款微信主号 100.00 元、经营卡到账 101.00 元与 +1.00 显示正确。取消后候选仍 5 笔且焦点返回，确认后 3 笔，6 笔源记录仅计 1 笔 1.00 收益，已抵消双方锁定，详情可见撤销按钮。未实际点击浏览器撤销。本轮 Orca 测试页关闭结果 True，本次隔离服务退出请求 HTTP 204。
- 本窗未跑全量门禁、desktop 标签全测、10 万笔基准、独立 Win32 EXE 控件与工作集、控制台和端口检查，未验证发布子系统或哈希。下方历史结果不能代替本次验收。

## 下一步清单

1. 新窗口遵循协调指令，收到 bind 先执行所给新序号，不要复用旧编号。读本节、DESKTOP_REQUIREMENTS.md 和当前代码。仅 当前仓库，全程离线、Go 四项环境、隔离临时目录，不碰真实账单、配置、运行实例、exe~ 或两份协调文件。
2. 复核最后 UI 修改与双边限定条件，重点查看普通钱包提现、同一商户不同标识、错误候选和取消不落账。用临时 LOCALAPPDATA 及上述四个合成文件，参考 tmp/native-perf/smoke.py 只按本次新进程 PID 操作，检查最小窗口、名单预览、默认未勾选、组合冲突、确认与撤销、重启及导出。兼容 Web 可另起独立临时 cli 服务验证重启和撤销。更新两份 README，说明账户优先级、组合上限、商户条件、差额统计及构建入口。
3. 本阶段同一绑定会话完成 go test -tags desktop -count=1 ./...、go test -run '^$' -bench '100K' -benchtime=1x -benchmem ./... 和 pwsh -NoProfile -File scripts/relay-gate.ps1 -Release。以用户指定默认 GUI 构建为准，完整门禁含 gofmt、vet、全量测试、Node、暂存和根目录成品构建、PE GUI 2 与 SHA-256 一致性。再用独立隔离发布版检查无控制台、无 TCP 监听、工作集和原生交互。只允许上述发布脚本更新根目录 exe。
4. 完成后更新首行及四节，执行 node "relay.mjs" check，汇报哈希。禁止自行启动新接力。

---

# bill-cleaner 2/2 CONTINUE

## 当前进度

本窗口已先执行 bind 2 并成功，阶段 3/3 增量开发中。收到用户立即收尾指令后停止代码、测试、编译和新任务。尚未执行 -Release，根目录 bill-cleaner.exe 仍是旧版，不能当作本次成品。未启动新接力，未改 relay.config.json、scripts/relay-gate.ps1 或已有 exe~。保留现有工作树和下方旧记录，当前以本节为准。
已接入 Windows 默认入口和兼容 Web 的逐文件账户标签、商户独立保存与加载、商户消费/结算单笔转账、带符号差额提示、明确确认、撤销、统计及追溯。另按 DESKTOP_REQUIREMENTS.md 补原生「可抵消 · 商户组合…」，支持双边提现、条件预览、1 至 4 笔合并、共用流水冲突和按组原子重放。每笔到账查看最近 16 笔符合条件的支出，最多 32 个答案，总计最多 2000 组和 40 万次组合检查，触限提示缩小日期范围。每行商户全名或 全名|提现关键词|商户号或独立备注标识。Web 支持一对一差额和已记组的撤销，组合发现界面在 Windows。没有新增依赖。

## 已改文件

- cmd/bill-cleaner/{native_store_windows,home_windows,settings_windows,reviews_windows,detail_windows,merchant_windows,settlement_windows}.go 原生导入、商户设置和复核界面。
- cmd/bill-cleaner/{desktop,serve,import,merchant_http,changes}.go、internal/review/{http,merchant,settlement,offset,period,detail}.go 兼容 HTTP、本地商户配置、分组提交与重放、详情和统计。internal/review/web/{home.html,home.css,home.js,index.html,app.css,app.js,transfers.js} 导入标签、名单、单笔转账和差额确认/撤销。
- internal/engine/{merchant,booking,settlement}.go、internal/model/transaction.go 商户归属、组合、等额、冲突保护、原始金额和差额记账。
- testdata/merchant.go、internal/{engine,review}/settlement_test.go、cmd/bill-cleaner/{merchant_integration_windows_test,merchant_http_test,serve_test}.go 合成数据、原生/HTTP/分组回归和独立服务测试环境隔离。最后一项改完仅格式化，尚未复测。
- scripts/check.ps1 增加 GOSUMDB=off，桌面精简构建验证改写 build/check-desktop.exe，避免协调脚本在 -VerifyRelease 后用精简版覆盖用户指定默认构建。未改发布门禁。.gitignore 忽略独立商户配置。README.md、internal/exporter/README.md 尚未更新。

## 验证结果

所有已运行的 Go 命令均设置 GOPROXY=off、GOSUMDB=off、GOVCS=*:off、GOTOOLCHAIN=local。仅合成样本与临时测试。注意早期一次 cmd 包回归中既有 serve 子进程测试未单独设置 LOCALAPPDATA，新增加载逻辑可能探测默认商户配置文件是否存在，未核实该文件是否存在，未手动打开、写入或展示实际配置。已改为子进程专用临时目录。
- 初版 go test -count=1 ./cmd/bill-cleaner ./internal/review 与 node --check internal/review/web/app.js、transfers.js 通过。后续还有增量修改。
- go test -count=1 ./internal/engine ./internal/review ./internal/model ./cmd/bill-cleaner -run 'Merchant|Legacy|NativeWindow' 通过（model 无匹配项）。
- go test -count=1 ./internal/engine ./internal/review ./cmd/bill-cleaner -run 'Settlement|GroupJournal|LocalMerchant' 通过。覆盖 0/72 小时和越界、反向手续费、等额、跨商户和工资退款、重复占用、失败回滚、重启重放、五种导出等。
- go test -count=1 ./cmd/bill-cleaner -run 'HTTPMerchant' 通过，含三文件、名单失效、确认与撤销、重启、统计和五格式。未完成真实 Web 浏览器和独立 EXE 控件、无控制台/端口/工作集、全量门禁、desktop 标签全测、10 万笔基准和发布哈希。未发布。

## 下一步清单

1. 新窗口按协调指令先 bind 2，再读本节、DESKTOP_REQUIREMENTS.md 和当前代码。仅 当前仓库，保持全离线和 Go 四项环境，绝不接触真实账单、配置、运行实例或 exe~。不重置改动，不改 relay.config.json 或 scripts/relay-gate.ps1。核对用户本轮发布参数优先于旧桌面精简发布说明。
2. 复核组合提交与重放、商户限定条件、普通提现和无关转账防误配、原生按钮/状态与小窗布局。检查新旧测试，补齐两份 README。实际验证用临时 LOCALAPPDATA，Web 可用 -tags cli 独立临时程序 ui -no-open 只访问对应 127.0.0.1 端口。Orca 指南仅加载，未打开页面、未启动程序。临时脚本 tmp/native-perf/smoke.py 可参考其按 PID 选窗做法，样本须在 testdata 或隔离临时目录生成，不触碰用户进程。
3. 跑完整回归、desktop 标签与 100K 基准，按用户指令在同一绑定会话执行 pwsh -NoProfile -File scripts/relay-gate.ps1 -Release，确认 gofmt、vet、全量测试、Node、默认 GUI 发布、子系统 2、暂存与根目录 SHA-256 相同。仅本次发布脚本更新根目录 exe。实际控制独立发布版复核，核对界面反馈和无控制台、无监听、工作集。若仍有问题先修复复测，不能把旧版哈希当成此次结果。
4. 完成后首行改 # bill-cleaner 2/2 DONE，保留四节，执行 node "relay.mjs" check 后结束，不自行新开窗口。

---

# bill-cleaner 1/2 DONE

## 当前进度

已绑定 1/2，项目阶段 2/3 后端增量已实现。离线门禁通过，仅构建到 build/relay-gui.exe。未发布、未动根目录 exe 和 exe~、实际账单、用户配置、运行实例、relay.config.json 或 scripts/relay-gate.ps1。原有未提交和未跟踪文件均保留。下方历史说明仅供参考，当前以本节为准。

## 已改文件

- internal/model/transaction.go、internal/parser/{account,parser,transaction,headers,card,json}.go、internal/engine/match.go。独立 account_label，保留支付方式、卡尾和文件基名。无标签沿用 v1 指纹。标签严格隔离同源去重、银行扣款及原单号、商户单号和商户名退款。JSON 回读兼容导出 tags 数组。
- internal/engine/{engine,rules,report,merchant,merchant_index,booking}.go。新增商户证据、整数分区间匹配、双向关联和确认后差额。旧同额 ±1 分优先，其次商户差额，再次往来。要求付款命中配置商户，入账同名、对应备注或有明确商户结算证据，排除工资、退款和笼统提现。时间为付款后 0 至 72 小时含端点。正差上限取付款 5% 和 20 元的较小值，负差按 38 至 60 个基点四舍五入到分。仅选绝对差至少 2 分。合计溢出拒绝确认。
- internal/review/{queue,query,detail,period,decision,offset,merchant}.go、cmd/bill-cleaner/{changes,merchant_aliases}.go。个人经营商户单独保存在 merchant-aliases.json，旧 transfer-lists.json 不变。确认和撤销均为双行一次提交，持久化失败回滚，重放核验配对及金额，不需要当前名单。
- internal/exporter/{exporter,beancount,xlsx}.go。五种格式保留账户及配对字段。CSV/XLSX 在旧 20 列后增加 account_label、pair_role、pair_peer、pair_delta_cents。两笔原金额作为 transfer，入账当天额外生成一条稳定 ID 的 benefit 收入或 fee 支出，分类 other。Beancount 用过渡户清差。统计满足 input + adjustments = repeated + duplicates + exported。复核列表匹配数只数源行，导出及期间 valid_count 含差额行，期间另给 adjustments、benefit、fee。
- testdata/merchant.go、internal/parser/label_test.go、internal/engine/{account_label,merchant}_test.go、internal/review/merchant_test.go、internal/exporter/{exporter,audit,merchant}_test.go、cmd/bill-cleaner/merchant_aliases_test.go。合成样本和隔离临时目录。

## 验证结果

所有 Go 命令均设 GOPROXY=off、GOSUMDB=off、GOVCS=*:off、GOTOOLCHAIN=local。未新增依赖。
- pwsh -NoProfile -File scripts/relay-gate.ps1 退出 0。gofmt、go vet、go test -count=1 ./...、前端语法和 Node 测试、build/relay-gui.exe 构建与 GUI 子系统校验通过。
- go test -count=1 -tags desktop ./cmd/bill-cleaner ./internal/review ./internal/engine 通过。商户及旧报告专项、账户及导出专项通过。git diff --check 仅原有换行提示。
- go test -run '^$' -bench '100K' -benchtime=1x -benchmem ./... 全通过。单次采样原生导入约 347 ms，完整流水线约 1.12 s，商户候选约 69 ms。非性能保证。

## 下一步清单

下一绑定窗口进入阶段 3/3，负责原生 Windows、Web/HTTP 导入和复核接线、说明及发布门禁。本窗口未开发界面或 HTTP 路由。
1. parser.AccountLabelFromFilename(name) 预览方括号别名。parser.ParseUploadWithLabel(name,label,reader,emit) 在规范化前覆盖账户，空值按行标签、ZIP 成员名、外层文件名顺序回退。原 ParseFile/ParseUpload 已自动识别。OCR 核对后保留原基名。
2. 在本人/账户别名旁增加独立商户编辑。调用 readMerchantAliases(root)、saveMerchantAliases(root,raw)。打开报告与每次保存或清空后调用 session.SetMerchants(review.ContactNames(raw)) 并刷新版本。HTTP 同包可调用 q.setMerchants。不要混入自动互转 Names。当前入口尚未加载该设置。
3. Query(view=offsettable) 返回 Item.AccountLabel、MerchantRole、Offset.Type（near、counterparty、merchant_difference）、ExpenseID、IncomeID、DeltaCents、带符号 Difference、Hint 及对端 AccountLabel。只对 merchant_difference 明确确认后调用 Session.DecideMerchant(review.MerchantDecision{Revision, ExpenseID, IncomeID, DeltaCents, From, To, Confirm:true})，参数使用具名字段并原样回传当前日期区间。HTTP 在 review 包接 q.decideMerchant。不可用普通批量转账代替差额确认。单笔手动转账仍用 Apply。
4. 已确认记录由 Item.Pair 或 Detail.Pair 和 PairedWith 追溯，按 BaseKind 判断付款与入账。撤销使用新 Revision、原两端 ID、原差额、Confirm 和 Undo 均 true。先撤销再单独改账。界面要区分源行数和含差额的导出数。同步 README、internal/exporter/README.md 和 Windows/Web 集成测试。仅阶段 3 按其指令运行发布脚本。

---

# bill-cleaner · 新增桌面需求待接力（旧版桌面已交付）

## 当前进度

同目录已有多账户与商户差额接力在运行，勿重复启动或重复派发。用户新要求见根目录 `DESKTOP_REQUIREMENTS.md`，请本轮和后续窗口先读取并在下一次交接保留此文件引用。用户要求保留全部功能，只改 Win32 桌面界面，不增加网页端。新要求包含个人经营商户别名、可配置提现规则、商户出账与银行入账配对、自扫 1 对 1 及 N 对 1、明细汇总和勾选确认。这些新增项尚未完成或验收。

## 已改文件

协调窗口只补充需求、交接和接力配置，不重复改写接力窗口中的业务代码。

## 验证结果

已检查交接、活动接力状态和既有商户引擎接口。下方测试数字只代表此前已交付的纯桌面版本。

## 下一步清单

当前引擎阶段按 `DESKTOP_REQUIREMENTS.md` 补齐商户双边和组合支持，保留用户手动勾选后才写入的语义。后续原生窗口阶段看实际进度，若前一阶段未覆盖新增需求，请先补齐后端再接入原生界面。旧记录中“无需启动”仅针对当时已完成的任务。当前接力已在运行。

---

# bill-cleaner · Windows 原生桌面与性能优化已交付

## 当前进度

本手动窗口完成单阶段开发、全量测试、Windows x64 发布和成品复测。根目录 `bill-cleaner.exe` 使用 Win32 控件和 Windows GUI 子系统，单文件双击运行，无控制台、HTTP 监听、浏览器、WebView2、Go 缓存或额外 DLL 要求。直接关闭窗口即退出。新版不接受 serve 或 --no-open 作为服务入口。旧兼容功能只保留在源码的独立构建中。

## 已改文件

- `cmd/bill-cleaner/{main_windows,window_windows,controls_windows,dialogs_windows,home_windows,reviews_windows,detail_windows,settings_windows,scan_windows,native_store_windows}.go` 实现原生多选与拖放、历史、区间和筛选、复核、抵消、名单、规则、清空及五种导出。后台执行导入、查询与写入，回到首页释放当前报告。按钮、列表通知结束后才切换控件，修复快速切换时偶发退出。
- `cmd/bill-cleaner/{report_store,remove_reports,desktop,clear_history,import,audit,transfer_lists,main,cli_main,serve,ocr,ocr_http_windows,ocr_windows}.go`、`ocr.ps1`、`internal/review/{session,http_decisions,http,contacts,duplicate,audit,detail,suggestions}.go` 拆分本地存储、复核会话和可选的旧版接口。继续读取原报告、复核日志、名单和规则。桌面发布使用 desktop 标签，排除网络栈和网页资源。
- `internal/engine/{engine,report,json}.go`、`internal/model/transaction.go`、`internal/parser/{parser,account,detect}.go` 直接填充报告、复用相邻同类分类结果、按索引排序、减少重复标准化和指纹编码分配、批量缓冲写入、本地压缩包按需读取。未改变既有身份格式、去重与退款规则。
- `scripts/{build-desktop,check}.ps1`、`README.md`、`cmd/bill-cleaner/*_test.go`、`internal/{engine/import,model/identity,review/session}_test.go`、`internal/review/*_test.go` 增加桌面版回归、兼容测试分组、GUI 子系统和网络依赖检查。根目录成品已更新。保留既有未提交工作，未重置或提交，未新增依赖。

## 验证结果

- 使用合成账单和隔离临时报告目录，未读取或清除用户账单。设置 `BILL_CLEANER_TEST_OCR=1` 后执行 `pwsh -NoProfile -NonInteractive -File scripts/check.ps1 -Benchmark` 退出 0。含 gofmt、go vet、7 个 Go 包、桌面专用测试、脚本语法和 12 项旧版 Node 回归、Windows 发布及基准。另验 `go test -tags desktop -count=1 ./...` 和 `git diff --check`，仅原有换行提示。
- 旧版 15,173,120 字节，新版 5,032,960 字节（4.80 MiB，减少 66.8%）。SHA-256 为 `BEDF162C9DDEE23C7B865C02CD5D262855E43C38006C84065845797E0B3E5DB0`。PE 子系统值为 2，desktop 构建依赖无 net、net/http。只重建成品用 `pwsh -NoProfile -File scripts/build-desktop.ps1`。
- 同机、同一项 `BenchmarkDesktop100K/import`，合成银行 CSV，3 组每组 3 次，保持相同 CPU 与内存采样参数。中位耗时 740.24 → 317.40 ms，累计分配 183.00 → 73.36 MB，减少 59.9%。`BenchmarkNative100K` 读取本机文件、清洗、同步写盘、索引、查询首屏，中位 317.52 ms。均不含界面绘制。数据为合成样本，不代表所有格式。
- 最终程序在隔离目录连续 3 次通过 Win32 控件实测，含无控制台和 IPv4/IPv6 无 TCP 监听检查、三份账单 7 笔转 6 笔有效、备注持久化和重启、分类统计、规则、名单、导出界面、双页 PDF 识别与翻页、10 万笔导入和退出。主进程工作集启动约 14 MiB，10 万笔约 87 MiB，回首页约 17.5 MiB。另有同哈希成品 24 轮连续切换与保存压力测试通过。五种文件实际写入由 Go 测试验证。临时基准和检查脚本位于 Git 忽略的 tmp/native-perf，不是运行依赖。

## 下一步清单

没有待接力开发阶段，无需启动既有 relay.config.json。原在运行实例未干预，旧备份保留。请先正常退出旧版，避免两个实例同时编辑相同报告，再双击新版。PDF 和图片通过无窗口 Windows PowerShell 调用系统 PDF 与 OCR 组件，需要逐页对照原件确认或手动补录，无法保留旧 PDF.js 的完整文字层与密码输入能力。加密 PDF 请先解锁，精确字段以原始表格为佳。报告及导出仍是本机明文。

---

# bill-cleaner · 全栈审计、本机规则、交易注释和独立桌面窗口已交付

## 当前进度

本次主任务和两次补充在同一阶段完成。代码、匿名回归、WebView2 隔离集成、浏览器交互、Windows 成品重新编译及重启检查均已收口。没有剩余开发阶段。全程零新增依赖，无真实账单。未提交、暂存或重置原有工作树。

## 已改文件

- `internal/model/{transaction,annotations}.go`、`internal/parser/{account,headers,transaction,parser,card,xlsx}.go`、`internal/review/web/{statement-pdf,image-import}.mjs`。提取卡尾、文件标识、交易场所、商户单号及平台，补订单支付列与退款识别。银行新记录的卡尾参与有单号的身份区分。旧报告保持原匹配，缺失字段须重新导入。
- `internal/engine/{engine,match,report,offset,rules,audit}.go`。卡尾冲突保留候选，按商户单号补退款匹配，购汇还款与支付渠道优先级、分类依据、人工锁定、可逆自动规则和重复排除纠错。重跑按导入基线应用第一条匹配规则，其余收支再按名单全名匹配。跳过人工和排除项。原始去重和退款图不重建。
- `internal/review/{audit,contacts,decision,detail,duplicate,http,offset,period,query,queue,suggestions}.go` 以及 `web/{index.html,app.css,app.js,audit.js,transfers.js,home.html}`。来源卡尾和账单编号、金额差与时间差排序、双向交易线索、名单推荐与标签、命中拆分、规则增删改和优先级、整份报告重跑、备注与标签编辑和搜索。写入校验版本，错误回滚。
- `cmd/bill-cleaner/{audit,changes,desktop,main,serve,window_windows}.go`。配置与日志重放、Windows 原生 WebView2 窗口、Edge 独立窗口和浏览器回退。WebView2 使用现有微软 x64 加载器和系统运行时，固定校验本机缓存，不复制 DLL。CLI 和 --no-open 保留。
- `internal/exporter/{exporter,beancount,xlsx}.go`、`README.md`、`internal/exporter/README.md`、根目录 `bill-cleaner.exe`。五种格式保留备注、标签及溯源字段。CSV、XLSX 扩展到 20 列，Ledger 不单列文件标识。新增各包 audit_test.go、window_windows_test.go 和 PDF 测试，同步原有导出、复核与清空测试。

## 验证结果

所有 Go 命令设 GOPROXY=off、GOSUMDB=off、GOTOOLCHAIN=local。全量测试另设 BILL_CLEANER_TEST_WEBVIEW=1，实际创建隐藏原生窗口、加载隔离本机页、发送关闭事件并退出。

1. `gofmt -l .` 退出 0，无输出。
2. `go vet ./...` 退出 0，无诊断。
3. `go test -count=1 ./...` 退出 0，cmd/bill-cleaner、engine、exporter、integration、model、parser、review 七个包全部通过。
4. `node --test internal/review/statement-pdf.test.mjs` 退出 0，12 通过，0 失败，0 跳过。
5. `go build -o bill-cleaner.exe ./cmd/bill-cleaner` 退出 0，15,173,120 字节，SHA-256 为 9DCBB0A0C212C2A35F07744F2411B5DBA70200018A44BA19DD346C9C1AA6AEE6。

另通过六份前端脚本语法检查、git diff --check（既有换行提示）。Orca 浏览器以 4 份共 11 笔合成数据检查 1366 桌面、375 竖屏、812 横屏，核对一分差额与原单、恢复排除项、名单应用前后计数、抵消预览、本机规则与重跑、人工锁定和注释。根目录程序重启后检查交易备注、标签、规则方向和人工锁定，导出 Ledger 11 笔中 1 笔带预期注释。测试服务及测试页已关闭。Edge 与系统浏览器回退未强制实测。

## 下一步清单

没有待接力任务，不运行旧 relay.config.json。用户原来的在运行实例未干预，原有 bill-cleaner.exe~ 已保留。先从旧页面正常退出再双击新版。配置、日志和导出含明文。发布时注意包含原工作区未跟踪源码及图标资源。若要继续开发，请新开会话读取本文件。

---

# bill-cleaner 1/1 DONE

## 当前进度

「清空账单」已完成。首页「本地报告」旁显示入口，无报告时禁用。确认框列出全部批次数，包括未展开的报告，说明不可撤销及保留项目。默认聚焦取消，可按 Esc 关闭。确认时重新核对批次，清空成功后刷新历史并使旧复核页失效。未对用户实际账单执行删除。

## 已改文件

- `cmd/bill-cleaner/desktop.go`、`cmd/bill-cleaner/clear_history.go` 共用历史列表读取逻辑，新增仅桌面模式的 POST /api/history/clear。校验回环来源、本地请求头、显式确认和完整批次 ID 集合，和导入、打开及复核互斥。仅处理匹配的普通 .json 报告与 .jsonl 日志，先暂存再逐文件删除，暂存失败尝试回滚。最终清理失败时反馈残留目录。互转名单、原件、导出及无关文件保留。
- `internal/review/web/home.html`、`home.css`、`home.js` 增加按钮、确认框、状态与失败反馈。原有待导入文件清空功能保持独立。
- `cmd/bill-cleaner/clear_history_test.go` 新增 HTTP、重启、并发和错误路径测试。同步 README.md、HANDOFF.md，已更新根目录 bill-cleaner.exe。

## 验证结果

所有 Go 命令均设 GOPROXY=off、GOSUMDB=off、GOTOOLCHAIN=local。仅用匿名合成样本与隔离临时目录。

1. `gofmt -l .` 无输出，`go vet ./...` 无诊断。
2. `go test -count=1 ./...` 7 个包全部通过。覆盖未确认、重放、列表变化、非法 ID、本地访问限制、占用、日志异常、保留其他文件、清空后重启及再次导入。
3. `node --test internal/review/statement-pdf.test.mjs` 11 项通过，0 失败。app.js、home.js、transfers.js 语法检查及 git diff --check 通过，仅有原有换行提示。
4. `go build -o bill-cleaner.exe ./cmd/bill-cleaner` 成功。14,243,840 字节，SHA-256 为 `30DD072CAC23032ACAA332106131FC92EDBD577C68F47CFACD86DC2E4403016C`。
5. 用该 exe 和 Orca 浏览器核对桌面、375px 竖屏、812px 横屏。6 批合成报告默认展示 5 批，取消与 Esc 保留全部。确认前新导入第 7 批，原确认被拒绝，刷新后重新确认清空 7 批，目录为空。另实测 Windows 锁定复核日志，暂存失败后报告哈希未变，仍可复核，释放锁后清空成功。测试服务与页面已关闭。

## 下一步清单

本次无其他待开发阶段，旧 relay.config.json 中的清空任务已完成，无需再次启动。未干预用户运行中的旧版程序，请在原页面正常退出后打开新版。构建保留上版为 bill-cleaner.exe~，更早的原有备份已移到 tmp/clear-history-41d9bb/preexisting-backup.exe。未提交或重置工作树。

---

# bill-cleaner · 互转抵消、区间净结余与跨渠道明细升级完成

## 当前进度

两次需求已经合并到本窗口的同一次交付，完成开发、全量离线测试、重新编译和根目录程序实测。全部验证使用匿名合成数据，未打开真实账单，未安装依赖、切换模型、提交或重置工作树。无剩余开发阶段。

- 净结余按收入减净消费计算，金额用整数分，最终结果也支持超过 int64 正上限的情况。可抵消按当前日期范围内的交易笔数计数，优先配对相隔不超过 14 天、差额不超过 1 分的支出和收入，其次取同一交易对方的双向记录。每笔显示一个候选，可能共用另一笔。只在用户操作后调整方向，转账可处理两笔，单对冲正仅改收入并采用支出分类。列表勾选只处理当前页选中项。
- 桌面与命令行复核共用本机明文配置 `%LOCALAPPDATA%\BillCleaner\reports\transfer-lists.json`，跨随机端口保存。本人和联系人可分别预览整份报告的往来净额及全部分页。按交易对方或摘要匹配，包含已确认项，跳过退款、转账与已排除项。应用时重验版本与命中笔数，整批一次保存。名单本身不写入报告或日志。
- 导入提取银行、卡尾与文件名标识，去重合并场所、摘要、说明和附言。单笔详情接口展示账户、单号、商户、说明及原交易摘要。跨渠道对照按 UTC+8 取前后各一天，含已排除重复扣款，允许回到原视图。已确认及转账仍可再编辑。JSON、CSV、XLSX 保留账户和流水号。

## 已改文件

- `internal/engine/offset.go`、`internal/review/{offset,contacts,detail,http,period,queue,query,decision}.go` 实现候选索引、统计、名单预览与提交、详情和对照查询。
- `cmd/bill-cleaner/{desktop,serve,transfer_lists,import}.go` 实现配置文件和原文件名传递。仅使用文件名，不按上传名访问文件。
- `internal/parser/{account,archive,card,csv,headers,parser,transaction}.go`、`internal/model/transaction.go`、`internal/exporter/exporter.go` 处理导入线索、标识与 JSON 字段。
- `internal/review/web/{index.html,app.css,app.js,transfers.js,home.html,home.js,statement-pdf.mjs,card-pdf.mjs}` 更新看板、批量选择、名单弹窗、详情和 PDF 转换。
- 新增或更新 `internal/engine/offset_test.go`、`internal/review/{offset,detail,period}_test.go`、`cmd/bill-cleaner/transfer_lists_test.go`、`internal/parser/{account,formats}_test.go`、`internal/exporter/xlsx_test.go`、`internal/review/statement-pdf.test.mjs`。同步 `README.md`、`.gitignore` 和 `bill-cleaner.exe`。

## 验证结果

Go 1.27.5 Windows amd64，所有 Go 命令均设 GOPROXY=off、GOSUMDB=off、GOTOOLCHAIN=local。

1. `gofmt -l .` 退出 0，无输出。
2. `go vet ./...` 退出 0，无诊断。
3. `go test -count=1 ./...` 共 7 个包全部通过。涵盖 514 笔跨分页、金额与日期临界值、写盘失败回滚、重启重放、已确认转账改回支出、关联详情和导出。
4. `node --test internal/review/statement-pdf.test.mjs` 共 11 项通过，0 失败，0 跳过。
5. `go build -o bill-cleaner.exe ./cmd/bill-cleaner` 成功。产物 14,221,312 字节，SHA-256 为 `9AC64AB000F42D4EF472EA32EC0CCCB082C6CEEC9FA56E70BF314D39D4B2F02E`。

另通过 app.js、home.js、transfers.js 语法与 git diff --check，只有既有换行提示。Orca 浏览器隔离目录实测 12 笔合成交易、批量抵消、单对转账、收入转退款、名单分组与跨区间应用、正负和零结余。检查 1366、1024、375 竖屏及 812 横屏。根目录新版程序在新端口恢复名单，另导入 4 笔合成交易，三天对照显示 3 笔，统计仅 2 笔有效交易。银行详情保留卡尾、前导零单号、完整摘要及微信原交易。返回原列表成功。测试服务、浏览器测试页已关闭，临时程序与合成账单已清理，原有 bill-cleaner.exe~ 已保留。

## 下一步清单

本次无待办，无需启动旧 relay.config.json。如需后续扩展，请在新会话先读本文件。已有报告可以继续复核，原导入未保留的信息需要重新导入才能补齐。导出与本机报告可能包含文件名标识、账户与单号，请按本机明文资料保管。工作区保留原有未跟踪目录状态，发布源码时需包含 internal/ 等目录。

---

# bill-cleaner · 消费分析与快速核账工作台已完成

## 当前进度

本窗口完成本阶段开发、离线全量测试和 Windows 重新编译。没有待接力的开发阶段。仅使用合成数据，未读取真实账单，未安装依赖，未暂存、提交或重置工作树。

- 新导入时，上海拉扎斯、拉扎斯信息科技归入餐饮，美团极速优鲜归入购物。已验证商户名前带支付宝、财付通和美团支付的情况，单独的收单渠道仍待复核。
- 队列保留原有三个原因筛选，默认时间倒序。大额消费只列有效支出，门槛含等值金额，默认 500 元。分类和大额视图默认按金额从高到低排列。全部明细包含高置信度和已确认的有效交易。区间看板独立于列表筛选，分类卡片为支出减退款，列表合计为所有匹配行的金额绝对值之和。下钻时另列支出退款笔数、净消费与收入转账笔数。
- 修改分类和收支类型后，点确认或保存才写盘。批量按明确的有效指纹数组，或从指定交易找整份报告中商户名、原分类、原收支类型相同的未确认有效交易。后者覆盖筛选区间以外的同类项，弹窗先展示影响笔数。指纹、去重与原始退款关联保留，手工改方向更新看板、明细、摘要与导出。桌面日志一批一行，能重放旧单笔记录。旧版程序不能识别新版批量日志，请避免混用版本编辑同一批次。

## 已改文件

- `internal/engine/{rules.go,rules_test.go,engine.go,report.go,report_test.go}`、`internal/model/transaction.go` 补全别名、方向校验和手动收支类型。
- `internal/review/{http.go,queue.go,period.go,query.go,decision.go}` 新增列表查询、精确小计和批量写入，复核版本与分块统计同步更新。
- `internal/review/{http_test.go,period_test.go,query_test.go,decision_test.go}` 覆盖倒序分页、日期、组合筛选、金额精度、批量原子性和导出。
- `cmd/bill-cleaner/{changes.go,changes_test.go,desktop_test.go}` 兼容旧日志，验证多笔重放与中断截尾恢复。
- `internal/review/web/{index.html,app.css,app.js,home.html}`、`README.md` 更新工作台、首页提示、使用说明和 API 约定。根目录 `bill-cleaner.exe` 已更新。

## 验证结果

Go 1.27.5 Windows amd64，全部 Go 命令设置 GOPROXY=off、GOSUMDB=off、GOTOOLCHAIN=local。

1. `gofmt -l .` 退出码 0，无输出。
2. `go vet ./...` 退出码 0，无诊断。
3. `go test -count=1 ./...` 退出码 0，7 个包全部通过。
4. `node --test internal/review/statement-pdf.test.mjs` 10 项通过，0 失败，0 跳过。
5. `go build -o bill-cleaner.exe ./cmd/bill-cleaner` 成功。产物 14,125,568 字节，SHA-256 为 `C1794C24937336FE4115F7D97F8EF0A284C2572BFF9AC26F7BE147A9B208F75D`。

另通过 `node --check internal/review/web/app.js`、HTML 控件引用检查和 `git diff --check`，Git 仅提示既有换行转换。用 38 笔合成账单在 Orca 浏览器核对桌面、375px 竖屏和 812px 横屏。500 元门槛命中 4 笔 7,630.60 元，3000 元命中 2 笔 6,600.20 元。验证分类下钻、收支筛选、搜索、升降序、翻页、单笔确认、同商户 3 笔批量改分类及方向。新编译的根目录程序重启后成功恢复这些修改，导出 JSON 共 38 笔，3 笔更新完整，区间下载链接只带日期。预览服务已退出，已清理本次合成数据和测试程序。

## 下一步清单

本阶段完成，无需启动旧的 relay.config.json。用户原有进程未中断。请先从旧版页面正常退出，再双击根目录新版程序。历史批次保留原有分类，需要新规则自动重算时请重新导入原账单。Go 将运行中的旧版保留为 `bill-cleaner.exe~`，更早的同名备份已移到 `tmp/analysis-check-730db2/preexisting-backup.exe`。工作树沿用原有未跟踪目录状态，发布前需包含 `internal/` 等文件。

---

# bill-cleaner · 账单分类与区间复核升级完成

## 当前进度

本轮两个需求已作为一次完整升级开发、验证并重新编译。全程离线，未新增 Go 或 NPM 依赖。既有信用卡解析、PDF 处理、图标资源与两个页面的 favicon 保留。未提交、暂存或重置工作树。

- 订单快照识别实付金额和支付时间，缺少收支方向时按支出处理。跳过关闭、取消和整单退款快照，保留独立退款流水。没有钱包来源标记的订单沿用通用银行表格来源。
- 还款、划转及理财动作优先。细分平台业务优先于平台兜底，淘宝买菜和美团买菜归入购物。纯收单渠道保留低置信度。已有报告可继续复核，重新导入原账单才能应用新规则。
- 先在全量报告中去重和关联退款，然后按 UTC+8 自然日闭区间统计、分页和导出。按退款发生日冲减净消费，分类笔数包括支出和退款。快速区间以最晚有效交易日为终点，月末按目标月最后一天截断。
- 复核 API 的金额以元为单位，采用两位小数字符串。导出可选择当前区间或全量，新增标准库 XLSX，保留原有 CSV、JSON、Ledger 和 Beancount。

## 已改文件

- `internal/parser/headers.go`、`transaction.go`、`orders_test.go` 处理订单表头、方向与状态并覆盖 CSV、XLSX。
- `internal/engine/rules.go`、`report.go`、`rules_test.go` 扩充七类商户和资金流转规则，兼容历史报告。
- `internal/review/http.go`、`queue.go`、`period.go`、`period_test.go` 增加参数验证、按日期定位、分块汇总、分页和区间导出测试。允许本地内嵌的 data 图片以显示原有 favicon。
- `internal/review/web/index.html`、`app.js`、`app.css`、`home.html` 新增日期选择、消费看板与导出范围，修正下载图标和链接共用 ID 的问题。
- `internal/exporter/exporter.go`、`xlsx.go`、`exporter_test.go`、`xlsx_test.go`、`README.md` 复用表格列并生成工作簿，测试精度、文本和回读。
- `cmd/bill-cleaner/main.go`、根目录 `README.md` 更新 CLI 帮助、导入及导出约定。根目录 `bill-cleaner.exe` 已重建。

## 验证结果

以下五项按顺序完成。Go 命令均设置 GOPROXY=off、GOSUMDB=off、GOTOOLCHAIN=local。

1. `gofmt -l .` 退出码 0，无输出。
2. `go vet ./...` 退出码 0，无诊断。
3. `go test -count=1 ./...` 退出码 0，cmd/bill-cleaner、engine、exporter、integration、model、parser、review 共 7 个包通过。
4. `node --test internal/review/statement-pdf.test.mjs` 10 项通过，0 失败，0 跳过。
5. `go build -o bill-cleaner.exe ./cmd/bill-cleaner` 退出码 0。产物 14,054,912 字节，SHA-256 为 `C63D88CDF2C928BAE21DCBD56C3271C5CE8095E887054AB1A1C100F80C846B7C`。

额外验证包括脚本语法、回环浏览器桌面与移动视口操作、闰年末日回推、反向日期拦截、改分类与确认、区间和全量下载链接。12 笔合成交易筛出 8 笔，下载 XLSX 回读净消费 179.30 元，与看板一致。仅退款日为 -5.05 元。预览服务已停止，预览副本已清理，批量清理匿名测试文件时环境策略拒绝执行，少量合成样本和本地预览日志留在 Git 忽略的 `tmp/period-ui-synthetic-2f6c/`。

## 下一步清单

本轮没有待开发阶段，不需自动接力。若需复验，可直接运行根目录程序导入合成样本，或按上面的五项命令重新验证。既有工作树中包括 `internal/` 在内的多个目录尚未纳入 Git，发布前需核对文件清单。

---

# bill-cleaner 2/2 DONE

## 当前进度 · 农行信用卡明细识别已修复

本次追加任务完成农行信用卡双日期、双金额格式的导入与验证。根目录 bill-cleaner.exe 已更新为 13,822,464 字节。未打开用户账单，也没有把用户粘贴的交易写入测试、日志或交接文件。测试使用虚构商户和金额，未验证用户原始文件的具体排版。原接力已结束，没有剩余开发阶段。

## 已改文件

- internal/parser/card.go、parser.go、csv.go、xlsx.go、xls.go、markup.go 新增专用识别。两列日期均需有效，按 20YY 年解析，第一列为交易日。保留卡号末四位、交易类型和跨行商户，以末列入账金额为准，只计一次。两列人民币金额绝对值不等、残缺或非法日期会整批失败。
- internal/review/web/statement-pdf.mjs 在通用表格前识别无表头信用卡文本，支持封面、页眉页脚和商户换行。保留商户中文标点，转交同一 Go 解析逻辑。cmd/bill-cleaner/import.go 提示出错行号，不回显交易原文。
- internal/parser/card_test.go、cmd/bill-cleaner/formats_test.go、internal/review/statement-pdf.test.mjs 覆盖文本、表格、PDF 拼行和失败批次不落盘。README.md 和 internal/parser/README.md 记录格式和限度。

## 验证结果

- pwsh -NoProfile -NonInteractive -File scripts/check.ps1 -Benchmark 最终通过，含 gofmt、vet、7 个 Go 包、6 个 Node 测试、单文件构建和十万行基准。桌面导入 391.50 ms，CLI 流程 790.68 ms。git diff --check 通过，只有原有换行提示。
- Orca 浏览器使用独立测试目录和根目录新版程序上传三页合成 PDF（含封面、两页明细），与 CLI 导入同一份合成 TXT 逐笔比较。两边均为 18 笔、支出 308.25 元，时间、账户、方向、金额、商户、描述、指纹全部一致。此金额只属于合成测试。已退出测试服务。
- 两个原有用户进程未中断。首次构建遇到 Windows 旧版文件占用，将原有旧备份移至 tmp/abc-format-verify/previous-run.exe，随后构建成功。此前运行的版本保留为 bill-cleaner.exe~。合成验证文件保留在 Git 忽略的 tmp/abc-format-verify/，程序无需读取该目录。未提交 Git。

## 下一步清单

1. 用户在旧页面正常退出后，双击根目录 bill-cleaner.exe，重新导入原文件。若仍失败，下一窗口请先读取本文件，再根据文件类型、错误提示和已脱敏的版式样例复现，避免传递真实账单。
2. 文字 PDF 仍依赖可提取的文字层，扫描件仍需在原图旁核对。原接力配置无需启动。

---

## 上一阶段 · 通用账单导入已完成

本次手动窗口只完成通用导入这一个阶段。项目原接力早已结束，不要重跑旧的 relay.config.json。本轮未提交 Git，保留原工作区的未提交文件。根目录新版 bill-cleaner.exe 为 13,435,904 字节。直接双击或执行 ui，按内容识别，不限定后缀和银行名称。仍是人民币账单工具，不能保证任意文件都能提取交易。

## 已改文件

- internal/parser/{parser,detect,csv,headers,transaction,time}.go 集中检测格式、表头和来源。分隔文本支持逗号、制表符、分号、竖线、UTF-8、GBK 和带 BOM 的 UTF-16。补充中英文表头、整数分及人民币校验。
- internal/parser/{archive,xlsx,ole,xls,markup,json,ofx,qif}.go 读取 XLSX/XLSM、BIFF8 XLS、ODS、表格 XML、HTML、DOCX、JSON/JSONL、OFX/QFX、QIF、ZIP。普通压缩包按整包校验，工作簿不执行宏。
- cmd/bill-cleaner/{import,main,desktop,ocr,ocr_windows}.go、ocr.ps1 统一导入入口，提供回环本机图片识别。Windows 用嵌入的固定脚本通过系统 Windows PowerShell 调用 WinRT，图片只经标准输入传递，识别不可用时允许手动填写。
- internal/review/http.go、web/{home.html,home.js,home.css,statement-pdf.mjs,image-import.mjs} 接入工作区已有的 PDF.js、CMap 和 PDF 解析草稿，原 icbc.mjs 已改为通用模块。密码只交给本页 PDF 阅读器。图片和无文字扫描页须对照原图确认。PDF、图片仅支持导入页，压缩包内请先解压。
- internal/parser/{formats,xls}_test.go、cmd/bill-cleaner/formats_test.go、internal/review/statement-pdf.test.mjs、scripts/check.ps1、README.md、internal/parser/README.md、.gitignore 补齐测试、验证入口、适用范围和本地文件排除项。

## 验证结果

- pwsh -NoProfile -NonInteractive -File scripts/check.ps1 -Benchmark 全通过，包含 gofmt、vet、七个 Go 包、Windows 单文件构建、网页脚本语法及四组 Node 测试。十万笔桌面导入 386.26 ms、命令行流水线 758.62 ms。git diff --check 通过，仅有原有 Windows 换行提示。
- 合成样本覆盖无后缀与误标后缀、双字节编码、大小两类 XLS 流、交易精度、跨格式混合、失败批次不落盘。新版 exe 的 clean 和 inspect 对 JSONL、无后缀 UTF-16、XLSX 得出相同的 4 笔结果。
- Orca 浏览器在隔离报告目录实测两页非工行中文 PDF、无后缀 UTF-16、JSONL、微信 XLSX 混合导入 7 笔。加密英文 PDF 取消及重试后导入 2 笔。核对过 375px 竖屏及 812px 横屏。PNG 手动补录和扫描 PDF 均进入复核，扫描测试自动识别一笔 12.34 元支出并拦截错日期，更正后导入成功。仅用合成样本，未接触用户账单。测试服务已退出。自动审批拒绝清理 tmp/general-import-smoke/ 的命令，工具仅返回 blocked by policy。该目录留有合成测试输入、临时程序、临时报告及合成加密样本的测试口令，已被 Git 忽略，可在不需要时删除。

## 下一步清单

1. 没有未完成的开发阶段。测试时发现用户旧版仍在运行，未干预其进程。先从旧版页面正常退出，再双击根目录新版程序。构建留下的 bill-cleaner.exe~ 是旧文件，已忽略。
2. 如需扩展特殊版式，在新窗口先读本文件和 README 的格式表，用合成样本复现。图片识别会漏字和错行，需人工核对笔数及金额。加密表格或压缩包请先在本机解锁，XLSB、原生 ET 等请导出为 XLSX。离线验证沿用 scripts/check.ps1 -Benchmark。

---

# 上一阶段记录（以下为旧版本数据）

## 当前进度

原接力已完成项目阶段 3/3。本次追加的双击导入、复核与性能优化也已完成。根目录 bill-cleaner.exe 已重新构建，11,094,528 字节。双击或不带参数运行会请求系统默认浏览器打开本机回环页。支持拖放、多选、逐笔复核、继续历史批次、四种格式导出、从页面退出服务。保留 clean、inspect、serve、export 及其语义。全程离线，仅用 testdata/ 合成样本，未开新窗口、未提交 Git。

## 已改文件

- `cmd/bill-cleaner/main.go`、`serve.go`、`desktop.go`、`import.go`、`changes.go` 增加无参数和 ui 入口、自动打开浏览器、本机多文件导入、批次历史、复核记录同步写盘及中断恢复。单批 32 份、64 MiB、50 万笔。按请求大小有限预分配。
- `internal/parser/parser.go` 新增 ParseUpload，CSV 流式读取，仅为当前 XLSX 缓冲压缩包。原始上传文件不另存。
- `internal/review/http.go`、`queue.go` 共用来源校验和复核接口，按 256 行分块维护计数和指纹索引，避免每次展示遍历全表。双击版每笔追加一条更改，命令行 serve 仍完整校验并替换指定报告。
- `internal/review/web/{home.html,home.js,home.css,desktop.js,index.html,app.css,app.js}` 新增导入、继续复核、历史、退出及窄屏布局。保留全部有效记录的 JSON、CSV、Beancount 和 Ledger 文件导出。
- `cmd/bill-cleaner/{main_test,desktop_test}.go`、`internal/review/{http_test,benchmark_test}.go` 增加无参数入口、进程重启、回环 HTTP、错误文件、历史隔离、复核恢复、分页索引和性能测试。README.md 更新使用方法与实测数据。

## 验证结果

- Windows amd64、Go 1.27.5，GOPROXY=off、GOVCS=*:off、GOTOOLCHAIN=local。通过 `pwsh -NoProfile -File scripts/check.ps1 -Benchmark`，含 gofmt、vet、7 个包全量测试、CGO 关闭的单文件构建和基准。三份前端 JS 均通过 node --check。go test -count=1 -cover ./... 通过，CLI 83.0%，review 92.8%。
- 十万行基准，末页查询从约 2.36 ms 降到 0.025 ms。双击版导入、清洗、写报告和建索引共 386.31 ms，预分配后累计分配由约 210 MB 降至 136 MB。读取一页并改分类含落盘 2.02 ms，累计分配约 33 KB。CLI 全流程 759.55 ms。基准不计浏览器绘制，累计分配并非峰值内存。
- 无参数入口用测试替身捕获打开浏览器的请求，实际请求回环首页和退出。通过独立 exe 的 ui -no-open 启动、导入、退出、重启测试。未实际调用用户系统默认浏览器。Orca 本机浏览器验证文件多选和模拟拖放、批次切换、修改分类、确认、导出选项、窄屏和退出。根目录最终 exe 从隔离目录恢复两批历史，首批导入 7 笔，已确认 1 笔，待复核 3 笔，Ledger 6 笔，修改分类保留，退出码 0。
- 已清除本轮测试程序与合成临时数据，服务已停止。复查 git status，保留前序工作树和所有未跟踪源码。git diff --check 通过，仅有 README.md 和 relay.config.json 的 Windows 换行提示。原接力已结束，事后运行 relay.mjs check 会按下一个序号要求 3/2。保留约定的 2/2 首行，改用接力器自带 handoff 函数按原末阶段校验。

## 下一步清单

1. 本次追加任务无剩余开发阶段，无需启动接力。使用时直接双击根目录 bill-cleaner.exe，首页也可打开以前的本地报告。
2. Windows 双击版报告位于 `%LOCALAPPDATA%\BillCleaner\reports`，初始 JSON 与同名 JSONL 决定记录均为本机明文，备份和删除需成对处理。一次只编辑一个批次，避免多实例同时编辑同一批。回环服务不含用户认证，完成后点击「退出」。
