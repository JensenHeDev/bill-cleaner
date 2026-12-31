"""Regenerate the GBK double-byte lookup table from Python's standard codec."""
from pathlib import Path

# Index = (lead - 0x81) * 190 + position of trail in 40..7e, 80..fe.
table = bytearray()
for lead in range(0x81, 0xff):
    for trail in range(0x40, 0xff):
        if trail == 0x7f:
            continue
        char = bytes((lead, trail)).decode("gbk", errors="ignore")
        table.extend(ord(char or "\0").to_bytes(2, "little"))
Path(__file__).with_name("gbk.bin").write_bytes(table)
