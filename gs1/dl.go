package gs1

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// DefaultBase is the base URI that BuildDigitalLink uses when none is given.
const DefaultBase = "https://id.example.com"

var primaryKeys = []string{"01", "00", "414"}

// qualifiers gives the path qualifiers allowed after a primary key, in the
// required order (GS1 Digital Link: 01 then 22, 10, 21; 414 then 254).
func qualifiers(primary string) []string {
	switch primary {
	case "01":
		return []string{"22", "10", "21"}
	case "414":
		return []string{"254"}
	}
	return nil
}

func isUnreserved(b byte) bool {
	return b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b == '-' || b == '.' || b == '_'
}

// PercentEncode keeps A-Z, a-z, 0-9, '-', '.' and '_' and encodes every other byte.
func PercentEncode(s string) string {
	var sb strings.Builder
	for i := 0; i < len(s); i++ {
		if isUnreserved(s[i]) {
			sb.WriteByte(s[i])
		} else {
			fmt.Fprintf(&sb, "%%%02X", s[i])
		}
	}
	return sb.String()
}

func hexValue(b byte) (byte, bool) {
	switch {
	case b >= '0' && b <= '9':
		return b - '0', true
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10, true
	case b >= 'A' && b <= 'F':
		return b - 'A' + 10, true
	}
	return 0, false
}

// PercentDecode decodes "%XX" sequences. A '+' stays a '+'.
func PercentDecode(s string) (string, error) {
	var out []byte
	for i := 0; i < len(s); {
		if s[i] != '%' {
			out = append(out, s[i])
			i++
			continue
		}
		if i+2 >= len(s) {
			return "", fmt.Errorf("bad percent escape in '%s'", s)
		}
		hi, ok1 := hexValue(s[i+1])
		lo, ok2 := hexValue(s[i+2])
		if !ok1 || !ok2 {
			return "", fmt.Errorf("bad percent escape in '%s'", s)
		}
		out = append(out, hi*16+lo)
		i += 3
	}
	if !utf8.Valid(out) {
		return "", fmt.Errorf("'%s' does not decode to UTF-8 text", s)
	}
	return string(out), nil
}

// elementFrom looks up an AI, decodes its value and checks it.
// A GTIN-8/12/13 after AI 01 is padded to 14 digits.
func elementFrom(code, rawValue string, refYear int) (Element, error) {
	def := LookupAI(code)
	if def == nil {
		return Element{}, fmt.Errorf("unknown or unsupported AI (%s)", code)
	}
	value, err := PercentDecode(rawValue)
	if err != nil {
		return Element{}, err
	}
	if n := len(value); code == "01" && (n == 8 || n == 12 || n == 13) && AllDigits(value) {
		value = strings.Repeat("0", 14-n) + value
	}
	if err := ValidateValue(def, value, refYear); err != nil {
		return Element{}, err
	}
	return Element{def, value}, nil
}

// ParseDigitalLink parses an uncompressed GS1 Digital Link URI: path elements
// first, then query elements. Query keys that are not digits are ignored.
func ParseDigitalLink(uri string, refYear int) ([]Element, error) {
	uri = strings.TrimSpace(uri)
	rest, ok := strings.CutPrefix(uri, "https://")
	if !ok {
		if rest, ok = strings.CutPrefix(uri, "http://"); !ok {
			return nil, errors.New("a GS1 Digital Link URI must start with http:// or https://")
		}
	}
	rest, _, _ = strings.Cut(rest, "#")
	beforeQuery, query, _ := strings.Cut(rest, "?")
	slash := strings.IndexByte(beforeQuery, '/')
	if slash < 0 {
		return nil, errors.New("the URI has no path")
	}
	var segments []string
	for _, s := range strings.Split(beforeQuery[slash:], "/") {
		if s != "" {
			segments = append(segments, s)
		}
	}

	// The primary key is the first key segment followed by an even number of segments.
	start := -1
	for i, seg := range segments {
		if slices.Contains(primaryKeys, seg) && (len(segments)-i)%2 == 0 {
			start = i
			break
		}
	}
	if start < 0 {
		return nil, errors.New("no GS1 primary key (01, 00 or 414) with a value found in the URI path")
	}

	primary := segments[start]
	first, err := elementFrom(primary, segments[start+1], refYear)
	if err != nil {
		return nil, err
	}
	out := []Element{first}
	allowed := qualifiers(primary)
	next := 0
	for i := start + 2; i+1 < len(segments); i += 2 {
		code := segments[i]
		pos := slices.Index(allowed, code)
		if pos < next {
			list := "none"
			if len(allowed) > 0 {
				list = strings.Join(allowed, ", ")
			}
			return nil, fmt.Errorf("AI (%s) is not allowed in the path after AI (%s); allowed in order: %s", code, primary, list)
		}
		next = pos + 1
		e, err := elementFrom(code, segments[i+1], refYear)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}

	for _, param := range strings.Split(query, "&") {
		if param == "" {
			continue
		}
		key, value, _ := strings.Cut(param, "=")
		if !AllDigits(key) {
			continue
		}
		e, err := elementFrom(key, value, refYear)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}

// BuildDigitalLink builds a GS1 Digital Link URI from pairs. The first primary
// key found (01, then 00, then 414) and its qualifiers go in the path; all other
// AIs go in the query string, in input order.
func BuildDigitalLink(pairs []Pair, base string, refYear int) (string, error) {
	// Check every value with the element string rules first.
	if _, err := Build(pairs, refYear); err != nil {
		return "", err
	}
	if !strings.HasPrefix(base, "https://") && !strings.HasPrefix(base, "http://") {
		return "", fmt.Errorf("base URI '%s' must start with http:// or https://", base)
	}
	indexOf := func(code string) int {
		return slices.IndexFunc(pairs, func(p Pair) bool { return p.AI == code })
	}
	primaryIdx := -1
	for _, k := range primaryKeys {
		if primaryIdx = indexOf(k); primaryIdx >= 0 {
			break
		}
	}
	if primaryIdx < 0 {
		return "", errors.New("a Digital Link needs a primary key: AI 01, 00 or 414")
	}
	used := make([]bool, len(pairs))
	used[primaryIdx] = true
	primary := pairs[primaryIdx].AI
	var sb strings.Builder
	sb.WriteString(strings.TrimRight(base, "/"))
	fmt.Fprintf(&sb, "/%s/%s", primary, PercentEncode(pairs[primaryIdx].Value))
	for _, q := range qualifiers(primary) {
		if p := indexOf(q); p >= 0 {
			used[p] = true
			fmt.Fprintf(&sb, "/%s/%s", q, PercentEncode(pairs[p].Value))
		}
	}
	var query []string
	for i, p := range pairs {
		if !used[i] {
			query = append(query, p.AI+"="+PercentEncode(p.Value))
		}
	}
	if len(query) > 0 {
		sb.WriteString("?" + strings.Join(query, "&"))
	}
	return sb.String(), nil
}
