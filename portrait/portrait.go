// Package portrait reads everything a character's portrait is made from out
// of a game and its mods, and builds the models it is drawn with: the body
// of its sex, dressed in the parts posed with it, and the head, seated on
// the body where the game attaches it, with the parts posed with the head,
// such as the hair, the eyes and a hat.
//
// Which parts those are, and what the genes morph, lay over the skin and
// colour, pdx-parser-go's package character works out from the genes; this
// package reads the meshes and the textures it names. It is plain Go, which
// runs off the thread that draws; drawing the models is for package render.
package portrait

import (
	"github.com/kaiser-chris/pdx-parser-go/asset"
	"github.com/kaiser-chris/pdx-parser-go/character"
	"github.com/kaiser-chris/pdx-parser-go/database"
	"github.com/kaiser-chris/pdx-parser-go/europauniversalis5"
	"github.com/kaiser-chris/pdx-parser-go/folders"
	"github.com/kaiser-chris/pdx-parser-go/game"
	"github.com/kaiser-chris/pdx-parser-go/genes"
	staged "github.com/kaiser-chris/pdx-parser-go/portrait"
	"github.com/kaiser-chris/pdx-parser-go/report"

	"github.com/kaiser-chris/pdx-asset-go/entity"
	"github.com/kaiser-chris/pdx-asset-go/texture"
)

// Data is everything a portrait is made from, as a game and its mods hold
// it: how the game puts a portrait together, the genes and what is made of
// them, how it stages a portrait, the palettes the colours are picked from
// and the textures the genes lay over the skin.
//
// Its entities are read by one loader, which the models are built with, so
// they are built on one goroutine at a time; animations, of which it keeps
// nothing, can be read on any.
type Data struct {
	Set  *folders.Set
	Game game.Game

	// Assembly is how the game puts a portrait together, and Assets the
	// entities and meshes of the folders it is put together from.
	Assembly character.Assembly
	Assets   *asset.Assets

	// The genes and what a character is made of with them: its ethnicities
	// as written, the DNA of the game's characters, the portrait accessories
	// the accessory genes pick, the portrait modifiers a character is dressed
	// in, the animations it plays and the packs of modifiers they name.
	Genes       *genes.Genes
	Ethnicities database.Table[genes.Ethnicity]
	Characters  database.Table[genes.DNA]
	Accessories database.Table[genes.Accessory]
	Modifiers   database.Table[genes.ModifierGroup]
	Animations  database.Table[genes.AnimationSet]
	Packs       database.Table[genes.ModifierPack]

	// How the game stages a portrait: the environments that light it, the
	// cameras that look at it, and what every environment shares.
	Environments database.Table[staged.Environment]
	Cameras      database.Table[staged.PortraitCamera]
	Settings     staged.Settings

	// Palettes are the palettes the colours of the skin, the hair and the
	// eyes are picked from, by what each colours, as the colour genes name
	// it; a palette that could not be read is left out.
	Palettes map[string]*texture.Image

	// Textures are the textures the decals and the texture overrides of the
	// genes name, by their paths below the folders' root; one that could
	// not be read is there as nil.
	Textures map[string]*texture.Image

	// Diagnostics are the problems worth knowing of: the warnings and
	// errors of everything read.
	Diagnostics report.Diagnostics

	loader *entity.Loader
}

// Read reads everything a portrait is made from out of a set of folders, as
// the game they are for reads it, which it tells from how they are laid out.
//
// Reading never fails. Everything worth knowing about the files is in the
// diagnostics; a portrait whose body cannot be read fails to be built.
func Read(set *folders.Set) *Data {
	d := &Data{Set: set, Game: game.OfSet(set), Assets: asset.Load(set)}
	d.loader = entity.NewLoader(set, d.Assets)

	keep := func(diagnostics report.Diagnostics) {
		d.Diagnostics = append(d.Diagnostics, diagnostics.Filter(report.SeverityWarning)...)
	}

	var diagnostics report.Diagnostics

	d.Assembly, diagnostics = character.LoadAssembly(d.Game, set)
	keep(diagnostics)

	// What the genes files hold that is worth knowing is a warning or worse;
	// the rest is about fields the parser keeps without reading.
	d.Genes = genes.Load(set)
	keep(d.Genes.Diagnostics)

	// The files do not say how wide the values of a DNA string are, and a
	// string copied into Europa Universalis 5 must be as wide as its own.
	if d.Game == game.EuropaUniversalis5 {
		d.Genes.StringValueSize = europauniversalis5.DNAStringValueSize
	}

	d.Ethnicities, diagnostics = genes.LoadEthnicities(set)
	keep(diagnostics)
	d.Characters, diagnostics = genes.LoadDNA(set)
	keep(diagnostics)
	d.Accessories, diagnostics = genes.LoadAccessories(set)
	keep(diagnostics)
	d.Modifiers, diagnostics = genes.LoadModifiers(set)
	keep(diagnostics)
	d.Animations, diagnostics = genes.LoadAnimations(set)
	keep(diagnostics)
	d.Packs, diagnostics = genes.LoadModifierPacks(set)
	keep(diagnostics)

	d.Environments, diagnostics = staged.LoadEnvironments(set)
	keep(diagnostics)
	d.Cameras, diagnostics = staged.LoadCameras(set)
	keep(diagnostics)
	d.Settings, diagnostics = staged.LoadSettings(set)
	keep(diagnostics)

	d.Palettes, diagnostics = readPalettes(set, d.Assembly)
	d.Diagnostics = append(d.Diagnostics, diagnostics...)

	d.Textures, diagnostics = ReadGeneTextures(set, d.Genes)
	d.Diagnostics = append(d.Diagnostics, diagnostics...)

	return d
}

// TemplateEthnicity is the ethnicity of common/ethnicities every other
// ethnicity builds on, which a character made from scratch is made from.
const TemplateEthnicity = "ethnicity_template"

// Scratch is the DNA of a character made from scratch, as the game's
// portrait editor shows one: the template ethnicity with every gene neutral,
// and that ethnicity, flattened, whose colours a character is picked among.
// Without the template ethnicity every gene is neutral, and that is said.
//
// The parts of the head every character has, such as the eyes and the
// teeth, are the exception: neutral is their first template, which in
// Crusader Kings 3 draws no eyes and no teeth, and nobody making a character
// is offered them to change. So they are what the template ethnicity likeliest
// gives them, where it lists them, as it does in Crusader Kings 3.
func (d *Data) Scratch() (*genes.DNA, *genes.Ethnicity, report.Diagnostics) {
	var diagnostics report.Diagnostics

	ethnicity, err := genes.Flatten(d.Ethnicities, TemplateEthnicity)
	if err != nil {
		diagnostics = append(diagnostics, report.Diagnostic{
			Severity: report.SeverityWarning,
			Subject:  "ethnicity " + TemplateEthnicity,
			Message:  err.Error() + "; the portrait is neutral",
		})
	}

	dna := d.Genes.Preview(ethnicity, genes.PreviewNeutral)
	if ethnicity == nil {
		return dna, ethnicity, diagnostics
	}

	likeliest := d.Genes.Preview(ethnicity, genes.PreviewLikeliest)

	for index := range dna.Genes {
		value := &dna.Genes[index]

		gene, ok := d.Genes.AccessoryGenes.Get(value.Gene)
		if !ok || !character.EveryHeadHas(gene.Key) {
			continue
		}

		if _, listed := ethnicity.Gene(value.Gene); !listed {
			continue
		}

		if given, ok := likeliest.Gene(value.Gene); ok {
			*value = *given
		}
	}

	return dna, ethnicity, diagnostics
}
