package learnermodel_test

import (
	"math"
	"testing"

	lm "github.com/altnovatrail/learner-model"
	"github.com/altnovatrail/learner-model/detmath"
)

// The level of a skill, Readout.SkillLevel. Every value here is synthetic.

// levelGraph is olympiad maths on the ladder of three bands: a is taught at bands 1 and 3, b at
// none, c and d at band 2, the essay e, with a rubric, at band 2 too, and old is retired, replaced
// by a.
func levelGraph(t *testing.T) lm.Graph {
	t.Helper()
	g, err := lm.NewGraph(olympiad, ladder(), []lm.Skill{
		{ID: topic("a"), Assessability: lm.AssessabilityVerdict},
		{ID: topic("b"), Assessability: lm.AssessabilityVerdict},
		{ID: topic("c"), Assessability: lm.AssessabilityVerdict},
		{ID: topic("d"), Assessability: lm.AssessabilityVerdict},
		{ID: topic("e"), Assessability: lm.AssessabilityRubric},
	}, []lm.RetiredSkill{{ID: topic("old"), ReplacedBy: []string{topic("a")}}}, []lm.Task{
		{ID: olympiad + "/task/one", Band: ladderBand(1), Difficulty: 2, Primary: []string{topic("a")}},
		{ID: olympiad + "/task/three", Band: ladderBand(3), Difficulty: 4, Primary: []string{topic("a")}},
		{ID: olympiad + "/task/two", Band: ladderBand(2), Difficulty: 3, Primary: []string{topic("c"), topic("d"), topic("e")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// levelState is a state of olympiad maths at a level, with practice of a, b, c, the essay e — as
// an earlier version may have left it with a verdict — and the retired old.
func levelState(level float64) lm.State {
	sk := func(name string, correction float64) lm.SkillState {
		return lm.SkillState{Skill: topic(name), Correction: correction, AnswerWeight: 6, EvidenceCount: 3,
			LastPractice: schoolPractice, Stability: 2}
	}
	return lm.State{Kind: lm.StateKind, Modules: []lm.ModuleState{{Module: olympiad, Level: level, AnswerWeight: 12,
		StartBand: ladderBand(2), Skills: []lm.SkillState{sk("a", 0.4), sk("b", -0.2), sk("c", 0.1), sk("e", 0.2), sk("old", 0.3)}}}}
}

// readLevel reads a skill's level of olympiad maths, with the readings of its module and of the
// skill beside it.
func readLevel(t *testing.T, s lm.State, g lm.Graphs, skill string) (lm.SkillLevel, bool, lm.ModuleReadout, lm.SkillReadout) {
	t.Helper()
	r := mustRead(t, s, g, schoolRead, lm.Grade{})
	got, ok := r.SkillLevel(olympiad, skill)
	for _, m := range r.Modules {
		for _, sk := range m.Skills {
			if m.Module == olympiad && sk.Skill == skill {
				return got, ok, m, sk
			}
		}
	}
	t.Fatalf("no reading of %s", skill)
	return got, ok, lm.ModuleReadout{}, lm.SkillReadout{}
}

func TestSkillLevel(t *testing.T) {
	g := lm.Graphs{olympiad: {Graph: levelGraph(t), Current: true}}
	for _, c := range []struct {
		name      string
		level     float64
		levelBand int32 // the place of the band of the module's level, 0 for none
		skill     string
		place     int32
	}{
		{"a module at band 2 masters a at band 1", lm.BandStep, 2, topic("a"), 1},
		{"a module at band 3 masters a at band 3", 2 * lm.BandStep, 3, topic("a"), 3},
		{"a module above its highest band masters a at band 3", 4 * lm.BandStep, 3, topic("a"), 3},
		{"a module below its lowest band masters a at the lowest it is taught at", lm.LevelFloor, 0, topic("a"), 1},
		{"a module at band 1 masters c at band 2, the lowest it is taught at", 0, 1, topic("c"), 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, ok, m, sk := readLevel(t, levelState(c.level), g, c.skill)
			if m.HasLevelBand != (c.levelBand > 0) || m.LevelBand.Place != c.levelBand {
				t.Fatalf("the module's level at %+v, %v, want the place %d", m.LevelBand, m.HasLevelBand, c.levelBand)
			}
			if !ok {
				t.Fatal("no level")
			}
			if want := ladderBand(c.place); got.Band != want {
				t.Errorf("band %+v, want %+v", got.Band, want)
			}
			beta := float64(lm.BandStep * float64(c.place-lm.FirstPlace))
			spread := math.Sqrt(sk.Uncertainty)
			if want := detmath.Sigmoid(sk.Estimate - beta); got.Chance != want {
				t.Errorf("chance %v, want σ(θ + δ − β) = %v", got.Chance, want)
			}
			if want := detmath.Sigmoid(sk.Estimate - spread - beta); got.Low != want {
				t.Errorf("low %v, want %v", got.Low, want)
			}
			if want := detmath.Sigmoid(sk.Estimate + spread - beta); got.High != want {
				t.Errorf("high %v, want %v", got.High, want)
			}
			if !(0 < got.Low && got.Low < got.Chance && got.Chance < got.High && got.High < 1) {
				t.Errorf("not 0 < low < chance < high < 1: %+v", got)
			}
		})
	}
}

func TestSkillLevelNone(t *testing.T) {
	g := lm.Graphs{olympiad: {Graph: levelGraph(t), Current: true}}
	s := levelState(lm.BandStep)
	r := mustRead(t, s, g, schoolRead, lm.Grade{})
	for _, c := range []struct{ name, module, skill string }{
		{"a skill taught at no band", olympiad, topic("b")},
		{"a retired skill", olympiad, topic("old")},
		{"a skill with no practice", olympiad, topic("d")},
		{"a skill with no practice and none in the graph", olympiad, topic("z")},
		{"a skill now with a rubric", olympiad, topic("e")},
		{"a module with no state", school, schoolSkill("division")},
	} {
		if got, ok := r.SkillLevel(c.module, c.skill); ok {
			t.Errorf("%s: %+v, want none", c.name, got)
		}
	}

	gone := lm.Graphs{olympiad: {}}
	if got, ok := mustRead(t, s, gone, schoolRead, lm.Grade{}).SkillLevel(olympiad, topic("a")); ok {
		t.Errorf("a module with no current version: %+v, want none", got)
	}

	bare, err := lm.NewGraph(olympiad, nil, []lm.Skill{{ID: topic("a"), Assessability: lm.AssessabilityVerdict}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	r = mustRead(t, s, lm.Graphs{olympiad: {Graph: bare, Current: true}}, schoolRead, lm.Grade{})
	if got, ok := r.SkillLevel(olympiad, topic("a")); ok {
		t.Errorf("a module with no bands: %+v, want none", got)
	}
}
