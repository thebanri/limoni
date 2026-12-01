package graphics

import (
	"bytes"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

//go:embed duck.glb
var embeddedDuckGLB []byte

// LoadModel loads a 3D model from disk, automatically detecting the format
// (.glb, .gltf, .obj, .stl, .ply) by file extension or content magic headers.
func LoadModel(path string) (Model3D, error) {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".glb":
		return LoadGLB(path)
	case ".gltf":
		return LoadGLTF(path)
	case ".obj":
		return LoadOBJ(path)
	case ".stl":
		return LoadSTL(path)
	case ".ply":
		return LoadPLY(path)
	}

	// Fallback to inspecting initial file bytes
	data, err := os.ReadFile(path)
	if err != nil {
		return Model3D{}, err
	}

	if len(data) >= 4 && string(data[:4]) == "glTF" {
		return ParseGLB(data)
	}
	if bytes.HasPrefix(data, []byte("ply")) {
		return ParsePLY(bytes.NewReader(data))
	}
	if bytes.HasPrefix(data, []byte("solid")) || (len(data) >= 84 && !bytes.Contains(data[:80], []byte{0})) {
		if model, err := ParseSTL(data); err == nil && len(model.Vertices) > 0 {
			return model, nil
		}
	}
	if strings.Contains(string(data[:min(len(data), 512)]), "v ") {
		return ParseOBJ(bytes.NewReader(data))
	}

	return Model3D{}, fmt.Errorf("unknown or unsupported 3D model format for %q", path)
}

// NewDuck creates the canonical high-resolution 3D rubber duck model (Khronos Duck.glb)
// with vibrant yellow body, bright orange beak, and black eyes.
func NewDuck() Model3D {
	model, err := ParseGLB(embeddedDuckGLB)
	if err != nil {
		// The file is built in; TestNewDuck parses it.
		panic("graphics: the built-in duck does not parse: " + err.Error())
	}
	model.Name = "Duck"
	model.Normalize(2.0)
	return model
}
