package kitdown

import (
	"errors"
	"fmt"
	"math/bits"

	"github.com/nico-barbas/kit/content"
	"github.com/nico-barbas/kit/types"
)

type (
	parser struct {
		lexer    lexer
		current  token
		previous token

		//
		containerMarkerBuf []containerMarker
	}

	// Uint8 representation but this marker enum MUST always be contained 2 bits
	containerMarker         uint8
	containerMarkerEncoding uint64
)

var (
	errInvalidLeadingToken            = errors.New("invalid leading token")
	errInvalidContainerMarkerEncoding = errors.New("invalid container marker encoding")
	errMaxDepthReached                = errors.New("max depth reached")
)

var (
	delimiterLookup = [tokenKind_MAX]struct {
		associatedFlags content.ContentFlags
	}{
		tokenKindStar:       {content.ContentFlags(content.ContentFlagItalic)},
		tokenKindDoubleStar: {content.ContentFlags(content.ContentFlagStrong)},
	}
)

const (
	delimiterMask tokenBitmask = 1<<tokenKindStar | 1<<tokenKindDoubleStar
	listMask      tokenBitmask = 1 << tokenKindDash
)

const (
	containerMarkerInvalid containerMarker = iota
	containerMarkerQuote
	containerMarkerUnorderedList
	containerMarkerOrderedList
	containerMarker_MAX
)

const containerMarkerBitLength = 2
const containerMaxDepth = 32

// NOTE(nico): poor man's static assert
// Check that the length of the enum fits inside 2 bits
const _ = uint(1<<containerMarkerBitLength) - uint(containerMarker_MAX)

// Check that the bit encoding and max depth fit inside a uint64
const _ = uint(containerMaxDepth*containerMarkerBitLength) - uint(64)

var (
	containerMarkerLookup = [tokenKind_MAX]containerMarker{
		tokenKindGreater: containerMarkerQuote,
		tokenKindDash:    containerMarkerUnorderedList,
		tokenKindIndex:   containerMarkerOrderedList,
	}
)

func Parse(source string) ([]content.ContentNode, error) {
	p := parser{
		lexer:              newLexer(source),
		containerMarkerBuf: make([]containerMarker, 0, 32),
	}

	var roots []content.ContentNode

	for {
		p.skipUntilNotAny(
			tokenBitmaskFrom(tokenKindWhitespace, tokenKindNewline),
		)

		if p.current.kind == tokenKindEOF {
			break
		}

		root, err := p.parseBlock()
		if err != nil {
			return nil, err
		}

		roots = append(roots, root)
	}

	return roots, nil
}

func (p *parser) parseBlock() (result content.ContentNode, err error) {

	switch p.current.kind {
	case tokenKindGreater, tokenKindDash, tokenKindIndex:
		return p.parseContainerBlock()
	default:
		return p.parseLeafBlock()
	}
}

func (p *parser) parseContainerBlock() (result content.ContentNode, err error) {
	marker := containerMarkerLookup[p.current.kind]
	if marker == containerMarkerInvalid {
		return content.ContentNode{}, fmt.Errorf(
			"%w: expected one of > | - | 1.", errInvalidLeadingToken,
		)
	}

	if next := p.peekToken(); next.kind != tokenKindWhitespace {
		return p.parseParagraph(content.ContentFlagsNone)
	}
	p.consumeToken()

	if err := p.pushContainerMarker(containerMarkerQuote); err != nil {
		return content.ContentNode{}, err
	}
	defer p.popContainerMarker()

	encoding := p.packContainerMarkerEncoding()

	switch p.previous.kind {
	case tokenKindGreater:
		return p.parseBlockquote(encoding)
	case tokenKindDash:
		return p.parseUnorderedList(0)
	case tokenKindIndex:
		return p.parseOrderedList()
	}

	// Unreachable, but the compiler can't verify it
	return content.ContentNode{}, fmt.Errorf(
		"%w: expected one of > | - | 1.", errInvalidLeadingToken,
	)
}

func (p *parser) parseBlockquote(
	encoding containerMarkerEncoding,
) (result content.ContentNode, err error) {
	result.Kind = content.ContentNodeKindBlockContainer

	p.consumeToken()
	for {
		if p.current.kind == tokenKindEOF {
			break
		}

		node, err := p.parseBlock()
		if err != nil {
			return content.ContentNode{}, err
		}

		result.Children = append(result.Children, node)

		next := p.peekToken()
		if next.kind == tokenKindNewline || next.kind == tokenKindEOF {
			break
		}

		// NOTE(nico): cheap rejection check without consuming tokens that do not belong
		// to this container
		nextLineEncoding := p.peekContainerMarkerEncoding()
		if nextLineEncoding < encoding {
			break
		}

		if err := p.consumeContainerMarkerTokens(encoding); err != nil {
			return content.ContentNode{}, err
		}
	}

	return result, nil
}

func (p *parser) parseUnorderedList(markerCol int) (content.ContentNode, error) {
	return content.ContentNode{}, errors.New("unsupported")
	// 	checkListStartMarker := func(c, n token) bool {
	// 		return tokenBitmaskFrom(c.kind)&listMask != 0 && n.kind == tokenKindWhitespace
	// 	}

	// 	list := content.ContentNode{
	// 		Kind:  content.ContentNodeKindBlock,
	// 		Flags: content.ContentFlags(content.ContentFlagList),
	// 	}

	// loop:
	// 	for {
	// 		next := p.peekToken()

	// 		if !checkListStartMarker(p.current, next) {
	// 			break loop
	// 		}

	// 		p.skipUntilNotAny(tokenBitmaskFrom(tokenKindWhitespace))

	// 		item, err := p.parseInline(tokenBitmaskFrom(tokenKindNewline))
	// 		if err != nil {
	// 			return content.ContentNode{}, nil
	// 		}
	// 		list.Children = append(list.Children, item)

	// 		nextMarkerCol := p.countUntilNotAny(tokenBitmaskFrom(tokenKindWhitespace))

	// 		if nextMarkerCol > markerCol {
	// 			next := p.peekToken()

	// 			if checkListStartMarker(p.current, next) {
	// 				subList, err := p.parseList(nextMarkerCol)
	// 				if err != nil {
	// 					return content.ContentNode{}, err
	// 				}

	// 				// NOTE(nico): not sure about this one
	// 				item.Children = append(item.Children, subList)
	// 			}
	// 		} else if nextMarkerCol < markerCol {
	// 			break loop
	// 		}
	// 	}

	// return list, nil
}

func (p *parser) parseOrderedList() (result content.ContentNode, err error) {
	return content.ContentNode{}, errors.New("unsupported")
}

func (p *parser) parseLeafBlock() (result content.ContentNode, err error) {
	switch p.current.kind {
	case tokenKindPound:
		return p.parseHeading()
	default:
		return p.parseParagraph(content.ContentFlagsNone)
	}
}

func (p *parser) parseHeading() (result content.ContentNode, err error) {
	isHeading := false
	flags := content.ContentFlagsNone
	level := 1

	_p := *p
	for p.current.kind != tokenKindEOF {
		next := p.peekToken()

		if next.kind != tokenKindPound {
			if next.kind == tokenKindWhitespace {
				isHeading = true
				flags |= content.ContentFlagHeading
			} else {
				*p = _p
			}
			break
		}

		level += 1
	}

	result, err = p.parseParagraph(flags)
	if err != nil {
		return content.ContentNode{}, err
	}

	if isHeading {
		result.Level = level
	}

	return result, nil
}

func (p *parser) parseParagraph(
	optionalFlags content.ContentFlags,
) (result content.ContentNode, err error) {
	span, err := p.parseInlineSpan(types.None[tokenKind](), content.ContentFlagsNone)
	if err != nil {
		return content.ContentNode{}, err
	}

	result = content.ContentNode{
		Kind:     content.ContentNodeKindBlockLeaf,
		Flags:    optionalFlags,
		Children: []content.ContentNode{span},
	}
	return result, nil
}

// NOTE(nico): The span can be rewritten for single leaf nodes. Currently every text is wrapped
// inside a span.
func (p *parser) parseInlineSpan(
	delimiter types.Option[tokenKind],
	flags content.ContentFlags,
) (result content.ContentNode, err error) {
	span := content.ContentNode{
		Kind:  content.ContentNodeKindInlineSpan,
		Flags: flags,
	}

	del, some := delimiter.Get()
	start := p.current.start
	end := p.current.end

loop:
	for {
		if some && p.current.kind == del {
			break
		}

		switch p.current.kind {
		case tokenKindEOF, tokenKindNewline:
			break loop
		default:
			if tokenBitmaskFrom(p.current.kind)&delimiterMask != 0 {
				span.Children = append(span.Children, content.ContentNode{
					Kind: content.ContentNodeKindInlineText,
					Text: p.lexer.source[start:p.current.start],
				})

				p.consumeToken()
				node, err := p.parseInlineSpan(
					types.Some(p.current.kind),
					delimiterLookup[p.previous.kind].associatedFlags,
				)
				if err != nil {
					return content.ContentNode{}, err
				}

				span.Children = append(span.Children, node)
				p.consumeToken()
				start = p.current.end
			}

			end = p.current.end
		}

		p.consumeToken()
	}

	if some && p.current.kind != del {
		return content.ContentNode{}, fmt.Errorf("unterminated delimiter: %v", del)
	}

	span.Children = append(span.Children, content.ContentNode{
		Kind: content.ContentNodeKindInlineText,
		Text: p.lexer.source[start:end],
	})

	result = span
	if len(span.Children) == 1 {
		result = span.Children[0]
		result.Flags = span.Flags
	}

	return result, nil
}

//-----------------------------Helpers------------------------------//

func (p *parser) setLexer(l lexer) {
	p.lexer = l
}

func (p *parser) consumeToken() token {
	p.previous = p.current
	p.current = p.lexer.nextToken()
	return p.current
}

func (p *parser) peekToken() token {
	l := p.lexer
	defer p.setLexer(l)
	return p.lexer.nextToken()
}

func (p *parser) skipUntilNotAny(mask tokenBitmask) {
	for {
		next := p.consumeToken()
		if tokenBitmaskFrom(next.kind)&mask == 0 || next.kind == tokenKindEOF {
			break
		}
	}
}

func (p *parser) countUntilNotAny(mask tokenBitmask) (count int) {
	for tokenBitmaskFrom(p.current.kind)&mask != 0 {
		p.consumeToken()
		count += 1
	}

	return count
}

func (p *parser) pushContainerMarker(m containerMarker) error {
	if len(p.containerMarkerBuf) >= containerMaxDepth {
		return errMaxDepthReached
	}

	p.containerMarkerBuf = append(p.containerMarkerBuf, m)
	return nil
}

func (p *parser) popContainerMarker() {
	if len(p.containerMarkerBuf) == 0 {
		return
	}

	p.containerMarkerBuf = p.containerMarkerBuf[:len(p.containerMarkerBuf)-1]
}

func (p *parser) packContainerMarkerEncoding() containerMarkerEncoding {
	result := uint64(0)
	for _, marker := range p.containerMarkerBuf {
		result = (result << containerMarkerBitLength) | uint64(marker)
	}

	return containerMarkerEncoding(result)
}

func (p *parser) peekContainerMarkerEncoding() containerMarkerEncoding {
	_p := *p

	result := uint64(0)
peekLoop:
	for {
		marker := containerMarkerLookup[p.consumeToken().kind]
		if marker == containerMarkerInvalid || p.consumeToken().kind != tokenKindWhitespace {
			break peekLoop
		}

		result = (result << containerMarkerBitLength) | uint64(marker)
	}

	*p = _p
	return containerMarkerEncoding(result)
}

func (p *parser) consumeContainerMarkerTokens(expectedEncoding containerMarkerEncoding) error {
	length := (bits.Len64(uint64(expectedEncoding)) + 1) / containerMarkerBitLength

	encoding := uint64(0)
	for i := range length {
		shift := uint(length-1-i) * containerMarkerBitLength

		expected := containerMarker((expectedEncoding >> shift) & (1<<containerMarkerBitLength - 1))
		got := containerMarkerLookup[p.consumeToken().kind]
		if expected != got && p.consumeToken().kind != tokenKindWhitespace {
			// Not the clearest
			return fmt.Errorf(
				"%w: expected %b, got %b",
				errInvalidContainerMarkerEncoding,
				expectedEncoding,
				encoding,
			)
		}

		encoding = (encoding << containerMarkerBitLength) | uint64(got)
	}

	return nil
}
