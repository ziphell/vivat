package story

func cpStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, len(in))
	copy(out, in)
	return out
}

// clone returns a deep copy of the document for Apply's copy-on-write batch:
// empty slices become nil (as omitempty would drop them), the derived Carry /
// SeriesScope / idSet are dropped, and every slice (and Block.Shot) is copied
// so the input document is untouched. It is a plain struct copy — no
// serialization.
func (d *Document) clone() *Document {
	if d == nil {
		return nil
	}
	n := *d
	n.Carry = nil
	n.SeriesScope = nil
	n.idSet = nil
	n.Characters = nil
	if len(d.Characters) > 0 {
		n.Characters = append([]Character(nil), d.Characters...)
	}
	n.Facts = nil
	if len(d.Facts) > 0 {
		n.Facts = append([]Fact(nil), d.Facts...)
	}
	n.Flags = nil
	if len(d.Flags) > 0 {
		n.Flags = append([]Flag(nil), d.Flags...)
	}
	n.Knowledge = nil
	if len(d.Knowledge) > 0 {
		n.Knowledge = append([]Knowledge(nil), d.Knowledge...)
	}
	n.Memory = nil
	if len(d.Memory) > 0 {
		n.Memory = append([]Memory(nil), d.Memory...)
	}
	n.States = nil
	if len(d.States) > 0 {
		n.States = append([]State(nil), d.States...)
	}
	n.Arcs = nil
	if len(d.Arcs) > 0 {
		n.Arcs = make([]Arc, len(d.Arcs))
		for i := range d.Arcs {
			a := d.Arcs[i]
			a.Turns = cpStrings(a.Turns)
			n.Arcs[i] = a
		}
	}
	n.Relations = nil
	if len(d.Relations) > 0 {
		n.Relations = append([]Relation(nil), d.Relations...)
	}
	n.Omits = cpStrings(d.Omits)
	n.Adds = cpStrings(d.Adds)
	n.KernelFacts = nil
	if len(d.KernelFacts) > 0 {
		n.KernelFacts = append([]Fact(nil), d.KernelFacts...)
	}
	n.Scenes = make([]Scene, len(d.Scenes))
	for i := range d.Scenes {
		sc := d.Scenes[i]
		sc.Characters = cpStrings(sc.Characters)
		beats := make([]Beat, len(sc.Beats))
		for bi := range sc.Beats {
			b := sc.Beats[bi]
			b.Tags = cpStrings(b.Tags)
			b.Covers = cpStrings(b.Covers)
			b.Characters = cpStrings(b.Characters)
			b.When = cpStrings(b.When)
			b.Sets = cpStrings(b.Sets)
			b.Clears = cpStrings(b.Clears)
			blocks := make([]Block, len(b.Blocks))
			for ki := range b.Blocks {
				blk := b.Blocks[ki]
				blk.Mentions = cpStrings(blk.Mentions)
				blk.Reveals = cpStrings(blk.Reveals)
				if blk.Shot != nil {
					s := *blk.Shot
					blk.Shot = &s
				}
				blocks[ki] = blk
			}
			b.Blocks = blocks
			beats[bi] = b
		}
		sc.Beats = beats
		n.Scenes[i] = sc
	}
	return &n
}

// clone returns a deep copy of the kernel for ApplyKernel's copy-on-write
// batch (Characters / Facts are value structs; Event slices are copied).
func (k *Kernel) clone() *Kernel {
	if k == nil {
		return nil
	}
	n := *k
	n.Characters = nil
	if len(k.Characters) > 0 {
		n.Characters = append([]Character(nil), k.Characters...)
	}
	n.Facts = nil
	if len(k.Facts) > 0 {
		n.Facts = append([]Fact(nil), k.Facts...)
	}
	n.Events = nil
	if len(k.Events) > 0 {
		n.Events = make([]Event, len(k.Events))
		for i := range k.Events {
			e := k.Events[i]
			e.Characters = cpStrings(e.Characters)
			e.Requires = cpStrings(e.Requires)
			n.Events[i] = e
		}
	}
	return &n
}

// clone returns a deep copy of the series manifest for ApplySeries's
// copy-on-write batch.
func (s *Series) clone() *Series {
	if s == nil {
		return nil
	}
	n := *s
	n.Episodes = nil
	if len(s.Episodes) > 0 {
		n.Episodes = append([]SeriesEpisode(nil), s.Episodes...)
	}
	return &n
}
