package gs1

import (
	"errors"
	"fmt"
)

// BuildSSCC builds one SSCC-18: extension digit + company prefix + serial
// (padded with zeros on the left) = 17 digits, then the check digit.
func BuildSSCC(extension int, companyPrefix string, serial uint64) (string, error) {
	if extension < 0 || extension > 9 {
		return "", fmt.Errorf("extension digit must be 0-9, found %d", extension)
	}
	if !AllDigits(companyPrefix) {
		return "", fmt.Errorf("company prefix '%s' must contain digits only", companyPrefix)
	}
	plen := len(companyPrefix)
	if plen < 4 || plen > 12 {
		return "", fmt.Errorf("company prefix must have 4 to 12 digits, found %d", plen)
	}
	width := 16 - plen
	serialText := fmt.Sprintf("%0*d", width, serial)
	if len(serialText) > width {
		return "", fmt.Errorf("serial %d does not fit in %d digits for a %d-digit prefix", serial, width, plen)
	}
	return AppendCheckDigit(fmt.Sprintf("%d%s%s", extension, companyPrefix, serialText))
}

// BuildSSCCRange builds count SSCCs with the serials start, start+1, ...
func BuildSSCCRange(extension int, companyPrefix string, start, count uint64) ([]string, error) {
	var out []string
	for i := uint64(0); i < count; i++ {
		serial := start + i
		if serial < start {
			return nil, errors.New("serial overflow")
		}
		code, err := BuildSSCC(extension, companyPrefix, serial)
		if err != nil {
			return nil, err
		}
		out = append(out, code)
	}
	return out, nil
}
