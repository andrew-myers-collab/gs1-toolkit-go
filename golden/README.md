# Golden cases

Each folder is one case: `args.txt` (one command-line argument per line), `stdout.txt` (the expected
standard output), `exit_code.txt` and, for `validate`, `input.txt` (the file that the case reads).
`TestGolden` in `main_test.go` runs each case in process and compares the output and the exit code.

The original `gs1-toolkit-rs` could not run on the build machine (no Rust compiler there). So no case
was made by a new run of the original. Every expected output was copied from text that the original
repository commits:

| Case | Source in gs1-toolkit-rs |
|---|---|
| 01-demo | README "Sample output": real demo output from its GitHub Actions run (Linux) |
| 02-validate-text | the "Batch validation" part of the same demo output (same input file, same report function) |
| 03-validate-csv | README "CSV output" example |
| 04-parse-json | exact JSON text pinned by the unit test `report::tests::json_for_a_valid_line` (also in the README), in the array that `parse --json` prints |
| 05-parse-escaped | README "Parentheses in values" example |
| 06-decode-symbols | README "Decode Code 128 symbol values" example |
| 07, 08, 09 convert | README "Convert between forms" examples |
| 10, 11 dl build | README "GS1 Digital Link" examples |
| 12-convert-invalid | exact stdout pinned by the CLI test `cli_convert_invalid_input_exits_one` |
| 13-validate-csv-quote | exact stdout pinned by the CLI test `cli_validate_csv_quotes_fields` |
| 14-check-digit | exact stdout pinned by the CLI test `check_digit_appends` |
| 15-sscc-range | exact stdout pinned by the CLI test `sscc_builds_range` |
| 16-dl-build-escape | exact stdout pinned by the CLI test `cli_escapes_in_validate_parse_and_dl_build` |

The original README says that its CSV, convert and Digital Link examples were written from the code
and the CLI tests, not copied from a CI run. Exit codes come from the rules in the original README
(0 = valid, 1 = invalid data, 2 = usage or file error).

Kinds of case: clean data (01 partly, 04 to 11, 14 to 16), planted defects (02, 03, 12) and edge
cases (05 escapes, 13 CSV quoting).

All data is synthetic.
