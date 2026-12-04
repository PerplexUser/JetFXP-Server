package ipc

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"testing"
)

func TestSharedGoldenRequest(t *testing.T) {
	raw, err := os.ReadFile("../../../schemas/fixtures/request.json")
	if err != nil {
		t.Fatal(err)
	}
	var request Request
	if err := json.Unmarshal(raw, &request); err != nil {
		t.Fatal(err)
	}
	var frame bytes.Buffer
	if err := Write(&frame, request); err != nil {
		t.Fatal(err)
	}
	var restored Request
	if err := Read(&frame, &restored); err != nil {
		t.Fatal(err)
	}
	if restored.Version != 1 || restored.ID != "golden-1" || restored.Method != "GetStatus" || string(restored.Payload) != "{}" {
		t.Fatal(restored)
	}
}

func TestFramingAndBounds(t *testing.T) {
	r := Request{Version: 1, ID: "contract-1", Method: "GetStatus"}
	var b bytes.Buffer
	if e := Write(&b, r); e != nil {
		t.Fatal(e)
	}
	var got Request
	if e := Read(&b, &got); e != nil || got.ID != r.ID {
		t.Fatal(e, got)
	}
	for _, n := range []uint32{0, MaxFrame + 1, 0xffffffff} {
		b.Reset()
		binary.Write(&b, binary.LittleEndian, n)
		if Read(&b, &got) == nil {
			t.Fatal("oversize frame")
		}
	}
}
