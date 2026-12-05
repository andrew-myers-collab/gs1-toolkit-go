package gs1

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

const y = 2026

func mustParse(t *testing.T, input string) []Element {
	t.Helper()
	v, err := Parse(input, y)
	if err != nil {
		t.Fatalf("Parse(%q): %v", input, err)
	}
	return v
}

func codes(v []Element) []string {
	var out []string
	for _, e := range v {
		out = append(out, e.Def.Code)
	}
	return out
}

func asPairs(v []Element) []Pair {
	var out []Pair
	for _, e := range v {
		out = append(out, Pair{e.Def.Code, e.Value})
	}
	return out
}

func pairs(kv ...string) []Pair {
	var out []Pair
	for i := 0; i+1 < len(kv); i += 2 {
		out = append(out, Pair{kv[i], kv[i+1]})
	}
	return out
}

// ---- check digits ----

func TestComputeCheckDigit(t *testing.T) {
	for _, tc := range []struct {
		body string
		want int
	}{
		{"2000001", 1}, {"20000000001", 1}, {"200000000001", 5}, {"1200000000001", 2},
		{"1200000000002", 9}, {"00200000000000001", 1}, {"30200000123456789", 0},
	} {
		if got, err := ComputeCheckDigit(tc.body); err != nil || got != tc.want {
			t.Errorf("ComputeCheckDigit(%s) = %d, %v; want %d", tc.body, got, err, tc.want)
		}
	}
	for _, bad := range []string{"", "12a4"} {
		if _, err := ComputeCheckDigit(bad); err == nil {
			t.Errorf("ComputeCheckDigit(%q) gave no error", bad)
		}
	}
	if s, _ := AppendCheckDigit("200000000001"); s != "2000000000015" {
		t.Errorf("AppendCheckDigit = %s", s)
	}
	if _, err := VerifyCheckDigit("7"); err == nil {
		t.Error("VerifyCheckDigit(7) gave no error")
	}
}

func TestValidateKey(t *testing.T) {
	for _, tc := range []struct {
		code, name, msg string
		kind            ErrKind
	}{
		{"20000011", "GTIN-8", "", 0},
		{"200000000011", "GTIN-12", "", 0},
		{"2000000000015", "GTIN-13", "", 0},
		{"12000000000012", "GTIN-14", "", 0},
		{"002000000000000011", "SSCC-18", "", 0},
		{"2000000000016", "", "GTIN-13 check digit is wrong: expected 5, found 6", ErrCheck},
		{"12345", "", "length 5 is not a GTIN-8/12/13/14 or SSCC-18 length", ErrLength},
		{"12a4", "", "'12a4' must contain digits only", ErrSyntax},
	} {
		name, err := ValidateKey(tc.code)
		if tc.msg == "" {
			if err != nil || name != tc.name {
				t.Errorf("ValidateKey(%s) = %q, %v", tc.code, name, err)
			}
			continue
		}
		var ge *Error
		if !errors.As(err, &ge) || ge.Msg != tc.msg || ge.Kind != tc.kind {
			t.Errorf("ValidateKey(%s) error = %v (%#v); want %q", tc.code, err, ge, tc.msg)
		}
	}
}

// ---- SSCC ----

func TestBuildSSCC(t *testing.T) {
	for _, tc := range []struct {
		ext    int
		prefix string
		serial uint64
		want   string // "" means an error
	}{
		{0, "0200000", 1, "002000000000000011"},
		{3, "0200000", 123456789, "302000001234567890"},
		{0, "0200000", 999_999_999, "002000009999999993"},
		{10, "0200000", 1, ""},
		{0, "02A0000", 1, ""},
		{0, "020", 1, ""},
		{0, "0200000", 1_000_000_000, ""},
	} {
		got, err := BuildSSCC(tc.ext, tc.prefix, tc.serial)
		if tc.want == "" {
			if err == nil {
				t.Errorf("BuildSSCC(%d, %s, %d) gave no error", tc.ext, tc.prefix, tc.serial)
			}
		} else if err != nil || got != tc.want {
			t.Errorf("BuildSSCC(%d, %s, %d) = %s, %v; want %s", tc.ext, tc.prefix, tc.serial, got, err, tc.want)
		}
	}
	s, _ := BuildSSCC(7, "02000000", 4242)
	if name, err := ValidateKey(s); err != nil || name != "SSCC-18" {
		t.Errorf("built SSCC %s is not valid: %v", s, err)
	}
}

func TestBuildSSCCRange(t *testing.T) {
	got, err := BuildSSCCRange(0, "0200000", 1, 3)
	want := []string{"002000000000000011", "002000000000000028", "002000000000000035"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("BuildSSCCRange = %v, %v", got, err)
	}
	if _, err := BuildSSCCRange(0, "020000000000", ^uint64(0), 2); err == nil {
		t.Error("serial overflow not reported")
	}
}

// ---- dates ----

func TestFullYear(t *testing.T) {
	for _, tc := range []struct{ yy, ref, want int }{
		{26, 2026, 2026}, {76, 2026, 2076}, {77, 2026, 1977}, {0, 2026, 2000}, {30, 2080, 2130}, {31, 2080, 2031},
	} {
		if got := FullYear(tc.yy, tc.ref); got != tc.want {
			t.Errorf("FullYear(%d, %d) = %d; want %d", tc.yy, tc.ref, got, tc.want)
		}
	}
}

func TestParseYYMMDD(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"261231", "2026-12-31"},
		{"240229", "2024-02-29"},
		{"270600", "2027-06 (day not given, last day 30)"},
		{"261301", "date '261301' has month 13; use 01-12"},
		{"260001", "date '260001' has month 00; use 01-12"},
		{"250229", "date '250229' has day 29; 2025-02 has 28 days"},
		{"260431", "date '260431' has day 31; 2026-04 has 30 days"},
		{"2612", "date '2612' must be 6 digits (YYMMDD)"},
		{"26AB01", "date '26AB01' must be 6 digits (YYMMDD)"},
	} {
		d, err := ParseYYMMDD(tc.in, y)
		got := d.String()
		if err != nil {
			got = err.Error()
		}
		if got != tc.want {
			t.Errorf("ParseYYMMDD(%s) = %q; want %q", tc.in, got, tc.want)
		}
	}
	for year, leap := range map[int]bool{2000: true, 2024: true, 1900: false, 2026: false} {
		if IsLeap(year) != leap {
			t.Errorf("IsLeap(%d) != %v", year, leap)
		}
	}
	if CurrentYear() < 2024 {
		t.Error("CurrentYear is not plausible")
	}
}

// ---- AI table ----

func TestAITable(t *testing.T) {
	for _, tc := range []struct {
		code, title string
		maxLen      int
		predefined  bool
		kind        Kind
	}{
		{"01", "GTIN", 14, true, KindGTIN},
		{"02", "CONTENT", 14, true, KindGTIN},
		{"13", "PACK DATE", 6, true, KindDate},
		{"20", "VARIANT", 2, true, KindDigits},
		{"240", "ADDITIONAL ID", 30, false, KindText},
		{"400", "ORDER NUMBER", 30, false, KindText},
		{"410", "SHIP TO LOC", 13, true, KindGLN},
		{"414", "LOC No.", 13, true, KindGLN},
		{"420", "SHIP TO POST", 20, false, KindText},
		{"3305", "GROSS WEIGHT (kg)", 6, true, KindWeightKg},
		{"3203", "NET WEIGHT (lb)", 6, true, KindWeightLb},
		{"30", "VAR. COUNT", 8, false, KindCount},
		{"3405", "GROSS WEIGHT (lb)", 6, true, KindWeightLb},
		{"7003", "EXPIRY TIME", 10, false, KindDateTime},
		{"95", "INTERNAL", 90, false, KindText},
		{"22", "CPV", 20, false, KindText},
		{"254", "GLN EXTENSION COMPONENT", 20, false, KindText},
	} {
		d := LookupAI(tc.code)
		if d == nil || d.Title != tc.title || d.MaxLen != tc.maxLen || d.Predefined != tc.predefined || d.Kind != tc.kind {
			t.Errorf("LookupAI(%s) = %+v", tc.code, d)
		}
	}
	if d := LookupAI("3103"); d.Decimals != 3 {
		t.Errorf("3103 decimals = %d", d.Decimals)
	}
	for _, code := range []string{"3106", "99", "3206", "415", "3406"} {
		if LookupAI(code) != nil {
			t.Errorf("LookupAI(%s) should be nil", code)
		}
	}
	for _, a := range AIs {
		for _, b := range AIs {
			if a.Code != b.Code && strings.HasPrefix(b.Code, a.Code) {
				t.Errorf("%s is a prefix of %s", a.Code, b.Code)
			}
		}
	}
}

func TestMatchAIPrefix(t *testing.T) {
	for in, want := range map[string]string{
		"3102001250": "3102", "10ABC": "10", "2401X": "240", "4100200000000011": "410", "2001": "20",
		"3403012345": "3403", "3012": "30", "70032611301430": "7003", "22DEMO": "22", "254DEMO": "254",
		"21SN": "21", "9912": "", "3406000000": "", "7004": "", "255X": "",
	} {
		got := ""
		if d := MatchAIPrefix(in); d != nil {
			got = d.Code
		}
		if got != want {
			t.Errorf("MatchAIPrefix(%s) = %q; want %q", in, got, want)
		}
	}
}

func TestIsCSet82(t *testing.T) {
	for r, want := range map[rune]bool{'A': true, 'z': true, '7': true, '-': true, '"': true, '_': true,
		' ': false, '#': false, GS: false, '\u00e9': false, '\\': false} {
		if IsCSet82(r) != want {
			t.Errorf("IsCSet82(%q) != %v", r, want)
		}
	}
}

// ---- element strings ----

func TestParseForms(t *testing.T) {
	for _, tc := range []struct {
		in     string
		codes  string
		values string
	}{
		{"(01)12000000000012(17)261231(10)LOT-A1", "01 17 10", "12000000000012 261231 LOT-A1"},
		{"]C10112000000000012\x1d10LOT-A1\x1d21SN0001", "01 10 21", "12000000000012 LOT-A1 SN0001"},
		{"011200000000001217261231310200125010LOT-7", "01 17 3102 10", "12000000000012 261231 001250 LOT-7"},
		{"00002000000000000011<GS>", "00", "002000000000000011"},
		{"10ABC<GS>3724", "10 37", "ABC 24"},
		{"021200000000001213261015200141002000000000113202000500240ADD-1\x1d400PO-77\x1d42090210",
			"02 13 20 410 3202 240 400 420", "12000000000012 261015 01 0200000000011 000500 ADD-1 PO-77 90210"},
		{"0112000000000012340201234510LOT-1", "01 3402 10", "12000000000012 012345 LOT-1"},
		{"(01)12000000000012(10)LOT\\(1\\)(21)SN-1", "01 10 21", "12000000000012 LOT(1) SN-1"},
		{"(10)A)B(21)S", "10 21", "A)B S"},
	} {
		v := mustParse(t, tc.in)
		var vals []string
		for _, e := range v {
			vals = append(vals, e.Value)
		}
		if strings.Join(codes(v), " ") != tc.codes || strings.Join(vals, " ") != tc.values {
			t.Errorf("Parse(%q) = %v %v", tc.in, codes(v), vals)
		}
	}
}

func TestParseErrorMessages(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"(01)12000000000013", "AI (01) GTIN: '12000000000013' has a wrong check digit; expected 2"},
		{"(17)270230", "AI (17) USE BY OR EXPIRY: date '270230' has day 30; 2027-02 has 28 days"},
		{"10DEMO-LOT-WITHOUT-FNC1-SEPARATOR17271130",
			"AI (10) BATCH/LOT: value 'DEMO-LOT-WITHOUT-FNC1-SEPARATOR17271130' has 39 characters; it must have 1 to 20"},
		{"(10)LOT A", "AI (10) BATCH/LOT: character ' ' is not in GS1 character set 82"},
		{"(254)EXT#1", "AI (254) GLN EXTENSION COMPONENT: character '#' is not in GS1 character set 82"},
		{"(10)A\\\\B", "AI (10) BATCH/LOT: character '\\\\' is not in GS1 character set 82"},
		{"(99)ABC", "unknown or unsupported AI (99)"},
		{"9912345", "unknown or unsupported AI at position 0: '9912'"},
		{"", "no GS1 data found"},
		{"(10)", "AI (10) BATCH/LOT: value '' has 0 characters; it must have 1 to 20"},
		{"(37)12AB", "AI (37) COUNT: '12AB' must be digits"},
		{"01120000", "AI (01) GTIN: needs 14 characters, found '120000'"},
		{"(30)123456789", "AI (30) VAR. COUNT: value '123456789' has 9 characters; it must have 1 to 8"},
		{"(7003)2611302400", "AI (7003) EXPIRY TIME: time '2400' has hour 24; use 00-23"},
		{"(7003)2611301460", "AI (7003) EXPIRY TIME: time '1460' has minute 60; use 00-59"},
		{"(7003)2611001430", "AI (7003) EXPIRY TIME: date '261100' has day 00; this AI needs the day"},
		{"(7003)26113014AB", "AI (7003) EXPIRY TIME: date and time '26113014AB' must be 10 digits (YYMMDDhhmm)"},
		{"(10)AB\\x", "bad escape at position 6: a backslash must come before '(', ')' or '\\'"},
		{"(10)AB\\", "bad escape at position 6: a backslash must come before '(', ')' or '\\'"},
		{"(10ABC", "missing ')' in '(10ABC'"},
		{"(01)12000000000012 (10)A", "AI (01) GTIN: value '12000000000012 ' has 15 characters; it must have exactly 14"},
		{"(414)0200000000012", "AI (414) LOC No.: '0200000000012' has a wrong check digit; expected 1"},
		{"01120000000000127003261130143010LOT-1",
			"AI (7003) EXPIRY TIME: value '261130143010LOT-1' has 17 characters; it must have exactly 10"},
	} {
		_, err := Parse(tc.in, y)
		if err == nil || err.Error() != tc.want {
			t.Errorf("Parse(%q) error = %v; want %q", tc.in, err, tc.want)
		}
	}
	if _, err := ParseHRI("10ABC", y); err == nil || err.Error() != "expected '(' before an AI, found '10ABC'" {
		t.Errorf("ParseHRI(10ABC) error = %v", err)
	}
}

func TestParseTypedKinds(t *testing.T) {
	for in, kind := range map[string]ErrKind{
		"(01)12000000000013": ErrCheck, "(414)0200000000012": ErrCheck,
		"(30)123456789": ErrLength, "01120000": ErrLength,
		"(42)X": ErrSyntax, "(17)270230": ErrSyntax, "(10)LOT A": ErrSyntax, "(10)AB\\x": ErrSyntax,
	} {
		_, err := ParseTyped(in, y)
		plain, _ := Parse(in, y)
		if err == nil || err.Kind != kind || plain != nil {
			t.Errorf("ParseTyped(%q) = %v; want kind %v", in, err, kind)
		}
	}
	if v, err := ParseTyped("(10)LOT-1", y); err != nil || len(v) != 1 {
		t.Errorf("ParseTyped valid input: %v", err)
	}
}

func TestBuild(t *testing.T) {
	for _, tc := range []struct {
		in       []Pair
		raw, hri string
	}{
		{pairs("01", "12000000000012", "10", "LOT-A1", "17", "261231", "21", "SN0001"),
			"011200000000001210LOT-A1\x1d1726123121SN0001", "(01)12000000000012(10)LOT-A1(17)261231(21)SN0001"},
		{pairs("400", "PO-77", "410", "0200000000011", "420", "90210", "20", "01"),
			"400PO-77\x1d410020000000001142090210\x1d2001", "(400)PO-77(410)0200000000011(420)90210(20)01"},
		{pairs("01", "12000000000012", "7003", "2611301430", "10", "LOT-1"),
			"011200000000001270032611301430\x1d10LOT-1", "(01)12000000000012(7003)2611301430(10)LOT-1"},
		{pairs("01", "12000000000012", "7003", "2611301430"),
			"011200000000001270032611301430", "(01)12000000000012(7003)2611301430"},
		{pairs("22", "CPV-1", "10", "L1"), "22CPV-1\x1d10L1", "(22)CPV-1(10)L1"},
		{pairs("254", "EXT-1", "414", "0200000000011"), "254EXT-1\x1d4140200000000011", "(254)EXT-1(414)0200000000011"},
	} {
		b, err := Build(tc.in, y)
		if err != nil || b.Raw != tc.raw || b.HRI != tc.hri {
			t.Errorf("Build(%v) = %+v, %v", tc.in, b, err)
			continue
		}
		// Round trip through both parsers.
		raw, err1 := ParseRaw(b.Raw, y)
		hri, err2 := ParseHRI(b.HRI, y)
		if err1 != nil || err2 != nil || !reflect.DeepEqual(asPairs(raw), tc.in) || !reflect.DeepEqual(raw, hri) {
			t.Errorf("round trip of %v failed: %v %v", tc.in, err1, err2)
		}
	}
	b, _ := Build(pairs("01", "12000000000012", "10", "LOT-A1", "17", "261231"), y)
	if b.RawDisplay() != "011200000000001210LOT-A1<GS>17261231" {
		t.Errorf("RawDisplay = %s", b.RawDisplay())
	}
	for _, bad := range [][]Pair{nil, pairs("01", "12000000000013"), pairs("42", "X")} {
		if _, err := Build(bad, y); err == nil {
			t.Errorf("Build(%v) gave no error", bad)
		}
	}
}

func TestFormatWeight(t *testing.T) {
	for _, tc := range []struct {
		v    string
		d    int
		want string
	}{
		{"001250", 2, "12.50"}, {"001250", 0, "1250"}, {"000005", 5, "0.00005"}, {"012345", 3, "12.345"}, {"000000", 1, "0.0"},
	} {
		if got := FormatWeight(tc.v, tc.d); got != tc.want {
			t.Errorf("FormatWeight(%s, %d) = %s; want %s", tc.v, tc.d, got, tc.want)
		}
	}
}

func TestDescribe(t *testing.T) {
	in := "(00)002000000000000011(01)12000000000012(17)270600(3102)001250(37)0024(10)LOT-A1" +
		"(02)12000000000012(13)261015(20)01(414)0200000000011(3202)000500(3301)012345(241)CP-9" +
		"(30)00000024(3400)000100(3405)012345(7003)2611301430(91)DEMO-INT-1(22)DEMO-CPV-1(254)DEMO-EXT-1"
	want := []string{
		"(00) SSCC: 002000000000000011 -> extension 0, check digit 1 OK",
		"(01) GTIN: 12000000000012 -> indicator 1, check digit 2 OK",
		"(17) USE BY OR EXPIRY: 270600 -> 2027-06 (day not given, last day 30)",
		"(3102) NET WEIGHT (kg): 001250 -> 12.50 kg",
		"(37) COUNT: 0024 -> 24 units",
		"(10) BATCH/LOT: LOT-A1",
		"(02) CONTENT: 12000000000012 -> indicator 1, check digit 2 OK",
		"(13) PACK DATE: 261015 -> 2026-10-15",
		"(20) VARIANT: 01",
		"(414) LOC No.: 0200000000011 -> GLN, check digit 1 OK",
		"(3202) NET WEIGHT (lb): 000500 -> 5.00 lb",
		"(3301) GROSS WEIGHT (kg): 012345 -> 1234.5 kg",
		"(241) CUST. PART No.: CP-9",
		"(30) VAR. COUNT: 00000024 -> 24 units",
		"(3400) GROSS WEIGHT (lb): 000100 -> 100 lb",
		"(3405) GROSS WEIGHT (lb): 012345 -> 0.12345 lb",
		"(7003) EXPIRY TIME: 2611301430 -> 2026-11-30 14:30",
		"(91) INTERNAL: DEMO-INT-1",
		"(22) CPV: DEMO-CPV-1",
		"(254) GLN EXTENSION COMPONENT: DEMO-EXT-1",
	}
	v := mustParse(t, in)
	for i, e := range v {
		if got := Describe(e, y); got != want[i] {
			t.Errorf("Describe #%d = %q; want %q", i, got, want[i])
		}
	}
}

func TestUnescapeValue(t *testing.T) {
	for in, want := range map[string]string{"A\\\\B": "A\\B", "X\\(\\)\\\\": "X()\\", "LOT-1": "LOT-1"} {
		if got, err := UnescapeValue(in); err != nil || got != want {
			t.Errorf("UnescapeValue(%q) = %q, %v", in, got, err)
		}
	}
	if _, err := UnescapeValue("A\\n"); err == nil ||
		err.Error() != "bad escape at position 1: a backslash must come before '(', ')' or '\\'" {
		t.Errorf("UnescapeValue bad escape error = %v", err)
	}
}

// ---- association rules ----

func TestCheckRules(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want []string
	}{
		{"(00)002000000000000011", nil},
		{"(00)002000000000000011(02)12000000000012(37)24", nil},
		{"(01)12000000000012(17)271130(10)LOT-1(21)SN-1", nil},
		{"(01)12000000000012(3202)000500(20)01(240)A-1(241)P-1(13)261015", nil},
		{"(01)12000000000012(30)24(3402)012345(7003)2611301430(91)DEMO-INT-1(98)X", nil},
		{"(98)X(95)Y", nil},
		{"(01)12000000000012(10)A(10)A", nil},
		{"(00)002000000000000011(02)12000000000012", []string{"AI (02) CONTENT requires AI (37)"}},
		{"(01)12000000000012(37)24", []string{"AI (37) COUNT requires AI (02)"}},
		{"(10)LOT-1(17)271130(3102)001250", []string{
			"AI (10) BATCH/LOT requires AI (01) or (02)",
			"AI (17) USE BY OR EXPIRY requires AI (01) or (02)",
			"AI (3102) NET WEIGHT (kg) requires AI (01) or (02)"}},
		{"(02)12000000000012(37)5(21)SN-1", []string{"AI (21) SERIAL requires AI (01)"}},
		{"(3300)000100", []string{"AI (3300) GROSS WEIGHT (kg) requires AI (00) or (01) or (02)"}},
		{"(01)12000000000012(02)12000000000012(37)1", []string{"AI (01) and AI (02) must not be used together"}},
		{"(01)12000000000012(10)A(10)B(10)C", []string{"AI (10) BATCH/LOT appears twice with different values"}},
		{"(30)12", []string{"AI (30) VAR. COUNT requires AI (01) or (02)"}},
		{"(02)12000000000012(37)24(3405)012345", []string{"AI (3405) GROSS WEIGHT (lb) requires AI (00) or (01)"}},
		{"(7003)2611301430", []string{"AI (7003) EXPIRY TIME requires AI (01) or (02)"}},
	} {
		got := CheckRules(mustParse(t, tc.in))
		if len(got) != len(tc.want) || (len(got) > 0 && !reflect.DeepEqual(got, tc.want)) {
			t.Errorf("CheckRules(%s) = %q; want %q", tc.in, got, tc.want)
		}
	}
}

// ---- Digital Link ----

func TestPercentCoding(t *testing.T) {
	if got := PercentEncode("LOT/1 A&B"); got != "LOT%2F1%20A%26B" {
		t.Errorf("PercentEncode = %s", got)
	}
	for in, want := range map[string]string{"LOT%2F1%20A%26B": "LOT/1 A&B", "a+b%2f": "a+b/"} {
		if got, err := PercentDecode(in); err != nil || got != want {
			t.Errorf("PercentDecode(%s) = %q, %v", in, got, err)
		}
	}
	for _, bad := range []string{"bad%2", "bad%", "bad%ZZ", "%FF"} {
		if _, err := PercentDecode(bad); err == nil {
			t.Errorf("PercentDecode(%s) gave no error", bad)
		}
	}
}

func TestBuildDigitalLink(t *testing.T) {
	for _, tc := range []struct {
		in   []Pair
		base string
		want string
	}{
		{pairs("17", "271130", "21", "SN/7", "01", "12000000000012", "10", "LOT-1", "3103", "000500"), DefaultBase,
			"https://id.example.com/01/12000000000012/10/LOT-1/21/SN%2F7?17=271130&3103=000500"},
		{pairs("00", "002000000000000011", "10", "L1"), "https://x.example/", "https://x.example/00/002000000000000011?10=L1"},
		{pairs("414", "0200000000011"), DefaultBase, "https://id.example.com/414/0200000000011"},
		{pairs("21", "SN-1", "10", "LOT-1", "17", "271130", "22", "CPV-1", "01", "12000000000012"), DefaultBase,
			"https://id.example.com/01/12000000000012/22/CPV-1/10/LOT-1/21/SN-1?17=271130"},
		{pairs("01", "12000000000012", "254", "E1"), DefaultBase, "https://id.example.com/01/12000000000012?254=E1"},
		{pairs("01", "12000000000012", "22", "CPV/1&A"), DefaultBase, "https://id.example.com/01/12000000000012/22/CPV%2F1%26A"},
	} {
		got, err := BuildDigitalLink(tc.in, tc.base, y)
		if err != nil || got != tc.want {
			t.Errorf("BuildDigitalLink(%v) = %s, %v; want %s", tc.in, got, err, tc.want)
		}
	}
	for _, tc := range []struct {
		in   []Pair
		base string
	}{
		{pairs("10", "L1"), DefaultBase},
		{pairs("01", "12000000000013"), DefaultBase},
		{pairs("01", "12000000000012"), "ftp://x"},
		{pairs("01", "12000000000012", "10", "LOT 9/A"), DefaultBase},
	} {
		if _, err := BuildDigitalLink(tc.in, tc.base, y); err == nil {
			t.Errorf("BuildDigitalLink(%v, %s) gave no error", tc.in, tc.base)
		}
	}
}

func TestParseDigitalLink(t *testing.T) {
	for _, tc := range []struct {
		uri  string
		want []Pair
	}{
		{"https://id.example.com/01/12000000000012/10/LOT-1/21/SN%2F7?17=271130&linkType=all&3103=000500#top",
			pairs("01", "12000000000012", "10", "LOT-1", "21", "SN/7", "17", "271130", "3103", "000500")},
		{"https://shop.example.com/products/item/01/2000000000015", pairs("01", "02000000000015")},
		{"https://id.example.com/01/12000000000012?linkType=all&21=SN-1&17=271130&22=CPV-1&10=LOT-1",
			pairs("01", "12000000000012", "21", "SN-1", "17", "271130", "22", "CPV-1", "10", "LOT-1")},
		{"https://id.example.com/414/0200000000011/254/DEMO-EXT-1", pairs("414", "0200000000011", "254", "DEMO-EXT-1")},
		{"https://id.example.com/01/12000000000012/22/CPV%2F1%26A", pairs("01", "12000000000012", "22", "CPV/1&A")},
	} {
		v, err := ParseDigitalLink(tc.uri, y)
		if err != nil || !reflect.DeepEqual(asPairs(v), tc.want) {
			t.Errorf("ParseDigitalLink(%s) = %v, %v", tc.uri, asPairs(v), err)
		}
	}
	for uri, want := range map[string]string{
		"id.example.com/01/12000000000012":                           "a GS1 Digital Link URI must start with http:// or https://",
		"https://id.example.com":                                     "the URI has no path",
		"https://id.example.com/10/LOT-1":                            "no GS1 primary key (01, 00 or 414) with a value found in the URI path",
		"https://id.example.com/01/12000000000013":                   "AI (01) GTIN: '12000000000013' has a wrong check digit; expected 2",
		"https://id.example.com/01/12000000000012/10/LOT-1/22/CPV-1": "AI (22) is not allowed in the path after AI (01); allowed in order: 22, 10, 21",
		"https://id.example.com/414/0200000000011/22/CPV-1":          "AI (22) is not allowed in the path after AI (414); allowed in order: 254",
		"https://id.example.com/00/002000000000000011/10/L":          "AI (10) is not allowed in the path after AI (00); allowed in order: none",
		"https://id.example.com/01/12000000000012?99=X":              "unknown or unsupported AI (99)",
		"https://id.example.com/01/12000000000012?17=271332":         "AI (17) USE BY OR EXPIRY: date '271332' has month 13; use 01-12",
	} {
		_, err := ParseDigitalLink(uri, y)
		if err == nil || (want != "" && err.Error() != want) {
			t.Errorf("ParseDigitalLink(%s) error = %v; want %q", uri, err, want)
		}
	}
}

// ---- Code 128 ----

var demoSymbols = []int{105, 102, 1, 12, 0, 0, 0, 0, 0, 12, 10, 100, 36, 37, 45, 47, 13, 44, 47, 52, 13, 99, 10, 1,
	102, 17, 27, 11, 30, 21, 100, 36, 37, 45, 47, 13, 51, 46, 13, 99, 0, 42, 90, 106}

const demoRaw = "011200000000001210DEMO-LOT-1001\x1d1727113021DEMO-SN-0042"

func TestCode128Table(t *testing.T) {
	seen := map[string]bool{}
	for i, p := range Code128Patterns {
		want, bars := 11, 0
		if i == Stop {
			want = 13
		} else if len(p) != 6 {
			t.Errorf("pattern %d has %d widths", i, len(p))
		}
		total := 0
		for k, w := range p {
			total += int(w - '0')
			if k%2 == 0 {
				bars += int(w - '0')
			}
		}
		if total != want || bars%2 != 0 || seen[p] {
			t.Errorf("pattern %d (%s) is not well formed", i, p)
		}
		seen[p] = true
	}
}

func TestEncodeCode128(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want []int
	}{
		{"0112000000000012", []int{105, 102, 1, 12, 0, 0, 0, 0, 0, 12, 44, 106}},
		{"10AB", []int{105, 102, 10, 100, 33, 34, 5, 106}},
		{"10A\x1d3724", []int{105, 102, 10, 100, 33, 102, 99, 37, 24, 51, 106}},
		{"10A12345", []int{105, 102, 10, 100, 33, 17, 99, 23, 45, 5, 106}},
		{demoRaw, demoSymbols},
	} {
		got, err := EncodeCode128(tc.raw)
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("EncodeCode128(%q) = %v, %v", tc.raw, got, err)
			continue
		}
		if back, err := DecodeCode128(got); err != nil || back != tc.raw {
			t.Errorf("DecodeCode128 round trip of %q = %q, %v", tc.raw, back, err)
		}
	}
	if m := Code128Modules(demoSymbols); m != 486 {
		t.Errorf("modules = %d; want 486", m)
	}
	for raw, want := range map[string]string{
		"":         "no data to encode",
		"10\u00e9": "character 'é' cannot be encoded in Code 128 set B",
		"10A\tB":   "character '\\t' cannot be encoded in Code 128 set B",
	} {
		if _, err := EncodeCode128(raw); err == nil || err.Error() != want {
			t.Errorf("EncodeCode128(%q) error = %v; want %q", raw, err, want)
		}
	}
}

func TestDecodeCode128Errors(t *testing.T) {
	with := func(i, v int) []int {
		out := append([]int(nil), demoSymbols...)
		out[i] = v
		return out
	}
	for _, tc := range []struct {
		in   []int
		want string
	}{
		{with(42, 91), "check symbol is 91; expected 90"},
		{demoSymbols[:43], "the last value must be the stop symbol 106"},
		{with(5, 107), "symbol value 107 at position 6 is above 106"},
		{nil, "no symbol values to decode"},
		{[]int{105}, "the last value must be the stop symbol 106"},
		{[]int{105, 1, 106}, "no data between the start code and the check symbol"},
		{[]int{102, 1, 106}, "the first value must be a start code (103, 104 or 105), found 102"},
		{[]int{103, 102, 16, 31, 106}, "code set A is not supported"},
		{[]int{104, 33, 34, 106}, "not a GS1-128 symbol: FNC1 (102) must follow the start code"},
	} {
		if _, err := DecodeCode128(tc.in); err == nil || err.Error() != tc.want {
			t.Errorf("DecodeCode128(%v) error = %v; want %q", tc.in, err, tc.want)
		}
	}
	if _, err := DecodeCode128(with(2, 2)); err == nil || !strings.Contains(err.Error(), "expected") {
		t.Errorf("changed data value not caught: %v", err)
	}
}

// ---- reports ----

func TestResultJSON(t *testing.T) {
	r := CheckInput(1, "(01)12000000000012(10)LOT-1", y, true)
	want := `{"line":1,"input":"(01)12000000000012(10)LOT-1","valid":true,"elements":[` +
		`{"ai":"01","title":"GTIN","value":"12000000000012","text":"(01) GTIN: 12000000000012 -> indicator 1, check digit 2 OK"},` +
		`{"ai":"10","title":"BATCH/LOT","value":"LOT-1","text":"(10) BATCH/LOT: LOT-1"}],"errors":[]}`
	if got := r.JSON(y); got != want {
		t.Errorf("JSON =\n%s\nwant\n%s", got, want)
	}
	r = CheckInput(4, "(01)12000000000013", y, true)
	j := r.JSON(y)
	if r.Valid() || !strings.HasPrefix(j, `{"line":4,`) || !strings.Contains(j, `"elements":[]`) || !strings.Contains(j, "expected 2") {
		t.Errorf("JSON for an error = %s", j)
	}
	r = CheckInput(5, "(01)12000000000012(37)24", y, true)
	if !strings.HasSuffix(r.JSON(y), `"errors":["AI (37) COUNT requires AI (02)"]}`) {
		t.Errorf("JSON for a rule = %s", r.JSON(y))
	}
	if !CheckInput(1, "(01)12000000000012(37)24", y, false).Valid() {
		t.Error("rules off must keep the line valid")
	}
	if got := ResultsJSON(nil, y); got != "[]" {
		t.Errorf("empty ResultsJSON = %s", got)
	}
	// GS and quotes are escaped as in the original.
	r = Result(1, "10A\x1d\"<&>", nil, errors.New("x"), false)
	if !strings.Contains(r.JSON(y), `"input":"10A\u001d\"<&>"`) {
		t.Errorf("escapes = %s", r.JSON(y))
	}
}

func TestBatchReports(t *testing.T) {
	text := "# comment\n\n(00)002000000000000011\r\n(01)12000000000013\n(01)12000000000012(37)24\n"
	results := CheckText(text, y, true)
	var lines []int
	for _, r := range results {
		lines = append(lines, r.Line)
	}
	if !reflect.DeepEqual(lines, []int{3, 4, 5}) || Summarize(results) != (Summary{3, 1, 2}) {
		t.Fatalf("lines %v summary %+v", lines, Summarize(results))
	}
	txt := BatchText(results)
	for _, part := range []string{"line   3  OK       (00)002000000000000011\n", "line   4  INVALID  (01)12000000000013\n",
		"          RULE: AI (37) COUNT requires AI (02)\n"} {
		if !strings.Contains(txt, part) {
			t.Errorf("BatchText lacks %q:\n%s", part, txt)
		}
	}
	if !strings.HasSuffix(txt, "Summary: 3 lines, 1 valid, 2 invalid\n") {
		t.Errorf("BatchText summary:\n%s", txt)
	}
	j := BatchJSON("x.txt", results, y)
	if !strings.HasPrefix(j, `{"file":"x.txt","summary":{"lines":3,"valid":1,"invalid":2},"results":[{"line":3,`) || !strings.HasSuffix(j, "]}") {
		t.Errorf("BatchJSON = %s", j)
	}
}

func TestBatchCSV(t *testing.T) {
	for _, tc := range []struct {
		text  string
		rules bool
		want  string
	}{
		{"# c\n(01)12000000000012(10)LOT-1\n", true, "line,status,ai_count,errors\n2,OK,2,\n"},
		{"", true, "line,status,ai_count,errors\n"},
		{"(00)002000000000000011\n(10)LOT-1(17)271130\n(01)12000000000013\n", true, "line,status,ai_count,errors\n" +
			"1,OK,1,\n" +
			"2,INVALID,2,AI (10) BATCH/LOT requires AI (01) or (02); AI (17) USE BY OR EXPIRY requires AI (01) or (02)\n" +
			"3,INVALID,0,AI (01) GTIN: '12000000000013' has a wrong check digit; expected 2\n"},
		{"(10)A," + strings.Repeat("B", 20), false, "line,status,ai_count,errors\n" +
			"1,INVALID,0,\"AI (10) BATCH/LOT: value 'A," + strings.Repeat("B", 20) + "' has 22 characters; it must have 1 to 20\"\n"},
	} {
		if got := BatchCSV(CheckText(tc.text, y, tc.rules)); got != tc.want {
			t.Errorf("BatchCSV(%q) =\n%s\nwant\n%s", tc.text, got, tc.want)
		}
	}
}
