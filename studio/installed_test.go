//go:build uitest

package studio

import (
	"image/color"
	"os"
	"testing"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"

	"github.com/kaiser-chris/pdx-parser-go/character"
	"github.com/kaiser-chris/pdx-parser-go/folders"
	"github.com/kaiser-chris/pdx-parser-go/genes"

	"github.com/kaiser-chris/pdx-asset-go/portrait"
)

// TestDrawInstalled draws a man of a real game, named by PDX_GAME_DIR, as a
// tool that draws one picture and stops does: made from scratch, read,
// built, dressed and posed there and then, lit by the environment the game's
// portrait editor starts in with its cubemap, and drawn from the front. It
// logs how long each step takes.
func TestDrawInstalled(t *testing.T) {
	dir := os.Getenv("PDX_GAME_DIR")
	if dir == "" {
		t.Skip("set PDX_GAME_DIR to the game folder to run this test")
	}

	s := withStudio(t)
	s.Blocking = true

	started := time.Now()
	data := portrait.Read(folders.Open([]folders.Source{{Name: "game", Path: dir}}))
	read := time.Since(started)

	dna, _, _ := data.Scratch()

	started = time.Now()

	figure, _, err := data.Build(genes.Male, data.Genes.ApplyModifiers(dna, genes.Male))
	if err != nil {
		t.Fatal(err)
	}

	if err := s.Load(data, genes.Male, figure); err != nil {
		t.Fatal(err)
	}

	c := character.New(data.Genes, genes.Male, dna)
	c.SetDrawable(s.Attributes())

	if _, err := s.Update(c); err != nil {
		t.Fatal(err)
	}

	built := time.Since(started)
	started = time.Now()

	s.Pose(0.5)

	rl.BeginDrawing()
	picture := s.Front(512, 512, color.RGBA{})
	rl.EndDrawing()

	drawn := time.Since(started)

	t.Logf("%v: read in %v, built and dressed in %v, drawn in %v", data.Game, read, built, drawn)

	if s.Staging.Environment == "" || s.Lighting() == nil || s.Lighting().Environment == nil {
		t.Errorf("lit by %q, %+v; want the editor's environment with its cubemap", s.Staging.Environment, s.Lighting())
	}

	if !s.Animation.Playing() || s.Reading() {
		t.Errorf("playing %v, reading %v; want the animation playing and nothing left to read", s.Animation.Playing(), s.Reading())
	}

	outline, ok := Outline(picture)
	if !ok {
		t.Fatal("nothing is drawn")
	}

	if filled := float64(max(outline.Dx(), outline.Dy())) / 512; filled < FrontFill-0.05 {
		t.Errorf("the character fills %.2f of the picture, want about %.2f", filled, FrontFill)
	}

	for _, problem := range s.Problems() {
		t.Errorf("unexpected: %v", problem)
	}
}
