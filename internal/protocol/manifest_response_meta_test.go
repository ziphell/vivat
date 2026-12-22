package protocol

import (
	"context"
	"testing"
)

func TestManifestResponseKeepsTrackTypeAndSourceSubtitles(t *testing.T) {
	manifest := []byte(`{
		"apiVersion":"yingce.plugin/v1",
		"id":"audio-tracks","version":"1.0.0","name":"Audio Tracks","author":"Test","documentation":"# Tracks",
		"contributes":{"providers":[{
			"id":"audio-tracks","label":"Audio Tracks","capabilities":["audio"],"scopes":["user.custom-channel"],
			"create":{"method":"POST","path":"/tracks"},
			"response":{
				"status":{"$ref":"response.status"},
				"audios":{"$ref":"response.content.audios"},
				"subtitles":{"$ref":"response.content.subtitles"},
				"subtitlesSource":{"$ref":"response.content.subtitles_source"}
			}
		}]}
	}`)
	adapter, err := LoadManifest(manifest)
	if err != nil {
		t.Fatal(err)
	}
	created, err := adapter.ParseCreate(context.Background(), []byte(`{
		"status":"succeeded",
		"content":{
			"audios":[
				{"url":"https://cdn.example/speaker.mp3","type":"speaker","metadata":{"description":"host voice"}},
				{"url":"https://cdn.example/bgm.mp3","metadata":{"type":"bgm","description":"background"}}
			],
			"subtitles":[{"url":"https://cdn.example/translated.srt"}],
			"subtitles_source":[{"url":"https://cdn.example/source.srt"}]
		}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if created.Status != StatusSucceeded || created.Result == nil {
		t.Fatalf("created = %+v", created)
	}
	res := created.Result
	if len(res.Audios) != 2 {
		t.Fatalf("audios = %+v", res.Audios)
	}
	if res.Audios[0].Metadata["type"] != "speaker" || res.Audios[0].Metadata["description"] != "host voice" {
		t.Fatalf("top-level metadata not kept: %+v", res.Audios[0].Metadata)
	}
	if res.Audios[1].Metadata["type"] != "bgm" || res.Audios[1].Metadata["description"] != "background" {
		t.Fatalf("nested metadata not kept: %+v", res.Audios[1].Metadata)
	}
	if len(res.Subtitles) != 1 || res.Subtitles[0].URL != "https://cdn.example/translated.srt" {
		t.Fatalf("subtitles = %+v", res.Subtitles)
	}
	if len(res.SubtitlesSource) != 1 || res.SubtitlesSource[0].URL != "https://cdn.example/source.srt" {
		t.Fatalf("subtitlesSource = %+v", res.SubtitlesSource)
	}
}
