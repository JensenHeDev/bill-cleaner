# 开发、构建与验证

[中文首页](../README.md) · [English](development.en.md)

## 准备环境

Windows x64 使用 Go 1.26+、PowerShell 7 和 Node.js 22。Go 版本下限见 [go.mod](../go.mod)。普通构建使用标准库和仓库内资源，无需安装 npm 包。运行原生 EXE 无需开发工具。识别图片和 PDF 时依赖 Windows PowerShell、系统 PDF 解码器与 OCR 组件。以下命令均从仓库根目录运行。

## 验证代码

```powershell
$env:GOPROXY = 'off'
$env:GOSUMDB = 'off'
$env:GOVCS = '*:off'
$env:GOTOOLCHAIN = 'local'
pwsh -NoProfile -File scripts/check.ps1
go test -tags cli -count=1 ./...
go test -tags desktop -count=1 ./...
go vet ./...
```

[check.ps1](../scripts/check.ps1) 检查 gofmt、静态分析、全量 Go 测试、Windows 精简版测试和构建。检测到 Node.js 时也会检查脚本语法及 PDF、OCR、语言切换测试。发布门禁必须有 Node.js。`cli` 和 `desktop` 分开构建。非 Windows 平台使用命令行入口，跳过 Windows 专用步骤。

## 构建三个入口

- **Windows 默认 GUI** 由 [main_windows.go](../cmd/bill-cleaner/main_windows.go) 启动，经 [relay-gate.ps1](../scripts/relay-gate.ps1) 使用 `go build -ldflags "-H=windowsgui"` 构建。`-Release` 会替换根目录 `bill-cleaner.exe`，旧成品移入 `build/`。请先退出旧版本。`-VerifyRelease` 重建暂存版，检查 GUI 子系统为 2 且与根目录成品 SHA-256 一致。默认构建带 Go 的版本控制信息，提交或工作区状态变化后应重新构建再比较。
- **精简版** 使用 [build-desktop.ps1](../scripts/build-desktop.ps1) 和 `desktop` 标签，关闭 VCS 标记，去除调试信息并检查依赖不含 `net`、`net/http` 及 Web 资源标记。使用单独路径以保留默认 GUI。
- **兼容命令行** 使用 `cli` 标签，提供本机导入页、独立报告复核和离线转换。[完整示例](cli.md)包含三份样本及五种导出。

```powershell
pwsh -NoProfile -File scripts/relay-gate.ps1 -Release
pwsh -NoProfile -File scripts/relay-gate.ps1 -VerifyRelease
```

```powershell
New-Item -ItemType Directory -Force -Path build | Out-Null
pwsh -NoProfile -File scripts/build-desktop.ps1 -Output build/check-desktop.exe
go build -tags cli -trimpath -o build/bill-cleaner-cli.exe ./cmd/bill-cleaner
```

## 十万笔基准与系统识别

下面同时启用 Windows 本机图片识别测试。仅跑常规基准可省略第一行。测试使用合成数据和临时目录。

```powershell
$env:BILL_CLEANER_TEST_OCR = '1'
pwsh -NoProfile -File scripts/check.ps1 -Benchmark
```

`BenchmarkNative100K` 从磁盘读取 10 万笔合成 CSV，包含清洗、同步写报告、索引和首屏数据查询。兼容基准 `BenchmarkDesktop100K/import` 使用相同的导入、清洗和保存逻辑，可用于与改动前比较。`BenchmarkMerchant100K` 测单笔差额检索，`BenchmarkMerchantGroups100K` 测有搜索上限的商户组合。测试不含窗口绘制。B/op 是一次操作累计分配字节，进程驻留内存另行测量。

## 重建样本

只在需要更新合成样本或 GBK 映射时运行。下列命令用 Python 3.12 标准库重写仓库内对应文件。提交前检查差异，禁止加入真实流水、凭据和本机报告。

```powershell
python testdata/generate.py
python internal/parser/generate_gbk.py
```

新增界面文案时同步检查 Go 与 Web 词典、格式参数、英文长文案和用户字段保真。使用隔离的 `LOCALAPPDATA` 和合成数据检查重启、回退、复核与导出。

[架构](architecture.md) · [技术选型](ADR-001-tech-stack.md) · [隐私与安全](privacy.md)
