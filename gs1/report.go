package gs1

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strings"
)

// LineResult is the result of checking one input.
type LineResult struct {
	Line       int // file line number (batch) or argument number (parse), from 1
	Input      string
	Elements   []Element
	ParseError string   // the parse or value error; "" when the input parsed
	RuleErrors []string // broken association rules (only when rules are on)
}

// Valid reports whether the input parsed and broke no rule.
func (r LineResult) Valid() bool { return r.ParseError == "" && len(r.RuleErrors) == 0 }

// Errors lists the parse error first, then the rule errors.
func (r LineResult) Errors() []string {
	out := []string{}
	if r.ParseError != "" {
		out = append(out, r.ParseError)
	}
	return append(out, r.RuleErrors...)
}

// Result builds a LineResult from a parse outcome and checks the rules when asked.
func Result(line int, input string, elements []Element, err error, checkRules bool) LineResult {
	r := LineResult{Line: line, Input: input}
	switch {
	case err != nil:
		r.ParseError = err.Error()
	case checkRules:
		r.Elements = elements
		r.RuleErrors = CheckRules(elements)
	default:
		r.Elements = elements
	}
	return r
}

// CheckInput parses one element string and checks it.
func CheckInput(line int, input string, refYear int, checkRules bool) LineResult {
	elements, err := Parse(input, refYear)
	return Result(line, input, elements, err, checkRules)
}

// CheckText checks each data line of a text. Blank lines and '#' lines are skipped.
func CheckText(text string, refYear int, checkRules bool) []LineResult {
	var out []LineResult
	for i, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, CheckInput(i+1, line, refYear, checkRules))
	}
	return out
}

// Summary counts the results of a batch.
type Summary struct {
	Lines   int `json:"lines"`
	Valid   int `json:"valid"`
	Invalid int `json:"invalid"`
}

// Summarize counts valid and invalid results.
func Summarize(results []LineResult) Summary {
	s := Summary{Lines: len(results)}
	for _, r := range results {
		if r.Valid() {
			s.Valid++
		}
	}
	s.Invalid = s.Lines - s.Valid
	return s
}

// JSON shapes. The field order is the key order of the report.
type elementJSON struct {
	AI    string `json:"ai"`
	Title string `json:"title"`
	Value string `json:"value"`
	Text  string `json:"text"`
}

type resultJSON struct {
	Line     int           `json:"line"`
	Input    string        `json:"input"`
	Valid    bool          `json:"valid"`
	Elements []elementJSON `json:"elements"`
	Errors   []string      `json:"errors"`
}

type batchJSON struct {
	File    string       `json:"file"`
	Summary Summary      `json:"summary"`
	Results []resultJSON `json:"results"`
}

func (r LineResult) toJSON(refYear int) resultJSON {
	elements := []elementJSON{}
	for _, e := range r.Elements {
		elements = append(elements, elementJSON{e.Def.Code, e.Def.Title, e.Value, Describe(e, refYear)})
	}
	return resultJSON{r.Line, r.Input, r.Valid(), elements, r.Errors()}
}

// marshal writes compact JSON without HTML escapes and without the final newline.
func marshal(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		panic(err) // the report types always encode
	}
	return strings.TrimSuffix(buf.String(), "\n")
}

// JSON gives one JSON object for this result.
func (r LineResult) JSON(refYear int) string { return marshal(r.toJSON(refYear)) }

// ResultsJSON gives a JSON array with one object per result.
func ResultsJSON(results []LineResult, refYear int) string {
	out := []resultJSON{}
	for _, r := range results {
		out = append(out, r.toJSON(refYear))
	}
	return marshal(out)
}

// BatchJSON gives the file name, the summary and every result as one JSON object.
func BatchJSON(file string, results []LineResult, refYear int) string {
	b := batchJSON{File: file, Summary: Summarize(results), Results: []resultJSON{}}
	for _, r := range results {
		b.Results = append(b.Results, r.toJSON(refYear))
	}
	return marshal(b)
}

func status(r LineResult) string {
	if r.Valid() {
		return "OK"
	}
	return "INVALID"
}

// BatchText gives one status line per data line, its error lines, then the summary.
func BatchText(results []LineResult) string {
	var sb strings.Builder
	for _, r := range results {
		fmt.Fprintf(&sb, "line %3d  %-7s  %s\n", r.Line, status(r), ShowGS(r.Input))
		if r.ParseError != "" {
			fmt.Fprintf(&sb, "          ERROR: %s\n", r.ParseError)
		}
		for _, e := range r.RuleErrors {
			fmt.Fprintf(&sb, "          RULE: %s\n", e)
		}
	}
	s := Summarize(results)
	fmt.Fprintf(&sb, "Summary: %d lines, %d valid, %d invalid\n", s.Lines, s.Valid, s.Invalid)
	return sb.String()
}

// BatchCSV gives a header and one row per data line:
// line, status (OK or INVALID), ai_count, errors (joined with "; ").
func BatchCSV(results []LineResult) string {
	var sb strings.Builder
	w := csv.NewWriter(&sb)
	w.Write([]string{"line", "status", "ai_count", "errors"})
	for _, r := range results {
		w.Write([]string{fmt.Sprint(r.Line), status(r), fmt.Sprint(len(r.Elements)), strings.Join(r.Errors(), "; ")})
	}
	w.Flush()
	return sb.String()
}
