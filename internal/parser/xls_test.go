package parser

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

// Synthetic CFB with one directory, one FAT and either a regular Workbook
// stream or a mini stream. No desktop Office installation is required.
func syntheticXLS(mini bool) []byte {
	le := binary.LittleEndian
	put16 := func(b []byte, i, n int) { le.PutUint16(b[i:], uint16(n)) }
	put32 := func(b []byte, i int, n uint32) { le.PutUint32(b[i:], n) }
	var buf bytes.Buffer
	record := func(kind int, data []byte) {
		_ = binary.Write(&buf, le, []uint16{uint16(kind), uint16(len(data))})
		buf.Write(data)
	}
	bof := func(kind byte) { record(0x809, []byte{0, 6, kind, 0, 0, 0, 0, 0}) }
	cell := func(row, col int, payload []byte) []byte {
		a := make([]byte, 6)
		put16(a, 0, row)
		put16(a, 2, col)
		return append(a, payload...)
	}
	bof(5)
	sst := make([]byte, 8)
	put32(sst, 0, 3)
	put32(sst, 4, 3)
	sst = append(sst, 4, 0, 0, 'd', 'a', 't', 'e', 2, 0, 1)
	sst = append(sst, wideText("金", le)...)
	record(0xfc, sst)
	tail := append([]byte{1}, wideText("额", le)...)
	record(0x3c, append(tail, 8, 0, 0, 'm', 'e', 'r', 'c', 'h', 'a', 'n', 't'))
	record(0xa, nil)
	bof(0x10)
	for col := range 3 {
		record(0xfd, cell(0, col, []byte{byte(col), 0, 0, 0}))
	}
	record(0x203, cell(1, 0, le.AppendUint64(nil, math.Float64bits(46024.5))))
	cents := int32(-1234)
	record(0x27e, cell(1, 1, le.AppendUint32(nil, uint32(cents<<2)|3)))
	record(0x204, cell(1, 2, append([]byte{2, 0, 1}, wideText("测试", le)...)))
	record(0xa, nil)
	data := make([]byte, 11*512)
	copy(data, "\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1")
	put16(data, 26, 3)
	put16(data, 28, 0xfffe)
	put16(data, 30, 9)
	put16(data, 32, 6)
	put32(data, 44, 1)
	put32(data, 48, 1)
	put32(data, 56, 4096)
	put32(data, 60, endSector)
	put32(data, 68, endSector)
	put32(data, 76, 0)
	fat := data[512:1024]
	put32(fat, 0, 0xfffffffd)
	put32(fat, 4, endSector)
	entry := func(n int, name string, typ byte, first, size int) {
		b := data[1024+128*n:]
		label := wideText(name+"\x00", le)
		copy(b, label)
		put16(b, 64, len(label))
		b[66] = typ
		put32(b, 116, uint32(first))
		put32(b, 120, uint32(size))
	}
	if mini {
		put32(data, 60, 3)
		put32(data, 64, 1)
		put32(fat, 8, endSector)
		put32(fat, 12, endSector)
		entry(0, "Root Entry", 5, 2, 512)
		entry(1, "Workbook", 2, 0, buf.Len())
		miniFAT := data[2048:]
		for i := 0; i < buf.Len(); i += 64 {
			next := uint32(i/64 + 1)
			if i+64 >= buf.Len() {
				next = endSector
			}
			put32(miniFAT, i/16, next)
		}
	} else {
		entry(0, "Root Entry", 5, 0, 0)
		entry(1, "Workbook", 2, 2, 4096)
		for i := 2; i < 9; i++ {
			put32(fat, i*4, uint32(i+1))
		}
		put32(fat, 36, endSector)
	}
	copy(data[1536:], buf.Bytes())
	return data
}

func TestLegacyExcel(t *testing.T) {
	for _, mini := range []bool{false, true} {
		data := syntheticXLS(mini)
		var got []model.Transaction
		err := ParseUpload("", bytes.NewReader(data), func(tx model.Transaction) error { got = append(got, tx); return nil })
		if err != nil || len(got) != 1 || got[0].Merchant != "测试" || got[0].AmountCents != 1234 || got[0].Kind != model.Expense || got[0].Time.Hour() != 12 {
			t.Fatal("BIFF8", mini, err)
		}
		binary.LittleEndian.PutUint32(data[516:], 1)
		if err := ParseUpload("", bytes.NewReader(data), func(model.Transaction) error { return nil }); !errors.Is(err, errXLS) {
			t.Fatal("directory loop accepted", err)
		}
	}
	for _, data := range [][]byte{{0x2f, 0, 0, 0}, {0x09, 0x08, 0x10, 0, 0}, {0xfc, 0, 8, 0, 1, 0, 0, 0, 1, 0, 0, 0}} {
		if err := readBIFF(data, table{}); err == nil {
			t.Fatal("malformed or encrypted XLS")
		}
	}
}
