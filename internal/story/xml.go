package story

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// XML is the on-disk source format for script-source@1 (script.xml) and
// ip-source@1 (ip.xml): hierarchy elements carry their own attributes, closing
// tags name the element (line-oriented diffs), and prose blocks keep their text
// as element content. Only XML is read.

type xmlNode struct {
	name     string
	attrs    map[string]string
	text     string
	children []*xmlNode
}

// parseXMLTree builds the node tree for a story XML document: the byte-level
// fast scanner handles the canonical shapes and falls back to encoding/xml for
// anything unusual (or to report exact parse errors).
func parseXMLTree(src []byte) (*xmlNode, error) {
	if root, err := parseXMLTreeFast(src); err == nil {
		return root, nil
	}
	return parseXMLTreeSlow(src)
}

// parseXMLTreeSlow is the encoding/xml-based parser (full compatibility).
func parseXMLTreeSlow(src []byte) (*xmlNode, error) {
	dec := xml.NewDecoder(bytes.NewReader(src))
	var stack []*xmlNode
	var root *xmlNode
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("XML parse error: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			node := &xmlNode{name: t.Name.Local, attrs: map[string]string{}}
			for _, a := range t.Attr {
				if a.Name.Space != "" {
					return nil, fmt.Errorf("XML parse error: namespaced attribute %q on <%s> is not supported", a.Name.Local, t.Name.Local)
				}
				if _, dup := node.attrs[a.Name.Local]; dup {
					return nil, fmt.Errorf("XML parse error: duplicate attribute %q on <%s>", a.Name.Local, t.Name.Local)
				}
				node.attrs[a.Name.Local] = a.Value
			}
			if len(stack) == 0 {
				if root != nil {
					return nil, errors.New("XML parse error: multiple root elements")
				}
				root = node
			} else {
				parent := stack[len(stack)-1]
				parent.children = append(parent.children, node)
			}
			stack = append(stack, node)
		case xml.EndElement:
			if len(stack) == 0 {
				return nil, errors.New("XML parse error: unexpected closing tag")
			}
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(stack) == 0 {
				if strings.TrimSpace(string(t)) != "" {
					return nil, errors.New("XML parse error: text outside the root element")
				}
				continue
			}
			stack[len(stack)-1].text += string(t)
		}
	}
	if root == nil {
		return nil, errors.New("XML parse error: empty document")
	}
	return root, nil
}

// ---- parsing helpers ----

func checkXMLAttrs(n *xmlNode, allowed ...string) error {
	ok := map[string]bool{}
	for _, a := range allowed {
		ok[a] = true
	}
	for k := range n.attrs {
		if !ok[k] {
			return fmt.Errorf("<%s>: unknown attribute %q", n.name, k)
		}
	}
	return nil
}

func requireLeaf(n *xmlNode) error {
	if len(n.children) > 0 {
		return fmt.Errorf("<%s>: unexpected child element <%s>", n.name, n.children[0].name)
	}
	return nil
}

func requireContainerText(n *xmlNode) error {
	if strings.TrimSpace(n.text) != "" {
		return fmt.Errorf("<%s>: unexpected text content", n.name)
	}
	return nil
}

func xmlCSV(v string) []string {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func xmlBool(v string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "false", "0", "no", "off":
		return false, nil
	case "true", "1", "yes", "on":
		return true, nil
	}
	return false, fmt.Errorf("invalid boolean %q", v)
}

func xmlInt(v string, def int) (int, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("invalid integer %q", v)
	}
	return n, nil
}

func xmlFloat(v string) (float64, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, nil
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid number %q", v)
	}
	return f, nil
}

// ---- document parsing ----

// ParseDocumentXML parses a script-source@1 XML document.
func ParseDocumentXML(src []byte) (*Document, error) {
	root, err := parseXMLTree(src)
	if err != nil {
		return nil, err
	}
	if root.name != "script" {
		return nil, fmt.Errorf("root element is <%s>, want <script>", root.name)
	}
	if err := checkXMLAttrs(root, "version", "name", "form", "expression", "revision", "ip", "omits", "adds", "targetSeconds", "dialogueCps", "actionCps", "sceneBaseSeconds", "shotSeconds"); err != nil {
		return nil, err
	}
	if err := requireContainerText(root); err != nil {
		return nil, err
	}
	version, err := xmlInt(root.attrs["version"], SchemaVersion)
	if err != nil {
		return nil, fmt.Errorf("<script>: version: %w", err)
	}
	if version != SchemaVersion {
		return nil, fmt.Errorf("unsupported script-source version %d (want %d)", version, SchemaVersion)
	}
	revision, err := xmlInt(root.attrs["revision"], 0)
	if err != nil {
		return nil, fmt.Errorf("<script>: revision: %w", err)
	}
	doc := &Document{
		Version:    version,
		Name:       strings.TrimSpace(root.attrs["name"]),
		Form:       strings.ToLower(strings.TrimSpace(root.attrs["form"])),
		Expression: strings.TrimSpace(root.attrs["expression"]),
		Revision:   revision,
		IP:         strings.TrimSpace(root.attrs["ip"]),
		Omits:      xmlCSV(root.attrs["omits"]),
		Adds:       xmlCSV(root.attrs["adds"]),
	}
	targetSeconds, err := xmlFloat(root.attrs["targetSeconds"])
	if err != nil {
		return nil, fmt.Errorf("<script>: targetSeconds: %w", err)
	}
	doc.TargetSeconds = targetSeconds
	for _, f := range []struct {
		attr string
		dest *float64
	}{
		{"dialogueCps", &doc.DialogueCPS}, {"actionCps", &doc.ActionCPS},
		{"sceneBaseSeconds", &doc.SceneBaseSeconds}, {"shotSeconds", &doc.ShotSeconds},
	} {
		v, ferr := xmlFloat(root.attrs[f.attr])
		if ferr != nil {
			return nil, fmt.Errorf("<script>: %s: %w", f.attr, ferr)
		}
		*f.dest = v
	}
	for _, ch := range root.children {
		switch ch.name {
		case "character":
			c, err := parseXMLCharacter(ch)
			if err != nil {
				return nil, err
			}
			doc.Characters = append(doc.Characters, c)
		case "fact":
			f, err := parseXMLFact(ch)
			if err != nil {
				return nil, err
			}
			doc.Facts = append(doc.Facts, f)
		case "flag":
			fl, err := parseXMLFlag(ch)
			if err != nil {
				return nil, err
			}
			doc.Flags = append(doc.Flags, fl)
		case "knowledge":
			k, err := parseXMLKnowledge(ch)
			if err != nil {
				return nil, err
			}
			doc.Knowledge = append(doc.Knowledge, k)
		case "memory":
			m, err := parseXMLMemory(ch)
			if err != nil {
				return nil, err
			}
			doc.Memory = append(doc.Memory, m)
		case "state":
			st, err := parseXMLState(ch)
			if err != nil {
				return nil, err
			}
			doc.States = append(doc.States, st)
		case "arc":
			a, err := parseXMLArc(ch)
			if err != nil {
				return nil, err
			}
			doc.Arcs = append(doc.Arcs, a)
		case "relation":
			r, err := parseXMLRelation(ch)
			if err != nil {
				return nil, err
			}
			doc.Relations = append(doc.Relations, r)
		case "scene":
			sc, err := parseXMLScene(ch)
			if err != nil {
				return nil, err
			}
			doc.Scenes = append(doc.Scenes, sc)
		default:
			return nil, fmt.Errorf("<script>: unknown element <%s>", ch.name)
		}
	}
	doc.normalize()
	return doc, nil
}

func parseXMLCharacter(n *xmlNode) (Character, error) {
	var c Character
	if err := checkXMLAttrs(n, "id", "name", "goal", "voice", "notes", "want", "need", "lie", "truth", "wound"); err != nil {
		return c, err
	}
	if err := requireLeaf(n); err != nil {
		return c, err
	}
	if err := requireContainerText(n); err != nil {
		return c, err
	}
	c.ID = strings.TrimSpace(n.attrs["id"])
	c.Name = strings.TrimSpace(n.attrs["name"])
	c.Goal = strings.TrimSpace(n.attrs["goal"])
	c.Voice = strings.TrimSpace(n.attrs["voice"])
	c.Notes = strings.TrimSpace(n.attrs["notes"])
	c.Want = strings.TrimSpace(n.attrs["want"])
	c.Need = strings.TrimSpace(n.attrs["need"])
	c.Lie = strings.TrimSpace(n.attrs["lie"])
	c.Truth = strings.TrimSpace(n.attrs["truth"])
	c.Wound = strings.TrimSpace(n.attrs["wound"])
	return c, nil
}

func parseXMLFact(n *xmlNode) (Fact, error) {
	var f Fact
	if err := checkXMLAttrs(n, "id", "public"); err != nil {
		return f, err
	}
	if err := requireLeaf(n); err != nil {
		return f, err
	}
	f.ID = strings.TrimSpace(n.attrs["id"])
	f.Text = strings.TrimSpace(n.text)
	pub, err := xmlBool(n.attrs["public"])
	if err != nil {
		return f, fmt.Errorf("<fact>: public: %w", err)
	}
	f.Public = pub
	return f, nil
}

func parseXMLFlag(n *xmlNode) (Flag, error) {
	var f Flag
	if err := checkXMLAttrs(n, "id", "desc", "initial"); err != nil {
		return f, err
	}
	if err := requireLeaf(n); err != nil {
		return f, err
	}
	if err := requireContainerText(n); err != nil {
		return f, err
	}
	f.ID = strings.TrimSpace(n.attrs["id"])
	f.Desc = strings.TrimSpace(n.attrs["desc"])
	init, err := xmlBool(n.attrs["initial"])
	if err != nil {
		return f, fmt.Errorf("<flag>: initial: %w", err)
	}
	f.Initial = init
	return f, nil
}

func parseXMLKnowledge(n *xmlNode) (Knowledge, error) {
	var k Knowledge
	if err := checkXMLAttrs(n, "character", "fact", "at", "via", "belief"); err != nil {
		return k, err
	}
	if err := requireLeaf(n); err != nil {
		return k, err
	}
	if err := requireContainerText(n); err != nil {
		return k, err
	}
	k.Character = strings.TrimSpace(n.attrs["character"])
	k.Fact = strings.TrimSpace(n.attrs["fact"])
	k.At = strings.TrimSpace(n.attrs["at"])
	k.Via = strings.TrimSpace(n.attrs["via"])
	k.Belief = strings.TrimSpace(n.attrs["belief"])
	return k, nil
}

func parseXMLMemory(n *xmlNode) (Memory, error) {
	var m Memory
	if err := checkXMLAttrs(n, "character", "at", "feeling", "salience", "distortion", "event", "via"); err != nil {
		return m, err
	}
	if err := requireLeaf(n); err != nil {
		return m, err
	}
	m.Character = strings.TrimSpace(n.attrs["character"])
	m.At = strings.TrimSpace(n.attrs["at"])
	m.Text = strings.TrimSpace(n.text)
	m.Feeling = strings.TrimSpace(n.attrs["feeling"])
	m.Distortion = strings.TrimSpace(n.attrs["distortion"])
	m.Event = strings.TrimSpace(n.attrs["event"])
	m.Via = strings.TrimSpace(n.attrs["via"])
	sal, err := xmlFloat(n.attrs["salience"])
	if err != nil {
		return m, fmt.Errorf("<memory>: salience: %w", err)
	}
	m.Salience = sal
	return m, nil
}

func parseXMLState(n *xmlNode) (State, error) {
	var st State
	if err := checkXMLAttrs(n, "character", "at", "goal", "mask", "tension"); err != nil {
		return st, err
	}
	if err := requireLeaf(n); err != nil {
		return st, err
	}
	if err := requireContainerText(n); err != nil {
		return st, err
	}
	st.Character = strings.TrimSpace(n.attrs["character"])
	st.At = strings.TrimSpace(n.attrs["at"])
	st.Goal = strings.TrimSpace(n.attrs["goal"])
	st.Mask = strings.TrimSpace(n.attrs["mask"])
	st.Tension = strings.TrimSpace(n.attrs["tension"])
	return st, nil
}

func parseXMLArc(n *xmlNode) (Arc, error) {
	var a Arc
	if err := checkXMLAttrs(n, "id", "character", "from", "to", "want", "need", "lie", "truth", "turns"); err != nil {
		return a, err
	}
	if err := requireLeaf(n); err != nil {
		return a, err
	}
	if err := requireContainerText(n); err != nil {
		return a, err
	}
	a.ID = strings.TrimSpace(n.attrs["id"])
	a.Character = strings.TrimSpace(n.attrs["character"])
	a.From = strings.TrimSpace(n.attrs["from"])
	a.To = strings.TrimSpace(n.attrs["to"])
	a.Want = strings.TrimSpace(n.attrs["want"])
	a.Need = strings.TrimSpace(n.attrs["need"])
	a.Lie = strings.TrimSpace(n.attrs["lie"])
	a.Truth = strings.TrimSpace(n.attrs["truth"])
	a.Turns = xmlCSV(n.attrs["turns"])
	return a, nil
}

func parseXMLRelation(n *xmlNode) (Relation, error) {
	var r Relation
	if err := checkXMLAttrs(n, "from", "to", "at", "kind", "stance"); err != nil {
		return r, err
	}
	if err := requireLeaf(n); err != nil {
		return r, err
	}
	if err := requireContainerText(n); err != nil {
		return r, err
	}
	r.From = strings.TrimSpace(n.attrs["from"])
	r.To = strings.TrimSpace(n.attrs["to"])
	r.At = strings.TrimSpace(n.attrs["at"])
	r.Kind = strings.TrimSpace(n.attrs["kind"])
	r.Stance = strings.TrimSpace(n.attrs["stance"])
	return r, nil
}

func parseXMLScene(n *xmlNode) (Scene, error) {
	var sc Scene
	if err := checkXMLAttrs(n, "id", "intExt", "location", "timeOfDay", "pov", "storyTime", "characters", "notes", "goal", "conflict", "outcome", "valueShift", "targetSeconds"); err != nil {
		return sc, err
	}
	if err := requireContainerText(n); err != nil {
		return sc, err
	}
	sc.ID = strings.TrimSpace(n.attrs["id"])
	sc.IntExt = strings.TrimSpace(n.attrs["intExt"])
	sc.Location = strings.TrimSpace(n.attrs["location"])
	sc.TimeOfDay = strings.TrimSpace(n.attrs["timeOfDay"])
	sc.POV = strings.TrimSpace(n.attrs["pov"])
	sc.StoryTime = strings.TrimSpace(n.attrs["storyTime"])
	sc.Characters = xmlCSV(n.attrs["characters"])
	sc.Notes = strings.TrimSpace(n.attrs["notes"])
	sc.Goal = strings.TrimSpace(n.attrs["goal"])
	sc.Conflict = strings.TrimSpace(n.attrs["conflict"])
	sc.Outcome = strings.TrimSpace(n.attrs["outcome"])
	sc.ValueShift = strings.TrimSpace(n.attrs["valueShift"])
	ts, err := xmlFloat(n.attrs["targetSeconds"])
	if err != nil {
		return sc, fmt.Errorf("<scene %s>: targetSeconds: %w", sc.ID, err)
	}
	sc.TargetSeconds = ts
	for _, ch := range n.children {
		if ch.name != "beat" {
			return sc, fmt.Errorf("<scene %s>: unknown element <%s>", sc.ID, ch.name)
		}
		b, err := parseXMLBeat(ch)
		if err != nil {
			return sc, err
		}
		sc.Beats = append(sc.Beats, b)
	}
	return sc, nil
}

func parseXMLBeat(n *xmlNode) (Beat, error) {
	var b Beat
	if err := checkXMLAttrs(n, "id", "role", "summary", "device", "payoff", "tags", "covers", "characters", "when", "sets", "clears"); err != nil {
		return b, err
	}
	if err := requireContainerText(n); err != nil {
		return b, err
	}
	b.ID = strings.TrimSpace(n.attrs["id"])
	b.Role = strings.TrimSpace(n.attrs["role"])
	b.Summary = strings.TrimSpace(n.attrs["summary"])
	b.Device = strings.TrimSpace(n.attrs["device"])
	b.Payoff = strings.TrimSpace(n.attrs["payoff"])
	b.Tags = xmlCSV(n.attrs["tags"])
	b.Covers = xmlCSV(n.attrs["covers"])
	b.Characters = xmlCSV(n.attrs["characters"])
	b.When = xmlCSV(n.attrs["when"])
	b.Sets = xmlCSV(n.attrs["sets"])
	b.Clears = xmlCSV(n.attrs["clears"])
	for _, ch := range n.children {
		blk, err := parseXMLBlock(ch)
		if err != nil {
			return b, fmt.Errorf("<beat %s>: %w", b.ID, err)
		}
		b.Blocks = append(b.Blocks, blk)
	}
	return b, nil
}

func parseXMLBlock(n *xmlNode) (Block, error) {
	var blk Block
	switch n.name {
	case KindProse, KindAction, KindDialogue, KindShot, KindTransition, KindNote:
		blk.Kind = n.name
	default:
		return blk, fmt.Errorf("unknown block element <%s> (want prose|action|dialogue|shot|transition|note)", n.name)
	}
	allowed := []string{"id", "mentions", "reveals"}
	if n.name == KindDialogue {
		allowed = append(allowed, "character", "parenthetical", "intent")
	}
	if n.name == KindShot {
		allowed = append(allowed, "framing", "movement", "durationSec", "ref")
	}
	if err := checkXMLAttrs(n, allowed...); err != nil {
		return blk, err
	}
	if err := requireLeaf(n); err != nil {
		return blk, err
	}
	blk.ID = strings.TrimSpace(n.attrs["id"])
	blk.Mentions = xmlCSV(n.attrs["mentions"])
	blk.Reveals = xmlCSV(n.attrs["reveals"])
	blk.Text = strings.TrimSpace(n.text)
	switch n.name {
	case KindDialogue:
		blk.Character = strings.TrimSpace(n.attrs["character"])
		blk.Parenthetical = strings.TrimSpace(n.attrs["parenthetical"])
		blk.Intent = strings.TrimSpace(n.attrs["intent"])
	case KindShot:
		dur, err := xmlFloat(n.attrs["durationSec"])
		if err != nil {
			return blk, fmt.Errorf("<shot %s>: durationSec: %w", blk.ID, err)
		}
		blk.Shot = &Shot{
			Framing:  strings.TrimSpace(n.attrs["framing"]),
			Movement: strings.TrimSpace(n.attrs["movement"]),
			Duration: dur,
			Ref:      strings.TrimSpace(n.attrs["ref"]),
		}
	}
	return blk, nil
}

// ---- kernel parsing ----

// ParseKernelXML parses an ip-source@1 XML kernel.
func ParseKernelXML(src []byte) (*Kernel, error) {
	root, err := parseXMLTree(src)
	if err != nil {
		return nil, err
	}
	if root.name != "kernel" {
		return nil, fmt.Errorf("root element is <%s>, want <kernel>", root.name)
	}
	if err := checkXMLAttrs(root, "version", "name", "revision"); err != nil {
		return nil, err
	}
	if err := requireContainerText(root); err != nil {
		return nil, err
	}
	version, err := xmlInt(root.attrs["version"], KernelSchemaVersion)
	if err != nil {
		return nil, fmt.Errorf("<kernel>: version: %w", err)
	}
	if version != KernelSchemaVersion {
		return nil, fmt.Errorf("unsupported ip-source version %d (want %d)", version, KernelSchemaVersion)
	}
	revision, err := xmlInt(root.attrs["revision"], 0)
	if err != nil {
		return nil, fmt.Errorf("<kernel>: revision: %w", err)
	}
	k := &Kernel{Version: version, Name: strings.TrimSpace(root.attrs["name"]), Revision: revision}
	for _, ch := range root.children {
		switch ch.name {
		case "character":
			c, err := parseXMLCharacter(ch)
			if err != nil {
				return nil, err
			}
			k.Characters = append(k.Characters, c)
		case "fact":
			f, err := parseXMLFact(ch)
			if err != nil {
				return nil, err
			}
			k.Facts = append(k.Facts, f)
		case "event":
			ev, err := parseXMLEvent(ch)
			if err != nil {
				return nil, err
			}
			k.Events = append(k.Events, ev)
		default:
			return nil, fmt.Errorf("<kernel>: unknown element <%s>", ch.name)
		}
	}
	k.normalize()
	return k, nil
}

func parseXMLEvent(n *xmlNode) (Event, error) {
	var ev Event
	if err := checkXMLAttrs(n, "id", "title", "storyTime", "characters", "requires", "variant"); err != nil {
		return ev, err
	}
	if err := requireLeaf(n); err != nil {
		return ev, err
	}
	ev.ID = strings.TrimSpace(n.attrs["id"])
	ev.Title = strings.TrimSpace(n.attrs["title"])
	ev.Summary = strings.TrimSpace(n.text)
	ev.StoryTime = strings.TrimSpace(n.attrs["storyTime"])
	ev.Characters = xmlCSV(n.attrs["characters"])
	ev.Requires = xmlCSV(n.attrs["requires"])
	variant, err := xmlBool(n.attrs["variant"])
	if err != nil {
		return ev, fmt.Errorf("<event %s>: variant: %w", ev.ID, err)
	}
	ev.Variant = variant
	return ev, nil
}

// ---- printing ----

var xmlTextEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
var xmlAttrEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "\n", "&#10;", "\r", "&#13;", "\t", "&#9;")

func xmlEscapeText(s string) string { return xmlTextEscaper.Replace(s) }
func xmlEscapeAttr(s string) string { return xmlAttrEscaper.Replace(s) }

type attrBuf struct{ parts []string }

func (b *attrBuf) add(k, v string) {
	if v != "" {
		b.parts = append(b.parts, k+`="`+xmlEscapeAttr(v)+`"`)
	}
}

func (b *attrBuf) addAlways(k, v string) {
	b.parts = append(b.parts, k+`="`+xmlEscapeAttr(v)+`"`)
}

func (b *attrBuf) addCSV(k string, list []string) {
	if len(list) > 0 {
		b.add(k, strings.Join(list, ","))
	}
}

func (b *attrBuf) addBool(k string, v bool) {
	if v {
		b.parts = append(b.parts, k+`="true"`)
	}
}

func (b *attrBuf) addFloat(k string, v float64) {
	if v > 0 {
		b.add(k, strconv.FormatFloat(v, 'f', -1, 64))
	}
}

func (b *attrBuf) String() string {
	if len(b.parts) == 0 {
		return ""
	}
	return " " + strings.Join(b.parts, " ")
}

func printXMLLeaf(b *strings.Builder, indent, name string, attrs string, text string) {
	if text == "" {
		fmt.Fprintf(b, "%s<%s%s/>\n", indent, name, attrs)
		return
	}
	fmt.Fprintf(b, "%s<%s%s>%s</%s>\n", indent, name, attrs, xmlEscapeText(text), name)
}

func xmlCharacterAttrs(c *Character) string {
	var a attrBuf
	a.add("id", c.ID)
	a.add("name", c.Name)
	a.add("goal", c.Goal)
	a.add("voice", c.Voice)
	a.add("notes", c.Notes)
	a.add("want", c.Want)
	a.add("need", c.Need)
	a.add("lie", c.Lie)
	a.add("truth", c.Truth)
	a.add("wound", c.Wound)
	return a.String()
}

func xmlFactAttrs(f *Fact) string {
	var a attrBuf
	a.add("id", f.ID)
	a.addBool("public", f.Public)
	return a.String()
}

func xmlBlockAttrs(blk *Block) string {
	var a attrBuf
	a.add("id", blk.ID)
	switch blk.Kind {
	case KindDialogue:
		a.add("character", blk.Character)
		a.add("parenthetical", blk.Parenthetical)
		a.add("intent", blk.Intent)
	case KindShot:
		if blk.Shot != nil {
			a.add("framing", blk.Shot.Framing)
			a.add("movement", blk.Shot.Movement)
			a.addFloat("durationSec", blk.Shot.Duration)
			a.add("ref", blk.Shot.Ref)
		}
	}
	a.addCSV("mentions", blk.Mentions)
	a.addCSV("reveals", blk.Reveals)
	return a.String()
}

// PrintXML renders a script-source@1 document as canonical XML (script.xml).
// Attribute order and element order follow the struct order, so the output is
// deterministic and line diffs stay small.
func PrintXML(doc *Document) string {
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	var root attrBuf
	root.addAlways("version", strconv.Itoa(SchemaVersion))
	root.add("name", doc.Name)
	form := doc.Form
	if form == "" {
		form = doc.FormOrDefault()
	}
	root.add("form", form)
	root.addAlways("revision", strconv.Itoa(doc.Revision))
	root.add("expression", doc.Expression)
	root.add("ip", doc.IP)
	root.addCSV("omits", doc.Omits)
	root.addCSV("adds", doc.Adds)
	root.addFloat("targetSeconds", doc.TargetSeconds)
	root.addFloat("dialogueCps", doc.DialogueCPS)
	root.addFloat("actionCps", doc.ActionCPS)
	root.addFloat("sceneBaseSeconds", doc.SceneBaseSeconds)
	root.addFloat("shotSeconds", doc.ShotSeconds)
	fmt.Fprintf(&b, "<script%s>\n", root.String())
	for i := range doc.Characters {
		c := &doc.Characters[i]
		printXMLLeaf(&b, "  ", "character", xmlCharacterAttrs(c), "")
	}
	for i := range doc.Facts {
		f := &doc.Facts[i]
		printXMLLeaf(&b, "  ", "fact", xmlFactAttrs(f), f.Text)
	}
	for i := range doc.Flags {
		f := &doc.Flags[i]
		var a attrBuf
		a.add("id", f.ID)
		a.add("desc", f.Desc)
		a.addBool("initial", f.Initial)
		printXMLLeaf(&b, "  ", "flag", a.String(), "")
	}
	for i := range doc.Knowledge {
		k := &doc.Knowledge[i]
		var a attrBuf
		a.add("character", k.Character)
		a.add("fact", k.Fact)
		a.add("at", k.At)
		a.add("via", k.Via)
		a.add("belief", k.Belief)
		printXMLLeaf(&b, "  ", "knowledge", a.String(), "")
	}
	for i := range doc.Memory {
		m := &doc.Memory[i]
		var a attrBuf
		a.add("character", m.Character)
		a.add("at", m.At)
		a.add("feeling", m.Feeling)
		a.addFloat("salience", m.Salience)
		a.add("distortion", m.Distortion)
		a.add("event", m.Event)
		a.add("via", m.Via)
		printXMLLeaf(&b, "  ", "memory", a.String(), m.Text)
	}
	for i := range doc.States {
		st := &doc.States[i]
		var a attrBuf
		a.add("character", st.Character)
		a.add("at", st.At)
		a.add("goal", st.Goal)
		a.add("mask", st.Mask)
		a.add("tension", st.Tension)
		printXMLLeaf(&b, "  ", "state", a.String(), "")
	}
	for i := range doc.Arcs {
		arc := &doc.Arcs[i]
		var a attrBuf
		a.add("id", arc.ID)
		a.add("character", arc.Character)
		a.add("from", arc.From)
		a.add("to", arc.To)
		a.add("want", arc.Want)
		a.add("need", arc.Need)
		a.add("lie", arc.Lie)
		a.add("truth", arc.Truth)
		a.addCSV("turns", arc.Turns)
		printXMLLeaf(&b, "  ", "arc", a.String(), "")
	}
	for i := range doc.Relations {
		r := &doc.Relations[i]
		var a attrBuf
		a.add("from", r.From)
		a.add("to", r.To)
		a.add("at", r.At)
		a.add("kind", r.Kind)
		a.add("stance", r.Stance)
		printXMLLeaf(&b, "  ", "relation", a.String(), "")
	}
	for si := range doc.Scenes {
		sc := &doc.Scenes[si]
		var a attrBuf
		a.add("id", sc.ID)
		a.add("intExt", sc.IntExt)
		a.add("location", sc.Location)
		a.add("timeOfDay", sc.TimeOfDay)
		a.add("pov", sc.POV)
		a.add("storyTime", sc.StoryTime)
		a.addCSV("characters", sc.Characters)
		a.add("notes", sc.Notes)
		a.add("goal", sc.Goal)
		a.add("conflict", sc.Conflict)
		a.add("outcome", sc.Outcome)
		a.add("valueShift", sc.ValueShift)
		a.addFloat("targetSeconds", sc.TargetSeconds)
		fmt.Fprintf(&b, "  <scene%s>\n", a.String())
		for bi := range sc.Beats {
			beat := &sc.Beats[bi]
			var ba attrBuf
			ba.add("id", beat.ID)
			ba.add("role", beat.Role)
			ba.add("summary", beat.Summary)
			ba.add("device", beat.Device)
			ba.add("payoff", beat.Payoff)
			ba.addCSV("tags", beat.Tags)
			ba.addCSV("covers", beat.Covers)
			ba.addCSV("characters", beat.Characters)
			ba.addCSV("when", beat.When)
			ba.addCSV("sets", beat.Sets)
			ba.addCSV("clears", beat.Clears)
			if len(beat.Blocks) == 0 {
				fmt.Fprintf(&b, "    <beat%s/>\n", ba.String())
				continue
			}
			fmt.Fprintf(&b, "    <beat%s>\n", ba.String())
			for ki := range beat.Blocks {
				blk := &beat.Blocks[ki]
				printXMLLeaf(&b, "      ", blk.Kind, xmlBlockAttrs(blk), blk.Text)
			}
			b.WriteString("    </beat>\n")
		}
		b.WriteString("  </scene>\n")
	}
	b.WriteString("</script>\n")
	return b.String()
}

// PrintKernelXML renders an ip-source@1 kernel as canonical XML (ip.xml).
func PrintKernelXML(k *Kernel) string {
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	var root attrBuf
	root.addAlways("version", strconv.Itoa(KernelSchemaVersion))
	root.add("name", k.Name)
	root.addAlways("revision", strconv.Itoa(k.Revision))
	fmt.Fprintf(&b, "<kernel%s>\n", root.String())
	for i := range k.Characters {
		c := &k.Characters[i]
		printXMLLeaf(&b, "  ", "character", xmlCharacterAttrs(c), "")
	}
	for i := range k.Facts {
		f := &k.Facts[i]
		printXMLLeaf(&b, "  ", "fact", xmlFactAttrs(f), f.Text)
	}
	for i := range k.Events {
		ev := &k.Events[i]
		var a attrBuf
		a.add("id", ev.ID)
		a.add("title", ev.Title)
		a.add("storyTime", ev.StoryTime)
		a.addCSV("characters", ev.Characters)
		a.addCSV("requires", ev.Requires)
		a.addBool("variant", ev.Variant)
		printXMLLeaf(&b, "  ", "event", a.String(), ev.Summary)
	}
	b.WriteString("</kernel>\n")
	return b.String()
}
