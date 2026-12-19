package timeline

// Summary is the JSON view of a timeline document used by the MCP tool and
// the local daemon (state / WebUI): settings, revision and every clip and
// overlay with the id edit ops address.
type Summary struct {
	Width    int              `json:"width"`
	Height   int              `json:"height"`
	FPS      float64          `json:"fps"`
	Revision int              `json:"revision"`
	Duration float64          `json:"duration"`
	Tracks   []TrackSummary   `json:"tracks"`
	Clips    []ClipSummary    `json:"clips"`
	Overlays []OverlaySummary `json:"overlays"`
}

// TrackSummary is one track row.
type TrackSummary struct {
	Kind     string `json:"kind"`
	Name     string `json:"name,omitempty"`
	Clips    int    `json:"clips"`
	Overlays int    `json:"overlays"`
	Hidden   bool   `json:"hidden,omitempty"`
}

// ClipSummary is one clip row (id is what ops address).
type ClipSummary struct {
	ID    string  `json:"id"`
	Src   string  `json:"src"`
	At    float64 `json:"at"`
	In    float64 `json:"in,omitempty"`
	For   float64 `json:"for"`
	Track int     `json:"track"`
}

// OverlaySummary is one overlay row.
type OverlaySummary struct {
	ID    string  `json:"id"`
	Kind  string  `json:"kind"`
	Text  string  `json:"text,omitempty"`
	At    float64 `json:"at"`
	For   float64 `json:"for"`
	Track int     `json:"track"`
}

// Summary projects the document for state answers.
func (d *Document) Summary() Summary {
	s := Summary{
		Width:    d.Width,
		Height:   d.Height,
		FPS:      d.FPS,
		Revision: d.Revision,
		Duration: d.Duration(),
		Tracks:   make([]TrackSummary, 0, len(d.Tracks)),
		Clips:    make([]ClipSummary, 0),
		Overlays: make([]OverlaySummary, 0),
	}
	for ti, t := range d.Tracks {
		s.Tracks = append(s.Tracks, TrackSummary{Kind: t.Kind, Name: t.Name, Clips: len(t.Clips), Overlays: len(t.Overlays), Hidden: t.Hidden})
		for _, c := range t.Clips {
			s.Clips = append(s.Clips, ClipSummary{ID: c.ID, Src: c.Src, At: c.At, In: c.In, For: c.For, Track: ti})
		}
		for _, o := range t.Overlays {
			s.Overlays = append(s.Overlays, OverlaySummary{ID: o.ID, Kind: o.Kind, Text: o.Text, At: o.At, For: o.For, Track: ti})
		}
	}
	return s
}
