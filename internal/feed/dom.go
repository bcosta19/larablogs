package feed

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"

	"golang.org/x/net/html/charset"
)

// node is a minimal XML DOM: just what the parser needs from PHP's DOMDocument.
type node struct {
	name     xml.Name // Space holds the namespace URI ("" when none)
	attrs    []xml.Attr
	children []*node
	parent   *node
	text     string
	isText   bool
}

const xmlNamespace = "http://www.w3.org/XML/1998/namespace"

// parseXML builds the tree. Like libxml's loadXML (without RECOVER), any well-formedness error
// fails the whole document.
func parseXML(data []byte) (*node, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true
	dec.CharsetReader = charset.NewReaderLabel

	var root, cur *node
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &node{name: t.Name, attrs: t.Attr, parent: cur}
			if cur == nil {
				if root != nil {
					return nil, errors.New("multiple root elements")
				}
				root = n
			} else {
				cur.children = append(cur.children, n)
			}
			cur = n
		case xml.EndElement:
			if cur == nil {
				return nil, errors.New("unexpected end element")
			}
			cur = cur.parent
		case xml.CharData:
			if cur == nil {
				if len(bytes.TrimSpace(t)) > 0 {
					return nil, errors.New("text outside the root element")
				}
				continue
			}
			cur.children = append(cur.children, &node{text: string(t), isText: true, parent: cur})
		}
	}
	if root == nil || cur != nil {
		return nil, errors.New("document has no complete root element")
	}
	return root, nil
}

func (n *node) element() bool { return n != nil && !n.isText }

// textContent concatenates all descendant text, as DOMNode::textContent does.
func (n *node) textContent() string {
	if n == nil {
		return ""
	}
	if n.isText {
		return n.text
	}
	var sb strings.Builder
	var walk func(*node)
	walk = func(m *node) {
		for _, c := range m.children {
			if c.isText {
				sb.WriteString(c.text)
			} else {
				walk(c)
			}
		}
	}
	walk(n)
	return sb.String()
}

// attr returns an attribute without namespace, "" when missing (DOMElement::getAttribute).
func (n *node) attr(local string) string {
	for _, a := range n.attrs {
		if a.Name.Space == "" && a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

// attrNS returns a namespaced attribute and whether it exists (hasAttributeNS/getAttributeNS).
func (n *node) attrNS(space, local string) (string, bool) {
	for _, a := range n.attrs {
		if a.Name.Space == space && a.Name.Local == local {
			return a.Value, true
		}
	}
	return "", false
}

// child returns the first child element with this local name in the parent's namespace.
func (n *node) child(local string) *node {
	for _, c := range n.children {
		if c.element() && c.name.Local == local && c.name.Space == n.name.Space {
			return c
		}
	}
	return nil
}

// firstDescendantNS returns the first descendant (document order) with this namespace and name.
func (n *node) firstDescendantNS(space, local string) *node {
	for _, c := range n.children {
		if !c.element() {
			continue
		}
		if c.name.Space == space && c.name.Local == local {
			return c
		}
		if d := c.firstDescendantNS(space, local); d != nil {
			return d
		}
	}
	return nil
}
