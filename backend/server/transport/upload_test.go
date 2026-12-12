package transport

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"reflect"
	"testing"

	"baboreborn/backend/gameconfig"
	"baboreborn/backend/server/match"
)

func TestUploadProtocolContract(t *testing.T) {
	// The browser writes the same frames in frontend/tests/network/upload.test.ts.
	data, err := os.ReadFile(fmt.Sprintf("testdata/v%d-upload.json", gameconfig.ProtocolVersion))
	if err != nil {
		t.Fatal(err)
	}
	var fixtures []struct {
		Message Message
		Wire    []byte
	}
	if err := json.Unmarshal(data, &fixtures); err != nil {
		t.Fatal(err)
	}
	for _, f := range fixtures {
		msg, err := decodeUpload(f.Wire)
		if err != nil || !reflect.DeepEqual(msg, f.Message) {
			t.Fatalf("decoded %#v, want %#v, err %v", msg, f.Message, err)
		}
		for i := range f.Wire {
			if _, err := decodeUpload(f.Wire[:i]); err == nil {
				t.Fatalf("accepted %s truncated at byte %d", msg.Type, i)
			}
		}
		if _, err := decodeUpload(append(f.Wire, 0)); err == nil {
			t.Fatalf("accepted trailing byte in %s", msg.Type)
		}
	}
}

func TestUploadRejectsMalformedFrames(t *testing.T) {
	const version = gameconfig.ProtocolVersion
	// One command at rest with no actions or view.
	valid := append([]byte{version, uploadInput, 1, 1, 1, 1, 0, 0, 1, 1}, make([]byte, 16)...)
	if _, err := decodeUpload(valid); err != nil {
		t.Fatal(err)
	}
	change := func(index int, value byte) []byte {
		data := append([]byte{}, valid...)
		data[index] = value
		return data
	}
	nonfinite := change(7, 0)
	binary.LittleEndian.PutUint64(nonfinite[10:], math.Float64bits(math.NaN()))
	for name, data := range map[string][]byte{
		"unknown kind":    change(1, 3),
		"unknown flags":   change(7, 32),
		"unknown axis":    change(8, 4),
		"missing view":    change(7, 16),
		"nonfinite aim":   nonfinite,
		"empty batch":     {version, uploadInput, 1, 0},
		"oversized batch": {version, uploadInput, 1, match.MaxInputBatch + 1},
		"unsafe sequence": append(binary.AppendUvarint([]byte{version, uploadReceipt, 1}, 1<<53), 0, 1, 'a'),
		"invalid UTF-8":   {version, uploadReceipt, 1, 1, 0, 1, 0xff},
	} {
		if _, err := decodeUpload(data); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}
