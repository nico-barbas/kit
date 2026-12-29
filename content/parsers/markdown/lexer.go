package markdown

import "unicode/utf8"

type (
	lexer struct {
		source     string
		offset     int
		readOffset int
	}

	// NOTE(nico): Fat tokens even though we should always have the source at
	// hand. It is a lot more convenient and should only be changed if it shows
	// up in the profiler
	token struct {
		start  int
		end    int
		lexeme string
		kind   tokenKind
	}

	tokenKind    int
	tokenBitmask int
)

const (
	tokenKindInvalid tokenKind = iota
	tokenKindEOF
	tokenKindWhitespace
	tokenKindNewline

	// Literals
	tokenKindString

	// Blocks
	tokenKindGreater
	tokenKindDash
	tokenKindIndex

	// Leafs
	tokenKindSeparator
	tokenKindPound
	tokenKindCodeMarker

	// Inlines
	tokenKindBacktick
	tokenKindStar
	tokenKindDoubleStar
	tokenKindOpenBracket
	tokenKindCloseBracket
	tokenKindOpenParen
	tokenKindCloseParen

	tokenKind_MAX
)

// This looks stupid, but it's easier than defining a long
// allowlist for what constitute a string
var tokenDelLookup = map[rune]tokenKind{
	'\n': tokenKindNewline,
	'#':  tokenKindPound,
	'`':  tokenKindBacktick,
	'*':  tokenKindStar,
	'[':  tokenKindOpenBracket,
	']':  tokenKindCloseBracket,
	'(':  tokenKindOpenParen,
	')':  tokenKindCloseParen,
}

const tokenBitmaskNone tokenBitmask = 0

func tokenBitmaskFrom(kinds ...tokenKind) tokenBitmask {
	var out tokenBitmask
	for _, k := range kinds {
		out |= 1 << k
	}

	return out
}

func newLexer(source string) lexer {
	l := lexer{
		source:     source,
		offset:     0,
		readOffset: 0,
	}

	return l
}

// This can't really fail since we aren't parsing any number lit or
// any input that can be malformed
func (l *lexer) nextToken() token {
	l.skip()
	if l.isEOF() {
		tok := token{
			kind:  tokenKindEOF,
			start: l.readOffset,
			end:   l.readOffset,
		}

		return tok
	}

	tok := token{
		start: l.readOffset,
	}

	r := l.advance()
	switch r {
	case ' ':
		tok.kind = tokenKindWhitespace
	case '\n':
		tok.kind = tokenKindNewline
	case '>':
		tok.kind = tokenKindGreater
	case '#':
		tok.kind = tokenKindPound
	case '-':
		dashCount := 1
		for !l.isEOF() {
			next, w := l.peek()
			if next != '-' {
				break
			}
			l.readOffset += w
		}

		switch dashCount {
		case 1:
			tok.kind = tokenKindDash
		case 3:
			tok.kind = tokenKindSeparator
		default:
			tok.kind = tokenKindString
		}
	case '*':
		tok.kind = l.compoundToken(tokenKindStar, tokenKindDoubleStar, '*')
	case '[':
		tok.kind = tokenKindOpenBracket
	case ']':
		tok.kind = tokenKindCloseBracket
	case '(':
		tok.kind = tokenKindOpenParen
	case ')':
		tok.kind = tokenKindCloseParen
	default:
		if r >= '0' && r <= '9' {
			next, w := l.peek()
			if next == '.' {
				l.readOffset += w
				tok.kind = tokenKindIndex
			} else {
				tok.kind = l.stringToken()
			}
		} else {
			tok.kind = l.stringToken()
		}
	}

	tok.end = l.readOffset
	tok.lexeme = l.source[tok.start:tok.end]

	return tok
}

func (l *lexer) stringToken() tokenKind {
	for !l.isEOF() {
		next, w := l.peek()
		if _, exist := tokenDelLookup[next]; exist {
			break
		}

		l.readOffset += w
	}

	return tokenKindString
}

func (l *lexer) compoundToken(single, compound tokenKind, predicate rune) tokenKind {
	if l.isEOF() {
		return single
	}

	var kind tokenKind

	next, w := l.peek()
	if next == predicate {
		l.readOffset += w
		kind = compound
	} else {
		kind = single
	}

	return kind
}

// Any call to peek before a eof check is a idiotic mistake
// NOTE(nico): returns the width of the rune so we don't have to
// recompute anything
func (l *lexer) peek() (rune, int) {
	l.offset = l.readOffset
	r, w := rune(l.source[l.readOffset]), 1

	switch {
	case r == 0:
	case r >= utf8.RuneSelf:
		// NOTE(nico): This shouldn't allocate but we aren't sure 100% and it's up to
		// the compiler to be nice
		r, w = utf8.DecodeRune([]byte(l.source[l.readOffset:]))
	}

	return r, w
}

// Any call to advance before a eof check is a idiotic mistake
func (l *lexer) advance() rune {
	l.offset = l.readOffset
	r, w := rune(l.source[l.readOffset]), 1

	switch {
	case r == 0:
	case r >= utf8.RuneSelf:
		// NOTE(nico): This shouldn't allocate but we aren't sure 100% and it's up to
		// the compiler to be nice
		r, w = utf8.DecodeRune([]byte(l.source[l.readOffset:]))
	}

	l.readOffset += w
	return r
}

func (l *lexer) skip() {
	for !l.isEOF() {
		next, w := l.peek()
		if next != '\r' {
			break
		}

		l.readOffset += w
	}
}

func (l *lexer) isEOF() bool {
	return l.readOffset >= len(l.source)
}
