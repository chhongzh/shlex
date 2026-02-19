// Package shlex provides a lexical analyzer for simple shell-like syntaxes.
package shlex

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

// Shlex is a lexical analyzer class for simple shell-like syntaxes.
type Shlex struct {
	instream         *bufio.Reader
	infile           string
	posix            bool
	eof              string
	commenters       string
	wordchars        string
	whitespace       string
	whitespaceSplit  bool
	quotes           string
	escape           string
	escapedquotes    string
	state            rune
	pushback         []string
	lineno           int
	debug            int
	token            string
	filestack        []sourceInfo
	source           string
	punctuationChars string
	pushbackChars    []rune
}

type sourceInfo struct {
	infile   string
	instream *bufio.Reader
	lineno   int
}

// New creates a new Shlex instance.
func New(instream io.Reader) *Shlex {
	s := &Shlex{
		instream:        bufio.NewReader(instream),
		posix:           false,
		eof:             "",
		commenters:      "#",
		wordchars:       "abcdfeghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_",
		whitespace:      " \t\r\n",
		whitespaceSplit: false,
		quotes:          "'\"",
		escape:          "\\",
		escapedquotes:   "\"",
		state:           ' ',
		pushback:        make([]string, 0),
		lineno:          1,
		debug:           0,
		token:           "",
		filestack:       make([]sourceInfo, 0),
		source:          "",
	}
	return s
}

// NewString creates a new Shlex instance from a string.
func NewString(s string) *Shlex {
	return New(strings.NewReader(s))
}

// SetPosix sets the posix mode.
func (s *Shlex) SetPosix(posix bool) {
	s.posix = posix
	if posix {
		s.eof = ""
		s.wordchars += "ßàáâãäåæçèéêëìíîïðñòóôõöøùúûüýþÿÀÁÂÃÄÅÆÇÈÉÊËÌÍÎÏÐÑÒÓÔÕÖØÙÚÛÜÝÞ"
	} else {
		s.eof = "" // In Python it's None for posix=True, '' for posix=False. Here we use "" for empty string.
	}
}

// SetPunctuationChars sets the punctuation characters.
func (s *Shlex) SetPunctuationChars(chars string) {
	if chars == "" {
		s.punctuationChars = ""
		return
	}
	if chars == "true" { // Mimic Python's True
		s.punctuationChars = "();<>|&"
	} else {
		s.punctuationChars = chars
	}

	s.pushbackChars = make([]rune, 0)
	s.wordchars += "~-./*?="

	// Remove punctuation chars from wordchars
	newWordChars := ""
	for _, c := range s.wordchars {
		if !strings.ContainsRune(s.punctuationChars, c) {
			newWordChars += string(c)
		}
	}
	s.wordchars = newWordChars
}

// PushToken pushes a token onto the stack.
func (s *Shlex) PushToken(tok string) {
	if s.debug >= 1 {
		fmt.Printf("shlex: pushing token %q\n", tok)
	}
	// Prepend to pushback (mimic deque.appendleft)
	s.pushback = append([]string{tok}, s.pushback...)
}

// GetToken gets a token from the input stream.
func (s *Shlex) GetToken() (string, error) {
	if len(s.pushback) > 0 {
		tok := s.pushback[0]
		s.pushback = s.pushback[1:]
		if s.debug >= 1 {
			fmt.Printf("shlex: popping token %q\n", tok)
		}
		return tok, nil
	}

	tok, err := s.readToken()
	if err != nil {
		if err == io.EOF {
			return s.eof, io.EOF
		}
		return "", err
	}

	// Handle inclusions (sourcehook) - skipped for now unless needed

	return tok, nil
}

// readToken is the main state machine.
func (s *Shlex) readToken() (string, error) {
	quoted := false
	escapedstate := ' '

	for {
		var nextchar rune
		var err error

		if s.punctuationChars != "" && len(s.pushbackChars) > 0 {
			nextchar = s.pushbackChars[len(s.pushbackChars)-1]
			s.pushbackChars = s.pushbackChars[:len(s.pushbackChars)-1]
		} else {
			nextchar, _, err = s.instream.ReadRune()
			if err != nil {
				if err == io.EOF {
					if s.state == ' ' {
						s.state = 0 // end of file
						break
					}
					// If EOF inside quotes or escape, raise error
					if strings.ContainsRune(s.quotes, s.state) {
						return "", fmt.Errorf("no closing quotation")
					}
					if strings.ContainsRune(s.escape, s.state) {
						return "", fmt.Errorf("no escaped character")
					}
					if s.state == 'a' || s.state == 'c' {
						s.state = 0
						break
					}
					s.state = 0
					break
				}
				return "", err
			}
		}

		if nextchar == '\n' {
			s.lineno++
		}

		if s.debug >= 3 {
			fmt.Printf("shlex: in state %c I see character: %c\n", s.state, nextchar)
		}

		if s.state == 0 {
			s.token = ""
			break
		} else if s.state == ' ' {
			if nextchar == 0 { // Should be handled by EOF check above, but for safety
				s.state = 0
				break
			} else if strings.ContainsRune(s.whitespace, nextchar) {
				if s.debug >= 2 {
					fmt.Println("shlex: I see whitespace in whitespace state")
				}
				if s.token != "" || (s.posix && quoted) {
					break // emit current token
				}
				continue
			} else if strings.ContainsRune(s.commenters, nextchar) {
				s.instream.ReadLine() // Consume rest of line
				s.lineno++
			} else if s.posix && strings.ContainsRune(s.escape, nextchar) {
				escapedstate = 'a'
				s.state = nextchar
			} else if strings.ContainsRune(s.wordchars, nextchar) {
				s.token = string(nextchar)
				s.state = 'a'
			} else if strings.ContainsRune(s.punctuationChars, nextchar) {
				s.token = string(nextchar)
				s.state = 'c'
			} else if strings.ContainsRune(s.quotes, nextchar) {
				if !s.posix {
					s.token = string(nextchar)
				}
				s.state = nextchar
			} else if s.whitespaceSplit {
				s.token = string(nextchar)
				s.state = 'a'
			} else {
				s.token = string(nextchar)
				if s.token != "" || (s.posix && quoted) {
					break // emit current token
				}
				continue
			}
		} else if strings.ContainsRune(s.quotes, s.state) {
			quoted = true
			if nextchar == 0 { // EOF
				// Handled by top-level EOF check, but logic here for safety
				return "", fmt.Errorf("no closing quotation")
			}
			if nextchar == s.state {
				if !s.posix {
					s.token += string(nextchar)
					s.state = ' '
					break
				}
				s.state = 'a'
			} else if s.posix && strings.ContainsRune(s.escape, nextchar) && strings.ContainsRune(s.escapedquotes, s.state) {
				escapedstate = s.state
				s.state = nextchar
			} else {
				s.token += string(nextchar)
			}
		} else if strings.ContainsRune(s.escape, s.state) {
			// EOF handled at top
			if nextchar == 0 {
				return "", fmt.Errorf("no escaped character")
			}
			if strings.ContainsRune(s.quotes, escapedstate) && nextchar != s.state && nextchar != escapedstate {
				s.token += string(s.state)
			}
			s.token += string(nextchar)
			s.state = escapedstate
		} else if s.state == 'a' || s.state == 'c' {
			if nextchar == 0 { // EOF
				s.state = 0
				break
			} else if strings.ContainsRune(s.whitespace, nextchar) {
				if s.debug >= 2 {
					fmt.Println("shlex: I see whitespace in word state")
				}
				s.state = ' '
				if s.token != "" || (s.posix && quoted) {
					break // emit current token
				}
				continue
			} else if strings.ContainsRune(s.commenters, nextchar) {
				s.instream.ReadLine()
				s.lineno++
				if s.posix {
					s.state = ' '
					if s.token != "" || (s.posix && quoted) {
						break // emit current token
					}
					continue
				}
			} else if s.state == 'c' {
				if strings.ContainsRune(s.punctuationChars, nextchar) {
					s.token += string(nextchar)
				} else {
					if !strings.ContainsRune(s.whitespace, nextchar) {
						s.pushbackChars = append(s.pushbackChars, nextchar)
					}
					s.state = ' '
					break
				}
			} else if s.posix && strings.ContainsRune(s.quotes, nextchar) {
				s.state = nextchar
			} else if s.posix && strings.ContainsRune(s.escape, nextchar) {
				escapedstate = 'a'
				s.state = nextchar
			} else if strings.ContainsRune(s.wordchars, nextchar) || strings.ContainsRune(s.quotes, nextchar) || (s.whitespaceSplit && !strings.ContainsRune(s.punctuationChars, nextchar)) {
				s.token += string(nextchar)
			} else {
				if s.punctuationChars != "" {
					s.pushbackChars = append(s.pushbackChars, nextchar)
				} else {
					// Prepend to pushback (not pushbackChars)?
					// In Python: self.pushback.appendleft(nextchar) -> But Python's pushback handles tokens, not chars?
					// Wait, Python's read_token uses self.pushback.appendleft(nextchar) which implies pushback can hold chars too?
					// No, `self.pushback` is a deque of tokens.
					// But in line 258: `self.pushback.appendleft(nextchar)`
					// Wait, `nextchar` is a string (len 1).
					// If `read_token` puts a char into `self.pushback`, then `get_token` will pop it.
					// But `get_token` expects tokens.
					// Let's check Python code again.
					// Line 46: `self.pushback = deque()`
					// Line 258: `self.pushback.appendleft(nextchar)`
					// Line 101: `tok = self.pushback.popleft()`
					// So `pushback` can contain characters that are treated as tokens?
					// Yes, if it's a single char, it's a token.
					s.PushToken(string(nextchar))
				}
				if s.debug >= 2 {
					fmt.Println("shlex: I see punctuation in word state")
				}
				s.state = ' '
				if s.token != "" || (s.posix && quoted) {
					break // emit current token
				}
				continue
			}
		}
	}

	result := s.token
	s.token = ""
	if s.posix && !quoted && result == "" {
		// Python returns None here, which usually signals EOF if called from iterator.
		// But if we returned EOF error earlier, we might not reach here.
		// If we are here, it means we broke out of loop.
		return "", io.EOF
	}

	// If result is empty string and we are at EOF (state=0 or None), return EOF
	if result == "" && s.state == 0 && !quoted {
		return "", io.EOF
	}

	if s.debug > 1 {
		if result != "" {
			fmt.Printf("shlex: raw token=%q\n", result)
		} else {
			fmt.Printf("shlex: raw token=EOF (quoted=%v)\n", quoted)
		}
	}
	return result, nil
}

// Split splits the string s using shell-like syntax.
func Split(s string) ([]string, error) {
	lex := NewString(s)
	lex.SetPosix(true)
	lex.whitespaceSplit = true
	lex.commenters = "" // Python split defaults comments=False

	var tokens = make([]string, 0)
	for {
		tok, err := lex.GetToken()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		tokens = append(tokens, tok)
	}
	return tokens, nil
}

// Quote returns a shell-escaped version of the string s.
func Quote(s string) string {
	if s == "" {
		return "''"
	}

	// Using simple logic for now, or match Python's regex approach?
	// Python: safe_chars = ...
	// if s is ascii and only safe chars, return s

	safe := true
	safeChars := "%+,-./0123456789:=@ABCDEFGHIJKLMNOPQRSTUVWXYZ_abcdefghijklmnopqrstuvwxyz"
	for _, c := range s {
		if !strings.ContainsRune(safeChars, c) {
			safe = false
			break
		}
	}
	if safe {
		return s
	}

	// Use single quotes, and put single quotes into double quotes
	return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'"
}

// Join returns a shell-escaped string from split_command.
func Join(splitCommand []string) string {
	var parts []string
	for _, arg := range splitCommand {
		parts = append(parts, Quote(arg))
	}
	return strings.Join(parts, " ")
}
