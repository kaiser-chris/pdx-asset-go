package render

import (
	"fmt"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"

	"github.com/kaiser-chris/pdx-asset-go/model"
	"github.com/kaiser-chris/pdx-asset-go/pattern"
)

// Drawing the patterns of an accessory in a pass of their own.
//
// A part with an accessory reads twelve textures for its patterns and one for
// their mask, beside its own maps, the shadows, the environment and the
// occlusion: more than the sixteen a shader of OpenGL 3.3 is sure to have.
// The drivers of Windows and Linux give a shader thirty two, and draw a part
// in one go. A Mac gives it the sixteen and refuses the shader.
//
// There the part is drawn twice. The first pass draws what its patterns bring
// each pixel, the colour, the normal and the material, into three pictures the
// size of the one being drawn, with a depth of their own, so that they hold
// the part's nearest surface. The second draws the part as ever, and reads the
// three at the pixel it draws. Both passes are the same shader file, told
// apart by the definitions below.

// The definitions that make the shader of each pass of standard.fs.
const (
	// patternPass draws what the patterns bring into the three pictures.
	patternPass = "PATTERN_PASS"

	// patternsDrawn reads the three pictures in the place of the patterns.
	patternsDrawn = "PATTERNS_DRAWN"
)

// The texture units the three pictures are bound to: the first of those the
// patterns themselves take where a part is drawn in one go.
const patternPictureUnit = accessoryUnit

// patternPictures is how many pictures the first pass draws.
const patternPictures = 3

// define writes a definition into a shader, below its version, which has to
// be the first line of one.
func define(source, name string) string {
	version, rest, _ := strings.Cut(source, "\n")

	return version + "\n#define " + name + "\n" + rest
}

// patternShader is a shader that reads the patterns themselves, and the places
// in it of what it reads: the model shader where a part is drawn in one go, and
// the shader of the first pass where it is not.
type patternShader struct {
	shader rl.Shader

	mask, layout, colours       int32
	pattern, normal, properties [pattern.Channels]int32
}

// locatePatterns finds what a shader reads the patterns through.
func locatePatterns(shader rl.Shader) patternShader {
	located := patternShader{
		shader:  shader,
		mask:    rl.GetShaderLocation(shader, "accessoryMask"),
		layout:  rl.GetShaderLocation(shader, "accessoryLayout"),
		colours: rl.GetShaderLocation(shader, "accessoryColours"),
	}

	for channel := range pattern.Channels {
		located.pattern[channel] = rl.GetShaderLocation(shader, accessoryPatternUniform(channel))
		located.normal[channel] = rl.GetShaderLocation(shader, accessoryNormalUniform(channel))
		located.properties[channel] = rl.GetShaderLocation(shader, accessoryPropertiesUniform(channel))
	}

	return located
}

// bind hands the patterns of an accessory to the shader.
//
// The mask goes in the texture unit raylib keeps for a material's roughness
// map, which a part drawn with a pattern puts no tint in: raylib binds it
// there as it draws the part, so the shader is only told which unit that is.
// The pattern of each channel, with the surface it brings, goes to the units
// above the four raylib binds a material's own maps to, since a material has
// room for that many and no more.
func (s *patternShader) bind(accessory *gpuAccessory) {
	rl.EnableShader(s.shader.ID)

	if s.mask > -1 {
		rl.SetUniform(s.mask, []int32{accessoryMaskUnit}, int32(rl.ShaderUniformInt), 1)
	}

	type bound struct {
		location int32
		texture  rl.Texture2D
	}

	var textures [accessoryUnits]bound

	for channel := range pattern.Channels {
		textures[channel] = bound{s.pattern[channel], accessory.pattern[channel]}
		textures[pattern.Channels+channel] = bound{s.normal[channel], accessory.normal[channel]}
		textures[2*pattern.Channels+channel] = bound{s.properties[channel], accessory.properties[channel]}
	}

	for at, one := range textures {
		unit := int32(accessoryUnit + at)

		rl.ActiveTextureSlot(unit)
		rl.EnableTexture(one.texture.ID)

		if one.location > -1 {
			rl.SetUniform(one.location, []int32{unit}, int32(rl.ShaderUniformInt), 1)
		}
	}

	rl.ActiveTextureSlot(0)

	layouts := make([]float32, 0, pattern.Channels*4)
	for _, layout := range accessory.layouts {
		layouts = append(layouts, layout[:]...)
	}

	rl.SetShaderValueV(s.shader, s.layout, layouts, rl.ShaderUniformVec4, pattern.Channels)

	colours := make([]float32, 0, pattern.Channels*model.PaletteColumns*3)
	for _, shades := range accessory.colours {
		for _, colour := range shades {
			colours = append(colours, colour[:]...)
		}
	}

	rl.SetShaderValueV(s.shader, s.colours, colours, rl.ShaderUniformVec3, pattern.Channels*model.PaletteColumns)
}

// patternPasses is what a part is drawn in two passes with. Its shader is none
// where a part is drawn in one go.
type patternPasses struct {
	patternShader

	// The switches of the first pass that say which pixels of the part are
	// drawn and where its maps are read, as in the second.
	cutout, coverage, atlas int32

	// pictures are where the second pass reads the three pictures.
	pictures [patternPictures]int32

	target patternTarget
}

// load compiles the shader of the first pass and finds where the second, the
// model shader, reads what it draws.
func (p *patternPasses) load(vertex, fragment string, second rl.Shader) error {
	shader := rl.LoadShaderFromMemory(vertex, define(fragment, patternPass))
	if shader.ID == 0 || shader.ID == rl.GetShaderIdDefault() {
		return fmt.Errorf("the pattern shader did not compile")
	}

	p.patternShader = locatePatterns(shader)
	p.cutout = rl.GetShaderLocation(shader, "cutout")
	p.coverage = rl.GetShaderLocation(shader, "coverage")
	p.atlas = rl.GetShaderLocation(shader, "atlas")

	for index, name := range [patternPictures]string{"patternColourPicture", "patternNormalPicture", "patternPropertiesPicture"} {
		p.pictures[index] = rl.GetShaderLocation(second, name)
	}

	return nil
}

// unload releases the shader and the pictures.
func (p *patternPasses) unload() {
	p.target.unload()

	if p.shader.ID != 0 {
		rl.UnloadShader(p.shader)
		p.shader = rl.Shader{}
	}
}

// patternTarget is the three pictures the first pass draws and their depth.
type patternTarget struct {
	framebuffer   uint32
	pictures      [patternPictures]rl.Texture2D
	depth         uint32
	width, height int32
}

// prepare makes the pictures in a size, or again in a new one, and reports
// whether there are any.
func (t *patternTarget) prepare(width, height int32) bool {
	if t.framebuffer != 0 && t.width == width && t.height == height {
		return true
	}

	t.unload()

	framebuffer := rl.LoadFramebuffer()
	if framebuffer == 0 {
		return false
	}

	t.framebuffer, t.width, t.height = framebuffer, width, height

	for index := range t.pictures {
		// A normal leans either way of nothing, so the pictures hold floating
		// point numbers.
		blank := rl.GenImageColor(int(width), int(height), rl.Blank)
		rl.ImageFormat(blank, rl.UncompressedR32g32b32a32)
		t.pictures[index] = rl.LoadTextureFromImage(blank)
		rl.UnloadImage(blank)
	}

	t.depth = rl.LoadTextureDepth(width, height, false)

	for index, picture := range t.pictures {
		rl.FramebufferAttach(framebuffer, picture.ID, int32(attachmentColour+index), attachmentTexture2D, 0)
	}

	rl.FramebufferAttach(framebuffer, t.depth, attachmentDepth, attachmentTexture2D, 0)

	// Attaching leaves no framebuffer bound, and what is drawn into is a
	// setting of the one that is.
	rl.EnableFramebuffer(framebuffer)
	rl.ActiveDrawBuffers(patternPictures)

	if !rl.FramebufferComplete(framebuffer) {
		t.unload()

		return false
	}

	return true
}

// unload releases the pictures. It needs the OpenGL context.
func (t *patternTarget) unload() {
	for _, picture := range t.pictures {
		if picture.ID != 0 {
			rl.UnloadTexture(picture)
		}
	}

	if t.depth != 0 {
		rl.UnloadTexture(rl.Texture2D{ID: t.depth})
	}

	if t.framebuffer != 0 {
		rl.UnloadFramebuffer(t.framebuffer)
	}

	*t = patternTarget{}
}

// drawPatterns draws the first pass of a part and hands what it drew to the
// second, and reports whether it did. The matrices and the viewport stay those
// of the picture being drawn, which is drawn into again afterwards.
func (m *Model) drawPatterns(part *gpuPart, transform rl.Matrix, coverage float32) bool {
	r := m.renderer
	p := &r.patterns

	into := rl.GetActiveFramebuffer()

	width, height := r.width, r.height
	if width == 0 || height == 0 {
		return false
	}

	prepared := p.target.prepare(width, height)
	if !prepared {
		rl.EnableFramebuffer(into)

		return false
	}

	rl.SetShaderValue(p.shader, p.cutout, []float32{boolFloat(part.look.cutout)}, rl.ShaderUniformFloat)
	rl.SetShaderValue(p.shader, p.coverage, []float32{coverage}, rl.ShaderUniformFloat)
	rl.SetShaderValue(p.shader, p.atlas, []float32{boolFloat(part.look.atlas)}, rl.ShaderUniformFloat)
	p.bind(part.accessory)

	// What is drawn is numbers rather than colours, which nothing may blend,
	// and the nearest of them is what counts, whatever the part hides.
	rl.EnableFramebuffer(p.target.framebuffer)
	rl.DisableColorBlend()
	rl.EnableDepthMask()
	rl.ClearColor(0, 0, 0, 0)
	rl.ClearScreenBuffers()

	first := *part.material
	first.Shader = p.shader

	for _, piece := range part.pieces {
		rl.DrawMesh(*piece.mesh, first, transform)
	}

	rl.EnableFramebuffer(into)
	rl.EnableColorBlend()

	if part.look.blend || coverage > 1 {
		rl.DisableDepthMask()
	}

	rl.EnableShader(r.shader.ID)

	for index, picture := range p.target.pictures {
		unit := int32(patternPictureUnit + index)

		rl.ActiveTextureSlot(unit)
		rl.EnableTexture(picture.ID)

		if p.pictures[index] > -1 {
			rl.SetUniform(p.pictures[index], []int32{unit}, int32(rl.ShaderUniformInt), 1)
		}
	}

	rl.ActiveTextureSlot(0)

	return true
}
