package parser

import (
	"encoding/binary"
	"errors"
	"strings"
)

// Minimal, read-only Compound File Binary (CFB) reader for the BIFF8 Workbook
// stream. No macros, linked documents or embedded objects are loaded.
var errXLS = errors.New("invalid or unsupported Excel 97-2003 workbook")

const endSector = 0xfffffffe

func u16(b []byte) int    { return int(binary.LittleEndian.Uint16(b)) }
func u32(b []byte) uint32 { return binary.LittleEndian.Uint32(b) }

type sectors struct {
	data  []byte
	width int
	fat   []uint32
}

func (s sectors) block(id uint32) ([]byte, error) {
	if uint64(id) >= uint64(len(s.data)/s.width) {
		return nil, errXLS
	}
	i := int(id) * s.width
	return s.data[i : i+s.width], nil
}

func (s sectors) chain(id uint32, size int) ([]byte, error) {
	if size > len(s.data) || size > maxMemberBytes {
		return nil, errLimit
	}
	var result []byte
	visited := make(map[uint32]bool)
	for id != endSector {
		if uint64(id) >= uint64(len(s.fat)) || visited[id] || (size >= 0 && len(result) >= size) {
			return nil, errXLS
		}
		visited[id] = true
		block, err := s.block(id)
		if err != nil {
			return nil, err
		}
		result = append(result, block...)
		id = s.fat[id]
	}
	if size < 0 {
		return result, nil
	}
	if len(result) < size {
		return nil, errXLS
	}
	return result[:size], nil
}

func fatWords(b []byte) []uint32 {
	out := make([]uint32, len(b)/4)
	for i := range out {
		out[i] = u32(b[4*i:])
	}
	return out
}

func workbookStream(data []byte) ([]byte, error) {
	if len(data) < 512 || u16(data[28:]) != 0xfffe || u16(data[32:]) != 6 || u32(data[56:]) != 4096 {
		return nil, errXLS
	}
	shift := u16(data[30:])
	if shift != 9 && shift != 12 {
		return nil, errXLS
	}
	width := 1 << shift
	if len(data)%width != 0 {
		return nil, errXLS
	}
	disk := sectors{width: width, data: data[width:]}
	count := u32(data[44:])
	if count == 0 || int64(count) > int64(len(data)/width/(width/4)+1) {
		return nil, errXLS
	}
	// The first 109 FAT sector IDs live in the header. Larger workbooks
	// continue this array in DIFAT sectors linked through their last word.
	difat := data[76:512]
	next := u32(data[68:])
	for i := uint32(0); i < count; i++ {
		if len(difat) == 0 {
			block, err := disk.block(next)
			if err != nil {
				return nil, err
			}
			difat = block[:width-4]
			next = u32(block[width-4:])
		}
		block, err := disk.block(u32(difat))
		if err != nil {
			return nil, err
		}
		disk.fat = append(disk.fat, fatWords(block)...)
		difat = difat[4:]
	}
	dir, err := disk.chain(u32(data[48:]), -1)
	if err != nil {
		return nil, err
	}
	var root, book []byte
	for len(dir) >= 128 {
		entry := dir[:128]
		dir = dir[128:]
		if entry[66] == 5 {
			root = entry
			continue
		}
		if entry[66] != 2 {
			continue
		}
		length := u16(entry[64:])
		if length < 2 || length > 64 {
			return nil, errXLS
		}
		name, err := decodeUTF16(entry[:length-2], binary.LittleEndian)
		if err != nil {
			return nil, err
		}
		switch strings.ToLower(name) {
		case "workbook", "book":
			if book != nil {
				return nil, errXLS
			}
			book = entry
		case "encryptedpackage", "encryptioninfo":
			return nil, ErrEncrypted
		}
	}
	if root == nil || book == nil {
		return nil, errXLS
	}
	size := u32(book[120:])
	if size > maxMemberBytes {
		return nil, errLimit
	}
	first := u32(book[116:])
	if size >= 4096 {
		return disk.chain(first, int(size))
	}
	miniSize := u32(root[120:])
	if miniSize > maxMemberBytes {
		return nil, errLimit
	}
	miniStream, err := disk.chain(u32(root[116:]), int(miniSize))
	if err != nil {
		return nil, err
	}
	miniFAT, err := disk.chain(u32(data[60:]), -1)
	if err != nil {
		return nil, err
	}
	mini := sectors{width: 64, data: miniStream, fat: fatWords(miniFAT)}
	return mini.chain(first, int(size))
}
