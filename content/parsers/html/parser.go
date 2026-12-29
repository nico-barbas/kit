package html

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/nico-barbas/kit/content"
	"golang.org/x/net/html"
)

// Dumb stupid version
func Parse(source string) ([]content.ContentNode, error) {
	fmt.Println(source)

	doc, err := html.Parse(strings.NewReader(source))
	if err != nil {
		return nil, err
	}

	nodes, err := parseChildren(doc)
	if err != nil {
		return nil, err
	}

	return nodes, nil
}

func parseChildren(n *html.Node) ([]content.ContentNode, error) {
	var nodes []content.ContentNode

	current := n.FirstChild
	for current != nil {
		node, err := parseNode(current)
		if err != nil {
			// recover
			return nil, err
		}

		nodes = append(nodes, node)
		current = current.NextSibling
	}

	return nodes, nil
}

func parseNode(n *html.Node) (content.ContentNode, error) {
	var result content.ContentNode

	switch n.Type {
	case html.DocumentNode:
		result.Flags |= content.ContentFlagList

		children, err := parseChildren(n)
		if err != nil {
			return content.ContentNode{}, err
		}

		result.Children = children
	case html.ElementNode:
		result.Flags |= content.ContentFlagList

		switch n.Data {
		case "a":
			result.Flags = content.ContentFlagURL
		case "strong":
			result.Flags |= content.ContentFlagStrong
		case "html", "head":
		default:
			if len(n.Data) > 0 && n.Data[0] == 'h' {
				result.Flags |= content.ContentFlagHeading
				level, err := strconv.Atoi(n.Data[1:])
				if err != nil {
					// recover
					return result, err
				}

				result.Level = level
			}
		}

		children, err := parseChildren(n)
		if err != nil {
			return content.ContentNode{}, err
		}

		result.Children = children
	case html.TextNode:
		// result.Kind = content.ContentNodeKindText
		result.Text = n.Data
	}

	return result, nil
}
