package transport

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"

	"baboreborn/backend/gameconfig"
)

// Save actual state deliveries and WebSocket byte counts for reproducible
// cross-version comparisons. This observer never changes the published bytes.
func TestSnapshotPrecisionCorpus(t *testing.T) {
	dir := os.Getenv("PRECISION_CORPUS")
	if dir == "" {
		t.Skip("set PRECISION_CORPUS to export the current protocol deliveries")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(dir, "manifest.json")
	requireNewCorpusPath(t, manifestPath)
	var created []string
	t.Cleanup(func() {
		if t.Failed() {
			for _, path := range created {
				if err := os.Remove(path); err != nil {
					t.Error(err)
				}
			}
		}
	})
	var manifest []any
	for _, mapName := range []string{"yard", "crossing", "cryo-lab"} {
		scenarios := []string{"mixed"}
		if mapName == "yard" {
			scenarios = []string{"devices", "grenades", "pickups", "rockets", "molotov", "mixed", "ctf"}
		}
		for _, scenario := range scenarios {
			if !t.Run(mapName+"/"+scenario, func(t *testing.T) {
				name := mapName + "-" + scenario + ".pbstream"
				path := filepath.Join(dir, name)
				requireNewCorpusPath(t, path)
				var corpus []byte
				frames := 0
				result := measureReplication(t, scenario, 1, true, mapName, func(frame []byte) {
					corpus = protowire.AppendBytes(corpus, frame)
					frames++
				})
				if frames != 900 {
					t.Fatalf("expected 900 state deliveries, got %d", frames)
				}
				writeCorpusFile(t, path, corpus)
				created = append(created, path)
				digest := sha256.Sum256(corpus)
				manifest = append(manifest, map[string]any{"file": name, "sha256": hex.EncodeToString(digest[:]), "frames": frames, "map": mapName, "replay": result})
			}) {
				return
			}
		}
	}
	if len(manifest) == 0 {
		return // A go test subtest filter selected no scenarios.
	}
	data, err := json.MarshalIndent(map[string]any{"protocol": gameconfig.ProtocolVersion, "players": 16, "recipient": 1, "simulatedSeconds": 30, "results": manifest}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeCorpusFile(t, manifestPath, append(data, '\n'))
}

func requireNewCorpusPath(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); err == nil {
		t.Fatalf("refusing to overwrite corpus %s", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}

func writeCorpusFile(t *testing.T, path string, data []byte) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.Write(data)
	if err := errors.Join(err, f.Close()); err != nil {
		t.Fatal(errors.Join(err, os.Remove(path)))
	}
	t.Logf("wrote %s", path)
}
