package graphics

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/thebanri/limoni/core/cell"
)

func floats(fs ...float32) []byte {
	var b bytes.Buffer
	for _, f := range fs {
		_ = binary.Write(&b, binary.LittleEndian, f)
	}
	return b.Bytes()
}

// A text glTF whose buffer and texture are files beside it: a textured
// triangle without indices takes its colour from the picture at its UVs,
// and indexed triangles in bytes and in 32-bit numbers take the material's
// base colour.
func TestLoadGLTFWithFilesTexturesAndIndices(t *testing.T) {
	dir := t.TempDir()
	tex := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for i := range tex.Pix {
		tex.Pix[i] = 255
	}
	tex.Set(0, 0, color.RGBA{200, 10, 20, 255})
	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, tex)
	if err := os.WriteFile(filepath.Join(dir, "tex.png"), pngBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	var bin bytes.Buffer
	bin.Write(floats(0, 1, 0, -1, -1, 0, 1, -1, 0))                // 0: positions, 36 bytes
	bin.Write(floats(0, 0, 0, 0, 0, 0))                            // 36: UVs at the red corner, 24 bytes
	bin.Write([]byte{0, 1, 2, 0})                                  // 60: byte indices
	_ = binary.Write(&bin, binary.LittleEndian, []uint32{2, 1, 0}) // 64: 32-bit indices
	if err := os.WriteFile(filepath.Join(dir, "tri.bin"), bin.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	ip := func(i int) *int { return &i }
	doc := gltfJSON{
		Meshes: []gltfMesh{{Primitives: []gltfPrimitive{
			{Attributes: map[string]int{"POSITION": 0, "TEXCOORD_0": 1}, Material: ip(0)},
			{Attributes: map[string]int{"POSITION": 0}, Indices: ip(2), Material: ip(1)},
			{Attributes: map[string]int{"POSITION": 0}, Indices: ip(3), Material: ip(1)},
			{Attributes: map[string]int{"NORMAL": 0}}, // no positions: skipped
		}}},
		Accessors: []gltfAccessor{
			{BufferView: ip(0), ComponentType: compTypeFloat, Count: 3, Type: "VEC3"},
			{BufferView: ip(1), ComponentType: compTypeFloat, Count: 3, Type: "VEC2"},
			{BufferView: ip(2), ComponentType: compTypeUnsignedByte, Count: 3, Type: "SCALAR"},
			{BufferView: ip(3), ComponentType: compTypeUnsignedInt, Count: 3, Type: "SCALAR"},
		},
		BufferViews: []gltfBufferView{
			{Buffer: 0, ByteLength: 36}, {Buffer: 0, ByteOffset: 36, ByteLength: 24},
			{Buffer: 0, ByteOffset: 60, ByteLength: 3}, {Buffer: 0, ByteOffset: 64, ByteLength: 12},
		},
		Buffers: []gltfBuffer{{ByteLength: bin.Len(), URI: "tri.bin"}},
		Materials: []gltfMaterial{
			{PbrMetallicRoughness: &gltfPbrMetallicRoughness{BaseColorTexture: &gltfTextureInfo{Index: 0}}},
			{PbrMetallicRoughness: &gltfPbrMetallicRoughness{BaseColorFactor: []float64{0, 1, 0, 1}}},
		},
		Textures: []gltfTexture{{Source: ip(0)}},
		Images:   []gltfImage{{URI: "tex.png"}},
	}
	body, _ := json.Marshal(doc)
	model, err := LoadGLTF(writeFile(t, dir, "m.gltf", string(body)))
	if err != nil {
		t.Fatal(err)
	}
	if len(model.Faces) != 3 || len(model.Vertices) != 9 {
		t.Fatalf("%d faces, %d vertices; want 3 and 9", len(model.Faces), len(model.Vertices))
	}
	if model.FaceColors[0] != cell.NewColorRGB(200, 10, 20) {
		r, g, b := model.FaceColors[0].RGB()
		t.Fatalf("textured face %d,%d,%d, want the red texel", r, g, b)
	}
	if model.FaceColors[1] != cell.NewColorRGB(0, 255, 0) || model.FaceColors[2] != cell.NewColorRGB(0, 255, 0) {
		t.Fatal("indexed faces did not take the base colour")
	}
	if model.Faces[2][0] != 6+2 {
		t.Fatalf("32-bit indices: face %v", model.Faces[2])
	}
	if model.Texture == nil || model.FaceUVs[0][0] != 0 || model.FaceUVs[1][0] != -1 {
		t.Fatalf("texture %v, face UVs %v", model.Texture != nil, model.FaceUVs)
	}
}

// What is wrong with a broken glTF is said, not drawn.
func TestLoadGLTFErrors(t *testing.T) {
	dir := t.TempDir()
	ip := func(i int) *int { return &i }
	tri := "data:application/octet-stream;base64,AAAAAAAAgD8AAAAAAACAvwAAgL8AAAAAAACAPwAAgL8AAAAA"
	base := func() gltfJSON {
		return gltfJSON{
			Meshes:      []gltfMesh{{Primitives: []gltfPrimitive{{Attributes: map[string]int{"POSITION": 0}}}}},
			Accessors:   []gltfAccessor{{BufferView: ip(0), ComponentType: compTypeFloat, Count: 3, Type: "VEC3"}},
			BufferViews: []gltfBufferView{{Buffer: 0, ByteLength: 36}},
			Buffers:     []gltfBuffer{{ByteLength: 36, URI: tri}},
		}
	}
	if _, err := LoadGLTF(writeFile(t, dir, "ok.gltf", mustJSON(t, base()))); err != nil {
		t.Fatalf("the base document does not load: %v", err)
	}
	cases := []struct {
		name, want string
		edit       func(*gltfJSON)
	}{
		{"no comma", "invalid data URI", func(d *gltfJSON) { d.Buffers[0].URI = "data:nothing" }},
		{"bad base64", "decode base64", func(d *gltfJSON) { d.Buffers[0].URI = "data:x,!!!" }},
		{"missing file", "read glTF buffer", func(d *gltfJSON) { d.Buffers[0].URI = "gone.bin" }},
		{"accessor out of range", "accessor index", func(d *gltfJSON) { d.Meshes[0].Primitives[0].Attributes["POSITION"] = 5 }},
		{"no buffer view", "no bufferView", func(d *gltfJSON) { d.Accessors[0].BufferView = nil }},
		{"view out of range", "bufferView index", func(d *gltfJSON) { d.Accessors[0].BufferView = ip(4) }},
		{"buffer out of range", "buffer index", func(d *gltfJSON) { d.BufferViews[0].Buffer = 3 }},
		{"offset past the end", "offset out of range", func(d *gltfJSON) { d.BufferViews[0].ByteOffset = 400 }},
		{"no vertices", "no vertices", func(d *gltfJSON) { d.Meshes = nil }},
	}
	for _, c := range cases {
		d := base()
		c.edit(&d)
		_, err := LoadGLTF(writeFile(t, dir, "bad.gltf", mustJSON(t, d)))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want an error saying %q", c.name, err, c.want)
		}
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
