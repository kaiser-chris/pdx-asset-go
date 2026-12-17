//go:build uitest

package studio

import (
	"image"
	"image/color"
	"runtime"
	"slices"
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"

	"github.com/kaiser-chris/pdx-parser-go/character"
	"github.com/kaiser-chris/pdx-parser-go/genes"

	"github.com/kaiser-chris/pdx-asset-go/portrait"
	"github.com/kaiser-chris/pdx-asset-go/portrait/portraittest"
)

// withStudio opens a hidden window for a test that needs an OpenGL context,
// and a studio in it. The context belongs to the thread that created it, and
// a test runs on a goroutine of its own, so each test opens one and stays on
// its thread.
func withStudio(t *testing.T) *Studio {
	t.Helper()

	runtime.LockOSThread()

	rl.SetTraceLogLevel(rl.LogWarning)
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(64, 64, "studio tests")

	s, err := New()
	if err != nil {
		rl.CloseWindow()
		runtime.UnlockOSThread()
		t.Fatalf("New: %v", err)
	}

	t.Cleanup(func() {
		s.Unload()
		rl.CloseWindow()
		runtime.UnlockOSThread()
	})

	return s
}

// loadScratch loads a man made from scratch of portraittest's game into a
// studio, its skin at a place of the palette across, and draws him as he is,
// reading what he needs there and then.
func loadScratch(t *testing.T, s *Studio, skin int) *character.Character {
	t.Helper()

	data := portrait.Read(portraittest.Game(t))

	dna, _, diagnostics := data.Scratch()
	if len(diagnostics) != 0 {
		t.Fatalf("made from scratch: %v", diagnostics)
	}

	figure, _, err := data.Build(genes.Male, data.Genes.ApplyModifiers(dna, genes.Male))
	if err != nil {
		t.Fatal(err)
	}

	s.Blocking = true
	if err := s.Load(data, genes.Male, figure); err != nil {
		t.Fatal(err)
	}

	c := character.New(data.Genes, genes.Male, dna)
	c.SetDrawable(s.Attributes())
	c.Looks.Groups = character.GroupsOf(data.Modifiers)

	colour, ok := c.Colour("skin")
	if !ok {
		t.Fatal("the character has no skin colour")
	}

	colour.Value = [2]int{skin, 0}

	if _, err := s.Update(c); err != nil {
		t.Fatal(err)
	}

	return c
}

// draw draws the studio's portrait as it stands, and takes its picture.
func draw(s *Studio) *image.RGBA {
	rl.BeginDrawing()
	s.Draw()
	rl.EndDrawing()

	return s.Viewer.Image()
}

// skin is the colour of the middle of the body of the whole figure drawn,
// which lies below the head, whose hair covers it.
func skin(t *testing.T, picture *image.RGBA) color.RGBA {
	t.Helper()

	outline, ok := Outline(picture)
	if !ok {
		t.Fatal("nothing is drawn")
	}

	return picture.RGBAAt((outline.Min.X+outline.Max.X)/2, outline.Max.Y-outline.Dy()/12)
}

// A character is drawn framed as asked, the skin in the colour its skin
// colour gene picks from the palette: red at the lowest, blue at the highest,
// as soon as it is coloured again.
func TestDrawsTheSkinColour(t *testing.T) {
	s := withStudio(t)
	s.Viewer.Resize(64, 64)
	s.Figure = true

	c := loadScratch(t, s, 0)

	if !s.Framing {
		t.Fatal("a portrait loaded is not to be framed")
	}

	picture := draw(s)

	if s.Framing {
		t.Error("the portrait was drawn but not framed")
	}

	if pixel := skin(t, picture); int(pixel.R) < 2*int(max(pixel.G, pixel.B)) {
		t.Errorf("the skin is %v at the palette's left, want red", pixel)
	}

	colour, _ := c.Colour("skin")
	colour.Value = [2]int{character.MaxValue, 0}
	s.Colour(c)
	s.Morph(c)

	if pixel := skin(t, draw(s)); int(pixel.B) < 2*int(max(pixel.R, pixel.G)) {
		t.Errorf("the skin is %v at the palette's right, want blue", pixel)
	}

	for _, problem := range s.Problems() {
		t.Errorf("unexpected: %v", problem)
	}
}

// A character is drawn with the parts its genes pick, and dressed in the
// clothes of the looks picked for it, which taken off again leave the body
// its own.
func TestUpdateDresses(t *testing.T) {
	s := withStudio(t)
	c := loadScratch(t, s, 0)

	if !slices.Equal(s.HeadParts, []string{"hair_entity"}) || len(s.BodyParts) != 0 {
		t.Fatalf("head parts %v, body parts %v; want the hair and nothing", s.HeadParts, s.BodyParts)
	}

	bodyParts := len(s.Body.Attributes())

	c.Looks.Dressed = true
	c.Looks.Pick("clothes", "coat")

	if _, err := s.Update(c); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(s.BodyParts, []string{"coat_entity"}) {
		t.Errorf("dressed in a coat, the body is drawn with %v", s.BodyParts)
	}

	if reading, _, _ := s.Dress(c); reading != nil {
		t.Errorf("a character drawn as it is still needs %+v", reading)
	}

	c.Looks.Unpick("clothes")

	if _, err := s.Update(c); err != nil {
		t.Fatal(err)
	}

	if len(s.BodyParts) != 0 || len(s.Body.Attributes()) != bodyParts {
		t.Errorf("undressed, the body is drawn with %v", s.BodyParts)
	}
}

// The front view fills the picture with the whole character, touching none
// of its edges, and the current view is drawn at the size asked for.
func TestPictures(t *testing.T) {
	s := withStudio(t)
	loadScratch(t, s, 0)
	draw(s)

	rl.BeginDrawing()
	front := s.Front(96, 64, color.RGBA{})
	current := s.Picture(40, 80, color.RGBA{A: 255})
	rl.EndDrawing()

	if size := front.Bounds().Size(); size.X != 96 || size.Y != 64 {
		t.Fatalf("the front view is %v, want 96x64", size)
	}

	outline, ok := Outline(front)
	if !ok {
		t.Fatal("the front view is empty")
	}

	if outline.Min.X <= 0 || outline.Min.Y <= 0 || outline.Max.X >= 96 || outline.Max.Y >= 64 {
		t.Errorf("the character reaches %v, an edge of the front view", outline)
	}

	if filled := float64(outline.Dy()) / 64; filled < FrontFill-0.08 || filled > FrontFill+0.02 {
		t.Errorf("the character fills %.2f of the front view, want about %.2f", filled, FrontFill)
	}

	if size := current.Bounds().Size(); size.X != 40 || size.Y != 80 {
		t.Errorf("the current view is %v, want 40x80", size)
	}
}
