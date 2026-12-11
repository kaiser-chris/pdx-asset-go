package render

import (
	"fmt"
	"runtime"
	"slices"
	"unsafe"

	rl "github.com/gen2brain/raylib-go/raylib"

	"github.com/kaiser-chris/pdx-asset-go/anim"
	"github.com/kaiser-chris/pdx-asset-go/mat"
	"github.com/kaiser-chris/pdx-asset-go/mesh"
	"github.com/kaiser-chris/pdx-asset-go/model"
	"github.com/kaiser-chris/pdx-asset-go/pattern"
	"github.com/kaiser-chris/pdx-asset-go/skin"
	"github.com/kaiser-chris/pdx-asset-go/texture"
)

// Model is a model on the GPU.
type Model struct {
	renderer *Renderer

	// Name, Min and Max are those of the model it was uploaded from.
	Name     string
	Min, Max [3]float32

	parts    []gpuPart
	textures []rl.Texture2D

	// shared are the textures of the model by the image they were uploaded
	// from, so that a texture several parts name is uploaded once, and an
	// accessory that is switched to another alternative needs no re-upload of
	// the ones it already holds.
	shared map[*texture.Image]rl.Texture2D

	// lastPose is what the model was last posed to, so that a model standing
	// still is not re-posed every frame.
	lastPose        *anim.Animation
	lastSeconds     float64
	lastLoop        bool
	lastAttachments []int

	// morphed is set when the blend shapes of a skinned part have changed
	// since it was last posed, which poses it again even where the pose is
	// the same.
	morphed bool

	// follows is the model the model's skeleton is joined to, and links the
	// joints it is joined by; see follow.go.
	follows *Model
	links   []JointLink

	// hangsFrom is the model the model hangs from, rigidly, and hangJoint the
	// joint of it; see hang.go.
	hangsFrom *Model
	hangJoint string

	// welded is the model the model's ring of vertices is welded to, and
	// welds the vertices of each piece welded; see weld.go.
	welded *Model
	welds  map[*gpuPiece][]weld

	// The arrays raylib draws from stay pinned for as long as the model
	// lives: raylib keeps the pointers it was handed, and every draw hands
	// them back to C.
	pinned runtime.Pinner
}

// gpuPart is one part of a model: its pieces and the material they are all
// drawn with.
type gpuPart struct {
	pieces   []*gpuPiece
	material *rl.Material

	// pass is the order the part is drawn in; see model.Part.Pass, and
	// shadowOnly says the part is drawn as nothing but its shadow, which is
	// not drawn at all.
	pass       int
	shadowOnly bool

	// look is how the shader draws the part; see look.go.
	look partLook

	// skeleton and placement are those of the model part, for skinning:
	// skeleton the bones the pieces are skinned to, and placement where the
	// vertices were placed before they were converted. A part without a
	// skeleton does not move. attachment is the number of the attachment the
	// part belongs to, 0 for the model's own entity, which says whether an
	// animation moves it. entity is the entity the part is of.
	skeleton []mesh.Bone

	// sharesPose says the part is posed by the bones of the model's first
	// skinned part; see model.Part.SharesPose.
	sharesPose bool
	placement  mat.Transform
	attachment int
	entity     string

	// accessory colours the part, where the entity's game data gave it a
	// portrait accessory, and source is the accessory it was read from, which
	// the alternatives are chosen from.
	accessory *gpuAccessory
	source    *model.Accessory

	// decalBodyPart is the part of a portrait the part is, which decals are
	// laid over, and decals what is laid over it; see decal.go.
	decalBodyPart string
	decals        *partDecals

	// colorMaskInterval is the interval of the colour mask the entity's game
	// data gives the part, nil for that of the look.
	colorMaskInterval *[2]float32

	// uploadedMaps are the diffuse, normal and properties maps the part was
	// uploaded with, and baseMaps those its decals are laid over and it is
	// drawn with where there are none: its own, or those a gene overrides
	// them with; see override.go.
	uploadedMaps, baseMaps [decalMaps]rl.Texture2D

	// attributes are those of the model part, which say what morphs its
	// pieces.
	attributes []model.Attribute

	// additive are the additive animations of the part's skeleton, playing
	// the time along each that the attributes have picked, and resting the
	// time their defaults pick, which each is measured from; see morph.go.
	additive []model.Additive
	playing  []float64
	resting  []float64

	// occlusion is the colour the part is darkened towards where it is
	// hidden from the light around it; see occlusion.go.
	occlusion rl.Texture2D
}

// gpuAccessory is what colours and surfaces a part: the mask whose channels
// say where each pattern is drawn, the pattern of each channel, with the
// surface it brings, and the colours the palette gives them, with the values
// the shader lays them over the surface with.
type gpuAccessory struct {
	mask    rl.Texture2D
	pattern [pattern.Channels]rl.Texture2D

	// normal and properties are the surface each channel's pattern brings, and
	// colours the shades of the colour the palette holds for it.
	normal, properties [pattern.Channels]rl.Texture2D
	colours            [pattern.Channels][model.PaletteColumns][3]float32

	// layouts are where each channel's pattern is placed. drawn is the pattern
	// and the palette of the variation that are on the GPU now.
	layouts [pattern.Channels][4]float32
	drawn   [2]int
}

// gpuPiece is one piece of geometry on the GPU.
type gpuPiece struct {
	mesh *rl.Mesh

	// skin holds what moves a skinned piece, and nil for a static one.
	skin *gpuSkin

	// morph holds what morphs a piece with blend shapes, and nil for one
	// without; see morph.go.
	morph *gpuMorph

	// colors are the colours of the vertices, whose alpha says how little
	// each is highlighted; see highlight.go.
	colors []byte
}

// gpuSkin is the CPU side of a skinned piece: the pose it starts from, the
// arrays the mesh draws from, and the bones that move each vertex.
type gpuSkin struct {
	// rest are the vertices posing starts from, in the converted coordinates
	// the mesh was uploaded in. moved are the arrays the mesh draws from,
	// which posing writes into; they are the ones that are pinned.
	restPositions, restNormals, restTangents    []float32
	movedPositions, movedNormals, movedTangents []float32

	// joints and weights say which bones move each vertex, as the piece's
	// skin does.
	joints  []int32
	weights []float32
}

// Upload hands a model to the GPU. A texture several parts share is uploaded
// once. It needs the OpenGL context.
func (r *Renderer) Upload(source *model.Model) (*Model, error) {
	uploaded := &Model{renderer: r, Name: source.Name, Min: source.Min, Max: source.Max, shared: map[*texture.Image]rl.Texture2D{}}

	textureOf := uploaded.texture

	for index := range source.Parts {
		part := &source.Parts[index]

		material := rl.LoadMaterialDefault()
		material.Shader = r.shader

		gpu := gpuPart{
			material:          &material,
			pass:              part.Pass(),
			shadowOnly:        part.ShadowOnly,
			look:              lookOf(part),
			skeleton:          part.Skeleton,
			sharesPose:        part.SharesPose,
			placement:         part.Placement,
			attachment:        part.Attachment,
			entity:            part.Entity,
			source:            part.Accessory,
			decalBodyPart:     part.DecalBodyPart,
			colorMaskInterval: part.ColorMaskInterval,
			attributes:        part.Attributes,
			additive:          part.Additive,
		}

		uploaded.parts = append(uploaded.parts, gpu)

		for slot, chosen := range map[int32]struct {
			image   *texture.Image
			standIn rl.Texture2D
		}{
			rl.MapDiffuse:   {part.Textures.Diffuse, r.white},
			rl.MapSpecular:  {part.Textures.Properties, r.plain},
			rl.MapNormal:    {part.Textures.Normal, r.flat},
			rl.MapRoughness: {part.Textures.Tint, r.white},
		} {
			done, err := textureOf(chosen.image, chosen.standIn)
			if err != nil {
				uploaded.Unload()

				return nil, fmt.Errorf("model %s, part %s: %w", source.Name, part.Name, err)
			}

			rl.SetMaterialTexture(gpu.material, slot, done)
		}

		occlusion, err := textureOf(part.Textures.Occlusion, r.black)
		if err != nil {
			uploaded.Unload()

			return nil, fmt.Errorf("model %s, part %s: %w", source.Name, part.Name, err)
		}

		uploaded.parts[len(uploaded.parts)-1].occlusion = occlusion

		added := &uploaded.parts[len(uploaded.parts)-1]
		for kind, slot := range decalMaterialMaps {
			added.uploadedMaps[kind] = added.material.GetMap(slot).Texture
		}

		added.baseMaps = added.uploadedMaps

		for index := range part.Pieces {
			piece, err := uploaded.uploadPiece(&part.Pieces[index])
			if err != nil {
				uploaded.Unload()

				return nil, fmt.Errorf("model %s, part %s: %w", source.Name, part.Name, err)
			}

			uploaded.parts[len(uploaded.parts)-1].pieces = append(uploaded.parts[len(uploaded.parts)-1].pieces, piece)
		}

		if part.Accessory == nil {
			continue
		}

		accessory, err := uploaded.uploadAccessory(&uploaded.parts[len(uploaded.parts)-1], part.Accessory)
		if err != nil {
			uploaded.Unload()

			return nil, fmt.Errorf("model %s, part %s: %w", source.Name, part.Name, err)
		}

		uploaded.parts[len(uploaded.parts)-1].accessory = accessory
	}

	return uploaded, nil
}

// uploadAccessory hands an accessory's mask to the GPU and fills in what the
// alternative it is drawn with needs.
func (m *Model) uploadAccessory(part *gpuPart, source *model.Accessory) (*gpuAccessory, error) {
	accessory := &gpuAccessory{}

	mask, err := m.texture(source.Mask, m.renderer.white)
	if err != nil {
		return nil, err
	}

	accessory.mask = mask

	if err := m.chooseAccessory(part, accessory, source, source.Pattern, source.Palette); err != nil {
		return nil, err
	}

	return accessory, nil
}

// chooseAccessory fills in the pattern and the palette of one alternative of a
// variation: the pattern of each channel of the mask with the surface it
// brings, where each is placed over the surface, and the colours the palette
// gives them.
//
// A channel that brings no normal map of its own is bound a flat one, which
// laid over the part's leaves it as it was, and one that brings no properties
// map is bound the part's, which leaves its material as it was; a channel
// that brings no pattern at all is bound the first shade of its colour over
// the whole of it.
func (m *Model) chooseAccessory(part *gpuPart, accessory *gpuAccessory, source *model.Accessory, patternIndex, paletteIndex int) error {
	chosen, palette, ok := source.Alternative(patternIndex, paletteIndex)
	if !ok {
		return fmt.Errorf("the variation %s has no pattern %d with the palette %d", source.Variation, patternIndex, paletteIndex)
	}

	ownProperties := part.material.GetMap(rl.MapSpecular).Texture

	for channel := range pattern.Channels {
		layer := chosen.Layers[channel]

		colourMask, err := m.texture(layer.ColourMask, m.renderer.firstShade)
		if err != nil {
			return err
		}

		normal, err := m.texture(layer.Normal, m.renderer.flat)
		if err != nil {
			return err
		}

		properties, err := m.texture(layer.Properties, ownProperties)
		if err != nil {
			return err
		}

		accessory.pattern[channel] = colourMask
		accessory.normal[channel] = normal
		accessory.properties[channel] = properties
		accessory.layouts[channel] = [4]float32{
			float32(layer.Placement.Scale),
			float32(layer.Placement.Rotation),
			float32(layer.Placement.Offset[0]),
			float32(layer.Placement.Offset[1]),
		}
		accessory.colours[channel] = palette.Colours[channel]
	}

	accessory.drawn = [2]int{patternIndex, paletteIndex}

	return nil
}

// ChooseAccessory draws another pattern and palette of the accessory an
// entity's game data names, for every part of that entity: one accessory
// colours every part of it. It reports whether the model holds such an
// accessory, and draws nothing else if it does not.
//
// It has to run on the thread that owns the OpenGL context, after the model
// has been uploaded.
func (m *Model) ChooseAccessory(entity string, attachment, patternIndex, paletteIndex int) bool {
	found := false

	for index := range m.parts {
		part := &m.parts[index]
		if part.source == nil || part.entity != entity || part.attachment != attachment {
			continue
		}

		if err := m.chooseAccessory(part, part.accessory, part.source, patternIndex, paletteIndex); err != nil {
			continue
		}

		part.source.Pattern, part.source.Palette = patternIndex, paletteIndex
		found = true
	}

	return found
}

// AccessoryChoice is which alternative of an accessory is drawn, and how many
// there are to choose between.
type AccessoryChoice struct {
	Entity     string
	Attachment int
	Variation  string

	// Pattern and Palette are the alternatives drawn, of Patterns and
	// Palettes of them.
	Pattern, Palette   int
	Patterns, Palettes int

	// Descriptions name each alternative, in order.
	PatternNames []string
	PaletteNames []string

	// Drawn is false where no part of the entity is drawn by an effect that
	// lays a pattern, which is the effect the games colour an accessory with:
	// the accessory is read all the same, and drawn by nothing.
	Drawn bool
}

// Accessories are the accessories the model's parts are coloured with, by the
// entity and the attachment they belong to, in the order the parts are drawn
// in. An accessory shared by several parts is listed once.
func (m *Model) Accessories() []AccessoryChoice {
	var found []AccessoryChoice

	seen := map[string]bool{}

	for index := range m.parts {
		part := &m.parts[index]
		if part.source == nil {
			continue
		}

		key := fmt.Sprintf("%s\x00%d", part.entity, part.attachment)
		if seen[key] {
			continue
		}

		seen[key] = true

		choice := AccessoryChoice{
			Entity:     part.entity,
			Attachment: part.attachment,
			Variation:  part.source.Variation,
			Pattern:    part.source.Pattern,
			Palette:    part.source.Palette,
			Patterns:   len(part.source.Patterns),
			Palettes:   len(part.source.Palettes),
			Drawn:      part.look.patterned,
		}

		for _, alternative := range part.source.Patterns {
			choice.PatternNames = append(choice.PatternNames, alternative.Description)
		}

		for _, alternative := range part.source.Palettes {
			choice.PaletteNames = append(choice.PaletteNames, alternative.Description)
		}

		found = append(found, choice)
	}

	return found
}

// texture hands an image to the GPU, once however many parts and alternatives
// name it, and stands in for one that is not there.
func (m *Model) texture(image *texture.Image, standIn rl.Texture2D) (rl.Texture2D, error) {
	if image == nil {
		return standIn, nil
	}

	if done, ok := m.shared[image]; ok {
		return done, nil
	}

	done, err := UploadTexture(image)
	if err != nil {
		return rl.Texture2D{}, err
	}

	m.shared[image] = done
	m.textures = append(m.textures, done)

	return done, nil
}

// uploadPiece hands one piece of geometry to the GPU.
func (m *Model) uploadPiece(piece *model.Piece) (*gpuPiece, error) {
	if piece.Vertices() == 0 || piece.Triangles() == 0 {
		return nil, fmt.Errorf("a piece of %d vertices and %d triangles cannot be drawn", piece.Vertices(), piece.Triangles())
	}

	positions, normals, tangents := piece.Positions, piece.Normals, piece.Tangents

	var (
		skinned *gpuSkin
		morph   *gpuMorph
	)

	// A piece with blend shapes is morphed into arrays of its own, which
	// start as the piece's own vertices: the ones it draws from, or for a
	// skinned piece the ones its skin poses from.
	if len(piece.BlendShapes) > 0 {
		morph = newMorph(piece)
		positions, normals, tangents = morph.positions, morph.normals, morph.tangents
	}

	// A skinned piece draws from buffers posing fills in each frame, which
	// start as the piece's own vertices and are handed to the GPU as
	// dynamic, so they can be changed.
	if len(piece.Joints) > 0 {
		skinned = &gpuSkin{
			restPositions:  positions,
			restNormals:    normals,
			restTangents:   tangents,
			movedPositions: clone(positions),
			movedNormals:   clone(normals),
			movedTangents:  clone(tangents),
			joints:         piece.Joints,
			weights:        piece.Weights,
		}

		positions, normals, tangents = skinned.movedPositions, skinned.movedNormals, skinned.movedTangents
	}

	// The mesh is allocated on its own rather than kept in a larger struct.
	// Handing C a pointer into a larger structure has it check everything
	// that structure holds for pointers the garbage collector may move, and
	// the arrays of a mesh are the only ones that are pinned.
	// Every vertex has a colour, of full alpha until it is highlighted.
	colors := make([]byte, piece.Vertices()*4)
	for index := range colors {
		colors[index] = 255
	}

	mesh := &rl.Mesh{
		VertexCount:   int32(piece.Vertices()),
		TriangleCount: int32(piece.Triangles()),
		Vertices:      &positions[0],
		Normals:       &normals[0],
		Tangents:      &tangents[0],
		Texcoords:     &piece.UV0[0],
		Texcoords2:    &piece.UV1[0],
		Colors:        &colors[0],
		Indices:       &piece.Indices[0],
	}

	for _, pointer := range []any{mesh.Vertices, mesh.Normals, mesh.Tangents, mesh.Texcoords, mesh.Texcoords2, mesh.Colors, mesh.Indices} {
		m.pinned.Pin(pointer)
	}

	rl.UploadMesh(mesh, skinned != nil || morph != nil)

	if mesh.VaoID == 0 {
		return nil, fmt.Errorf("the GPU did not take a piece of %d vertices", piece.Vertices())
	}

	return &gpuPiece{mesh: mesh, skin: skinned, morph: morph, colors: colors}, nil
}

// clone copies a slice of numbers.
func clone(values []float32) []float32 {
	if len(values) == 0 {
		return nil
	}

	cloned := make([]float32, len(values))
	copy(cloned, values)

	return cloned
}

// Pose moves the model's skinned parts to the pose of an animation at a time,
// in seconds. Only the parts of the attachments named are moved, by their
// numbers, 0 for the model's own entity; every other part is put back in the
// pose its mesh is stored in, which is where a nil animation leaves them all.
// It has to run on the thread that owns the OpenGL context, after the model
// has been uploaded.
func (m *Model) Pose(animation *anim.Animation, seconds float64, loop bool, attachments []int) {
	// A model that follows another, or is welded to it, is posed again every
	// time, since the other may have moved since.
	if !m.morphed && m.follows == nil && m.welded == nil && animation == m.lastPose && seconds == m.lastSeconds && loop == m.lastLoop && slices.Equal(attachments, m.lastAttachments) {
		return
	}

	m.lastPose = animation
	m.lastSeconds = seconds
	m.lastLoop = loop
	m.lastAttachments = append(m.lastAttachments[:0], attachments...)
	m.morphed = false

	// The parts that share the pose of the model's first skinned part are
	// posed by its bones; see skin.Shared.
	var (
		host         *gpuPart
		hostMatrices []mat.Transform
	)

	for index := range m.parts {
		part := &m.parts[index]
		if len(part.skeleton) == 0 {
			continue
		}

		var matrices []mat.Transform

		switch {
		case part.sharesPose && host != nil:
			if hostMatrices != nil {
				matrices = skin.Shared(hostMatrices, host.skeleton, part.skeleton)
			}
		default:
			matrices = m.skinOf(part)

			if host == nil {
				host, hostMatrices = part, matrices
			}
		}

		var converted []mat.Transform

		if matrices != nil {
			// The skin matrices are made in the coordinates of the mesh
			// file, then conjugated by the placement and mirror the vertices
			// were placed and converted by, to move them in the coordinates
			// the piece holds.
			converted = conjugate(matrices, part.placement.Then(model.Mirror))
		}

		for _, piece := range part.pieces {
			if piece.skin == nil {
				continue
			}

			skinned := piece.skin

			if converted == nil {
				copy(skinned.movedPositions, skinned.restPositions)
				copy(skinned.movedNormals, skinned.restNormals)
				copy(skinned.movedTangents, skinned.restTangents)
			} else {
				skin.Apply(skinned.restPositions, skinned.restNormals, skinned.restTangents, skinned.joints, skinned.weights, converted,
					skinned.movedPositions, skinned.movedNormals, skinned.movedTangents)
			}

			m.applyWelds(piece)

			rl.UpdateMeshBuffer(*piece.mesh, vertexBufferPosition, floatBytes(skinned.movedPositions), 0)
			rl.UpdateMeshBuffer(*piece.mesh, vertexBufferNormal, floatBytes(skinned.movedNormals), 0)
			rl.UpdateMeshBuffer(*piece.mesh, vertexBufferTangent, floatBytes(skinned.movedTangents), 0)
		}
	}
}

// The vertex buffers of a mesh raylib indexes, the shader attribute locations
// it binds them to: positions, then normals and tangents.
const (
	vertexBufferPosition = 0
	vertexBufferNormal   = 2
	vertexBufferTangent  = 4
)

// conjugate moves skin matrices into the coordinates a mesh was converted
// into, by the transform that conversion applied: each skin matrix becomes
// fixed⁻¹·skin·fixed.
func conjugate(matrices []mat.Transform, fixed mat.Transform) []mat.Transform {
	inverse, ok := fixed.Inverse()
	if !ok {
		return matrices
	}

	converted := make([]mat.Transform, len(matrices))
	for index, matrix := range matrices {
		converted[index] = inverse.Then(matrix).Then(fixed)
	}

	return converted
}

// floatBytes views a slice of numbers as its bytes, for raylib.
func floatBytes(values []float32) []byte {
	if len(values) == 0 {
		return nil
	}

	return unsafe.Slice((*byte)(unsafe.Pointer(&values[0])), len(values)*4)
}

// Draw draws the model with a transform. It has to run in 3D mode, between
// raylib's BeginMode3D and EndMode3D, which a Viewer does.
//
// The parts are drawn in the order of their passes, as the games draw
// them: the solid geometry, then the decals of the ground, then those of the
// building over them.
func (m *Model) Draw(transform rl.Matrix) {
	m.drawSolid(transform)
	m.drawTranslucent(transform)
}

// drawSolid draws the parts in the order of their passes, and of the parts
// drawn with alpha to coverage what of them is solid.
func (m *Model) drawSolid(transform rl.Matrix) {
	transform = m.placed(transform)

	for pass := range 3 {
		for index := range m.parts {
			part := &m.parts[index]
			if part.pass != pass || part.shadowOnly || m.renderer.castingShadows && part.look.shadowless {
				continue
			}

			m.drawPart(part, transform, stageSolid)
		}
	}
}

// drawTranslucent lays what is not solid of the parts drawn with alpha to
// coverage over what is drawn already.
func (m *Model) drawTranslucent(transform rl.Matrix) {
	transform = m.placed(transform)

	for index := range m.parts {
		part := &m.parts[index]
		if part.look.coverage && !part.shadowOnly && !(m.renderer.castingShadows && part.look.shadowless) {
			m.drawPart(part, transform, stageTranslucent)
		}
	}
}

// Unload releases the model's geometry and textures. It needs the OpenGL
// context.
func (m *Model) Unload() {
	for index := range m.parts {
		part := &m.parts[index]
		part.unloadDecals()

		for _, piece := range part.pieces {
			rl.UnloadMesh(piece.mesh)
		}

		if part.material != nil {
			releaseMaterial(part.material)
		}
	}

	for _, done := range m.textures {
		rl.UnloadTexture(done)
	}

	m.parts = nil
	m.textures = nil
	m.pinned.Unpin()
}
