package story

import (
	"bytes"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"
)

// errXMLFastFallback signals that the fast scanner met a construct it does not
// handle (comments, CDATA, single quotes, namespaces, malformed markup, …):
// the caller then re-parses with encoding/xml for full compatibility and exact
// error messages.
var errXMLFastFallback = errors.New("xml: fast-path fallback")

// parseXMLTreeFast is a byte-level scanner for the restricted XML the story
// family reads and writes (elements, double-quoted attributes, text, the XML
// prolog). It builds the same *xmlNode tree as the encoding/xml-based parser
// without the per-token decoder overhead, which is what makes loading a
// multi-megabyte script.xml fast. Any construct it does not recognise returns
// errXMLFastFallback and the slow parser takes over.
func parseXMLTreeFast(src []byte) (*xmlNode, error) {
	n := len(src)
	i := 0
	// UTF-8 BOM
	if n >= 3 && src[0] == 0xEF && src[1] == 0xBB && src[2] == 0xBF {
		i = 3
	}
	if i >= n {
		return nil, errXMLFastFallback
	}
	skipWS := func() {
		for i < n {
			switch src[i] {
			case ' ', '\t', '\n', '\r':
				i++
			default:
				return
			}
		}
	}
	// readName reads an ASCII XML name; namespaces / non-ASCII names fall back.
	readName := func() (string, bool) {
		start := i
		for i < n {
			c := src[i]
			if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '/' || c == '>' || c == '=' {
				break
			}
			if c == '<' || c == ':' || c == '"' || c == '\'' || c == '&' || c >= 0x80 {
				return "", false
			}
			i++
		}
		if i == start {
			return "", false
		}
		return string(src[start:i]), true
	}
	var stack []*xmlNode
	var root *xmlNode
	for i < n {
		// character data up to the next tag
		start := i
		for i < n && src[i] != '<' {
			i++
		}
		if i > start {
			text, terr := decodeXMLChars(src[start:i])
			if terr != nil {
				return nil, errXMLFastFallback
			}
			if len(stack) == 0 {
				if strings.TrimSpace(text) != "" {
					return nil, errXMLFastFallback
				}
			} else {
				stack[len(stack)-1].text += text
			}
		}
		if i >= n {
			break
		}
		// src[i] == '<'
		if i+1 >= n {
			return nil, errXMLFastFallback
		}
		switch src[i+1] {
		case '?':
			j := bytes.Index(src[i+2:], []byte("?>"))
			if j < 0 {
				return nil, errXMLFastFallback
			}
			i += 2 + j + 2
			continue
		case '!', '<', '>':
			return nil, errXMLFastFallback
		case '/':
			i += 2
			name, ok := readName()
			if !ok {
				return nil, errXMLFastFallback
			}
			skipWS()
			if i >= n || src[i] != '>' {
				return nil, errXMLFastFallback
			}
			i++
			if len(stack) == 0 || stack[len(stack)-1].name != name {
				return nil, errXMLFastFallback
			}
			stack = stack[:len(stack)-1]
			continue
		}
		// start tag
		i++
		name, ok := readName()
		if !ok {
			return nil, errXMLFastFallback
		}
		node := &xmlNode{name: name, attrs: map[string]string{}}
		selfClosed := false
		for {
			skipWS()
			if i >= n {
				return nil, errXMLFastFallback
			}
			c := src[i]
			if c == '>' {
				i++
				break
			}
			if c == '/' {
				if i+1 >= n || src[i+1] != '>' {
					return nil, errXMLFastFallback
				}
				i += 2
				selfClosed = true
				break
			}
			aname, ok := readName()
			if !ok {
				return nil, errXMLFastFallback
			}
			skipWS()
			if i >= n || src[i] != '=' {
				return nil, errXMLFastFallback
			}
			i++
			skipWS()
			if i >= n || src[i] != '"' {
				return nil, errXMLFastFallback
			}
			i++
			vstart := i
			for i < n && src[i] != '"' {
				i++
			}
			if i >= n {
				return nil, errXMLFastFallback
			}
			val, verr := decodeXMLChars(src[vstart:i])
			if verr != nil {
				return nil, errXMLFastFallback
			}
			if _, dup := node.attrs[aname]; dup {
				return nil, errXMLFastFallback
			}
			node.attrs[aname] = val
			i++
		}
		if len(stack) == 0 {
			if root != nil {
				return nil, errXMLFastFallback
			}
			root = node
		} else {
			parent := stack[len(stack)-1]
			parent.children = append(parent.children, node)
		}
		if !selfClosed {
			stack = append(stack, node)
		}
	}
	if root == nil || len(stack) != 0 {
		return nil, errXMLFastFallback
	}
	return root, nil
}

// decodeXMLChars normalizes CRLF / CR to LF and decodes the predefined
// entities and numeric character references. Unknown entities fall back.
func decodeXMLChars(b []byte) (string, error) {
	if bytes.IndexByte(b, '&') < 0 && bytes.IndexByte(b, '\r') < 0 && utf8.Valid(b) {
		return string(b), nil
	}
	var out strings.Builder
	out.Grow(len(b))
	for i := 0; i < len(b); {
		c := b[i]
		switch c {
		case '\r':
			if i+1 < len(b) && b[i+1] == '\n' {
				i++
			}
			out.WriteByte('\n')
			i++
		case '&':
			semi := bytes.IndexByte(b[i:], ';')
			if semi < 0 || semi > 12 {
				return "", errXMLFastFallback
			}
			ent := string(b[i+1 : i+semi])
			switch ent {
			case "amp":
				out.WriteByte('&')
			case "lt":
				out.WriteByte('<')
			case "gt":
				out.WriteByte('>')
			case "quot":
				out.WriteByte('"')
			case "apos":
				out.WriteByte('\'')
			default:
				if !strings.HasPrefix(ent, "#") {
					return "", errXMLFastFallback
				}
				cp := 0
				if len(ent) > 1 && (ent[1] == 'x' || ent[1] == 'X') {
					v, err := strconv.ParseInt(ent[2:], 16, 32)
					if err != nil || v < 0 {
						return "", errXMLFastFallback
					}
					cp = int(v)
				} else {
					v, err := strconv.Atoi(ent[1:])
					if err != nil || v < 0 {
						return "", errXMLFastFallback
					}
					cp = v
				}
				if !utf8.ValidRune(rune(cp)) {
					return "", errXMLFastFallback
				}
				out.WriteRune(rune(cp))
			}
			i += semi + 1
		default:
			start := i
			for i < len(b) && b[i] != '&' && b[i] != '\r' {
				i++
			}
			out.Write(b[start:i])
		}
	}
	return out.String(), nil
}
