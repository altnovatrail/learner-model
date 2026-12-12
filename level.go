package learnermodel

import (
	"math"
	"slices"

	"github.com/altnovatrail/learner-model/detmath"
)

// SkillLevel is a skill's level as a chance: of a right answer, with no guessing and no
// forgetting, by the skill's estimate θ + δ, at the middle task of Band, the band the model would
// master the skill at now by the module's level — not the band it is mastered at, which never
// moves down. Low and High are the same chance with the estimate less and plus √v, its band of
// uncertainty: Low ≤ Chance ≤ High, all from 0 to 1.
type SkillLevel struct {
	Band   BandRef
	Chance float64
	Low    float64
	High   float64
}

// SkillLevel gives the level of a skill with practice in a module, at the band the model would
// master the skill at now: the highest band the skill is taught at that is not above the band of
// the module's level, else the lowest band it is taught at — so too when the module's level is
// below its lowest band, which then gives no band of the level to stay under. It reads the
// module's state and the graph of its current version as Read took them, so it gives the same at
// the time of reading and at any moment a replay of the log was read at.
//
// It gives false for a module with no state or no current version, a skill with no practice in
// the module, and a skill the current version does not assess with a verdict — a retired one,
// whose evidence the skills that replaced it carry, or one now without a verdict — or teaches at no
// band, as in a module with no bands.
func (r Readout) SkillLevel(module, skill string) (SkillLevel, bool) {
	mi, ok := r.state.moduleIndex(module)
	if !ok {
		return SkillLevel{}, false
	}
	mg, ok := r.graphs[module]
	if !ok || !mg.Current {
		return SkillLevel{}, false
	}
	g := &mg.Graph
	ms := &r.state.Modules[mi]
	si, ok := ms.skillIndex(skill)
	if !ok {
		return SkillLevel{}, false
	}
	gs, ok := graphSkill(g, skill)
	if !ok || gs.Assessability != AssessabilityVerdict {
		return SkillLevel{}, false
	}
	var below int32 // no band of the level: every band taught is above it
	if b, ok := levelBand(ms.Level, g.Bands); ok {
		below = b.Place
	}
	place, ok := levelPlace(gs.BandsTaught, below)
	if !ok {
		return SkillLevel{}, false
	}
	sk := ms.Skills[si]
	chance, low, high := levelChances(ms.Level+sk.Correction, uncertainty(ms.AnswerWeight, sk.AnswerWeight), place)
	return SkillLevel{Band: bandAt(g, place), Chance: chance, Low: low, High: high}, true
}

// levelPlace is the place of the band a skill would be mastered at now: of the places it is taught
// at, ascending, the highest not above the place of the module's level, else the lowest; false when
// it is taught at none.
func levelPlace(taught []int32, level int32) (int32, bool) {
	if len(taught) == 0 {
		return 0, false
	}
	for _, p := range slices.Backward(taught) {
		if p <= level {
			return p, true
		}
	}
	return taught[0], true
}

// levelChances is σ(e − β) of the middle task of the band at a place, without guessing or
// forgetting, for the estimate e and for e ∓ √v.
func levelChances(estimate, v float64, place int32) (chance, low, high float64) {
	b := beta(place, middleDifficulty)
	spread := math.Sqrt(v)
	return detmath.Sigmoid(estimate - b), detmath.Sigmoid(estimate - spread - b), detmath.Sigmoid(estimate + spread - b)
}
