package shlex

import (
	"reflect"
	"strings"
	"testing"
)

func TestSplit(t *testing.T) {
	testCases := []struct {
		name     string
		input    string
		expected []string
	}{
		{"Empty", "", []string{}},
		{"Simple", "one", []string{"one"}},
		{"Two words", "one two", []string{"one", "two"}},
		{"Double quotes", "one \"two three\"", []string{"one", "two three"}},
		{"Single quotes", "one 'two three'", []string{"one", "two three"}},
		{"Nested quotes", "one \"two 'three'\"", []string{"one", "two 'three'"}},
		{"Escaped quote", "one \\\"two", []string{"one", "\"two"}},
		{"Escaped space", "one\\ two", []string{"one two"}},
		{"Multiple spaces", "one   two", []string{"one", "two"}},
		{"Tabs and newlines", "one\ttwo\nthree", []string{"one", "two", "three"}},
		{"Complex", "a \"b c\" d", []string{"a", "b c", "d"}},
		{"Empty quotes", "'' \"\"", []string{"", ""}},
		{"Quote concatenation", "'a'\"b\"", []string{"ab"}},
		{"Backslash inside double quotes", "\"a\\\"b\"", []string{"a\"b"}}, // "a\"b" -> a"b
		{"Backslash inside single quotes", "'a\\b'", []string{"a\\b"}},     // 'a\b' -> a\b (no escape in single quotes)
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := Split(testCase.input)
			if err != nil {
				t.Errorf("Split(%q) error: %v", testCase.input, err)
				return
			}
			if !reflect.DeepEqual(got, testCase.expected) {
				t.Errorf("Split(%q) = %v, expected %v", testCase.input, got, testCase.expected)
			}
		})
	}
}

func TestQuote(t *testing.T) {
	testCases := []struct {
		input    string
		expected string
	}{
		{"", "''"},
		{"abc", "abc"},
		{"a b", "'a b'"},
		{"a'b", "'a'\"'\"'b'"},
	}

	for _, testCase := range testCases {
		got := Quote(testCase.input)
		if got != testCase.expected {
			t.Errorf("Quote(%q) = %v, expected %v", testCase.input, got, testCase.expected)
		}
	}
}

func TestComments(t *testing.T) {
	input := "one # comment\ntwo"
	// Default Split disables comments
	got, err := Split(input)
	if err != nil {
		t.Fatalf("Split error: %v", err)
	}
	// Python split(comments=False) treats # as literal if not space-separated? No, Python split(comments=False) makes # a regular char.
	// shlex defaults comments=False in split().
	// So "one # comment" -> ["one", "#", "comment"]
	expected := []string{"one", "#", "comment", "two"}
	if !reflect.DeepEqual(got, expected) {
		t.Errorf("Split comments=False: got %v, expected %v", got, expected)
	}

	// Test with comments enabled manually
	lex := NewString(input)
	lex.commenters = "#"
	lex.whitespaceSplit = true
	lex.SetPosix(true) // Split implies posix=True

	var tokens []string
	for {
		tok, err := lex.GetToken()
		if err != nil {
			break
		}
		tokens = append(tokens, tok)
	}
	expectedComments := []string{"one", "two"}
	if !reflect.DeepEqual(tokens, expectedComments) {
		t.Errorf("Split comments=True: got %v, expected %v", tokens, expectedComments)
	}
}

func TestErrors(t *testing.T) {
	testCases := []struct {
		name  string
		input string
		err   string
	}{
		{"Unclosed double quote", "\"abc", "no closing quotation"},
		{"Unclosed single quote", "'abc", "no closing quotation"},
		{"Unclosed escape", "abc\\", "no escaped character"}, // End of file after backslash
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := Split(testCase.input)
			if err == nil {
				t.Errorf("Expected error for input %q, got nil", testCase.input)
			} else if !strings.Contains(err.Error(), testCase.err) {
				t.Errorf("Expected error containing %q, got %v", testCase.err, err)
			}
		})
	}
}

func TestPunctuation(t *testing.T) {
	input := "a && b || c"
	lex := NewString(input)
	lex.SetPunctuationChars("true") // "();<>|&"
	lex.whitespaceSplit = true      // Usually punctuation implies splitting?
	// In Python: punctuation_chars=True makes these chars split words.

	// Wait, shlex default whitespace_split=False.
	// If I use Split(), it sets whitespace_split=True.
	// If I use shlex(), it sets whitespace_split=False.

	// Let's emulate manual usage
	lex.whitespaceSplit = false
	// But we need to consume all tokens.

	var tokens []string
	for {
		tok, err := lex.GetToken()
		if err != nil {
			break
		}
		tokens = append(tokens, tok)
	}

	// Expectation: "a", "&&", "b", "||", "c"
	// But whitespace_split=False means it relies on get_token logic which splits on punctuation.

	expected := []string{"a", "&&", "b", "||", "c"}
	if !reflect.DeepEqual(tokens, expected) {
		t.Errorf("Punctuation: got %v, expected %v", tokens, expected)
	}
}
