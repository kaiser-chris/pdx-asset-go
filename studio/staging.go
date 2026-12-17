package studio

import (
	"fmt"
	"math"
	"os"
	"slices"

	"github.com/kaiser-chris/pdx-asset-go/portrait"
	"github.com/kaiser-chris/pdx-asset-go/render"
	"github.com/kaiser-chris/pdx-asset-go/texture"
	"github.com/kaiser-chris/pdx-parser-go/folders"
	staged "github.com/kaiser-chris/pdx-parser-go/portrait"
)

// The game stages a portrait in an environment, which lights it, and looks
// at it through a camera, both of gfx/portraits. The portrait is lit as the
// environment picked says, the one the game's portrait editor starts in
// unless another is, or by the renderer's own studio of lights for none;
// graded as the game grades it; and seen through the camera picked, or
// framed freely on the face or the whole figure for none.
//
// An environment's lights stand at places measured from the game's origin,
// the portrait's feet, and point at bones of the portrait; a camera stands at
// a place measured from one bone and looks at another. They are placed every
// time the portrait is drawn, so that they follow the bones wherever the
// portrait's animation takes them. The game's coordinates are the mirror of
// the renderer's across x.

// Staging is the environment and the camera of a portrait.
type Staging struct {
	// Environment is the environment picked, empty for the renderer's own
	// lights, and Camera the camera picked, empty to frame freely.
	Environment, Camera string

	// Grading is how the game the folders are grades its portraits; see
	// grading.go.
	Grading Grading

	// data is what the portrait is made from, which the environments, the
	// cameras and the settings are of, and the cubemaps read from. picked is
	// set once an environment has been picked, so that a portrait loaded
	// after does not pick the default over a choice of none.
	data   *portrait.Data
	picked bool

	// cubemaps are the cubemaps on the GPU, by their paths, nil for one that
	// could not be read, and reading those being read.
	cubemaps map[string]*render.Environment
	reading  map[string]bool
	read     chan cubemapRead
}

// cubemapRead is a cubemap read off the thread that draws.
type cubemapRead struct {
	path  string
	faces [6]*texture.Image
	err   error
}

// prepare takes what a portrait is made from. An environment picked before
// stays picked where the folders still have it; otherwise the default is.
func (s *Staging) prepare(data *portrait.Data) {
	s.data = data
	s.Grading = GradingOf(data.Game)

	if s.read == nil {
		s.read = make(chan cubemapRead, 4)
		s.cubemaps, s.reading = map[string]*render.Environment{}, map[string]bool{}
	}

	if !s.picked || (s.Environment != "" && !data.Environments.Has(s.Environment)) {
		s.Environment = ""
		if data.Environments.Has(s.Grading.DefaultEnvironment) {
			s.Environment = s.Grading.DefaultEnvironment
		}
	}

	if s.Camera != "" && !data.Cameras.Has(s.Camera) {
		s.Camera = ""
	}
}

// PickEnvironment lights the portrait by an environment, empty for the
// renderer's own lights, which stays picked for the portraits loaded after.
func (s *Staging) PickEnvironment(environment string) {
	s.Environment, s.picked = environment, true
}

// unload releases the cubemaps on the GPU. It needs the OpenGL context.
func (s *Staging) unload() {
	for path, cubemap := range s.cubemaps {
		cubemap.Unload()
		delete(s.cubemaps, path)
	}
}

// EnvironmentKeys and CameraKeys are what can be picked, by name.
func (s *Staging) EnvironmentKeys() []string {
	if s.data == nil {
		return nil
	}

	keys := s.data.Environments.Keys()
	slices.Sort(keys)

	return keys
}

func (s *Staging) CameraKeys() []string {
	if s.data == nil {
		return nil
	}

	keys := s.data.Cameras.Keys()
	slices.Sort(keys)

	return keys
}

// Lighting is the lighting of the environment picked, with its lights placed
// on the portrait as it stands now, or nil for the renderer's own. The
// cubemap is read the first time it is wanted, and the portrait is lit
// without it meanwhile, unless the studio is Blocking.
func (s *Studio) Lighting() *render.Lighting {
	staging := &s.Staging
	if staging.data == nil || staging.Environment == "" {
		return nil
	}

	environment, ok := staging.data.Environments.Get(staging.Environment)
	if !ok {
		return nil
	}

	s.collectCubemaps()

	lighting := &render.Lighting{EnvironmentIntensity: float32(environment.CubemapIntensity.Or(1))}

	if environment.Cubemap != "" {
		lighting.Environment = s.cubemap(environment.Cubemap)
	}

	for _, light := range environment.Lights {
		position := add(s.node(light.PositionNode), mirrored(light.Position.Cartesian()))
		target := add(s.node(light.LookAtNode), mirrored(light.LookAt))

		kind := render.LightSpot

		switch light.Type {
		case staged.LightPoint:
			kind = render.LightPoint
		case staged.LightDirectional:
			kind = render.LightDirectional
		}

		// The files give a spot light's cone as the whole of its angle;
		// the renderer takes the angle from its middle.
		lighting.Lights = append(lighting.Lights, render.Light{
			Kind:             kind,
			Position:         position,
			Direction:        [3]float32{target[0] - position[0], target[1] - position[1], target[2] - position[2]},
			Color:            [3]float32{float32(light.Color[0]), float32(light.Color[1]), float32(light.Color[2])},
			Radius:           float32(light.Radius),
			Falloff:          float32(light.Falloff),
			InnerCone:        float32(light.InnerConeAngle / 2 * math.Pi / 180),
			OuterCone:        float32(light.OuterConeAngle / 2 * math.Pi / 180),
			AffectedByShadow: light.AffectedByShadow,
		})
	}

	settings := staging.data.Settings

	// The shadows are cast from the environment's shadow camera, which
	// stands where the lights do, measured from the game's origin.
	if camera, ok := environment.ShadowCamera.Get(); ok {
		nearFar := camera.NearFar.Or([2]float64{10, 2000})

		lighting.Shadow = &render.Shadow{
			Position:    add(s.node(camera.PositionNode), mirrored(camera.Position.Cartesian())),
			Target:      add(s.node(camera.LookAtNode), mirrored(camera.LookAt)),
			FieldOfView: float32(camera.FOV.Or(45)),
			Near:        float32(nearFar[0]),
			Far:         float32(nearFar[1]),
			KernelScale: float32(settings.ShadowmapKernelScale.Or(1)),
			FadeFactor:  float32(settings.ShadowmapFadeFactor.Or(1)),
		}
	}

	staging.Grading.Grade(lighting, settings)

	if ssao, ok := settings.SSAO.Get(); ok && ssao.Enabled && staging.Grading.Occludes {
		lighting.Occlusion = &render.Occlusion{
			Samples:        ssao.Samples,
			Radius:         float32(ssao.Radius),
			MaxRadius:      float32(ssao.MaxRadius),
			DepthDistance:  float32(ssao.DepthDistance),
			MaxDepth:       float32(ssao.MaxDepth),
			Scale:          float32(ssao.ApplyScale),
			Bias:           float32(ssao.ApplyBias),
			Power:          float32(ssao.ApplyPower),
			BlendFactor:    float32(ssao.BlendFactor),
			Blur:           ssao.BlurEnabled,
			BlurWidth:      float32(ssao.BlurWidth),
			BlurScale:      float32(ssao.BlurScale),
			BlurDepthPower: float32(ssao.BlurDepthPower),
			BlurWeights:    ssao.BlurWeights,
		}
	}

	return lighting
}

// cubemap is a cubemap on the GPU, and nil while it is read, which this
// starts the first time it is asked, or when it could not be read. A studio
// that is Blocking reads it there and then.
func (s *Studio) cubemap(path string) *render.Environment {
	staging := &s.Staging
	if cubemap, ok := staging.cubemaps[path]; ok {
		return cubemap
	}

	set := staging.data.Set
	if set == nil {
		return nil
	}

	if s.Blocking {
		faces, err := readCubemap(set, path)
		s.keepCubemap(cubemapRead{path: path, faces: faces, err: err})

		return staging.cubemaps[path]
	}

	if !staging.reading[path] {
		staging.reading[path] = true

		go func() {
			faces, err := readCubemap(set, path)
			staging.read <- cubemapRead{path: path, faces: faces, err: err}
		}()
	}

	return nil
}

// collectCubemaps uploads the cubemaps read since the portrait was last lit.
func (s *Studio) collectCubemaps() {
	for {
		select {
		case read := <-s.Staging.read:
			s.keepCubemap(read)

		default:
			return
		}
	}
}

// keepCubemap uploads a cubemap read. One that could not be read or uploaded
// is reported, and kept as nil, so that it is not read again.
func (s *Studio) keepCubemap(read cubemapRead) {
	delete(s.Staging.reading, read.path)

	var uploaded *render.Environment

	err := read.err
	if err == nil {
		uploaded, err = s.Renderer.UploadEnvironment(read.faces)
	}

	if err != nil {
		s.problem(fmt.Errorf("%s: %w", read.path, err))
	}

	s.Staging.cubemaps[read.path] = uploaded
}

// readCubemap reads the faces of a cubemap of the folders.
func readCubemap(set *folders.Set, relative string) ([6]*texture.Image, error) {
	found, ok := set.Find(relative)
	if !ok {
		return [6]*texture.Image{}, fmt.Errorf("%s is in none of the folders", relative)
	}

	data, err := os.ReadFile(found.Path)
	if err != nil {
		return [6]*texture.Image{}, err
	}

	return texture.DecodeCubeDDS(data)
}

// look stands the viewer's camera where the camera picked stands, and reports
// whether one is picked.
func (s *Studio) look() bool {
	staging := &s.Staging
	if staging.data == nil || staging.Camera == "" {
		return false
	}

	camera, ok := staging.data.Cameras.Get(staging.Camera)
	if !ok {
		return false
	}

	position := add(s.node(camera.Camera.PositionNode), mirrored(camera.Camera.Position.Cartesian()))
	target := add(s.node(camera.Camera.LookAtNode), mirrored(camera.Camera.LookAt))

	s.Viewer.LookFrom(position, target, camera.Camera.FOV.Or(0))

	return true
}

// node is where the bone a place is measured from is now, in the coordinates
// the models are drawn in: the bone named for the portrait group of the
// game, which only Crusader Kings 3 names by group, of the body, or failing
// that of the head; the game's origin for none, or one neither has.
func (s *Studio) node(node staged.Node) [3]float32 {
	return s.Bone(node.For(s.Data.Assembly.Group))
}

// Bone is where a bone of the portrait is now, in the coordinates the models
// are drawn in: of the body, or failing that of the head; the game's origin
// for none, or one neither has.
func (s *Studio) Bone(name string) [3]float32 {
	if name == "" {
		return [3]float32{}
	}

	for _, model := range []*render.Model{s.Body, s.Head} {
		if model == nil {
			continue
		}

		if _, posed, ok := model.JointPosition(name); ok {
			return posed
		}
	}

	return [3]float32{}
}

// mirrored turns a place of the game's coordinates into the renderer's, the
// mirror of them across x.
func mirrored(place [3]float64) [3]float32 {
	return [3]float32{float32(-place[0]), float32(place[1]), float32(place[2])}
}

// add adds two places.
func add(a, b [3]float32) [3]float32 {
	return [3]float32{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}
