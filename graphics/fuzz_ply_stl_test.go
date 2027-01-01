package graphics

import (
	"bytes"
	"encoding/binary"
	"runtime"
	"strings"
	"testing"
)

const fuzzPLY = "ply\nformat ascii 1.0\nelement vertex 3\nproperty float x\nproperty float y\nproperty float z\nelement face 1\nproperty list uchar int vertex_indices\nend_header\n0 0 0\n1 0 0\n0 1 0\n3 0 1 2\n"

const fuzzASCIISTL = "solid t\nfacet normal 0 0 1\nouter loop\nvertex 0 0 0\nvertex 1 0 0\nvertex 0 1 0\nendloop\nendfacet\nendsolid t\n"

// fuzzBinarySTL builds a binary STL whose header claims the given number of
// triangles and whose body holds the given number.
func fuzzBinarySTL(claimed uint32, held int) []byte {
	data := make([]byte, 84+held*50)
	binary.LittleEndian.PutUint32(data[80:], claimed)
	return data
}

// checkModel fails when a parser returned a model that a renderer could not
// walk safely: every face must point at vertices that exist.
func checkModel(t *testing.T, model Model3D) {
	t.Helper()
	for _, face := range model.Faces {
		for _, index := range face {
			if index < 0 || index >= len(model.Vertices) {
				t.Fatalf("face index %d with %d vertices", index, len(model.Vertices))
			}
		}
	}
}

// FuzzParsePLY checks that no input makes ParsePLY panic or return a face that
// points outside its vertices.
func FuzzParsePLY(f *testing.F) {
	f.Add([]byte(fuzzPLY))
	f.Add([]byte(strings.Replace(fuzzPLY, "element vertex 3", "element vertex 10000000", 1)))
	f.Add([]byte(strings.Replace(fuzzPLY, "3 0 1 2", "9223372036854775807 0 1 2", 1)))
	f.Add([]byte("ply\nformat binary_little_endian 1.0\nend_header\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		model, err := ParsePLY(bytes.NewReader(data))
		if err == nil {
			checkModel(t, model)
		}
	})
}

// FuzzParseSTL checks the same for ParseSTL, in both its binary and ASCII forms.
func FuzzParseSTL(f *testing.F) {
	f.Add([]byte(fuzzASCIISTL))
	f.Add(fuzzBinarySTL(1, 1))
	f.Add(fuzzBinarySTL(2, 1))
	f.Add(fuzzBinarySTL(0xFFFFFFFF, 1))
	f.Fuzz(func(t *testing.T, data []byte) {
		model, err := ParseSTL(data)
		if err == nil {
			checkModel(t, model)
		}
	})
}

// A header is a few bytes, so the counts in it are a claim, not a size: the
// parser must not reserve room for ten million vertices because a 200 byte
// file says it has them.
func TestPLYDoesNotReserveWhatTheHeaderClaims(t *testing.T) {
	data := strings.Replace(fuzzPLY, "element vertex 3", "element vertex 10000000", 1)
	data = strings.Replace(data, "element face 1", "element face 10000000", 1)

	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, _ = ParsePLY(strings.NewReader(data))
	runtime.ReadMemStats(&after)

	if grew := after.TotalAlloc - before.TotalAlloc; grew > 1<<20 {
		t.Fatalf("a %d byte PLY made the parser allocate %d bytes", len(data), grew)
	}
}

func TestPLYFaceWithAHugeVertexCountIsAnError(t *testing.T) {
	data := strings.Replace(fuzzPLY, "3 0 1 2", "9223372036854775807 0 1 2", 1)
	if _, err := ParsePLY(strings.NewReader(data)); err == nil {
		t.Fatal("expected an error for a face that claims more indices than its line holds")
	}
}
