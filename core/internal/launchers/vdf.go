package launchers

import (
	"errors"
	"os"
	"strings"
)

var errVDF = errors.New("the file is not in the format Steam uses")

// vdf is a block of Steam's text files. Its keys are in lower case, since Steam does not keep to one spelling.
type vdf map[string]any

func readVDF(path string) (vdf, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	rest := string(data)
	return parseVDF(&rest, false)
}

func (v vdf) block(path ...string) vdf {
	for _, key := range path {
		v, _ = v[strings.ToLower(key)].(vdf)
	}
	return v
}

func (v vdf) text(key string) string {
	value, _ := v[strings.ToLower(key)].(string)
	return value
}

func parseVDF(rest *string, inside bool) (vdf, error) {
	block := vdf{}
	for {
		key, kind := nextVDF(rest)
		switch {
		case kind == '}' && inside, kind == 0 && !inside:
			return block, nil
		case kind != '"':
			return nil, errVDF
		}
		value, kind := nextVDF(rest)
		switch kind {
		case '"':
			block[strings.ToLower(key)] = value
		case '{':
			inner, err := parseVDF(rest, true)
			if err != nil {
				return nil, err
			}
			block[strings.ToLower(key)] = inner
		default:
			return nil, errVDF
		}
	}
}

// nextVDF returns a text with a quote as its kind, a brace, or 0 at the end.
func nextVDF(rest *string) (string, byte) {
	for {
		*rest = strings.TrimLeft(*rest, " \t\r\n")
		if !strings.HasPrefix(*rest, "//") {
			break
		}
		_, *rest, _ = strings.Cut(*rest, "\n")
	}
	s := *rest
	if s == "" {
		return "", 0
	}
	if s[0] == '{' || s[0] == '}' {
		*rest = s[1:]
		return "", s[0]
	}
	if s[0] != '"' {
		end := strings.IndexAny(s, " \t\r\n{}\"")
		if end < 0 {
			end = len(s)
		}
		*rest = s[end:]
		return s[:end], '"'
	}
	var text strings.Builder
	for i := 1; i < len(s); i++ {
		switch {
		case s[i] == '"':
			*rest = s[i+1:]
			return text.String(), '"'
		case s[i] == '\\' && i+1 < len(s):
			i++
			text.WriteByte(unescapeVDF(s[i]))
		default:
			text.WriteByte(s[i])
		}
	}
	*rest = ""
	return "", '?'
}

func unescapeVDF(c byte) byte {
	switch c {
	case 'n':
		return '\n'
	case 't':
		return '\t'
	}
	return c
}
