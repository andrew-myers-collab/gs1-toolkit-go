// Command gs1 checks, builds and explains GS1 logistics data. Run "gs1 help".
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"example.com/gs1-toolkit-go/gs1"
)

const usage = `gs1 - GS1 check digits, SSCC and GS1-128 element strings

USAGE:
  gs1 check <code>...                  Validate GTIN-8/12/13/14 or SSCC-18 codes
  gs1 check-digit <digits>...          Add the check digit to each code body
  gs1 sscc --prefix <digits> --serial <n> [--ext <0-9>] [--count <n>]
                                       Build one or more SSCC-18 codes
  gs1 parse [--ref-year <yyyy>] [--rules] [--json] <data>...
                                       Parse element strings and show them
  gs1 build [--ref-year <yyyy>] <AI=value>...
                                       Build an element string
  gs1 validate [--ref-year <yyyy>] [--no-rules] [--json | --csv] <file>
                                       Check each line of a file and print a summary
  gs1 dl parse [--ref-year <yyyy>] [--json] <uri>...
                                       Parse GS1 Digital Link URIs
  gs1 dl build [--ref-year <yyyy>] [--base <uri>] <AI=value>...
                                       Build a GS1 Digital Link URI
  gs1 decode-symbols [--ref-year <yyyy>] "<values>"
                                       Decode Code 128 symbol values
  gs1 convert --to hri|raw|dl [--base <uri>] [--ref-year <yyyy>] <data>...
                                       Convert element strings or Digital Link URIs to another form
  gs1 demo                             Run the demo on the built-in sample data
  gs1 help                             Show this text

OPTIONS:
  --rules      also check AI association rules (for example, AI 02 requires AI 37)
  --no-rules   do not check association rules ('validate' checks them by default)
  --json       print JSON instead of text
  --csv        'validate' only: print CSV (line,status,ai_count,errors) instead of text

DATA FORMS:
  (01)12000000000012(10)LOT-1          human-readable form with AIs in brackets
  ]C10112000000000012<GS>10LOT-1       raw form; write FNC1 as <GS> or the 0x1D byte
  (10)LOT\(1\)                         in a bracket-form value, \( \) and \\ are literal ( ) and \

EXIT CODES: 0 = all valid, 1 = invalid data found, 2 = usage or file error
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// cli holds the remaining arguments and the output of one run.
type cli struct {
	args []string
	out  io.Writer
}

func (c *cli) println(a ...any)               { fmt.Fprintln(c.out, a...) }
func (c *cli) printf(format string, a ...any) { fmt.Fprintf(c.out, format, a...) }

// run executes one command and returns the exit code:
// 0 = all valid, 1 = invalid data, 2 = usage or file error.
func run(args []string, stdout, stderr io.Writer) int {
	c := &cli{args: args, out: stdout}
	code, err := c.dispatch()
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\nRun 'gs1 help' for usage.\n", err)
		return 2
	}
	return code
}

func (c *cli) dispatch() (int, error) {
	if len(c.args) == 0 {
		c.printf("%s", usage)
		return 0, nil
	}
	cmd := c.args[0]
	c.args = c.args[1:]
	switch cmd {
	case "help", "-h", "--help":
		c.printf("%s", usage)
		return 0, nil
	case "check":
		return c.check()
	case "check-digit":
		return c.checkDigit()
	case "sscc":
		return c.sscc()
	case "parse":
		return c.parse()
	case "build":
		return c.build()
	case "validate":
		return c.validate()
	case "dl":
		return c.dl()
	case "decode-symbols":
		return c.decodeSymbols()
	case "convert":
		return c.convert()
	case "demo":
		return c.demo()
	}
	return 0, fmt.Errorf("unknown command '%s'", cmd)
}

// ---- argument helpers (options can stand anywhere, as in the original) ----

// option removes "--name value" (first match) and returns the value.
func (c *cli) option(name string) (string, bool, error) {
	pos := slices.Index(c.args, name)
	if pos < 0 {
		return "", false, nil
	}
	if pos+1 >= len(c.args) {
		return "", false, fmt.Errorf("%s needs a value", name)
	}
	value := c.args[pos+1]
	c.args = slices.Delete(c.args, pos, pos+2)
	return value, true, nil
}

// flag removes every "--name" and reports whether it was there.
func (c *cli) flag(name string) bool {
	before := len(c.args)
	c.args = slices.DeleteFunc(c.args, func(a string) bool { return a == name })
	return len(c.args) != before
}

// parseUint reads a whole number like the original: an optional '+', then digits.
func parseUint(s string, bits int) (uint64, error) {
	if strings.HasPrefix(s, "+") && len(s) > 1 && s[1] != '+' && s[1] != '-' {
		s = s[1:]
	}
	return strconv.ParseUint(s, 10, bits)
}

// number reads a whole-number option, or the default when it is not given.
func (c *cli) number(name string, def uint64, required bool) (uint64, error) {
	v, ok, err := c.option(name)
	if err != nil {
		return 0, err
	}
	if !ok {
		if required {
			return 0, fmt.Errorf("%s is required", name)
		}
		return def, nil
	}
	n, err := parseUint(v, 64)
	if err != nil {
		return 0, fmt.Errorf("%s must be a whole number, found '%s'", name, v)
	}
	return n, nil
}

// refYear reads --ref-year, or uses the current year.
func (c *cli) refYear() (int, error) {
	v, ok, err := c.option("--ref-year")
	if err != nil || !ok {
		return gs1.CurrentYear(), err
	}
	y, perr := parseUint(v, 32)
	if perr != nil || y < 1000 || y > 9999 {
		return 0, fmt.Errorf("--ref-year must be a 4-digit year, found '%s'", v)
	}
	return int(y), nil
}

// noUnknownOptions stops on an option that the command does not use.
func (c *cli) noUnknownOptions() error {
	for _, a := range c.args {
		if strings.HasPrefix(a, "--") {
			return fmt.Errorf("unknown option '%s'", a)
		}
	}
	return nil
}

// pairs splits "AI=value" arguments.
func (c *cli) pairs() ([]gs1.Pair, error) {
	var out []gs1.Pair
	for _, a := range c.args {
		ai, value, ok := strings.Cut(a, "=")
		if !ok {
			return nil, fmt.Errorf("'%s' is not in the form AI=value", a)
		}
		out = append(out, gs1.Pair{AI: ai, Value: value})
	}
	return out, nil
}

func exitCode(results []gs1.LineResult) int {
	for _, r := range results {
		if !r.Valid() {
			return 1
		}
	}
	return 0
}

// printResult prints the input, then each error, element and broken rule.
func (c *cli) printResult(r gs1.LineResult, refYear int) {
	c.println("Input: " + gs1.ShowGS(r.Input))
	if r.ParseError != "" {
		c.println("  ERROR: " + r.ParseError)
	}
	for _, e := range r.Elements {
		c.println("  " + gs1.Describe(e, refYear))
	}
	for _, e := range r.RuleErrors {
		c.println("  RULE: " + e)
	}
}

// ---- commands ----

func (c *cli) check() (int, error) {
	if err := c.noUnknownOptions(); err != nil {
		return 0, err
	}
	if len(c.args) == 0 {
		return 0, errors.New("check needs at least one code")
	}
	code := 0
	for _, s := range c.args {
		if name, err := gs1.ValidateKey(s); err != nil {
			c.printf("%s  INVALID  %v\n", s, err)
			code = 1
		} else {
			c.printf("%s  %s  OK\n", s, name)
		}
	}
	return code, nil
}

func (c *cli) checkDigit() (int, error) {
	if err := c.noUnknownOptions(); err != nil {
		return 0, err
	}
	if len(c.args) == 0 {
		return 0, errors.New("check-digit needs at least one code body")
	}
	for _, body := range c.args {
		full, err := gs1.AppendCheckDigit(body)
		if err != nil {
			return 0, err
		}
		c.println(full)
	}
	return 0, nil
}

func (c *cli) sscc() (int, error) {
	prefix, ok, err := c.option("--prefix")
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, errors.New("--prefix is required")
	}
	serial, err := c.number("--serial", 0, true)
	if err != nil {
		return 0, err
	}
	ext, err := c.number("--ext", 0, false)
	if err != nil {
		return 0, err
	}
	count, err := c.number("--count", 1, false)
	if err != nil {
		return 0, err
	}
	if len(c.args) > 0 {
		return 0, fmt.Errorf("unexpected argument '%s'", c.args[0])
	}
	if ext > 9 {
		return 0, fmt.Errorf("--ext must be 0-9, found %d", ext)
	}
	if count == 0 || count > 10_000 {
		return 0, errors.New("--count must be 1 to 10000")
	}
	codes, err := gs1.BuildSSCCRange(int(ext), prefix, serial, count)
	if err != nil {
		return 0, err
	}
	for _, s := range codes {
		c.println(s)
	}
	return 0, nil
}

func (c *cli) parse() (int, error) {
	year, err := c.refYear()
	if err != nil {
		return 0, err
	}
	asJSON := c.flag("--json")
	withRules := c.flag("--rules")
	if err := c.noUnknownOptions(); err != nil {
		return 0, err
	}
	if len(c.args) == 0 {
		return 0, errors.New("parse needs at least one element string")
	}
	var results []gs1.LineResult
	for i, input := range c.args {
		results = append(results, gs1.CheckInput(i+1, input, year, withRules))
	}
	if asJSON {
		c.println(gs1.ResultsJSON(results, year))
	} else {
		for _, r := range results {
			c.printResult(r, year)
		}
	}
	return exitCode(results), nil
}

func (c *cli) build() (int, error) {
	year, err := c.refYear()
	if err != nil {
		return 0, err
	}
	if err := c.noUnknownOptions(); err != nil {
		return 0, err
	}
	pairs, err := c.pairs()
	if err != nil {
		return 0, err
	}
	b, err := gs1.Build(pairs, year)
	if err != nil {
		c.println("INVALID  " + err.Error())
		return 1, nil
	}
	c.println("HRI:  " + b.HRI)
	c.println("Raw:  " + b.RawDisplay())
	c.println("Scan: ]C1" + b.RawDisplay())
	return 0, nil
}

func (c *cli) validate() (int, error) {
	year, err := c.refYear()
	if err != nil {
		return 0, err
	}
	asJSON := c.flag("--json")
	asCSV := c.flag("--csv")
	noRules := c.flag("--no-rules")
	if err := c.noUnknownOptions(); err != nil {
		return 0, err
	}
	if asJSON && asCSV {
		return 0, errors.New("--json and --csv cannot be used together")
	}
	if len(c.args) != 1 {
		return 0, errors.New("validate needs exactly one file")
	}
	path := c.args[0]
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, fmt.Errorf("cannot read '%s': %v", path, err)
	}
	if !utf8.Valid(data) {
		return 0, fmt.Errorf("cannot read '%s': stream did not contain valid UTF-8", path)
	}
	results := gs1.CheckText(string(data), year, !noRules)
	if len(results) == 0 {
		return 0, fmt.Errorf("'%s' has no data lines", path)
	}
	switch {
	case asJSON:
		c.println(gs1.BatchJSON(path, results, year))
	case asCSV:
		c.printf("%s", gs1.BatchCSV(results))
	default:
		c.printf("%s", gs1.BatchText(results))
	}
	return exitCode(results), nil
}

func (c *cli) dl() (int, error) {
	if len(c.args) == 0 {
		return 0, errors.New("dl needs 'parse' or 'build'")
	}
	sub := c.args[0]
	c.args = c.args[1:]
	year, err := c.refYear()
	if err != nil {
		return 0, err
	}
	switch sub {
	case "parse":
		return c.dlParse(year)
	case "build":
		return c.dlBuild(year)
	}
	return 0, fmt.Errorf("unknown dl command '%s'; use 'parse' or 'build'", sub)
}

func (c *cli) dlParse(year int) (int, error) {
	asJSON := c.flag("--json")
	if err := c.noUnknownOptions(); err != nil {
		return 0, err
	}
	if len(c.args) == 0 {
		return 0, errors.New("dl parse needs at least one URI")
	}
	var results []gs1.LineResult
	for i, uri := range c.args {
		elements, err := gs1.ParseDigitalLink(uri, year)
		results = append(results, gs1.Result(i+1, uri, elements, err, false))
	}
	if asJSON {
		c.println(gs1.ResultsJSON(results, year))
	} else {
		for _, r := range results {
			c.printResult(r, year)
			if r.Valid() {
				c.println("  HRI: " + gs1.HRI(r.Elements))
			}
		}
	}
	return exitCode(results), nil
}

func (c *cli) dlBuild(year int) (int, error) {
	base, ok, err := c.option("--base")
	if err != nil {
		return 0, err
	}
	if !ok {
		base = gs1.DefaultBase
	}
	if err := c.noUnknownOptions(); err != nil {
		return 0, err
	}
	pairs, err := c.pairs()
	if err != nil {
		return 0, err
	}
	// Values accept the same escapes as the bracket form: \( \) \\.
	for i := range pairs {
		v, err := gs1.UnescapeValue(pairs[i].Value)
		if err != nil {
			c.println("INVALID  " + err.Error())
			return 1, nil
		}
		pairs[i].Value = v
	}
	uri, err := gs1.BuildDigitalLink(pairs, base, year)
	if err != nil {
		c.println("INVALID  " + err.Error())
		return 1, nil
	}
	c.println(uri)
	return 0, nil
}

func (c *cli) decodeSymbols() (int, error) {
	year, err := c.refYear()
	if err != nil {
		return 0, err
	}
	if err := c.noUnknownOptions(); err != nil {
		return 0, err
	}
	// Accept one quoted list or separate arguments.
	var values []int
	for _, arg := range c.args {
		for _, token := range strings.Fields(arg) {
			v, err := parseUint(token, 8)
			if err != nil {
				return 0, fmt.Errorf("'%s' is not a symbol value (0 to 106)", token)
			}
			values = append(values, int(v))
		}
	}
	if len(values) == 0 {
		return 0, errors.New(`decode-symbols needs symbol values, for example "105 102 10 100 33 34 5 106"`)
	}
	raw, err := gs1.DecodeCode128(values)
	if err != nil {
		c.println("INVALID  " + err.Error())
		return 1, nil
	}
	r := gs1.CheckInput(1, raw, year, false)
	if r.Valid() {
		c.println("HRI:  " + gs1.HRI(r.Elements))
	}
	c.printResult(r, year)
	return exitCode([]gs1.LineResult{r}), nil
}

func (c *cli) convert() (int, error) {
	to, ok, err := c.option("--to")
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, errors.New("convert needs --to hri, raw or dl")
	}
	base, hasBase, err := c.option("--base")
	if err != nil {
		return 0, err
	}
	year, err := c.refYear()
	if err != nil {
		return 0, err
	}
	if err := c.noUnknownOptions(); err != nil {
		return 0, err
	}
	if to != "hri" && to != "raw" && to != "dl" {
		return 0, fmt.Errorf("--to must be hri, raw or dl, found '%s'", to)
	}
	if hasBase && to != "dl" {
		return 0, errors.New("--base works only with --to dl")
	}
	if !hasBase {
		base = gs1.DefaultBase
	}
	if len(c.args) == 0 {
		return 0, errors.New("convert needs at least one input")
	}
	code := 0
	for _, input := range c.args {
		text, err := convertOne(input, to, base, year)
		if err != nil {
			c.println("INVALID  " + err.Error())
			code = 1
			continue
		}
		c.println(text)
	}
	return code, nil
}

// convertOne reads one input in any form (HRI, raw or Digital Link URI) and
// writes it in the form "to". Association rules are not checked.
func convertOne(input, to, base string, year int) (string, error) {
	trimmed := strings.TrimSpace(input)
	var elements []gs1.Element
	var err error
	if strings.HasPrefix(trimmed, "https://") || strings.HasPrefix(trimmed, "http://") {
		elements, err = gs1.ParseDigitalLink(trimmed, year)
	} else {
		elements, err = gs1.Parse(trimmed, year)
	}
	if err != nil {
		return "", err
	}
	pairs := make([]gs1.Pair, len(elements))
	for i, e := range elements {
		pairs[i] = gs1.Pair{AI: e.Def.Code, Value: e.Value}
	}
	switch to {
	case "hri":
		return gs1.HRI(elements), nil
	case "raw":
		b, err := gs1.Build(pairs, year)
		return b.RawDisplay(), err
	}
	return gs1.BuildDigitalLink(pairs, base, year)
}
