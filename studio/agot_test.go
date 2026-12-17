package studio

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kaiser-chris/pdx-asset-go/render"
	"github.com/kaiser-chris/pdx-asset-go/texture"
	"github.com/kaiser-chris/pdx-parser-go/folders"
)

// markedDecal is a DXT1 texture of 64 pixels, as A Game of Thrones paints
// its decals: black, but for the blocks of its level of 16 pixels at the
// mod's control and body part markers, which are the colours given, as five,
// six and five bits of red, green and blue.
func markedDecal(control, bodyPart uint16) *texture.Image {
	solid := func(colour uint16) []byte {
		return []byte{byte(colour), byte(colour >> 8), 0, 0, 0, 0, 0, 0}
	}

	var data []byte

	// The levels of 64 and 32 pixels are 256 and 64 blocks.
	for range 256 + 64 {
		data = append(data, solid(0)...)
	}

	// The level of 16 pixels is four blocks a row: the control marker is
	// the first, the body part marker the second.
	data = append(data, solid(control)...)
	data = append(data, solid(bodyPart)...)

	for range 14 {
		data = append(data, solid(0)...)
	}

	return &texture.Image{Width: 64, Height: 64, Format: texture.DXT1, Levels: 3, Data: data}
}

// The colours of the markers, in five, six and five bits.
const (
	dxtRed      = 0xf800
	dxtGreen    = 0x07e0
	dxtHalfBlue = 0x0010
)

// A decal A Game of Thrones marks as a control, such as the palette of a
// dragon's colours, or as one of a body part a character has not, such as a
// dragon's body, is not laid on a character; neither is a properties map
// marked as not drawn. A decal marked as nothing is laid as it is.
func TestWithoutAgotMarked(t *testing.T) {
	plain := markedDecal(0, 0)
	palette := markedDecal(dxtHalfBlue, 0)
	dragon := markedDecal(0, dxtRed)
	hidden := markedDecal(0, dxtRed)

	decals := withoutAgotMarked([]render.Decal{
		{BodyPart: "palette", Diffuse: palette},
		{BodyPart: "dragon", Diffuse: dragon, Normal: plain},
		{BodyPart: "plain", Diffuse: plain, Properties: hidden},
		{BodyPart: "properties", Properties: hidden},
		{BodyPart: "eyes", Diffuse: markedDecal(0, dxtGreen)},
		{BodyPart: "kept", Diffuse: plain, Properties: plain},
	})

	if len(decals) != 2 || decals[0].BodyPart != "plain" || decals[1].BodyPart != "kept" {
		t.Fatalf("kept %+v, want the plain decals alone", decals)
	}

	if decals[0].Properties != nil || decals[1].Properties != plain {
		t.Error("the properties map marked as not drawn was laid, or one marked as nothing was not")
	}

	// A texture with no level of 16 pixels carries no markers.
	small := &texture.Image{Width: 4, Height: 4, Format: texture.DXT1, Levels: 1, Data: make([]byte, 8)}
	if kept := withoutAgotMarked([]render.Decal{{Diffuse: small}}); len(kept) != 1 {
		t.Error("a texture too small to be marked was left out")
	}
}

// The mod is known by its portrait shaders.
func TestUsesAgotShaders(t *testing.T) {
	plain, mod := t.TempDir(), t.TempDir()

	shaders := filepath.Join(mod, filepath.FromSlash(agotShaders))
	if err := os.MkdirAll(filepath.Dir(shaders), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(shaders, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	if usesAgotShaders(folders.Open([]folders.Source{{Name: "game", Path: plain}})) {
		t.Error("a folder without the mod's shaders was taken for the mod")
	}

	if !usesAgotShaders(folders.Open([]folders.Source{{Name: "game", Path: plain}, {Name: "mod", Path: mod}})) {
		t.Error("the mod was not known by its shaders")
	}
}
