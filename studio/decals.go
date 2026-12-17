package studio

import (
	"fmt"

	"github.com/kaiser-chris/pdx-asset-go/portrait"
	"github.com/kaiser-chris/pdx-asset-go/render"
	"github.com/kaiser-chris/pdx-asset-go/texture"
	"github.com/kaiser-chris/pdx-parser-go/character"
	"github.com/kaiser-chris/pdx-parser-go/database"
	"github.com/kaiser-chris/pdx-parser-go/genes"
	"github.com/kaiser-chris/pdx-parser-go/report"
)

// The decals of the morph genes are textures laid over the skin: wrinkles,
// crow's feet, stubble, the colour of the lips, the eyebrows. Which of them
// are laid, and how opaque, the template a gene picks, its strength and the
// age of the portrait say, as pdx-parser-go's Character.Decals works out, so
// they are laid again whenever the genes change.

// BlendProblems are the blend modes the decals of the morph genes name that
// the renderer does not know, which it lays as an overlay, the games' first
// mode, by the gene, each once.
func BlendProblems(all *genes.Genes) report.Diagnostics {
	var diagnostics report.Diagnostics

	reported := map[string]bool{}

	for _, table := range []database.Table[genes.MorphGene]{all.MorphGenes, all.SpecialMorphGenes} {
		for _, gene := range table.All() {
			for index := range gene.Templates {
				for _, sex := range genes.Sexes {
					for _, decal := range gene.Templates[index].For(sex).Decals {
						for _, mode := range []string{decal.BlendModes.Diffuse, decal.BlendModes.Normal, decal.BlendModes.Properties} {
							if _, ok := render.ParseBlendMode(mode); mode == "" || ok || reported[gene.Key+mode] {
								continue
							}

							reported[gene.Key+mode] = true
							origin := gene.Origin()
							diagnostics = append(diagnostics, report.Diagnostic{
								Severity: report.SeverityWarning,
								Source:   origin.Source,
								Path:     origin.Path,
								Line:     origin.Line,
								Subject:  "gene " + gene.Key,
								Message:  fmt.Sprintf("a decal is blended by %s, which is not overlay, replace, hard_light or multiply; laid as an overlay", mode),
							})
						}
					}
				}
			}
		}
	}

	return diagnostics
}

// skinOverride are the maps the genes of a character draw the skin of the
// head with, as they are set, from the override its SkinOverride picks. No
// override draws the skin with its own maps.
func skinOverride(c *character.Character, textures map[string]*texture.Image) render.SkinMaps {
	chosen, ok := c.SkinOverride()
	if !ok {
		return render.SkinMaps{}
	}

	return render.SkinMaps{Diffuse: textures[chosen.Diffuse], Normal: textures[chosen.Normal], Properties: textures[portrait.OverrideProperties(*chosen)]}
}

// blendMode is the blend mode a gene file names, an overlay where it names
// none or one the renderer does not know, as the games take it.
func blendMode(name string) render.BlendMode {
	mode, ok := render.ParseBlendMode(name)
	if !ok {
		return render.BlendOverlay
	}

	return mode
}

// decalsOf are the decals the genes of a character lay over the portrait at
// its age, with their textures.
func decalsOf(c *character.Character, textures map[string]*texture.Image) []render.Decal {
	var laid []render.Decal

	for _, decal := range c.Decals() {
		laid = append(laid, render.Decal{
			BodyPart:       decal.BodyPart,
			Diffuse:        textures[decal.Textures.Diffuse],
			Normal:         textures[decal.Textures.Normal],
			Properties:     textures[decal.Textures.Properties],
			DiffuseMode:    blendMode(decal.BlendModes.Diffuse),
			NormalMode:     blendMode(decal.BlendModes.Normal),
			PropertiesMode: blendMode(decal.BlendModes.Properties),
			Weight:         decal.Weight,
			Priority:       decal.Priority,
			PostSkinColor:  decal.PostSkinColor(),
		})
	}

	return laid
}

// Decals are the decals the genes of a character lay over the portrait at
// its age, with their textures, as Morph lays them: without those A Game of
// Thrones marks as none of a character's, where the folders draw with its
// shaders.
func (s *Studio) Decals(c *character.Character) []render.Decal {
	decals := decalsOf(c, s.Data.Textures)
	if s.agot {
		decals = withoutAgotMarked(decals)
	}

	return decals
}
