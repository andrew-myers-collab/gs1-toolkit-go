# gs1-toolkit-go

[![ci](https://github.com/andrew-myers-collab/gs1-toolkit-go/actions/workflows/ci.yml/badge.svg)](https://github.com/andrew-myers-collab/gs1-toolkit-go/actions/workflows/ci.yml)

Warehouse and shipping software reads and writes GS1 data every day: GTINs on cases, SSCCs on
pallets, and GS1-128 element strings that carry lot, expiry, serial, count and weight. Small
mistakes in this data (a wrong check digit, a missing FNC1 separator, a 30 February expiry) pass
through systems and fail later at a scanner or a trading partner. This project is a small Go
library and CLI that checks, builds and explains this data. It is a port of the Rust project
`gs1-toolkit-rs`, with the same rules, messages, exit codes and results on the same synthetic data.
It uses the Go standard library only.

Reference edition: GS1 General Specifications, Release 26.0 (published January 2026), the same
edition as the original. The Digital Link path order follows the GS1 Digital Link URI Syntax
standard. The tool checks the listed rules only. It does not make a label or a system compliant.

## Quick start

```sh
cd gs1-toolkit-go
go run . demo                              # one-command demo on built-in sample data
go run . check 2000000000015               # validate a GTIN or SSCC
go run . parse "(01)12000000000012(17)271130(10)LOT-1"
go run . validate samples/batch.txt        # batch check with a summary
go run . convert --to dl "(01)12000000000012(10)LOT-1"
go test ./...                              # library tests + golden and CLI tests
```

## Commands

| Command | What it does |
|---|---|
| `gs1 check <code>...` | Validate GTIN-8/12/13/14 or SSCC-18 (length + mod-10 check digit) |
| `gs1 check-digit <digits>...` | Add the check digit to a code body |
| `gs1 sscc --prefix P --serial N [--ext D] [--count C]` | Build SSCC-18 codes |
| `gs1 parse [--ref-year YYYY] [--rules] [--json] <data>...` | Parse element strings and print one line per AI |
| `gs1 build [--ref-year YYYY] AI=value...` | Build an element string, with FNC1 only where needed |
| `gs1 validate [--ref-year YYYY] [--no-rules] [--json \| --csv] <file>` | Check each line of a file, then print a summary (or JSON, or CSV) |
| `gs1 dl parse [--ref-year YYYY] [--json] <uri>...` | Parse GS1 Digital Link URIs |
| `gs1 dl build [--ref-year YYYY] [--base URI] AI=value...` | Build a GS1 Digital Link URI |
| `gs1 decode-symbols [--ref-year YYYY] "<values>"` | Decode Code 128 symbol values, then parse the data |
| `gs1 convert --to hri\|raw\|dl [--base URI] [--ref-year YYYY] <data>...` | Convert between the HRI form, raw data and a Digital Link URI |
| `gs1 demo` | Run the commands above on the built-in sample data |

`go build -o gs1 .` gives the `gs1` binary; `go run . <command>` does the same without a build.

Input forms: the human-readable form `(01)...(10)...`, or raw scanner data. In raw data, write
FNC1 as `<GS>` or send the real 0x1D byte. A leading symbology identifier (`]C1`, `]e0`, `]d2`,
`]Q3`, `]J1`) is removed. In the human-readable form, `\(`, `\)` and `\\` are a literal `(`, `)`
and backslash in a value. Exit codes: 0 = valid, 1 = invalid data, 2 = usage error or a file
that cannot be read.

Association rules (`parse --rules`, and `validate` unless `--no-rules`): AI 02 requires AI 37 and
AI 37 requires AI 02; AIs 10, 11, 13, 15, 17, 20, 240, 241, 30, 7003 and 31nn/32nn require AI 01
or 02; AI 21 requires AI 01; 33nn requires AI 00, 01 or 02; 34nn requires AI 00 or 01; AI 01 and
AI 02 must not be used together; the same AI must not appear twice with different values.

## Sample output

Real output of `go run . demo` (the part after the SSCC section):

```text
-- Parse sample labels --
Input: (00)002000000000000011
  (00) SSCC: 002000000000000011 -> extension 0, check digit 1 OK
Input: (01)12000000000012(17)271130(10)DEMO-LOT-1001(37)24(3102)001250
  (01) GTIN: 12000000000012 -> indicator 1, check digit 2 OK
  (17) USE BY OR EXPIRY: 271130 -> 2027-11-30
  (10) BATCH/LOT: DEMO-LOT-1001
  (37) COUNT: 24 -> 24 units
  (3102) NET WEIGHT (kg): 001250 -> 12.50 kg
...
-- GS1-128 barcode (Code 128 symbol values, same data) --
Symbols: 105 102 1 12 0 0 0 0 0 12 10 100 36 37 45 47 13 44 47 52 13 99 10 1 102 17 27 11 30 21 100 36 37 45 47 13 51 46 13 99 0 42 90 106
Modules: 486

-- Batch validation (samples/batch.txt) --
line   6  OK       (00)002000000000000011(02)12000000000012(37)24(3301)012345(400)DEMO-PO-1001(410)0200000000011(420)90210
line   9  OK       (01)12000000000012(13)261015(17)271130(10)DEMO-LOT-1001(3202)002750
line  12  OK       ]C101120000000000292001241DEMO-CP-77<GS>21DEMO-SN-0001
line  15  INVALID  (00)002000000000000028(02)12000000000012
          RULE: AI (02) CONTENT requires AI (37)
line  16  INVALID  (01)12000000000012(37)24
          RULE: AI (37) COUNT requires AI (02)
line  17  INVALID  (414)0200000000012
          ERROR: AI (414) LOC No.: '0200000000012' has a wrong check digit; expected 1
line  18  INVALID  (01)12000000000012(02)12000000000029(37)6
          RULE: AI (01) and AI (02) must not be used together
Summary: 7 lines, 3 valid, 4 invalid
```

The full demo output is equal, byte for byte, to the demo output in the README of the original
(golden case `golden/01-demo`).

## Design notes

- **Layout.** Package `gs1/` is the library: `checkdigit.go`, `sscc.go`, `date.go`, `ai.go` (the AI
  table), `element.go` (parse, build, describe), `rules.go`, `dl.go`, `code128.go`, `report.go`
  (text, JSON, CSV) and `errors.go`. `main.go` is the CLI and `demo.go` the demo.
- **Errors.** Functions return `(value, error)` with the same message text as the original.
  `ValidateKey` returns an `*gs1.Error` with a `Kind` (check, length, syntax), and `ParseTyped`
  sorts a parse message into a kind by its fixed wording, as the original does. Use `errors.As`.
- **AI table.** One `AIDef` row per AI (code, title, min/max length, predefined-length flag, kind,
  decimals). The weight rows 3100-3405 come from a small loop. The parser and builder both read it.
- **CLI options.** The original reads options anywhere on the line (also after the data) and
  removes every copy of a flag. The `flag` package stops at the first data argument, so the CLI
  keeps a small option reader to give the same behavior and the same error messages.
- **JSON and CSV.** `encoding/json` (HTML escape off, struct field order = key order) and
  `encoding/csv` write the reports. Sample data is built into the binary with `embed`.
- **Testable CLI.** `run(args, stdout, stderr) int` holds the whole CLI, so the golden and CLI tests
  run in process without a built binary. Tests are table-driven.

## Differences from the original

- **Not ported: `gs1 barcode` (SVG output).** The port rules leave out SVG output. The Code 128
  encoder, the check symbol, the module count and `decode-symbols` are ported; only the SVG
  drawing and the `barcode` command are not. `gs1 barcode` gives "unknown command" (exit 2),
  and the usage text has no `barcode` line.
- **Typed errors.** The original has `Gs1Error` enum variants and the `_typed` functions. The port
  has one `*gs1.Error` type with a `Kind` field, and `ValidateKey` always returns it.
- **File read errors.** "cannot read '<file>': ..." ends with the Go error text, not the Rust text.
  The exit code (2) is the same.
- **JSON escapes for rare characters.** `encoding/json` writes backspace and form feed as `\b`
  and `\f` and escapes U+2028 and U+2029; the original writes `\u0008`, `\u000c` and the raw
  characters. All other text is the same.
- **Character display in messages.** A character that is not in character set 82 is shown in
  quotes with Rust-style escapes (`'\t'`, `'\u{1d}'`). For rare Unicode characters, Go and Rust
  can disagree on which characters are printable.

## Limits

- The tests were run on the build machine as WebAssembly under Node (`GOOS=js GOARCH=wasm`),
  because the machine blocks new native executables. The native `go test ./...` runs in GitHub
  Actions on Linux and Windows.
- The original could not run on the build machine. The golden files are copied from the outputs
  that the original commits in its README and tests; see `golden/README.md`.
- Only the AIs of the original: 00, 01, 02, 10, 11, 13, 15, 17, 20, 21, 22, 240, 241, 254, 30, 37,
  3100-3105, 3200-3205, 3300-3305, 3400-3405, 400, 410-414, 420, 7003, 91-98. Other AIs are rejected
  as "unknown or unsupported". AI 99 is not supported.
- `decode-symbols` reads symbol values, not images. It does not decode code set A or FNC2, FNC3,
  FNC4 and SHIFT. The encoder does not pick the shortest symbol.
- The association rules are a subset of the GS1 rules. Rules that name unsupported AIs (for example
  8006 or 8026) are not checked. No rules are checked for AI 22 and AI 254.
- Digital Link: uncompressed URIs only; primary keys 01, 00 and 414 only; qualifiers 22, 10 and 21
  (after 01) and 254 (after 414) only. A `+` in a value is read as `+`, not as a space.
- `sscc` accepts a company prefix of 4 to 12 digits; it does not check prefix ownership.

## Data

All data is synthetic. The sample keys use the GS1 restricted-circulation number ranges
(prefix 02x / 2xx), which are not assigned to any company. Lot and serial values such as
`DEMO-LOT-1001` are invented. `id.example.com` is a reserved example domain.

## License

MIT. See `LICENSE`.
