package common

import (
	"strings"
	"unicode"
)

// SplitCommand parses a message whose first word is a bot command:
// "/name args…", or "/name@botusername args…" as Telegram clients send
// it in group chats. It returns the command name without the leading
// slash, the @-addressee ("" when absent), and the rest of the text
// trimmed. ok is false when the text does not start with '/'.
func SplitCommand(text string) (name, addressee, args string, ok bool) {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "/") {
		return "", "", "", false
	}
	word, rest := text, ""
	if i := strings.IndexFunc(text, unicode.IsSpace); i >= 0 {
		word, rest = text[:i], text[i:]
	}
	name, addressee, _ = strings.Cut(word[1:], "@")
	return name, addressee, strings.TrimSpace(rest), true
}

// CommandArgs returns the text after the leading command word, which
// includes any @botname suffix: "/get@MyBot  /etc/hosts" → "/etc/hosts".
func CommandArgs(text string) string {
	_, _, args, _ := SplitCommand(text)
	return args
}
