package graphics

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"math"
	"runtime"
	"testing"
)

const fuzzOBJ = `# square
v -1 -1 0
v 1 -1 0
v 1 1 0
v -1 1 0
f 1/1/1 2/2/1 3/3/1 4/4/1
`

const fuzzOBJTextured = `mtllib cube.mtl
usemtl red
vt 0 0
vt 1 0
vt 0 1
v 0 0 0
v 1 0 0
v 0 1 0
f 1/1 2/2 3/3
`

const fuzzOBJNegative = `v 0 0 0
v 1 0 0
v 0 1 0
f -3 -2 -1
`

func intPtr(v int) *int {
	return &v
}

// buildFuzzGLB assembles a valid GLB container from a glTF JSON document and a
// binary chunk, for fuzz seeds and parser regression tests.
func buildFuzzGLB(doc gltfJSON, binData []byte) []byte {
	jsonBytes, err := json.Marshal(doc)
	if err != nil {
		panic(err)
	}
	for len(jsonBytes)%4 != 0 {
		jsonBytes = append(jsonBytes, ' ')
	}
	paddedBin := append([]byte(nil), binData...)
	for len(paddedBin)%4 != 0 {
		paddedBin = append(paddedBin, 0x00)
	}

	totalLen := 12 + 8 + len(jsonBytes)
	if len(paddedBin) > 0 {
		totalLen += 8 + len(paddedBin)
	}

	var glb bytes.Buffer
	_ = binary.Write(&glb, binary.LittleEndian, uint32(glbMagic))
	_ = binary.Write(&glb, binary.LittleEndian, uint32(2))
	_ = binary.Write(&glb, binary.LittleEndian, uint32(totalLen))

	_ = binary.Write(&glb, binary.LittleEndian, uint32(len(jsonBytes)))
	_ = binary.Write(&glb, binary.LittleEndian, uint32(chunkJSON))
	glb.Write(jsonBytes)

	if len(paddedBin) > 0 {
		_ = binary.Write(&glb, binary.LittleEndian, uint32(len(paddedBin)))
		_ = binary.Write(&glb, binary.LittleEndian, uint32(chunkBIN))
		glb.Write(paddedBin)
	}

	return glb.Bytes()
}

func sampleGLBDocAndBin() (gltfJSON, []byte) {
	var bin bytes.Buffer
	for _, f := range []float32{
		0.0, 1.0, 0.0,
		-1.0, -1.0, 0.0,
		1.0, -1.0, 0.0,
	} {
		_ = binary.Write(&bin, binary.LittleEndian, f)
	}
	for _, idx := range []uint16{0, 1, 2} {
		_ = binary.Write(&bin, binary.LittleEndian, idx)
	}
	binData := bin.Bytes()

	doc := gltfJSON{
		Meshes: []gltfMesh{{
			Name: "SampleMesh",
			Primitives: []gltfPrimitive{{
				Attributes: map[string]int{"POSITION": 0},
				Indices:    intPtr(1),
			}},
		}},
		Accessors: []gltfAccessor{
			{BufferView: intPtr(0), ComponentType: compTypeFloat, Count: 3, Type: "VEC3"},
			{BufferView: intPtr(1), ComponentType: compTypeUnsignedShort, Count: 3, Type: "SCALAR"},
		},
		BufferViews: []gltfBufferView{
			{Buffer: 0, ByteOffset: 0, ByteLength: 36},
			{Buffer: 0, ByteOffset: 36, ByteLength: 6},
		},
		Buffers: []gltfBuffer{{ByteLength: len(binData)}},
	}
	return doc, binData
}

func sampleTexturedGLB() []byte {
	tex := image.NewRGBA(image.Rect(0, 0, 2, 2))
	tex.Set(0, 0, color.RGBA{R: 200, G: 10, B: 20, A: 255})
	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, tex)

	var bin bytes.Buffer
	for _, f := range []float32{0, 1, 0, -1, -1, 0, 1, -1, 0} {
		_ = binary.Write(&bin, binary.LittleEndian, f)
	}
	uvStart := bin.Len()
	for _, f := range []float32{0, 0, 1, 0, 0, 1} {
		_ = binary.Write(&bin, binary.LittleEndian, f)
	}
	imgStart := bin.Len()
	bin.Write(pngBuf.Bytes())

	doc := gltfJSON{
		Meshes: []gltfMesh{{
			Primitives: []gltfPrimitive{{
				Attributes: map[string]int{"POSITION": 0, "TEXCOORD_0": 1},
				Material:   intPtr(0),
			}},
		}},
		Accessors: []gltfAccessor{
			{BufferView: intPtr(0), ComponentType: compTypeFloat, Count: 3, Type: "VEC3"},
			{BufferView: intPtr(1), ComponentType: compTypeFloat, Count: 3, Type: "VEC2"},
		},
		BufferViews: []gltfBufferView{
			{Buffer: 0, ByteOffset: 0, ByteLength: uvStart},
			{Buffer: 0, ByteOffset: uvStart, ByteLength: imgStart - uvStart},
			{Buffer: 0, ByteOffset: imgStart, ByteLength: pngBuf.Len()},
		},
		Buffers:   []gltfBuffer{{ByteLength: bin.Len()}},
		Materials: []gltfMaterial{{PbrMetallicRoughness: &gltfPbrMetallicRoughness{BaseColorTexture: &gltfTextureInfo{Index: 0}}}},
		Textures:  []gltfTexture{{Source: intPtr(0)}},
		Images:    []gltfImage{{BufferView: intPtr(2), MimeType: "image/png"}},
	}
	return buildFuzzGLB(doc, bin.Bytes())
}

// checkModelGeometry checks that every vertex, UV, and color slice on a parsed
// Model3D stays within bounds so renderers can walk the model safely.
func checkModelGeometry(t *testing.T, model Model3D) {
	t.Helper()
	checkModel(t, model)
	if len(model.FaceUVs) > 0 && len(model.FaceUVs) != len(model.Faces) {
		t.Fatalf("FaceUVs length %d does not match Faces length %d", len(model.FaceUVs), len(model.Faces))
	}
	for fi, faceUV := range model.FaceUVs {
		if len(faceUV) != len(model.Faces[fi]) {
			t.Fatalf("FaceUVs[%d] length %d does not match Faces[%d] length %d", fi, len(faceUV), fi, len(model.Faces[fi]))
		}
		for _, uvIdx := range faceUV {
			if uvIdx != -1 && (uvIdx < 0 || uvIdx >= len(model.UVs)) {
				t.Fatalf("face UV index %d with %d UVs", uvIdx, len(model.UVs))
			}
		}
	}
	if len(model.FaceColors) > 0 && len(model.FaceColors) != len(model.Faces) {
		t.Fatalf("FaceColors length %d does not match Faces length %d", len(model.FaceColors), len(model.Faces))
	}
}

// FuzzParseOBJ checks that no input makes ParseOBJ panic or return out-of-range
// face or UV indices.
func FuzzParseOBJ(f *testing.F) {
	f.Add([]byte(fuzzOBJ))
	f.Add([]byte(fuzzOBJTextured))
	f.Add([]byte(fuzzOBJNegative))
	f.Add([]byte(cubeOBJ))
	f.Add([]byte("vt 0.5\nv 0 0 0\nv 1 0 0\nv 0 1 0\nf 1//1 2/1/1 3/-1\n"))
	f.Add([]byte("v 0 0 0\nv 1 0 0\nv 0 1 0\nf -9223372036854775808 2 3\n"))
	f.Add([]byte("vt 0 0\nv 0 0 0\nv 1 0 0\nv 0 1 0\nf 1/-9223372036854775808 2/1 3/1\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		model, err := ParseOBJ(bytes.NewReader(data))
		if err == nil {
			checkModelGeometry(t, model)
		}
	})
}

// FuzzParseGLB checks that no input makes ParseGLB panic or return out-of-range
// face or UV indices.
func FuzzParseGLB(f *testing.F) {
	doc, bin := sampleGLBDocAndBin()
	f.Add(buildFuzzGLB(doc, bin))
	f.Add(sampleTexturedGLB())

	// Byte and 32-bit indices with baseColorFactor.
	u8u32Bin := append([]byte(nil), bin[:36]...)
	u8Start := len(u8u32Bin)
	u8u32Bin = append(u8u32Bin, 0, 1, 2, 0)
	u32Start := len(u8u32Bin)
	u8u32Bin = binary.LittleEndian.AppendUint32(u8u32Bin, 2)
	u8u32Bin = binary.LittleEndian.AppendUint32(u8u32Bin, 1)
	u8u32Bin = binary.LittleEndian.AppendUint32(u8u32Bin, 0)
	u8u32Doc := gltfJSON{
		Meshes: []gltfMesh{{
			Primitives: []gltfPrimitive{
				{Attributes: map[string]int{"POSITION": 0}, Indices: intPtr(1), Material: intPtr(0)},
				{Attributes: map[string]int{"POSITION": 0}, Indices: intPtr(2), Material: intPtr(0)},
			},
		}},
		Accessors: []gltfAccessor{
			{BufferView: intPtr(0), ComponentType: compTypeFloat, Count: 3, Type: "VEC3"},
			{BufferView: intPtr(1), ComponentType: compTypeUnsignedByte, Count: 3, Type: "SCALAR"},
			{BufferView: intPtr(2), ComponentType: compTypeUnsignedInt, Count: 3, Type: "SCALAR"},
		},
		BufferViews: []gltfBufferView{
			{Buffer: 0, ByteOffset: 0, ByteLength: 36},
			{Buffer: 0, ByteOffset: u8Start, ByteLength: 3},
			{Buffer: 0, ByteOffset: u32Start, ByteLength: 12},
		},
		Buffers:   []gltfBuffer{{ByteLength: len(u8u32Bin)}},
		Materials: []gltfMaterial{{PbrMetallicRoughness: &gltfPbrMetallicRoughness{BaseColorFactor: []float64{0, 1, 0, 1}}}},
	}
	f.Add(buildFuzzGLB(u8u32Doc, u8u32Bin))

	negCountDoc, _ := sampleGLBDocAndBin()
	negCountDoc.Accessors[1].Count = -1
	f.Add(buildFuzzGLB(negCountDoc, bin))

	hugeCountDoc, _ := sampleGLBDocAndBin()
	hugeCountDoc.Accessors[1].Count = 100_000_000
	f.Add(buildFuzzGLB(hugeCountDoc, bin))

	negLenDoc, _ := sampleGLBDocAndBin()
	negLenDoc.BufferViews[0].ByteLength = -1
	f.Add(buildFuzzGLB(negLenDoc, bin))

	hugeStrideDoc, _ := sampleGLBDocAndBin()
	hugeStrideDoc.BufferViews[0].ByteStride = math.MaxInt
	f.Add(buildFuzzGLB(hugeStrideDoc, bin))

	f.Fuzz(func(t *testing.T, data []byte) {
		model, err := ParseGLB(data)
		if err == nil {
			checkModelGeometry(t, model)
		}
	})
}

func TestGLBHostileAccessorAndBufferViewFields(t *testing.T) {
	cases := []struct {
		name string
		edit func(*gltfJSON)
	}{
		{
			name: "negative index accessor count",
			edit: func(d *gltfJSON) { d.Accessors[1].Count = -1 },
		},
		{
			name: "negative position accessor count",
			edit: func(d *gltfJSON) { d.Accessors[0].Count = -1 },
		},
		{
			name: "negative bufferView byteLength",
			edit: func(d *gltfJSON) { d.BufferViews[0].ByteLength = -1 },
		},
		{
			name: "negative bufferView byteOffset",
			edit: func(d *gltfJSON) {
				d.BufferViews[0].ByteOffset = -4
				d.Accessors[0].ByteOffset = 4
			},
		},
		{
			name: "negative accessor byteOffset",
			edit: func(d *gltfJSON) {
				d.BufferViews[0].ByteOffset = 4
				d.Accessors[0].ByteOffset = -4
			},
		},
		{
			name: "negative bufferView byteStride",
			edit: func(d *gltfJSON) { d.BufferViews[0].ByteStride = -12 },
		},
		{
			name: "bufferView byteOffset plus byteLength overflow",
			edit: func(d *gltfJSON) {
				d.BufferViews[0].ByteOffset = 4
				d.BufferViews[0].ByteLength = math.MaxInt
			},
		},
		{
			name: "bufferView byteOffset plus accessor byteOffset overflow",
			edit: func(d *gltfJSON) {
				d.BufferViews[0].ByteOffset = math.MaxInt/2 + 1
				d.Accessors[0].ByteOffset = math.MaxInt/2 + 1
			},
		},
		{
			name: "position huge byteStride overflow",
			edit: func(d *gltfJSON) { d.BufferViews[0].ByteStride = math.MaxInt },
		},
		{
			name: "negative image bufferView byteLength",
			edit: func(d *gltfJSON) {
				d.BufferViews = append(d.BufferViews, gltfBufferView{Buffer: 0, ByteOffset: 4, ByteLength: -4})
				d.Images = []gltfImage{{BufferView: intPtr(len(d.BufferViews) - 1), MimeType: "image/png"}}
			},
		},
		{
			name: "image bufferView offset plus length overflow",
			edit: func(d *gltfJSON) {
				d.BufferViews = append(d.BufferViews, gltfBufferView{Buffer: 0, ByteOffset: 4, ByteLength: math.MaxInt})
				d.Images = []gltfImage{{BufferView: intPtr(len(d.BufferViews) - 1), MimeType: "image/png"}}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc, bin := sampleGLBDocAndBin()
			tc.edit(&doc)
			data := buildFuzzGLB(doc, bin)
			model, err := ParseGLB(data)
			if err == nil {
				checkModelGeometry(t, model)
			}
		})
	}
}

func TestGLBHugeUVStrideAndNaNUVsDoNotPanic(t *testing.T) {
	tex := image.NewRGBA(image.Rect(0, 0, 2, 2))
	tex.Set(0, 0, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, tex)

	var bin bytes.Buffer
	for _, f := range []float32{0, 1, 0, -1, -1, 0, 1, -1, 0} {
		_ = binary.Write(&bin, binary.LittleEndian, f)
	}
	uvStart := bin.Len()
	for _, f := range []float32{float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1)), -1e-20, 0, 0} {
		_ = binary.Write(&bin, binary.LittleEndian, f)
	}
	imgStart := bin.Len()
	bin.Write(pngBuf.Bytes())

	makeDoc := func(uvStride int) gltfJSON {
		return gltfJSON{
			Meshes: []gltfMesh{{
				Primitives: []gltfPrimitive{{
					Attributes: map[string]int{"POSITION": 0, "TEXCOORD_0": 1},
					Material:   intPtr(0),
				}},
			}},
			Accessors: []gltfAccessor{
				{BufferView: intPtr(0), ComponentType: compTypeFloat, Count: 3, Type: "VEC3"},
				{BufferView: intPtr(1), ComponentType: compTypeFloat, Count: 3, Type: "VEC2"},
			},
			BufferViews: []gltfBufferView{
				{Buffer: 0, ByteOffset: 0, ByteLength: uvStart},
				{Buffer: 0, ByteOffset: uvStart, ByteLength: imgStart - uvStart, ByteStride: uvStride},
				{Buffer: 0, ByteOffset: imgStart, ByteLength: pngBuf.Len()},
			},
			Buffers:   []gltfBuffer{{ByteLength: bin.Len()}},
			Materials: []gltfMaterial{{PbrMetallicRoughness: &gltfPbrMetallicRoughness{BaseColorTexture: &gltfTextureInfo{Index: 0}}}},
			Textures:  []gltfTexture{{Source: intPtr(0)}},
			Images:    []gltfImage{{BufferView: intPtr(2), MimeType: "image/png"}},
		}
	}

	t.Run("huge uv byteStride", func(t *testing.T) {
		model, err := ParseGLB(buildFuzzGLB(makeDoc(math.MaxInt), bin.Bytes()))
		if err == nil {
			checkModelGeometry(t, model)
		}
	})

	t.Run("non-finite UVs with texture", func(t *testing.T) {
		model, err := ParseGLB(buildFuzzGLB(makeDoc(0), bin.Bytes()))
		if err != nil {
			t.Fatalf("unexpected error for non-finite UVs: %v", err)
		}
		checkModelGeometry(t, model)
	})
}

// A small GLB whose header claims huge counts must not reserve memory for them.
func TestGLBDoesNotReserveWhatTheHeaderClaims(t *testing.T) {
	doc, bin := sampleGLBDocAndBin()
	doc.Accessors[0].Count = 100_000_000
	doc.Accessors[1].Count = 100_000_000
	data := buildFuzzGLB(doc, bin)

	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	model, err := ParseGLB(data)
	runtime.ReadMemStats(&after)

	if err == nil {
		checkModelGeometry(t, model)
	}
	if grew := after.TotalAlloc - before.TotalAlloc; grew > 1<<20 {
		t.Fatalf("a %d byte GLB made the parser allocate %d bytes", len(data), grew)
	}
}

// A tiny PNG header claiming giant dimensions inside a GLB must not exhaust
// memory during image.Decode.
func TestGLBSkipsOversizedEmbeddedImage(t *testing.T) {
	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, image.NewRGBA(image.Rect(0, 0, 1, 1)))
	rawPNG := pngBuf.Bytes()
	// Patch IHDR width and height to 10000 x 10000 and recompute its CRC so
	// image.Decode accepts the header and would allocate ~400 MB if
	// DecodeConfig is not checked first.
	binary.BigEndian.PutUint32(rawPNG[16:20], 10000)
	binary.BigEndian.PutUint32(rawPNG[20:24], 10000)
	binary.BigEndian.PutUint32(rawPNG[29:33], crc32.ChecksumIEEE(rawPNG[12:29]))

	doc, baseBin := sampleGLBDocAndBin()
	imgStart := len(baseBin)
	bin := append(append([]byte(nil), baseBin...), rawPNG...)
	doc.BufferViews = append(doc.BufferViews, gltfBufferView{
		Buffer:     0,
		ByteOffset: imgStart,
		ByteLength: len(rawPNG),
	})
	doc.Buffers[0].ByteLength = len(bin)
	doc.Images = []gltfImage{{BufferView: intPtr(2), MimeType: "image/png"}}
	doc.Textures = []gltfTexture{{Source: intPtr(0)}}
	doc.Materials = []gltfMaterial{{PbrMetallicRoughness: &gltfPbrMetallicRoughness{BaseColorTexture: &gltfTextureInfo{Index: 0}}}}
	doc.Meshes[0].Primitives[0].Material = intPtr(0)
	data := buildFuzzGLB(doc, bin)

	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	model, err := ParseGLB(data)
	runtime.ReadMemStats(&after)

	if err == nil {
		checkModelGeometry(t, model)
	}
	if grew := after.TotalAlloc - before.TotalAlloc; grew > 1<<20 {
		t.Fatalf("a %d byte GLB with a 10000x10000 PNG header allocated %d bytes", len(data), grew)
	}
}
