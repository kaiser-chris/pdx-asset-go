package studio

import (
	"fmt"
	"slices"

	"github.com/kaiser-chris/pdx-asset-go/anim"
	"github.com/kaiser-chris/pdx-asset-go/model"
	"github.com/kaiser-chris/pdx-asset-go/portrait"
	"github.com/kaiser-chris/pdx-asset-go/render"
	states "github.com/kaiser-chris/pdx-asset-go/state"
	"github.com/kaiser-chris/pdx-parser-go/asset"
	"github.com/kaiser-chris/pdx-parser-go/character"
	"github.com/kaiser-chris/pdx-parser-go/genes"
)

// A portrait plays an animation set of gfx/portraits/portrait_animations,
// idle by default, as the game does: the set says which state of the head and
// which of the torso the portrait starts in, for its sex, and the states of
// the entities' .asset files play the animations and go on from one to the
// next. The head and the torso each go their own way through their states,
// as in the game; the head follows the body's joints wherever its animation
// takes them.
//
// The clock is moved on by the caller, by as long as it likes, so that a
// tool can draw the portrait as it stands at any moment. The samples of an
// animation are read when it is first played and kept; until they are read
// the portrait stays in the pose it is in, unless the studio is Blocking.

// DefaultAnimation is the set a portrait plays unless another is picked.
const DefaultAnimation = "idle"

// Animation is what a portrait plays.
type Animation struct {
	// Set is the set picked, and Variant the variant of it, empty for its
	// default; None is set when the portrait plays nothing, and stands in
	// the pose its meshes are stored in. Paused stops the clock. A change
	// takes effect on Restart.
	Set, Variant string
	None, Paused bool

	// data is what the portrait is made from, which the animation sets and
	// the packs of portrait modifiers they name are of, and the animations
	// read from; states are the states of the body's and the head's
	// entities.
	data                   *portrait.Data
	bodyStates, headStates []asset.State

	// bodyFiles and headFiles are the files of the animations of the body
	// and the head, by their ids.
	bodyFiles, headFiles map[string]string

	// body and head play the states.
	body, head *states.Machine
	seed       uint64

	// samples are the animations read, by their files, nil for one that
	// could not be read, and reading those being read.
	samples map[string]*anim.Animation
	reading map[string]bool
	read    chan animationRead
}

// animationRead is an animation read off the thread that draws.
type animationRead struct {
	file    string
	samples *anim.Animation
	err     error
}

// prepare takes what a portrait is made from: the animation sets, and the
// states and the animations of the body's and the head's entities. A set
// picked before stays picked where the folders still have it.
func (a *Animation) prepare(data *portrait.Data, body, head *model.Model) {
	a.data = data
	a.bodyStates, a.bodyFiles = statesOf(data.Assets, body)
	a.headStates, a.headFiles = statesOf(data.Assets, head)

	if a.read == nil {
		a.read = make(chan animationRead, 16)
		a.samples, a.reading = map[string]*anim.Animation{}, map[string]bool{}
	}

	if a.Set == "" || !data.Animations.Has(a.Set) {
		a.Set, a.Variant = a.defaultSet(), ""
	}
}

// defaultSet is idle where the folders have it, otherwise the first set.
func (a *Animation) defaultSet() string {
	if a.data.Animations.Has(DefaultAnimation) {
		return DefaultAnimation
	}

	if keys := a.data.Animations.Keys(); len(keys) > 0 {
		return keys[0]
	}

	return ""
}

// statesOf are the states of the entity a model was loaded from, and the
// files of the animations its own mesh plays, by their ids.
func statesOf(assets *asset.Assets, loaded *model.Model) ([]asset.State, map[string]string) {
	files := map[string]string{}

	for _, animation := range loaded.Animations {
		if animation.Entity == loaded.Name && animation.Attachment == 0 {
			files[animation.ID] = animation.File
		}
	}

	if assets == nil {
		return nil, files
	}

	definition, ok := assets.Entities.Get(loaded.Name)
	if !ok {
		return nil, files
	}

	return definition.States, files
}

// headChanged takes the animations of a head read again with other parts,
// which are its own entity's as before.
func (a *Animation) headChanged(head *model.Model) {
	_, a.headFiles = statesOf(nil, head)
}

// bodyChanged is headChanged for a body read again, such as dressed in
// other clothes.
func (a *Animation) bodyChanged(body *model.Model) {
	_, a.bodyFiles = statesOf(nil, body)
}

// Restart starts the head and the torso in the states the set picked gives a
// sex, at the beginning.
func (a *Animation) Restart(sex genes.Sex) {
	a.seed++
	a.body, a.head = nil, nil

	if a.None || a.data == nil {
		return
	}

	set, ok := a.data.Animations.Get(a.Set)
	if !ok {
		return
	}

	pair := set.For(sex).Default

	for _, variant := range set.For(sex).Variants {
		if variant.Name == a.Variant {
			pair = variant.Animation
		}
	}

	a.body = states.New(a.bodyStates, pair.Torso, a.seed)
	a.head = states.New(a.headStates, pair.Head, a.seed+1)
}

// Modifiers are the portrait modifiers of what is played for a sex, which
// give it its props; see pdx-parser-go's character.PlayedModifiers. Playing
// nothing gives none.
func (a *Animation) Modifiers(sex genes.Sex) []genes.ModifierChoice {
	if a.None || a.data == nil {
		return nil
	}

	set, ok := a.data.Animations.Get(a.Set)
	if !ok {
		return nil
	}

	return character.PlayedModifiers(set, a.Variant, a.data.Packs, sex)
}

// key tells apart what is played for a sex, for knowing when it changed.
func (a *Animation) key(sex genes.Sex) string {
	if a.None {
		return "none"
	}

	return fmt.Sprintf("%s/%s/%s", a.Set, a.Variant, sex)
}

// Pose moves the clock on by seconds, unless the animation is paused, and
// poses the body, then the head, which follows the body's joints, as their
// states have them. A model whose animation has not been read yet stays as
// it is.
func (s *Studio) Pose(seconds float64) {
	if !s.Loaded() {
		return
	}

	a := &s.Animation
	s.collectAnimations()

	if !a.Paused {
		a.body.Advance(seconds, s.length(a.bodyFiles))
		a.head.Advance(seconds, s.length(a.headFiles))
	}

	s.poseOne(s.Body, a.body, a.bodyFiles)
	s.poseOne(s.Head, a.head, a.headFiles)
}

// poseOne poses a model as its machine has it, or in the pose its meshes are
// stored in for none.
func (s *Studio) poseOne(uploaded *render.Model, machine *states.Machine, files map[string]string) {
	id, seconds, loop, ok := machine.Playing()
	if !ok {
		uploaded.Pose(nil, 0, false, nil)

		return
	}

	samples, ok := s.samplesOf(files[id])
	if !ok {
		return
	}

	uploaded.Pose(samples, seconds, loop, []int{0})
}

// length says how long an animation of a model runs, by its id, once it has
// been read.
func (s *Studio) length(files map[string]string) func(string) (float64, bool) {
	return func(id string) (float64, bool) {
		samples, ok := s.samplesOf(files[id])
		if !ok || samples.FPS <= 0 {
			return 0, false
		}

		return float64(samples.Frames) / float64(samples.FPS), true
	}
}

// samplesOf are the samples of an animation file, and false while they are
// being read, which this starts the first time it is asked, or when the file
// could not be read. A studio that is Blocking reads it there and then.
func (s *Studio) samplesOf(file string) (*anim.Animation, bool) {
	a := &s.Animation
	if file == "" || a.data == nil || a.data.Set == nil {
		return nil, false
	}

	if samples, ok := a.samples[file]; ok {
		return samples, samples != nil
	}

	data := a.data

	if s.Blocking {
		samples, err := data.ReadAnimation(file)
		s.keepAnimation(animationRead{file: file, samples: samples, err: err})

		return samples, samples != nil
	}

	if !a.reading[file] {
		a.reading[file] = true

		go func() {
			samples, err := data.ReadAnimation(file)
			a.read <- animationRead{file: file, samples: samples, err: err}
		}()
	}

	return nil, false
}

// collectAnimations keeps the animations read since the clock last moved.
func (s *Studio) collectAnimations() {
	for {
		select {
		case read := <-s.Animation.read:
			s.keepAnimation(read)

		default:
			return
		}
	}
}

// keepAnimation keeps an animation read. One that could not be read is
// reported, and kept as nil, so that it is not read again.
func (s *Studio) keepAnimation(read animationRead) {
	delete(s.Animation.reading, read.file)

	if read.err != nil {
		s.problem(read.err)
	}

	s.Animation.samples[read.file] = read.samples
}

// Choices are the sets and their variants a sex can play, in order: the
// default set first, then the others by name, each followed by its variants.
func (a *Animation) Choices(sex genes.Sex) []Choice {
	if a.data == nil {
		return nil
	}

	keys := a.data.Animations.Keys()
	slices.Sort(keys)

	if at := slices.Index(keys, DefaultAnimation); at > 0 {
		keys = append([]string{DefaultAnimation}, slices.Delete(keys, at, at+1)...)
	}

	var choices []Choice

	for _, key := range keys {
		set, _ := a.data.Animations.Get(key)
		choices = append(choices, Choice{Set: key})

		for _, variant := range set.For(sex).Variants {
			choices = append(choices, Choice{Set: key, Variant: variant.Name})
		}
	}

	return choices
}

// Choice is a set, or a variant of it, to play.
type Choice struct {
	Set, Variant string
}

// Label is what the choice is shown as: the keys the game gives the set and
// the variant.
func (c Choice) Label() string {
	if c.Variant == "" {
		return c.Set
	}

	return c.Set + " / " + c.Variant
}

// Playing reports whether the body plays a state, as it does once it has
// been restarted in a set that gives its sex one, and not for none.
func (a *Animation) Playing() bool {
	_, _, _, ok := a.body.Playing()

	return ok
}

// Moves reports whether an animation read so far moves a joint: one that
// holds a pose, as Europa Universalis 5's idle stands in bind_pose, of frames
// that all hold the same, does not.
func (a *Animation) Moves() bool {
	for _, samples := range a.samples {
		if samples != nil && samples.Frames > 1 && samples.Changes() != 0 {
			return true
		}
	}

	return false
}
