"""Rebuild the entirely synthetic statements using only Python's standard library."""
import csv
from datetime import date
from io import StringIO
from pathlib import Path
from xml.sax.saxutils import escape
from zipfile import ZipFile, ZipInfo

ROOT = Path(__file__).parent
wechat = [
    ["微信支付账单明细", "合成样本"],
    ["共3笔记录"],
    ["交易时间", "交易类型", "交易对方", "商品", "收/支", "金额(元)", "支付方式", "当前状态", "交易单号", "原交易单号"],
    ["2026-01-02 12:00:00", "商户消费", "合成面馆", "午餐", "支出", "¥25.00", "模拟银行", "已退款(¥5.00)", "W001\t", ""],
    ["2026-01-02 13:00:00", "商户消费-退款", "合成面馆", "午餐退款", "收入", "¥5.00", "模拟银行", "退款成功", "W002", "W001"],
    ["2026-01-02 14:00:00", "零钱提现", "合成钱包", "提现", "中性交易", "¥200", "模拟银行", "提现成功", "W003", ""],
    ["合计", "3笔"],
]
alipay = [
    ["支付宝交易记录明细查询结果"],
    ["统计时间：模拟周期"],
    ["------------------------交易记录明细列表------------------------"],
    ["交易时间", "交易分类", "交易对方", "对方账号", "商品说明", "收/支", "金额", "收/付款方式", "交易状态", "交易订单号"],
    ["2026/1/3 10:00", "购物", "合成商城", "", "文具, 纸张", "支出", "88.00", "余额", "交易成功", "A001"],
    ["2026/01/03 11:00:00", "劳务", "合成工作室", "", "模拟收入", "收入", "1,234.56", "余额", "交易成功", "A002"],
    ["------------------------交易记录明细列表结束------------------------"],
    ["共2笔记录"],
]
bank = [
    ["合成银行交易明细"],
    ["交易日期", "交易时间", "交易对手", "摘要", "交易金额", "流水号"],
    ["20260102", "12:01:00", "微信支付-合成面馆", "微信支付", "-25.00", "B001"],
    ["20260104", "09:00:00", "合成商户", "消费", "-77", "B002"],
]


def write_csv(name, rows, encoding, prefix=b""):
    out = StringIO(newline="")
    csv.writer(out, lineterminator="\n").writerows(rows)
    (ROOT / name).write_bytes(prefix + out.getvalue().encode(encoding))


SS = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"
R = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
REL = "http://schemas.openxmlformats.org/package/2006/relationships"


def write_xlsx(name, rows, shared):
    strings, data = [], []
    for n, row in enumerate(rows, 1):
        data.append(f'<row r="{n}">')
        for i, value in enumerate(row):
            if not value:
                continue
            ref = f"{chr(65+i)}{n}"
            if shared and n in (4, 5, 6) and i == 0:
                day = (date(2026, 1, 2) - date(1899, 12, 30)).days
                # Excel times are a decimal fraction of a day.
                frac = ["5", "541666666667", "583333333333"][n-4]
                cell = f'<c r="{ref}"><v>{day}.{frac}</v></c>'
            elif shared:
                cell = f'<c r="{ref}" t="s"><v>{len(strings)}</v></c>'
                strings.append(f'<si><t>{escape(value)}</t></si>')
            else:
                cell = f'<c r="{ref}" t="inlineStr"><is><t>{escape(value)}</t></is></c>'
            data.append(cell)
        data.append("</row>")
    types = {"workbook.xml": "sheet.main", "worksheets/sheet1.xml": "worksheet"}
    links = [f'<Relationship Id="rId1" Type="{R}/worksheet" Target="worksheets/sheet1.xml"/>']
    files = {
        "_rels/.rels": f'<Relationships xmlns="{REL}"><Relationship Id="rId1" Type="{R}/officeDocument" Target="xl/workbook.xml"/></Relationships>',
        "xl/workbook.xml": f'<workbook xmlns="{SS}" xmlns:r="{R}"><sheets><sheet name="合成" sheetId="1" r:id="rId1"/></sheets></workbook>',
        "xl/worksheets/sheet1.xml": f'<worksheet xmlns="{SS}"><sheetData>{"".join(data)}</sheetData></worksheet>',
    }
    if shared:
        types["sharedStrings.xml"] = "sharedStrings"
        files["xl/sharedStrings.xml"] = f'<sst xmlns="{SS}">{"".join(strings)}</sst>'
        links.append(f'<Relationship Id="rId2" Type="{R}/sharedStrings" Target="sharedStrings.xml"/>')
    files["xl/_rels/workbook.xml.rels"] = f'<Relationships xmlns="{REL}">{"".join(links)}</Relationships>'
    overrides = "".join(f'<Override PartName="/xl/{p}" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.{t}+xml"/>' for p, t in types.items())
    files["[Content_Types].xml"] = f'<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/>{overrides}</Types>'
    with ZipFile(ROOT / name, "w") as archive:
        for path, body in files.items():
            archive.writestr(ZipInfo(path), body.encode())


if __name__ == "__main__":
    write_csv("wechat.csv", wechat, "utf-8-sig")
    write_csv("alipay.csv", alipay, "gbk")
    write_csv("alipay_mixed.csv", alipay, "gbk", b"\xef\xbb\xbf")
    write_csv("bank.csv", bank, "utf-8")
    write_xlsx("wechat.xlsx", wechat, True)
    write_xlsx("bank.xlsx", bank, False)
