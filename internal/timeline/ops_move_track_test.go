package timeline

import "testing"

func TestMoveClipToTrack(t *testing.T) {
	doc := &Document{Width: 320, Height: 180, FPS: 30, Revision: 1, Tracks: []Track{
		{ID: "video-1", Kind: "video", Clips: []Clip{
			{ID: "c1", Src: "a.png", At: 0, For: 2},
			{ID: "c2", Src: "b.png", At: 4, For: 1},
		}},
		{ID: "video-2", Kind: "video", Clips: []Clip{{ID: "c3", Src: "c.png", At: 1, For: 1}}},
		{ID: "caption-1", Kind: "caption"},
		{ID: "audio-1", Kind: "audio"},
	}}
	next, _, err := Apply(doc, []Op{{"op": "move_clip", "id": "c1", "at": 2.5, "trackId": "video-2"}})
	if err != nil {
		t.Fatalf("move_clip trackId: %v", err)
	}
	if len(next.Tracks[0].Clips) != 1 || next.Tracks[0].Clips[0].ID != "c2" {
		t.Fatalf("source track clips = %+v", next.Tracks[0].Clips)
	}
	if len(next.Tracks[1].Clips) != 2 || next.Tracks[1].Clips[0].ID != "c3" || next.Tracks[1].Clips[1].ID != "c1" {
		t.Fatalf("destination track clips = %+v", next.Tracks[1].Clips)
	}
	if next.Tracks[1].Clips[1].At != 2.5 {
		t.Fatalf("moved at = %v", next.Tracks[1].Clips[1].At)
	}
	// incompatible destinations are refused
	for _, trackID := range []string{"audio-1", "caption-1"} {
		if _, _, err := Apply(doc, []Op{{"op": "move_clip", "id": "c1", "at": 2, "trackId": trackID}}); err == nil {
			t.Fatalf("move to %s should fail", trackID)
		}
	}
	// moving within the same track only updates at
	same, _, err := Apply(doc, []Op{{"op": "move_clip", "id": "c1", "at": 3, "trackId": "video-1"}})
	if err != nil || len(same.Tracks[0].Clips) != 2 || same.Tracks[0].Clips[0].At != 3 {
		t.Fatalf("same-track move = %+v, %v", same, err)
	}
}
