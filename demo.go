package main

import (
	_ "embed"
	"fmt"
	"strings"

	"example.com/gs1-toolkit-go/gs1"
)

// The sample data is built into the binary so that the demo runs from any folder.
var (
	//go:embed samples/labels.txt
	sampleLabels string
	//go:embed samples/batch.txt
	sampleBatch string
)

// demoRefYear is fixed so that the demo output never changes.
const demoRefYear = 2026

func (c *cli) demo() (int, error) {
	const y = demoRefYear
	c.printf("== GS1 toolkit demo (synthetic data, reference year %d) ==\n\n", y)

	c.println("-- Check digits --")
	for _, code := range []string{"20000011", "200000000011", "2000000000015", "12000000000012", "2000000000016"} {
		if name, err := gs1.ValidateKey(code); err != nil {
			c.printf("%s  INVALID  %v\n", code, err)
		} else {
			c.printf("%s  %s  OK\n", code, name)
		}
	}

	c.println("\n-- SSCC builder (extension 0, prefix 0200000, serials 1-3) --")
	codes, err := gs1.BuildSSCCRange(0, "0200000", 1, 3)
	if err != nil {
		return 0, err
	}
	for _, s := range codes {
		c.println(s)
	}

	c.println("\n-- Parse sample labels --")
	for _, line := range strings.Split(sampleLabels, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		c.printResult(gs1.CheckInput(0, line, y, false), y)
	}

	c.println("\n-- Build an element string --")
	pairs := []gs1.Pair{
		{AI: "01", Value: "12000000000012"},
		{AI: "10", Value: "DEMO-LOT-1001"},
		{AI: "17", Value: "271130"},
		{AI: "21", Value: "DEMO-SN-0042"},
	}
	b, err := gs1.Build(pairs, y)
	if err != nil {
		return 0, err
	}
	c.println("HRI:  " + b.HRI)
	c.println("Raw:  " + b.RawDisplay())

	c.println("\n-- Association rules (parse --rules) --")
	for _, input := range []string{
		"(00)002000000000000011(02)12000000000012(37)24(3301)012345",
		"(01)12000000000012(37)24",
	} {
		c.printResult(gs1.CheckInput(0, input, y, true), y)
	}

	c.println("\n-- GS1 Digital Link (same data) --")
	uri, err := gs1.BuildDigitalLink(pairs, gs1.DefaultBase, y)
	if err != nil {
		return 0, err
	}
	c.println("URI:  " + uri)
	back, err := gs1.ParseDigitalLink(uri, y)
	if err != nil {
		return 0, err
	}
	c.println("Back: " + gs1.HRI(back))

	c.println("\n-- GS1-128 barcode (Code 128 symbol values, same data) --")
	values, err := gs1.EncodeCode128(b.Raw)
	if err != nil {
		return 0, err
	}
	c.println("Symbols: " + strings.Trim(fmt.Sprint(values), "[]"))
	c.printf("Modules: %d\n", gs1.Code128Modules(values))

	c.println("\n-- Batch validation (samples/batch.txt) --")
	c.printf("%s", gs1.BatchText(gs1.CheckText(sampleBatch, y, true)))
	return 0, nil
}
