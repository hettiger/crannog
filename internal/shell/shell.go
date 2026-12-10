// Package shell quotes arguments for a POSIX shell.
package shell

import "strings"

// plain are the characters a word can have without quoting.
const plain = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_./=:@%+,"

// Quote quotes s so a POSIX shell reads it as one word.
func Quote(s string) string {
	if s != "" && strings.Trim(s, plain) == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Join quotes each argument and joins them with spaces, so a shell runs
// exactly these arguments.
func Join(args []string) string {
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = Quote(a)
	}
	return strings.Join(quoted, " ")
}

// Escape escapes s with backslashes, as a terminal inserts the path of a
// file dropped on it, so a shell reads it as one word: every ASCII
// character that is not plain gets a backslash, characters outside ASCII
// stay. s must not contain control characters, which a backslash does
// not keep: a newline after one continues the line.
func Escape(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r < 0x80 && !strings.ContainsRune(plain, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}
