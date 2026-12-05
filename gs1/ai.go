package gs1

import (
	"fmt"
	"strings"
)

// Kind tells how to check and show the value of an AI.
type Kind int

// The value kinds.
const (
	KindSSCC     Kind = iota // 18 digits with a check digit
	KindGTIN                 // 14 digits with a check digit
	KindText                 // GS1 AI encodable character set 82
	KindDate                 // YYMMDD, day "00" allowed
	KindCount                // digits, shown as units
	KindWeightKg             // six digits in kg, Decimals implied decimal places
	KindWeightLb             // six digits in lb, Decimals implied decimal places
	KindGLN                  // 13 digits with a check digit
	KindDigits               // digits, shown without a unit
	KindDateTime             // YYMMDDhhmm, day given, hour 00-23, minute 00-59
)

// AIDef is one application identifier. Predefined is true when the GS1
// predefined-length table covers the AI, so no FNC1 is needed after it.
type AIDef struct {
	Code       string
	Title      string
	MinLen     int
	MaxLen     int
	Predefined bool
	Kind       Kind
	Decimals   int // weights only
}

// AIs is the table of supported AIs, in the order of the original toolkit.
var AIs = buildTable()

func buildTable() []AIDef {
	fixed := func(code, title string, n int, kind Kind) AIDef {
		return AIDef{Code: code, Title: title, MinLen: n, MaxLen: n, Predefined: true, Kind: kind}
	}
	variable := func(code, title string, maxLen int, kind Kind) AIDef {
		return AIDef{Code: code, Title: title, MinLen: 1, MaxLen: maxLen, Kind: kind}
	}
	weights := func(prefix, title string, kind Kind) []AIDef {
		var out []AIDef
		for d := 0; d <= 5; d++ {
			w := fixed(fmt.Sprintf("%s%d", prefix, d), title, 6, kind)
			w.Decimals = d
			out = append(out, w)
		}
		return out
	}
	t := []AIDef{
		fixed("00", "SSCC", 18, KindSSCC),
		fixed("01", "GTIN", 14, KindGTIN),
		fixed("02", "CONTENT", 14, KindGTIN),
		variable("10", "BATCH/LOT", 20, KindText),
		fixed("11", "PROD DATE", 6, KindDate),
		fixed("13", "PACK DATE", 6, KindDate),
		fixed("15", "BEST BEFORE or BEST BY", 6, KindDate),
		fixed("17", "USE BY OR EXPIRY", 6, KindDate),
		fixed("20", "VARIANT", 2, KindDigits),
		variable("21", "SERIAL", 20, KindText),
		variable("240", "ADDITIONAL ID", 30, KindText),
		variable("241", "CUST. PART No.", 30, KindText),
		variable("37", "COUNT", 8, KindCount),
		variable("400", "ORDER NUMBER", 30, KindText),
		fixed("410", "SHIP TO LOC", 13, KindGLN),
		fixed("411", "BILL TO", 13, KindGLN),
		fixed("412", "PURCHASE FROM", 13, KindGLN),
		fixed("413", "SHIP FOR LOC", 13, KindGLN),
		fixed("414", "LOC No.", 13, KindGLN),
		variable("420", "SHIP TO POST", 20, KindText),
	}
	t = append(t, weights("310", "NET WEIGHT (kg)", KindWeightKg)...)
	t = append(t, weights("320", "NET WEIGHT (lb)", KindWeightLb)...)
	t = append(t, weights("330", "GROSS WEIGHT (kg)", KindWeightKg)...)
	t = append(t, variable("30", "VAR. COUNT", 8, KindCount))
	t = append(t, weights("340", "GROSS WEIGHT (lb)", KindWeightLb)...)
	// 7003 has a fixed length of 10 but is not in the predefined-length table.
	t = append(t, AIDef{Code: "7003", Title: "EXPIRY TIME", MinLen: 10, MaxLen: 10, Kind: KindDateTime})
	// AI 99 is not supported on purpose.
	for n := 91; n <= 98; n++ {
		t = append(t, variable(fmt.Sprint(n), "INTERNAL", 90, KindText))
	}
	t = append(t, variable("22", "CPV", 20, KindText))
	t = append(t, variable("254", "GLN EXTENSION COMPONENT", 20, KindText))
	return t
}

// LookupAI finds an AI by its exact code, for example "01" or "3102".
func LookupAI(code string) *AIDef {
	for i := range AIs {
		if AIs[i].Code == code {
			return &AIs[i]
		}
	}
	return nil
}

// MatchAIPrefix finds the AI at the start of data. No code is a prefix of another.
func MatchAIPrefix(data string) *AIDef {
	for i := range AIs {
		if strings.HasPrefix(data, AIs[i].Code) {
			return &AIs[i]
		}
	}
	return nil
}

// IsCSet82 reports whether r is in GS1 AI encodable character set 82.
func IsCSet82(r rune) bool {
	switch {
	case r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z', r >= '0' && r <= '9':
		return true
	}
	return strings.ContainsRune(`!"%&'()*+,-./:;<=>?_`, r)
}
