# 架构与数据流

[中文首页](../README.md) · [English](architecture.en.md)

## 一批账单如何变成报告

1. [入口](../cmd/bill-cleaner)检查文件数量和总量。表格和文本交给 [parser](../internal/parser/README.md) 按内容识别。原生 PDF 和图片先经 Windows 识别，由用户核对候选行。兼容 Web 的文字 PDF 使用内嵌 PDF.js。
2. [model](../internal/model) 统一时间、整数分、方向、来源、标签和指纹。解析器逐行同步回调，调用者遇错丢弃本批未完成的结果。
3. [engine](../internal/engine) 在内存中按时间和金额等索引判断重复、退款、分类、转账及商户候选，保留原始凭据与复核原因。模型与引擎共同校验报告。流式解析仍需为报告和索引预留内存。
4. [review](../internal/review) 用同一套会话和查询逻辑服务 Win32 与浏览器。日期筛选决定统计和区间导出。列表搜索、排序与翻页不改变汇总。先预览商户组合，再用当前版本确认整组。写入失败时回滚本次决定。
5. [exporter](../internal/exporter/README.md) 按调用方给出的顺序序列化有效流水，支持 JSON、CSV、XLSX、Beancount、Personal Ledger JSON。差额行由业务层产生，导出器不再分类或去重。

## 入口与数据所有权

| 入口 | 交互和存储 |
|---|---|
| Windows 默认构建 | `main_windows.go` 创建原生控件。后台处理完成后回到窗口线程更新。直接调用复核会话，无需启动 HTTP。 |
| Windows `desktop` | 同一原生入口，构建时排除 Web 和网络实现。脚本检查依赖和 EXE 中的资源标记。 |
| `cli ui` | 以 `127.0.0.1` 提供嵌入页面，使用与桌面相同的批次目录。一次激活一份报告。 |
| `cli clean / inspect / export` | 显式路径和版本化 JSON 报告。`clean` 使用命令行规则，不自动套用桌面名单。 |
| `cli serve` | 复核独立报告，保存前检查文件是否被外部替换或修改，校验后整体替换。 |

桌面和 `ui` 首次发布 `<批次>.json` 及对应 `.jsonl`。打开时重放复核记录，初始报告不包含后续操作。独立 `serve` 直接保存到传入报告。两种保存方式不能互换。应用设置采用同目录临时文件写入后替换。程序不提供跨进程写锁。

## 界面语言

[internal/i18n](../internal/i18n) 处理语言值、原生模板、诊断和来源编号。[Web 词典](../internal/review/web/i18n.js) 在应用脚本前加载。首次翻译静态页面和模板，动态内容在渲染点传参。两端共用 `ui-settings.json`，默认 `zh-CN`，另支持 `en-US`。语言设置不进入流水指纹、报告版本、复核计算或导出字段。

[技术选型](ADR-001-tech-stack.md) · [开发与验证](development.md) · [隐私与安全](privacy.md)
