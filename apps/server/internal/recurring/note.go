package recurring

import "strings"

// notePrefix opens the note of every transaction a rule creates, so it can be told apart
// from one written by hand, also after its rule is deleted.
const notePrefix = "Định kỳ:"

// Note returns the note of a transaction created by the rule called name.
func Note(name string) string {
	return notePrefix + " " + PlainName(name)
}

// PlainName returns note without the prefix, which is the name of the rule behind it.
// Any other note is returned unchanged.
func PlainName(note string) string {
	if rest, ok := strings.CutPrefix(note, notePrefix); ok {
		return strings.TrimSpace(rest)
	}
	return note
}

// FromRule reports whether note carries the prefix of a rule-generated transaction.
func FromRule(note string) bool {
	return strings.HasPrefix(note, notePrefix)
}
