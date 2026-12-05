package gs1

import (
	"fmt"
	"strings"
)

// ErrKind is the kind of a GS1 data problem.
type ErrKind int

// The kinds of problem that *Error can hold.
const (
	ErrSyntax ErrKind = iota // bad characters, date, time, unknown AI or structure
	ErrCheck                 // a wrong check digit
	ErrLength                // a value or code with a length that is not allowed
	ErrRule                  // a broken AI association rule
)

func (k ErrKind) String() string {
	switch k {
	case ErrCheck:
		return "check"
	case ErrLength:
		return "length"
	case ErrRule:
		return "rule"
	}
	return "syntax"
}

// Error is a GS1 data problem with its kind. Error() gives the full message.
type Error struct {
	Kind ErrKind
	Msg  string
}

func (e *Error) Error() string { return e.Msg }

func newError(kind ErrKind, format string, args ...any) *Error {
	return &Error{Kind: kind, Msg: fmt.Sprintf(format, args...)}
}

// ParseTyped is Parse, but the error is an *Error sorted by its fixed wording.
func ParseTyped(input string, refYear int) ([]Element, *Error) {
	elements, err := Parse(input, refYear)
	if err != nil {
		return nil, classify(err.Error())
	}
	return elements, nil
}

// classify sorts a Parse message into a kind. The last "; " clause names the failed rule.
func classify(msg string) *Error {
	last := ""
	if p := strings.LastIndex(msg, "; "); p >= 0 {
		last = msg[p+2:]
	}
	aiMsg := strings.HasPrefix(msg, "AI (")
	switch {
	case aiMsg && strings.Contains(msg, " has a wrong check digit; ") && strings.HasPrefix(last, "expected "):
		return &Error{ErrCheck, msg}
	case aiMsg && (strings.HasPrefix(last, "it must have ") || strings.Contains(msg, ": needs ")):
		return &Error{ErrLength, msg}
	}
	return &Error{ErrSyntax, msg}
}
