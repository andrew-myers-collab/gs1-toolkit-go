package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// runCLI runs the command in process and returns the exit code, stdout and stderr.
func runCLI(args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

// readText reads a file in text mode: CRLF becomes LF.
func readText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

// TestGolden runs each case in golden/ and compares stdout and the exit code
// with the output that the original gs1-toolkit-rs committed.
func TestGolden(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join("golden", "*", "args.txt"))
	if err != nil || len(dirs) < 3 {
		t.Fatalf("need 3 or more golden cases, found %d (%v)", len(dirs), err)
	}
	for _, argsFile := range dirs {
		dir := filepath.Dir(argsFile)
		t.Run(filepath.Base(dir), func(t *testing.T) {
			args := strings.Split(strings.TrimSuffix(readText(t, argsFile), "\n"), "\n")
			want := readText(t, filepath.Join(dir, "stdout.txt"))
			wantCode, _ := strconv.Atoi(strings.TrimSpace(readText(t, filepath.Join(dir, "exit_code.txt"))))
			code, got, stderr := runCLI(args...)
			if code != wantCode {
				t.Errorf("exit code %d; want %d (stderr: %s)", code, wantCode, stderr)
			}
			if got != want {
				t.Errorf("stdout differs.\n--- got ---\n%s\n--- want ---\n%s", got, want)
			}
		})
	}
}

// TestExitCodes covers usage errors (2), invalid data (1) and valid data (0).
func TestExitCodes(t *testing.T) {
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty.txt")
	os.WriteFile(empty, []byte("# only a comment\n\n"), 0o644)
	clean := filepath.Join(dir, "clean.txt")
	os.WriteFile(clean, []byte("# ok\n(00)002000000000000011\n(01)12000000000012(10)A\n"), 0o644)
	batch := filepath.Join("samples", "batch.txt")

	for _, tc := range []struct {
		name   string
		args   []string
		code   int
		stdout string // a part of stdout
		stderr string // a part of stderr
	}{
		{"help", []string{"help"}, 0, "USAGE:", ""},
		{"no args", nil, 0, "USAGE:", ""},
		{"unknown command", []string{"frobnicate"}, 2, "", "error: unknown command 'frobnicate'\nRun 'gs1 help' for usage.\n"},
		{"check valid", []string{"check", "20000011", "2000000000015", "002000000000000011"}, 0, "002000000000000011  SSCC-18  OK", ""},
		{"check invalid", []string{"check", "2000000000016"}, 1, "2000000000016  INVALID  GTIN-13 check digit is wrong: expected 5, found 6", ""},
		{"check no code", []string{"check"}, 2, "", "check needs at least one code"},
		{"check-digit bad value", []string{"check-digit", "12a4"}, 2, "", "'12a4' must contain digits only"},
		{"sscc ext", []string{"sscc", "--ext", "3", "--prefix", "0200000", "--serial", "123456789"}, 0, "302000001234567890\n", ""},
		{"sscc no prefix", []string{"sscc", "--serial", "1"}, 2, "", "--prefix is required"},
		{"sscc bad serial", []string{"sscc", "--prefix", "0200000", "--serial", "x"}, 2, "", "--serial must be a whole number, found 'x'"},
		{"sscc bad count", []string{"sscc", "--prefix", "0200000", "--serial", "1", "--count", "0"}, 2, "", "--count must be 1 to 10000"},
		{"sscc bad ext", []string{"sscc", "--prefix", "0200000", "--serial", "1", "--ext", "12"}, 2, "", "--ext must be 0-9, found 12"},
		{"sscc extra arg", []string{"sscc", "--prefix", "0200000", "--serial", "1", "x"}, 2, "", "unexpected argument 'x'"},
		{"parse bad date", []string{"parse", "--ref-year", "2026", "(17)270230"}, 1, "  ERROR: AI (17) USE BY OR EXPIRY: date '270230' has day 30; 2027-02 has 28 days\n", ""},
		{"parse rules off", []string{"parse", "--ref-year", "2026", "(01)12000000000012(37)24"}, 0, "  (37) COUNT: 24 -> 24 units\n", ""},
		{"parse rules on", []string{"parse", "--rules", "--ref-year", "2026", "(01)12000000000012(37)24"}, 1, "  RULE: AI (37) COUNT requires AI (02)\n", ""},
		{"parse json mixed", []string{"parse", "--json", "--ref-year", "2026", "(10)LOT-1", "(01)12000000000013"}, 1,
			`{"line":2,"input":"(01)12000000000013","valid":false,"elements":[]`, ""},
		{"parse no input", []string{"parse"}, 2, "", "parse needs at least one element string"},
		{"parse unknown option", []string{"parse", "--frob", "(10)A"}, 2, "", "unknown option '--frob'"},
		{"parse bad ref-year", []string{"parse", "--ref-year", "26", "(10)A"}, 2, "", "--ref-year must be a 4-digit year, found '26'"},
		{"parse ref-year no value", []string{"parse", "(10)A", "--ref-year"}, 2, "", "--ref-year needs a value"},
		{"build", []string{"build", "--ref-year", "2026", "01=12000000000012", "10=LOT-1", "17=271130"}, 0,
			"HRI:  (01)12000000000012(10)LOT-1(17)271130\nRaw:  011200000000001210LOT-1<GS>17271130\nScan: ]C1011200000000001210LOT-1<GS>17271130\n", ""},
		{"build invalid", []string{"build", "01=12000000000013"}, 1, "INVALID  AI (01) GTIN: '12000000000013' has a wrong check digit", ""},
		{"build bad pair", []string{"build", "0112"}, 2, "", "'0112' is not in the form AI=value"},
		{"validate missing file", []string{"validate", "no-such-file-for-gs1-test.txt"}, 2, "", "cannot read 'no-such-file-for-gs1-test.txt'"},
		{"validate no file", []string{"validate"}, 2, "", "validate needs exactly one file"},
		{"validate empty file", []string{"validate", empty}, 2, "", "has no data lines"},
		{"validate clean file", []string{"validate", clean}, 0, "Summary: 2 lines, 2 valid, 0 invalid\n", ""},
		{"validate no rules", []string{"validate", "--no-rules", "--ref-year", "2026", batch}, 1, "Summary: 7 lines, 6 valid, 1 invalid\n", ""},
		{"validate json", []string{"validate", "--json", "--ref-year", "2026", batch}, 1, `"summary":{"lines":7,"valid":3,"invalid":4}`, ""},
		{"validate json and csv", []string{"validate", "--json", "--csv", batch}, 2, "", "--json and --csv cannot be used together"},
		{"dl parse", []string{"dl", "parse", "--ref-year", "2026", "https://id.example.com/01/12000000000012/10/LOT-1?17=271130"}, 0,
			"  (17) USE BY OR EXPIRY: 271130 -> 2027-11-30\n  HRI: (01)12000000000012(10)LOT-1(17)271130\n", ""},
		{"dl parse json invalid", []string{"dl", "parse", "--json", "https://id.example.com/01/12000000000013"}, 1, `[{"line":1,`, ""},
		{"dl build no primary key", []string{"dl", "build", "10=LOT-1"}, 1, "INVALID  a Digital Link needs a primary key: AI 01, 00 or 414", ""},
		{"dl build bad escape", []string{"dl", "build", "01=12000000000012", "10=LOT\\x"}, 1, "bad escape at position 3", ""},
		{"dl unknown sub", []string{"dl", "frob"}, 2, "", "unknown dl command 'frob'; use 'parse' or 'build'"},
		{"dl nothing", []string{"dl"}, 2, "", "dl needs 'parse' or 'build'"},
		{"decode separate args", []string{"decode-symbols", "105", "102", "10", "100", "33", "34", "5", "106"}, 0, "HRI:  (10)AB\n", ""},
		{"decode bad checksum", []string{"decode-symbols", "105 102 10 100 33 34 6 106"}, 1, "INVALID  check symbol is 6; expected 5", ""},
		{"decode no values", []string{"decode-symbols"}, 2, "", "decode-symbols needs symbol values"},
		{"decode bad token", []string{"decode-symbols", "105 x 106"}, 2, "", "'x' is not a symbol value (0 to 106)"},
		{"decode above 255", []string{"decode-symbols", "105 300 106"}, 2, "", "'300' is not a symbol value (0 to 106)"},
		{"decode above 106", []string{"decode-symbols", "105 107 106"}, 1, "INVALID  symbol value 107 at position 2 is above 106", ""},
		{"decode unknown option", []string{"decode-symbols", "--frob", "105"}, 2, "", "unknown option '--frob'"},
		{"convert to dl", []string{"convert", "--to", "dl", "--base", "https://x.example/", "(01)12000000000012(21)S1"}, 0, "https://x.example/01/12000000000012/21/S1\n", ""},
		{"convert no primary key", []string{"convert", "--to", "dl", "(10)LOT-1"}, 1, "needs a primary key", ""},
		{"convert no --to", []string{"convert", "(10)LOT-1"}, 2, "", "convert needs --to hri, raw or dl"},
		{"convert bad --to", []string{"convert", "--to", "xml", "(10)LOT-1"}, 2, "", "--to must be hri, raw or dl, found 'xml'"},
		{"convert no input", []string{"convert", "--to", "raw"}, 2, "", "convert needs at least one input"},
		{"convert base without dl", []string{"convert", "--to", "raw", "--base", "https://x.example", "(10)LOT-1"}, 2, "", "--base works only with --to dl"},
		{"barcode is not ported", []string{"barcode", "01=12000000000012"}, 2, "", "unknown command 'barcode'"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runCLI(tc.args...)
			if code != tc.code {
				t.Errorf("exit code %d; want %d\nstdout: %s\nstderr: %s", code, tc.code, stdout, stderr)
			}
			if !strings.Contains(stdout, tc.stdout) {
				t.Errorf("stdout lacks %q:\n%s", tc.stdout, stdout)
			}
			if !strings.Contains(stderr, tc.stderr) {
				t.Errorf("stderr lacks %q:\n%s", tc.stderr, stderr)
			}
			if tc.code == 2 && stdout != "" {
				t.Errorf("a usage error printed to stdout: %s", stdout)
			}
		})
	}
}

// TestValidateEscapes checks the escapes \( \) in a batch file.
func TestValidateEscapes(t *testing.T) {
	p := filepath.Join(t.TempDir(), "escaped.txt")
	os.WriteFile(p, []byte("(01)12000000000012(10)LOT\\(1\\)\n"), 0o644)
	code, out, _ := runCLI("validate", "--ref-year", "2026", p)
	want := "line   1  OK       (01)12000000000012(10)LOT\\(1\\)\nSummary: 1 lines, 1 valid, 0 invalid\n"
	if code != 0 || out != want {
		t.Errorf("exit %d, output:\n%s", code, out)
	}
}

// TestDemo checks that the demo exits 0 and prints every section.
func TestDemo(t *testing.T) {
	code, out, stderr := runCLI("demo")
	if code != 0 {
		t.Fatalf("demo exit code %d: %s", code, stderr)
	}
	for _, part := range []string{
		"-- Check digits --", "002000000000000035", "(21) SERIAL: DEMO-SN-0001",
		"  RULE: AI (37) COUNT requires AI (02)\n", "Modules: 486\n",
		"URI:  https://id.example.com/01/12000000000012/10/DEMO-LOT-1001/21/DEMO-SN-0042?17=271130\n",
	} {
		if !strings.Contains(out, part) {
			t.Errorf("demo output lacks %q", part)
		}
	}
	if !strings.HasSuffix(out, "Summary: 7 lines, 3 valid, 4 invalid\n") {
		t.Error("demo output does not end with the batch summary")
	}
}
