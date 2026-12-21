package protocol

import (
	"reflect"
	"testing"
)

func TestProviderReferenceInputsAndAudioOperationsDecode(t *testing.T) {
	raw := []byte(`{
  "apiVersion": "yingce.plugin/v2",
  "id": "meta-fields",
  "name": "Meta Fields",
  "version": "1.0.0",
  "contributes": {
    "providers": [{
      "id": "meta-fields-chat",
      "label": "Meta Fields Chat",
      "capabilities": ["text"],
      "scopes": ["user.custom-channel"],
      "baseUrl": "https://example.com/api",
      "referenceInputs": ["image", "video", "audio"],
      "audioOperations": ["separate", "dubbing", "reference_video"],
      "create": {"method": "POST", "path": "/v1/chat/completions", "contentType": "application/json", "body": {}},
      "response": {"textPaths": ["choices.0.message.content"]}
    }]
  }
}`)
	adapters, err := LoadInstalledProviders(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(adapters) != 1 {
		t.Fatalf("adapters = %d", len(adapters))
	}
	md := adapters[0].Metadata()
	if want := []string{"image", "video", "audio"}; !reflect.DeepEqual(md.ReferenceInputs, want) {
		t.Fatalf("referenceInputs = %v, want %v", md.ReferenceInputs, want)
	}
	if want := []string{"separate", "dubbing", "reference_video"}; !reflect.DeepEqual(md.AudioOperations, want) {
		t.Fatalf("audioOperations = %v, want %v", md.AudioOperations, want)
	}
}
