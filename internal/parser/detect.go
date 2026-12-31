package parser

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

const probeSize = 32 << 10

var (
	ErrPDF         = errors.New("open text PDF statements in the local import page (bill-cleaner ui)")
	ErrUnsupported = errors.New("unrecognized statement content; export a table with date and amount")
	ErrCurrency    = errors.New("only CNY statements are supported")
	ErrEncrypted   = errors.New("encrypted spreadsheet or archive; unlock it locally before import")
)

func boundedBytes(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxMemberBytes+1))
	if len(data) > maxMemberBytes {
		return nil, errLimit
	}
	return data, err
}

// A file on disk can be read directly by archive/zip. Multipart parts and
// archive members need a bounded copy for random access.
func parseStatement(r io.Reader, t table, budget *archiveBudget) error {
	if t.emit == nil {
		return errors.New("missing transaction callback")
	}
	in := bufio.NewReaderSize(r, probeSize)
	prefix, err := in.Peek(8)
	if err != nil && err != io.EOF {
		return err
	}
	switch {
	case bytes.HasPrefix(prefix, []byte("PK\x03\x04")):
		if file, ok := r.(*os.File); ok {
			info, err := file.Stat()
			if err != nil {
				return err
			}
			return parseArchive(file, info.Size(), t, budget)
		}
		if section, ok := r.(*io.SectionReader); ok {
			return parseArchive(section, section.Size(), t, budget)
		}
		data, err := boundedBytes(in)
		if err != nil {
			return err
		}
		return parseArchive(bytes.NewReader(data), int64(len(data)), t, budget)
	case bytes.Equal(prefix, []byte("\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1")):
		data, err := boundedBytes(in)
		if err != nil {
			return err
		}
		return parseXLS(data, t)
	case bytes.HasPrefix(prefix, []byte("\xff\xfe")), bytes.HasPrefix(prefix, []byte("\xfe\xff")):
		data, err := boundedBytes(in)
		if err != nil {
			return err
		}
		var order binary.ByteOrder = binary.LittleEndian
		if data[0] == 0xfe {
			order = binary.BigEndian
		}
		s, err := decodeUTF16(data[2:], order)
		if err != nil {
			return err
		}
		in = bufio.NewReaderSize(strings.NewReader(s), probeSize)
	case bytes.HasPrefix(prefix, []byte("\xef\xbb\xbf")):
		_, _ = in.Discard(3)
	}
	head, err := in.Peek(probeSize)
	if err != nil && err != io.EOF {
		return err
	}
	trimmed := bytes.TrimSpace(head)
	if bytes.HasPrefix(trimmed, []byte("%PDF-")) {
		return ErrPDF
	}
	if len(trimmed) == 0 || bytes.IndexByte(head, 0) >= 0 {
		return ErrUnsupported
	}
	if bytes.HasPrefix(trimmed, []byte("!Type:")) {
		return parseQIF(in, t)
	}
	switch trimmed[0] {
	case '[', '{':
		if trimmed[0] == '{' || bytes.HasPrefix(bytes.TrimSpace(trimmed[1:]), []byte("{")) {
			return parseJSON(in, t)
		}
	case '<', 'O', 'o':
		start := strings.ToLower(string(trimmed[:min(len(trimmed), 4096)]))
		if strings.HasPrefix(start, "ofxheader:") || strings.Contains(start, "<ofx>") {
			return parseOFX(in, t)
		}
		if trimmed[0] == '<' {
			return parseMarkup(in, t, start)
		}
	}
	return parseCSV(in, &t)
}

func validPrefix(data []byte) bool {
	for len(data) > 0 {
		if len(data) < utf8.UTFMax && !utf8.FullRune(data) {
			return true
		}
		r, n := utf8.DecodeRune(data)
		if r == utf8.RuneError && n == 1 {
			return false
		}
		data = data[n:]
	}
	return true
}

func readText(r io.Reader) (string, error) {
	data, err := boundedBytes(r)
	if err != nil {
		return "", err
	}
	if utf8.Valid(data) {
		return string(data), nil
	}
	return decodeGBK(string(data))
}

func decodeUTF16(data []byte, order binary.ByteOrder) (string, error) {
	if len(data)%2 != 0 {
		return "", errEncoding
	}
	var b strings.Builder
	b.Grow(len(data))
	for len(data) > 0 {
		ch := rune(order.Uint16(data))
		data = data[2:]
		if utf16.IsSurrogate(ch) {
			if len(data) < 2 {
				return "", errEncoding
			}
			ch = utf16.DecodeRune(ch, rune(order.Uint16(data)))
			if ch == utf8.RuneError {
				return "", errEncoding
			}
			data = data[2:]
		}
		b.WriteRune(ch)
	}
	return b.String(), nil
}
