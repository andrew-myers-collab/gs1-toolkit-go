package gs1

import (
	"errors"
	"fmt"
	"strings"
)

// Code128Patterns holds the bar and space widths for symbol values 0-105,
// then the stop pattern (106). Each pattern starts with a bar.
var Code128Patterns = [107]string{
	"212222", "222122", "222221", "121223", "121322", "131222", "122213", "122312", "132212", "221213",
	"221312", "231212", "112232", "122132", "122231", "113222", "123122", "123221", "223211", "221132",
	"221231", "213212", "223112", "312131", "311222", "321122", "321221", "312212", "322112", "322211",
	"212123", "212321", "232121", "111323", "131123", "131321", "112313", "132113", "132311", "211313",
	"231113", "231311", "112133", "112331", "132131", "113123", "113321", "133121", "313121", "211331",
	"231131", "213113", "213311", "213131", "311123", "311321", "331121", "312113", "312311", "332111",
	"314111", "221411", "431111", "111224", "111422", "121124", "121421", "141122", "141221", "112214",
	"112412", "122114", "122411", "142112", "142211", "241211", "221114", "413111", "241112", "134111",
	"111242", "121142", "121241", "114212", "124112", "124211", "411212", "421112", "421211", "212141",
	"214121", "412121", "111143", "111341", "131141", "114113", "114311", "411113", "411311", "113141",
	"114131", "311141", "411131", "211412", "211214", "211232", "2331112",
}

// Code 128 special symbol values.
const (
	CodeC  = 99
	CodeB  = 100
	FNC1   = 102
	StartA = 103
	StartB = 104
	StartC = 105
	Stop   = 106
)

// digitRun counts the ASCII digits from position i.
func digitRun(chars []rune, i int) int {
	n := 0
	for i+n < len(chars) && chars[i+n] >= '0' && chars[i+n] <= '9' {
		n++
	}
	return n
}

// EncodeCode128 turns raw GS1 data (GS = FNC1) into symbol values: start, FNC1,
// data, check symbol and stop. Digit pairs use code set C, other text code set B.
func EncodeCode128(raw string) ([]int, error) {
	chars := []rune(raw)
	if len(chars) == 0 {
		return nil, errors.New("no data to encode")
	}
	setC := digitRun(chars, 0) >= 2
	start := StartB
	if setC {
		start = StartC
	}
	out := []int{start, FNC1}
	for i := 0; i < len(chars); {
		c := chars[i]
		switch {
		case c == GS:
			out = append(out, FNC1)
			i++
		case setC && digitRun(chars, i) >= 2:
			out = append(out, int(chars[i]-'0')*10+int(chars[i+1]-'0'))
			i += 2
		case setC:
			out = append(out, CodeB)
			setC = false
		case digitRun(chars, i) >= 4 && digitRun(chars, i)%2 == 0:
			out = append(out, CodeC)
			setC = true
		case c < 32 || c > 126:
			return nil, fmt.Errorf("character %s cannot be encoded in Code 128 set B", debugRune(c))
		default:
			out = append(out, int(c)-32)
			i++
		}
	}
	return append(out, checkSymbol(out), Stop), nil
}

// checkSymbol is (start + sum(position * value)) mod 103.
func checkSymbol(values []int) int {
	sum := values[0]
	for k := 1; k < len(values); k++ {
		sum += k * values[k]
	}
	return sum % 103
}

// DecodeCode128 turns GS1-128 symbol values back into raw data. It checks the
// start code, the check symbol and the stop symbol, needs FNC1 after the start
// code, and decodes code sets B and C. A later FNC1 becomes GS.
func DecodeCode128(values []int) (string, error) {
	for k, v := range values {
		if v > Stop {
			return "", fmt.Errorf("symbol value %d at position %d is above 106", v, k+1)
		}
	}
	if len(values) == 0 {
		return "", errors.New("no symbol values to decode")
	}
	start := values[0]
	if start != StartA && start != StartB && start != StartC {
		return "", fmt.Errorf("the first value must be a start code (103, 104 or 105), found %d", start)
	}
	n := len(values)
	if n < 2 || values[n-1] != Stop {
		return "", errors.New("the last value must be the stop symbol 106")
	}
	if n < 4 {
		return "", errors.New("no data between the start code and the check symbol")
	}
	if expected := checkSymbol(values[:n-2]); values[n-2] != expected {
		return "", fmt.Errorf("check symbol is %d; expected %d", values[n-2], expected)
	}
	if start == StartA {
		return "", errors.New("code set A is not supported")
	}
	if values[1] != FNC1 {
		return "", errors.New("not a GS1-128 symbol: FNC1 (102) must follow the start code")
	}
	setC := start == StartC
	var sb strings.Builder
	// Data starts at index 2. Error positions count from 1.
	for k := 2; k < n-2; k++ {
		v := values[k]
		switch {
		case v == FNC1:
			sb.WriteRune(GS)
		case setC && v < 100:
			fmt.Fprintf(&sb, "%02d", v)
		case setC && v == CodeB:
			setC = false
		case !setC && v < 95:
			sb.WriteByte(byte(v + 32))
		case !setC && v == CodeC:
			setC = true
		default:
			set := "B"
			if setC {
				set = "C"
			}
			return "", fmt.Errorf("symbol value %d at position %d is not supported in code set %s", v, k+1, set)
		}
	}
	return sb.String(), nil
}

// Code128Modules is the total width of the symbols in modules.
func Code128Modules(values []int) int {
	total := 0
	for _, v := range values {
		for _, w := range Code128Patterns[v] {
			total += int(w - '0')
		}
	}
	return total
}
