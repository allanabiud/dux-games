package launchers

import (
	"bytes"
	"encoding/binary"
	"strings"
)

const (
	binaryBlock  = 0
	binaryText   = 1
	binaryNumber = 2
	binaryFloat  = 3
	binaryLong   = 7
	binaryEnd    = 8
)

// binaryVDF is a block of Steam's binary files. The order and everything unknown to us stay as they are.
type binaryVDF []binaryEntry

type binaryEntry struct {
	kind  byte
	key   string
	text  string
	raw   []byte
	block binaryVDF
}

func (v binaryVDF) find(key string) *binaryEntry {
	for i := range v {
		if strings.EqualFold(v[i].key, key) {
			return &v[i]
		}
	}
	return nil
}

func (v binaryVDF) text(key string) string {
	if entry := v.find(key); entry != nil {
		return entry.text
	}
	return ""
}

func (v binaryVDF) number(key string) uint32 {
	if entry := v.find(key); entry != nil && entry.kind == binaryNumber {
		return binary.LittleEndian.Uint32(entry.raw)
	}
	return 0
}

func textEntry(key, value string) binaryEntry {
	return binaryEntry{kind: binaryText, key: key, text: strings.ReplaceAll(value, "\x00", "")}
}

func numberEntry(key string, value uint32) binaryEntry {
	return binaryEntry{kind: binaryNumber, key: key, raw: binary.LittleEndian.AppendUint32(nil, value)}
}

// parseBinaryVDF refuses a file that would not come out the same when written back.
func parseBinaryVDF(data []byte) (binaryVDF, error) {
	rest := data
	block, ok := parseBinaryBlock(&rest)
	if !ok || len(rest) > 0 || !bytes.Equal(block.encode(), data) {
		return nil, errVDF
	}
	return block, nil
}

func parseBinaryBlock(rest *[]byte) (binaryVDF, bool) {
	block := binaryVDF{}
	for len(*rest) > 0 {
		entry := binaryEntry{kind: (*rest)[0]}
		*rest = (*rest)[1:]
		if entry.kind == binaryEnd {
			return block, true
		}
		var ok bool
		if entry.key, ok = cutBinaryText(rest); !ok {
			return nil, false
		}
		switch entry.kind {
		case binaryBlock:
			entry.block, ok = parseBinaryBlock(rest)
		case binaryText:
			entry.text, ok = cutBinaryText(rest)
		case binaryNumber, binaryFloat:
			entry.raw, ok = cutBinary(rest, 4)
		case binaryLong:
			entry.raw, ok = cutBinary(rest, 8)
		default:
			ok = false
		}
		if !ok {
			return nil, false
		}
		block = append(block, entry)
	}
	return nil, false
}

func cutBinaryText(rest *[]byte) (string, bool) {
	text, after, ok := bytes.Cut(*rest, []byte{0})
	*rest = after
	return string(text), ok
}

func cutBinary(rest *[]byte, size int) ([]byte, bool) {
	if len(*rest) < size {
		return nil, false
	}
	raw := (*rest)[:size]
	*rest = (*rest)[size:]
	return raw, true
}

func (v binaryVDF) encode() []byte {
	var out []byte
	for _, entry := range v {
		out = append(append(append(out, entry.kind), entry.key...), 0)
		switch entry.kind {
		case binaryBlock:
			out = append(out, entry.block.encode()...)
		case binaryText:
			out = append(append(out, entry.text...), 0)
		default:
			out = append(out, entry.raw...)
		}
	}
	return append(out, binaryEnd)
}
