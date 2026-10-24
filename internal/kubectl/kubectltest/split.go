// Package kubectltest checks a kubectl command the way a user meets it:
// the footer line splits back into its argv under POSIX shell rules, its
// verb only reads, and the argv runs against a cluster with exit code 0.
// The cluster-tagged release gate (make test-cluster) is built on it.
package kubectltest

import (
	"errors"
	"fmt"
	"strings"
)

// ErrShellWord is wrapped by every Split error: the line holds something a
// shell would read differently from the words it seems to spell.
var ErrShellWord = errors.New("not a plain shell word list")

// bare are the bytes a word may hold unquoted, as kubectl.Quote leaves
// them; anything else unquoted means something to sh, bash or zsh.
const bare = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789@%+=:,./_-"

// Split reads line the way a POSIX shell splits a simple command into
// words: blanks separate words, single quotes keep everything literal,
// double quotes keep everything but \" \\ \$ \` and a backslash escapes
// the next byte. It is stricter than a shell: an unquoted byte outside
// kubectl.Quote's bare set (an unquoted newline among them), a word that
// starts with =, an open quote, and an expansion or a history ! inside
// double quotes are errors, since sh, bash and zsh would each read those
// their own way. It never runs anything.
func Split(line string) ([]string, error) {
	s := &splitter{line: line}
	for i := 0; i < len(line); {
		next, err := s.step(i)
		if err != nil {
			return nil, err
		}
		i = next
	}
	s.endWord()
	return s.words, nil
}

// splitter holds the words read so far and the one being read.
type splitter struct {
	line   string
	words  []string
	cur    strings.Builder
	inWord bool
}

// step reads what starts at line[i], a blank or a part of a word, and
// returns the index after it.
func (s *splitter) step(i int) (int, error) {
	if b := s.line[i]; b == ' ' || b == '\t' {
		s.endWord()
		return i + 1, nil
	}
	next, err := s.part(i)
	if err != nil {
		return 0, err
	}
	s.inWord = true
	return next, nil
}

func (s *splitter) part(i int) (int, error) {
	switch b := s.line[i]; {
	case b == '\'':
		end := strings.IndexByte(s.line[i+1:], '\'')
		if end < 0 {
			return 0, shellErr("unterminated single quote", i)
		}
		s.cur.WriteString(s.line[i+1 : i+1+end])
		return i + end + 2, nil
	case b == '"':
		return s.doubleQuoted(i)
	case b == '\\':
		if i+1 >= len(s.line) || s.line[i+1] == '\n' {
			return 0, shellErr("backslash at the end of the line", i)
		}
		s.cur.WriteByte(s.line[i+1])
		return i + 2, nil
	case b == '=' && !s.inWord:
		return 0, shellErr("word starting with = (zsh expands it)", i)
	case strings.IndexByte(bare, b) < 0:
		return 0, shellErr(fmt.Sprintf("unquoted %q", b), i)
	default:
		s.cur.WriteByte(b)
		return i + 1, nil
	}
}

func (s *splitter) endWord() {
	if !s.inWord {
		return
	}
	s.words = append(s.words, s.cur.String())
	s.cur.Reset()
	s.inWord = false
}

// doubleQuoted reads the double-quoted part that opens at line[open] and
// returns the index after its closing quote.
func (s *splitter) doubleQuoted(open int) (int, error) {
	line, cur := s.line, &s.cur
	for i := open + 1; i < len(line); i++ {
		switch b := line[i]; b {
		case '"':
			return i + 1, nil
		case '$', '`', '!':
			return 0, shellErr(fmt.Sprintf("%q inside double quotes", b), i)
		case '\\':
			if i+1 < len(line) && strings.IndexByte("\"\\$`", line[i+1]) >= 0 {
				i++
				cur.WriteByte(line[i])
				continue
			}
			cur.WriteByte(b)
		default:
			cur.WriteByte(b)
		}
	}
	return 0, shellErr("unterminated double quote", open)
}

func shellErr(what string, at int) error {
	return fmt.Errorf("%w: %s at byte %d", ErrShellWord, what, at)
}
