// Package gs1 checks, builds and explains GS1 logistics data: check digits,
// SSCC-18 codes, GS1-128 element strings, GS1 Digital Link URIs and Code 128
// symbol values. It uses the Go standard library only.
package gs1

import "fmt"

// AllDigits reports whether s is not empty and holds ASCII digits only.
func AllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// ComputeCheckDigit returns the GS1 mod-10 check digit for body (the digits
// without the check digit). Weights are 3, 1, 3, 1 ... from the right.
func ComputeCheckDigit(body string) (int, error) {
	if !AllDigits(body) {
		return 0, fmt.Errorf("'%s' must contain digits only", body)
	}
	sum := 0
	for i := 0; i < len(body); i++ {
		d := int(body[len(body)-1-i] - '0')
		if i%2 == 0 {
			sum += 3 * d
		} else {
			sum += d
		}
	}
	return (10 - sum%10) % 10, nil
}

// AppendCheckDigit returns body with its check digit at the end.
func AppendCheckDigit(body string) (string, error) {
	cd, err := ComputeCheckDigit(body)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s%d", body, cd), nil
}

// VerifyCheckDigit reports whether the last digit of full is the correct check digit.
func VerifyCheckDigit(full string) (bool, error) {
	if !AllDigits(full) {
		return false, fmt.Errorf("'%s' must contain digits only", full)
	}
	if len(full) < 2 {
		return false, fmt.Errorf("a code needs at least 2 digits")
	}
	expected, err := ComputeCheckDigit(full[:len(full)-1])
	if err != nil {
		return false, err
	}
	return expected == int(full[len(full)-1]-'0'), nil
}

// KeyName gives the GS1 key name for a code length, or "" for an unknown length.
func KeyName(length int) string {
	switch length {
	case 8:
		return "GTIN-8"
	case 12:
		return "GTIN-12"
	case 13:
		return "GTIN-13"
	case 14:
		return "GTIN-14"
	case 18:
		return "SSCC-18"
	}
	return ""
}

// ValidateKey checks a GTIN-8/12/13/14 or SSCC-18 and returns its key name.
// A failure is an *Error, so the caller can read its Kind.
func ValidateKey(code string) (string, error) {
	if !AllDigits(code) {
		return "", newError(ErrSyntax, "'%s' must contain digits only", code)
	}
	name := KeyName(len(code))
	if name == "" {
		return "", newError(ErrLength, "length %d is not a GTIN-8/12/13/14 or SSCC-18 length", len(code))
	}
	body, last := code[:len(code)-1], code[len(code)-1:]
	// The body has 7 or more digits here, so this cannot fail.
	expected, _ := ComputeCheckDigit(body)
	if fmt.Sprint(expected) != last {
		return "", newError(ErrCheck, "%s check digit is wrong: expected %d, found %s", name, expected, last)
	}
	return name, nil
}
