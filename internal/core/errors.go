package core

import "fmt"

// Kind says what is wrong with a call that a person has made.
type Kind int

const (
	Invalid   Kind = iota + 1 // the input is not acceptable
	Conflict                  // the input clashes with what the notes have
	NotFound                  // the note or revision is not there
	Forbidden                 // only somebody else may do it
)

// Error is a failure that a person caused and can fix. Its message is for them.
type Error struct {
	Kind    Kind
	Message string
}

func (e Error) Error() string { return e.Message }

// Errorf returns an Error of a kind, with a message made like fmt.Sprintf does.
func Errorf(kind Kind, format string, args ...any) error {
	return Error{Kind: kind, Message: fmt.Sprintf(format, args...)}
}
