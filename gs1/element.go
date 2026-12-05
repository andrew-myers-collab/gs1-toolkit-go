package gs1

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// GS is the FNC1 separator in transmitted data (ASCII group separator).
const GS = '\x1d'

// symbologyIDs are the prefixes that a scanner can put in front of GS1 data.
var symbologyIDs = []string{"]C1", "]e0", "]d2", "]Q3", "]J1"}

// Element is one AI and its value.
type Element struct {
	Def   *AIDef
	Value string
}

// Built is the output of Build.
type Built struct {
	Raw string // raw data with GS where FNC1 is needed
	HRI string // human-readable form, for example "(01)12000000000012(10)LOT-A"
}

// RawDisplay is the raw data with each GS shown as "<GS>".
func (b Built) RawDisplay() string { return ShowGS(b.Raw) }

// ShowGS replaces each GS character with the text "<GS>".
func ShowGS(s string) string { return strings.ReplaceAll(s, string(GS), "<GS>") }

// HRI gives the human-readable form of a list of elements.
func HRI(elements []Element) string {
	var sb strings.Builder
	for _, e := range elements {
		fmt.Fprintf(&sb, "(%s)%s", e.Def.Code, e.Value)
	}
	return sb.String()
}

// debugRune writes a character the way the original tool shows it in messages:
// in single quotes, with escapes for quotes, backslash and control characters.
func debugRune(r rune) string {
	switch r {
	case '\t':
		return `'\t'`
	case '\r':
		return `'\r'`
	case '\n':
		return `'\n'`
	case '\\':
		return `'\\'`
	case '\'':
		return `'\''`
	case 0:
		return `'\0'`
	}
	if unicode.IsPrint(r) {
		return "'" + string(r) + "'"
	}
	return fmt.Sprintf(`'\u{%x}'`, r)
}

// ValidateValue checks one value against the rules of its AI.
func ValidateValue(def *AIDef, value string, refYear int) error {
	head := fmt.Sprintf("AI (%s) %s: ", def.Code, def.Title)
	if n := utf8.RuneCountInString(value); n < def.MinLen || n > def.MaxLen {
		rule := fmt.Sprintf("%d to %d", def.MinLen, def.MaxLen)
		if def.MinLen == def.MaxLen {
			rule = fmt.Sprintf("exactly %d", def.MaxLen)
		}
		return fmt.Errorf("%svalue '%s' has %d characters; it must have %s", head, ShowGS(value), n, rule)
	}
	switch def.Kind {
	case KindSSCC, KindGTIN, KindGLN:
		if !AllDigits(value) {
			return fmt.Errorf("%s'%s' must be digits", head, value)
		}
		if ok, _ := VerifyCheckDigit(value); !ok {
			expected, _ := ComputeCheckDigit(value[:len(value)-1])
			return fmt.Errorf("%s'%s' has a wrong check digit; expected %d", head, value, expected)
		}
	case KindDate:
		if _, err := ParseYYMMDD(value, refYear); err != nil {
			return fmt.Errorf("%s%v", head, err)
		}
	case KindDateTime:
		if _, _, _, err := ParseYYMMDDhhmm(value, refYear); err != nil {
			return fmt.Errorf("%s%v", head, err)
		}
	case KindCount, KindWeightKg, KindWeightLb, KindDigits:
		if !AllDigits(value) {
			return fmt.Errorf("%s'%s' must be digits", head, value)
		}
	case KindText:
		for _, r := range value {
			if !IsCSet82(r) {
				return fmt.Errorf("%scharacter %s is not in GS1 character set 82", head, debugRune(r))
			}
		}
	}
	return nil
}

// ParseRaw parses raw data (FNC1 = GS). A leading symbology identifier is removed.
// Predefined-length AIs take a fixed number of characters; others run to the next GS.
func ParseRaw(input string, refYear int) ([]Element, error) {
	s := input
	for _, id := range symbologyIDs {
		if rest, ok := strings.CutPrefix(s, id); ok {
			s = rest
			break
		}
	}
	chars := []rune(s)
	var out []Element
	for i := 0; i < len(chars); {
		if chars[i] == GS {
			// A leading FNC1 or an FNC1 after a predefined-length AI is allowed.
			i++
			continue
		}
		def := MatchAIPrefix(string(chars[i:]))
		if def == nil {
			head := chars[i:min(i+4, len(chars))]
			return nil, fmt.Errorf("unknown or unsupported AI at position %d: '%s'", i, ShowGS(string(head)))
		}
		i += len(def.Code)
		var value string
		if def.Predefined {
			if i+def.MaxLen > len(chars) {
				return nil, fmt.Errorf("AI (%s) %s: needs %d characters, found '%s'",
					def.Code, def.Title, def.MaxLen, ShowGS(string(chars[i:])))
			}
			value = string(chars[i : i+def.MaxLen])
			i += def.MaxLen
		} else {
			j := i
			for j < len(chars) && chars[j] != GS {
				j++
			}
			value = string(chars[i:j])
			i = j
		}
		if err := ValidateValue(def, value, refYear); err != nil {
			return nil, err
		}
		out = append(out, Element{def, value})
	}
	if len(out) == 0 {
		return nil, errors.New("no GS1 data found")
	}
	return out, nil
}

// readValue reads a value from chars[start:] and resolves the escapes \( \) and \\.
// With stopAtParen, an unescaped '(' ends the value. It returns the value and the
// index after it. Error positions count from 0 in chars.
func readValue(chars []rune, start int, stopAtParen bool) (string, int, error) {
	var sb strings.Builder
	i := start
	for i < len(chars) {
		c := chars[i]
		if c == '(' && stopAtParen {
			break
		}
		if c == '\\' {
			if i+1 < len(chars) && strings.ContainsRune(`()\`, chars[i+1]) {
				sb.WriteRune(chars[i+1])
				i += 2
				continue
			}
			return "", 0, fmt.Errorf(`bad escape at position %d: a backslash must come before '(', ')' or '\'`, i)
		}
		sb.WriteRune(c)
		i++
	}
	return sb.String(), i, nil
}

// UnescapeValue resolves \( \) and \\ in one value, for example a "dl build" value.
func UnescapeValue(s string) (string, error) {
	v, _, err := readValue([]rune(s), 0, false)
	return v, err
}

// ParseHRI parses the human-readable form "(AI)value(AI)value...".
// In a value, \( and \) are literal parentheses and \\ is a backslash.
func ParseHRI(input string, refYear int) ([]Element, error) {
	chars := []rune(strings.TrimSpace(input))
	var out []Element
	for i := 0; i < len(chars); {
		if chars[i] != '(' {
			return nil, fmt.Errorf("expected '(' before an AI, found '%s'", string(chars[i:]))
		}
		closeAt := i + 1
		for closeAt < len(chars) && chars[closeAt] != ')' {
			closeAt++
		}
		if closeAt >= len(chars) {
			return nil, fmt.Errorf("missing ')' in '%s'", string(chars[i:]))
		}
		code := string(chars[i+1 : closeAt])
		def := LookupAI(code)
		if def == nil {
			return nil, fmt.Errorf("unknown or unsupported AI (%s)", code)
		}
		value, end, err := readValue(chars, closeAt+1, true)
		if err != nil {
			return nil, err
		}
		if err := ValidateValue(def, value, refYear); err != nil {
			return nil, err
		}
		out = append(out, Element{def, value})
		i = end
	}
	if len(out) == 0 {
		return nil, errors.New("no GS1 data found")
	}
	return out, nil
}

// Parse reads either form. The text "<GS>" is read as the GS character.
func Parse(input string, refYear int) ([]Element, error) {
	cleaned := strings.ReplaceAll(strings.TrimSpace(input), "<GS>", string(GS))
	if strings.HasPrefix(cleaned, "(") {
		return ParseHRI(cleaned, refYear)
	}
	return ParseRaw(cleaned, refYear)
}

// Pair is one AI code and its value, in input order.
type Pair struct {
	AI, Value string
}

// Build makes an element string from pairs, in the given order.
// FNC1 (GS) goes after each variable-length value that is not last.
func Build(pairs []Pair, refYear int) (Built, error) {
	if len(pairs) == 0 {
		return Built{}, errors.New("give at least one AI=value pair")
	}
	var raw, hri strings.Builder
	for i, p := range pairs {
		def := LookupAI(p.AI)
		if def == nil {
			return Built{}, fmt.Errorf("unknown or unsupported AI (%s)", p.AI)
		}
		if err := ValidateValue(def, p.Value, refYear); err != nil {
			return Built{}, err
		}
		raw.WriteString(def.Code + p.Value)
		if !def.Predefined && i+1 < len(pairs) {
			raw.WriteRune(GS)
		}
		fmt.Fprintf(&hri, "(%s)%s", def.Code, p.Value)
	}
	return Built{raw.String(), hri.String()}, nil
}

// FormatWeight shows a six-digit weight with decimals implied decimal places.
func FormatWeight(value string, decimals int) string {
	split := max(len(value)-decimals, 0)
	intPart := strings.TrimLeft(value[:split], "0")
	if intPart == "" {
		intPart = "0"
	}
	if decimals == 0 {
		return intPart
	}
	return intPart + "." + value[split:]
}

// Describe gives one human-readable line for an element, for example
// "(17) USE BY OR EXPIRY: 261231 -> 2026-12-31".
func Describe(e Element, refYear int) string {
	head := fmt.Sprintf("(%s) %s: %s", e.Def.Code, e.Def.Title, e.Value)
	v := e.Value
	switch e.Def.Kind {
	case KindDate:
		if d, err := ParseYYMMDD(v, refYear); err == nil {
			return fmt.Sprintf("%s -> %s", head, d)
		}
	case KindDateTime:
		if d, h, m, err := ParseYYMMDDhhmm(v, refYear); err == nil {
			return fmt.Sprintf("%s -> %s %02d:%02d", head, d, h, m)
		}
	case KindWeightKg:
		return fmt.Sprintf("%s -> %s kg", head, FormatWeight(v, e.Def.Decimals))
	case KindWeightLb:
		return fmt.Sprintf("%s -> %s lb", head, FormatWeight(v, e.Def.Decimals))
	case KindGLN:
		return fmt.Sprintf("%s -> GLN, check digit %s OK", head, v[12:13])
	case KindCount:
		n := strings.TrimLeft(v, "0")
		if n == "" {
			n = "0"
		}
		return fmt.Sprintf("%s -> %s units", head, n)
	case KindSSCC:
		return fmt.Sprintf("%s -> extension %s, check digit %s OK", head, v[0:1], v[17:18])
	case KindGTIN:
		return fmt.Sprintf("%s -> indicator %s, check digit %s OK", head, v[0:1], v[13:14])
	}
	return head
}
