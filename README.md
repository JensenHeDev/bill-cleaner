<p align="center">
  <a href="https://github.com/JensenHeDev/bill-cleaner"><img src="https://img.shields.io/github/stars/JensenHeDev/bill-cleaner?style=flat&amp;logo=github&amp;label=Stars&amp;labelColor=243b49&amp;color=b7790e" height="20" alt="GitHub Stars"></a>
  <a href="https://github.com/JensenHeDev/bill-cleaner/commits/main/"><img src="docs/assets/branch.svg" height="20" alt="main 分支提交记录"></a>
  <a href="docs/development.md#构建三个入口"><img src="docs/assets/build-info.svg" height="20" alt="Windows x64 构建"></a>
  <a href="go.mod"><img src="docs/assets/go.svg" height="20" alt="Go 1.26+"></a>
  <a href="docs/guide.md#切换语言"><img src="docs/assets/languages.svg" height="20" alt="界面语言：简体中文与英语"></a>
  <a href="LICENSE"><img src="docs/assets/license.svg" height="20" alt="MIT 开源协议"></a>
</p>

<p align="center">
  <img src="docs/assets/bc-hero-banner-zh.jpg" width="100%" alt="Bill Cleaner · 在本机整理微信、支付宝和银行卡账单">
</p>

<h1 align="center">Bill Cleaner</h1>

<p align="center">把多份人民币账单合在一起，核对重复扣款、退款和转账，算清每月实际花销。</p>

<p align="center">
  <strong>简体中文</strong> · <a href="README.en.md">English</a>
</p>

<p align="center"><a href="#快速上手">快速上手</a> · <a href="#用三份样本试一遍">样本演示</a> · <a href="docs/guide.md">使用手册</a> · <a href="docs/development.md">开发指南</a> · <a href="docs/privacy.md">隐私与安全</a></p>

## 一笔消费，为什么会出现两次？

用微信绑定银行卡付款，微信账单和银行流水里可能各有一条支出。Bill Cleaner 会比对金额、时间、账户和渠道。匹配唯一且证据充分时，保留钱包记录，银行扣款仍可在复核页查到并恢复。遇到多种可能，保留双方供你核对。

- **合并多账户**　给不同账号加标签。支持 Excel、CSV、银行明细、平台订单等，[查看格式和限制](internal/parser/README.md)。
- **核对收支**　追溯原单与部分退款，识别还款和内部转账。商户抵消须手动确认，收益或手续费只记一次。
- **按自己的习惯整理**　保存分类规则、备注和标签，按日期和分类查看净消费。可导出 XLSX、CSV、JSON、Beancount 和 Personal Ledger JSON。

## 快速上手

已持有 `bill-cleaner.exe` 时，直接双击即可。Windows 原生窗口不需要浏览器或本地服务。首次使用默认为简体中文，可在「应用设置」中切换到 English。

从源码构建请在 Windows x64 上准备 Go 1.26+、PowerShell 7 和 Node.js 22，从仓库根目录运行以下命令。脚本会先检查代码和测试，再生成根目录的 EXE。

```powershell
pwsh -NoProfile -File scripts/relay-gate.ps1 -Release
.\bill-cleaner.exe
```

1. 拖入账单或点「选择文件…」，按需填写「账户标签…」。每批上限为 32 个文件、64 MiB、50 万笔。
2. 点「开始清洗」，查看「待复核」和「疑似重复」。双击一笔交易可检查依据、修正分类或恢复误排除的扣款。
3. 在「分类统计」查看净消费。点「导出…」选择当前日期区间或整份报告。搜索和分类筛选不会缩小导出范围。

## 用三份样本试一遍

将仓库中的三份合成账单放进同一批次，不加标签，使用空白规则和名单。

[wechat.xlsx](testdata/wechat.xlsx) · [alipay_mixed.csv](testdata/alipay_mixed.csv) · [bank.csv](testdata/bank.csv)

| 导入 | 排除重复扣款 | 待复核 | 有效导出 |
|---:|---:|---:|---:|
| 7 笔 | 1 笔 | 4 笔 | 6 笔 |

支出 190.00 元，退款 5.00 元，**净消费 185.00 元**。收入 1,234.56 元，内部转账 200.00 元，净结余 1,049.56 元。待复核的 4 笔里有 1 笔已排除的扣款、1 笔退款和 2 笔低置信度交易。可用[命令行示例](docs/cli.md)复现。

## 数据留在哪里？

原件不改动。Windows 版把报告和复核记录保存在 `%LOCALAPPDATA%\BillCleaner\reports`。**报告、日志、配置和导出文件都可能包含明文个人信息。** 备份前请先退出程序，将同名的 `.json` 和 `.jsonl` 一起保存。清空本地报告不会删除原件、导出文件和设置。详见[隐私与安全](docs/privacy.md)。

## 文档

| 用途 | 入口 |
|---|---|
| 日常操作 | [使用手册](docs/guide.md) · [术语与统计口径](docs/glossary.md) |
| 导入导出 | [解析约定](internal/parser/README.md) · [五种导出格式](internal/exporter/README.md) |
| 自动化与复核 | [CLI、兼容 Web 和本机 HTTP 接口](docs/cli.md) |
| 参与开发 | [开发与验证](docs/development.md) · [架构](docs/architecture.md) · [技术选型](docs/ADR-001-tech-stack.md) |

[MIT 许可](LICENSE) · [中文分享图](docs/assets/bc-social-preview-zh.png) · [English](README.en.md)
