package parser

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strconv"
)

// BIFF8 cells are ordered by row within each worksheet. Keep only the current
// row and the workbook's shared strings (SST), as in the XLSX reader.
func parseXLS(data []byte, base table) error {
	stream, err := workbookStream(data)
	if err != nil {
		return err
	}
	return readBIFF(stream, base)
}

func biffRecord(stream *[]byte) (int, []byte, error) {
	b := *stream
	if len(b) < 4 {
		return 0, nil, errXLS
	}
	end := 4 + u16(b[2:])
	if end > len(b) || end > 8228 {
		return 0, nil, errXLS
	}
	*stream = b[end:]
	return u16(b), b[4:end], nil
}

func readBIFF(stream []byte, base table) error {
	var shared []string
	var t table
	var row []string
	line := -1
	worksheet, found, globals := false, false, false
	flush := func() error {
		if row == nil {
			return nil
		}
		if err := t.consume(row, line+1); err != nil {
			return err
		}
		found = found || t.recognized()
		row = nil
		return nil
	}
	for len(stream) > 0 {
		id, b, err := biffRecord(&stream)
		if err != nil {
			return err
		}
		switch id {
		case 0x0809: // BOF
			if len(b) < 4 || u16(b) != 0x600 || worksheet {
				return errXLS
			}
			kind := u16(b[2:])
			if kind == 5 {
				globals = true
			}
			if !globals {
				return errXLS
			}
			worksheet = kind == 0x10
			t = base
			t.excel = true
			line = -1
			continue
		case 0x000a: // EOF
			if err := flush(); err != nil {
				return err
			}
			if err := t.finish(); err != nil {
				return err
			}
			worksheet = false
			if len(stream) == 0 || stream[0] == 0 && len(stream) > 1 && stream[1] == 0 {
				if !found {
					return errHeader
				}
				return nil
			}
			continue
		case 0x002f:
			return ErrEncrypted // FILEPASS
		case 0x0022: // DATEMODE
			if len(b) != 2 {
				return errXLS
			}
			base.date1904 = u16(b) == 1
		case 0x00fc: // SST followed by zero or more CONTINUE records
			if len(b) < 8 || shared != nil {
				return errXLS
			}
			n := u32(b[4:])
			if n > maxStrings {
				return errLimit
			}
			parts := biffStrings{b[8:]}
			for len(stream) >= 4 && u16(stream) == 0x3c {
				_, part, err := biffRecord(&stream)
				if err != nil || len(part) == 0 {
					return errXLS
				}
				parts = append(parts, part)
			}
			shared = make([]string, 0, min(n, 4096))
			for range n {
				s, err := parts.read()
				if err != nil {
					return err
				}
				shared = append(shared, s)
			}
		}
		if !worksheet {
			continue
		}
		switch id {
		case 0x00fd, 0x0204, 0x0203, 0x027e, 0x00bd, 0x0006, 0x0205:
		default:
			continue
		}
		if len(b) < 6 {
			return errXLS
		}
		r, c := u16(b), u16(b[2:])
		if r < line || c > 255 {
			return errXLS
		}
		if r != line {
			if err := flush(); err != nil {
				return err
			}
			line = r
		}
		if c < len(row) {
			return errXLS
		}
		for len(row) < c {
			row = append(row, "")
		}
		var v string
		switch id {
		case 0x00fd: // LABELSST
			if len(b) != 10 || uint64(u32(b[6:])) >= uint64(len(shared)) {
				return errXLS
			}
			v = shared[u32(b[6:])]
		case 0x0204: // LABEL
			parts := biffStrings{b[6:]}
			v, err = parts.read()
		case 0x0203, 0x0006: // NUMBER or cached numeric FORMULA
			if len(b) < 14 {
				return errXLS
			}
			if id == 6 && u16(b[12:]) == 0xffff {
				return errors.New("unsupported nonnumeric XLS formula result")
			}
			v, err = xlsNumber(math.Float64frombits(binary.LittleEndian.Uint64(b[6:])))
		case 0x027e: // RK
			if len(b) != 10 {
				return errXLS
			}
			v, err = rkNumber(u32(b[6:]))
		case 0x00bd: // MULRK
			if len(b) < 12 || len(b)%6 != 0 || len(b)/6-1+c > 256 || u16(b[len(b)-2:]) != c+len(b)/6-2 {
				return errXLS
			}
			for i := 6; i < len(b)-2; i += 6 {
				s, err := rkNumber(u32(b[i:]))
				if err != nil {
					return err
				}
				row = append(row, s)
			}
			continue
		case 0x0205: // BOOLERR
			if len(b) != 8 || b[7] != 0 {
				return errXLS
			}
			v = strconv.FormatBool(b[6] != 0)
		}
		if err != nil {
			return fmt.Errorf("row %d: %w", line+1, err)
		}
		row = append(row, v)
	}
	return errXLS
}

func rkNumber(raw uint32) (string, error) {
	n := math.Float64frombits(uint64(raw&^3) << 32)
	if raw&2 != 0 {
		n = float64(int32(raw) >> 2)
	}
	if raw&1 != 0 {
		n /= 100
	}
	return xlsNumber(n)
}

func xlsNumber(n float64) (string, error) {
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return "", errXLS
	}
	return strconv.FormatFloat(n, 'f', -1, 64), nil
}

// BIFF compressed Unicode uses one byte per UTF-16 code unit (not UTF-8).
// A CONTINUE interrupting character data starts with a new encoding flag.
// Headers, rich text runs and extension data cross records without that flag.
type biffStrings [][]byte

func (p *biffStrings) take(n int) ([]byte, error) {
	var result []byte
	for n > 0 {
		if len(*p) == 0 {
			return nil, errXLS
		}
		block := (*p)[0]
		m := min(n, len(block))
		(*p)[0] = block[m:]
		if m == len(block) {
			*p = (*p)[1:]
		}
		if result == nil && m == n {
			return block[:m], nil
		}
		result = append(result, block[:m]...)
		n -= m
	}
	return result, nil
}

func (p *biffStrings) read() (string, error) {
	h, err := p.take(3)
	if err != nil {
		return "", err
	}
	n, flags := u16(h), h[2]
	skip := 0
	if flags&8 != 0 {
		b, err := p.take(2)
		if err != nil {
			return "", err
		}
		skip = 4 * u16(b)
	}
	if flags&4 != 0 {
		b, err := p.take(4)
		if err != nil || u32(b) > maxTextBytes {
			return "", errXLS
		}
		skip += int(u32(b))
	}
	raw := make([]byte, 0, 2*n)
	for n > 0 {
		if len(*p) == 0 {
			return "", errXLS
		}
		width := 1 + int(flags&1)
		chars := min(n, len((*p)[0])/width)
		if chars == 0 {
			return "", errXLS
		}
		data, err := p.take(chars * width)
		if err != nil {
			return "", err
		}
		if width == 2 {
			raw = append(raw, data...)
		} else {
			for _, v := range data {
				raw = append(raw, v, 0)
			}
		}
		n -= chars
		if n > 0 {
			flag, err := p.take(1)
			if err != nil {
				return "", err
			}
			flags = flag[0]
		}
	}
	if _, err := p.take(skip); err != nil {
		return "", err
	}
	value, err := decodeUTF16(raw, binary.LittleEndian)
	if len(value) > maxTextBytes {
		return "", errLimit
	}
	return value, err
}
