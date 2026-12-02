package learnermodel_test

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	lm "github.com/altnovatrail/learner-model"
)

// The goal for the tutor set: a record of the log the model does not read. Every value here is
// synthetic.

// The values of the goal's tests.
const (
	goalTime      = epoch + 5*day // when the golden goal was set
	goalMaxItems  = 3             // the most items a goal has
	goalKind      = 4             // the kind that records a goal set
	goalField     = 22            // the field of the goal set in evidence
	goalLaterKind = goalKind + 1
)

// goldenGoal is what GoalSet gives for a goal of a skill, then an area.
func goldenGoal() lm.Evidence {
	return lm.GoalSet([]lm.GoalItem{{Skill: skill("subtraction")}, {Area: "logic"}}, goalTime)
}

// goalBytes encodes a goal set, which must encode.
func goalBytes(t *testing.T, e lm.Evidence) []byte {
	t.Helper()
	b, err := lm.EncodeEvidence(e)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestGoldenGoal(t *testing.T) {
	b := goalBytes(t, goldenGoal())
	golden(t, "goal.binpb", b)
	e, err := lm.DecodeEvidence(b)
	if err != nil {
		t.Fatal(err)
	}
	if !equalEvidence(e, goldenGoal()) {
		t.Errorf("the goal set reads as %+v", e)
	}
	if again := goalBytes(t, e); !bytes.Equal(again, b) {
		t.Errorf("encode(decode(b)) = %x; not b", again)
	}
	// A goal removed is a goal set with no items: field 22 empty, which tells it from an attempt.
	removed := lm.GoalSet(nil, goalTime)
	rb := goalBytes(t, removed)
	if !bytes.HasSuffix(rb, []byte{0xb2, 0x01, 0x00}) {
		t.Errorf("a goal removed is %x, without field 22 empty at its end", rb)
	}
	if e, err := lm.DecodeEvidence(rb); err != nil || !e.HasGoalSet || e.GoalItems != nil || e.PracticeTime != goalTime ||
		e.Kind != lm.EvidenceKind {
		t.Errorf("a goal removed reads as %+v: %v", e, err)
	}
	// Three items, in the order set, not sorted.
	three := lm.GoalSet([]lm.GoalItem{{Area: "numbers"}, {Skill: skill("addition")}, {Area: "logic"}}, goalTime)
	if e, err := lm.DecodeEvidence(goalBytes(t, three)); err != nil || !equalEvidence(e, three) {
		t.Errorf("a goal of three items reads as %+v: %v", e, err)
	}
}

// A goal set moves nothing and reads no graph: Append gives the state as it was, of StateKind,
// and the evidence as it is, and Recompute of a log with goal sets anywhere in it gives the bits
// the log without them gives — over every golden log, the transfer by retired skills and the
// rules in place of a calibration among them.
func TestGoalSetMovesNothing(t *testing.T) {
	goal := goldenGoal()
	empty, given, err := lm.Append(lm.State{}, goal, nil)
	if err != nil || empty.Kind != lm.StateKind || len(empty.Modules) != 0 || !equalEvidence(given, goal) {
		t.Fatalf("a goal set on the empty state gives %+v and %+v: %v", empty, given, err)
	}
	if again, err := lm.Recompute([]lm.Evidence{goal}, nil); err != nil || !sameState(t, again, empty) {
		t.Errorf("Recompute of a log of a goal set gives %+v: %v", again, err)
	}
	// Of a later kind too, as a later version writes it.
	later := goal
	later.Kind = goalLaterKind
	if _, _, err := lm.Append(lm.State{}, later, nil); err != nil {
		t.Errorf("a goal set of a later kind: %v", err)
	}

	read, err := lm.DecodeEvidence(goalBytes(t, goal))
	if err != nil {
		t.Fatal(err)
	}
	removed := lm.GoalSet(nil, goalTime)
	for _, j := range goldenJournals {
		t.Run(j.name, func(t *testing.T) {
			g := j.graphs(t)
			log := j.log()
			for i := range log {
				if j.kind != ownKinds {
					log[i].Kind = j.kind
				}
			}
			want, err := lm.Recompute(log, g)
			if err != nil {
				t.Fatal(err)
			}
			// Goal sets first, in the middle and last.
			mid := len(log) / 2
			with := slices.Concat([]lm.Evidence{goal}, log[:mid], []lm.Evidence{read, removed}, log[mid:], []lm.Evidence{goal})
			got, err := lm.Recompute(with, g)
			if err != nil {
				t.Fatal(err)
			}
			if !sameState(t, got, want) {
				t.Errorf("with goal sets the log gives\n%x\nwithout them\n%x", encodeState(t, got), encodeState(t, want))
			}
			// Appended one by one, with the state through its bytes, as api keeps it.
			var s lm.State
			for n, e := range with {
				next, stored, err := lm.Append(s, e, g)
				if err != nil {
					t.Fatalf("evidence %d: %v", n, err)
				}
				if e.HasGoalSet && (!equalEvidence(stored, e) || s.Kind != 0 && !sameState(t, next, s)) {
					t.Fatalf("evidence %d, a goal set, moves the state or comes back as %+v", n, stored)
				}
				if s, err = lm.DecodeState(encodeState(t, next)); err != nil {
					t.Fatal(err)
				}
			}
			if !sameState(t, s, want) {
				t.Errorf("appended with goal sets the log gives\n%x\nwithout them\n%x", encodeState(t, s), encodeState(t, want))
			}
		})
	}
}

// What a goal set must be: what GoalSet gives, of kind 4 or later, with nothing of an attempt and
// items a goal has. EncodeEvidence and Append refuse the rest alike.
func TestGoalSetRefused(t *testing.T) {
	area := func(a string) lm.GoalItem { return lm.GoalItem{Area: a} }
	for name, change := range map[string]func(*lm.Evidence){
		"kind 3":                 func(e *lm.Evidence) { e.Kind = goalKind - 1 },
		"items without the flag": func(e *lm.Evidence) { e.HasGoalSet = false },
		"four items": func(e *lm.Evidence) {
			e.GoalItems = []lm.GoalItem{area("a"), area("b"), area("c"), area("d")}
		},
		"an area twice":        func(e *lm.Evidence) { e.GoalItems = []lm.GoalItem{area("logic"), area("logic")} },
		"a skill twice":        func(e *lm.Evidence) { e.GoalItems = append(e.GoalItems, e.GoalItems[0]) },
		"an empty item":        func(e *lm.Evidence) { e.GoalItems = []lm.GoalItem{{}} },
		"an area and a skill":  func(e *lm.Evidence) { e.GoalItems = []lm.GoalItem{{Area: "logic", Skill: skill("a")}} },
		"a skill of no module": func(e *lm.Evidence) { e.GoalItems = []lm.GoalItem{{Skill: "counting"}} },
		"a task as a skill":    func(e *lm.Evidence) { e.GoalItems = []lm.GoalItem{{Skill: module + "/task/a"}} },
		"a skill of no ID":     func(e *lm.Evidence) { e.GoalItems = []lm.GoalItem{{Skill: module + "/skill/"}} },
		"an area of no UTF-8":  func(e *lm.Evidence) { e.GoalItems = []lm.GoalItem{area("\xff")} },
		"a task":               func(e *lm.Evidence) { e.Task.ID = module + "/task/x" },
		"a template":           func(e *lm.Evidence) { e.Task.Template = true },
		"a task band":          func(e *lm.Evidence) { e.Task.Band = lm.BandRef{Place: 1, ID: "grade-2"} },
		"a difficulty":         func(e *lm.Evidence) { e.Task.Difficulty = lm.MiddleDifficulty },
		"a key's provenance":   func(e *lm.Evidence) { e.Task.KeyProvenance = lm.ProvenanceAdult },
		"the tags' provenance": func(e *lm.Evidence) { e.Task.SkillTagsProvenance = lm.ProvenanceAdult },
		"a skill of the task":  func(e *lm.Evidence) { e.Task.Primary = []string{skill("a")} },
		"a supporting skill":   func(e *lm.Evidence) { e.Task.Supporting = []string{"core.counting"} },
		"a start band":         func(e *lm.Evidence) { e.StartBand = lm.BandRef{Place: 1, ID: "grade-2"} },
		"an outcome":           func(e *lm.Evidence) { e.Outcome.Kind = lm.OutcomeFirstSubmission },
		"a technique":          func(e *lm.Evidence) { e.TechniqueOnStep = true },
		"a request":            func(e *lm.Evidence) { e.TechniqueOnRequest = true },
		"a leading question":   func(e *lm.Evidence) { e.LeadingQuestionOnRequest = true },
		"explain again":        func(e *lm.Evidence) { e.ExplainAgainCount = 1 },
		"a seen solution":      func(e *lm.Evidence) { e.HasSolutionSeenFact = true },
		"a correction":         func(e *lm.Evidence) { e.LevelSetByAdult = true },
		"a trap":               func(e *lm.Evidence) { e.Traps = []lm.FoundTrap{{ID: module + "/trap/t"}} },
		"an item of the task": func(e *lm.Evidence) {
			e.Task.Items = []lm.TaskItem{{Place: 1}}
			e.Items = []lm.ItemAnswer{{Place: 1}}
		},
	} {
		e := goldenGoal()
		change(&e)
		if _, err := lm.EncodeEvidence(e); !errors.Is(err, lm.ErrInvalid) {
			t.Errorf("a goal set with %s encodes: %v", name, err)
		}
		if _, _, err := lm.Append(lm.State{}, e, lm.Graphs{module: {}}); !errors.Is(err, lm.ErrInvalid) {
			t.Errorf("a goal set with %s appends: %v", name, err)
		}
	}
	full := lm.GoalSet([]lm.GoalItem{area("a"), area("b"), area("c")}, goalTime)
	if len(full.GoalItems) != goalMaxItems {
		t.Fatal("the full goal is not of the most items")
	}
	if _, err := lm.EncodeEvidence(full); err != nil {
		t.Errorf("a goal of three items: %v", err)
	}
	// An area and a skill of one name are two items.
	if _, err := lm.EncodeEvidence(lm.GoalSet([]lm.GoalItem{area(skill("a")), {Skill: skill("a")}}, goalTime)); err != nil {
		t.Errorf("an area and a skill of one name: %v", err)
	}
}

// The reader refuses bytes of a goal set the writer would not give: of a kind before 4, with a
// field of an attempt, without its time, with an item that is not one of an area and a skill, or
// with items GoalSet refuses.
func TestGoalSetCorrupt(t *testing.T) {
	b := goalBytes(t, goldenGoal())
	// The golden goal: field 1, the kind; field 13, the time; field 22, its items.
	fields := splitFields(b)
	if len(fields) != 3 || fields[0].number != 1 || fields[1].number != 13 || fields[2].number != goalField {
		t.Fatalf("the goal set is %x, not fields 1, 13 and 22", b)
	}
	kind, at, items := fields[0].all, fields[1].all, fields[2].all
	// goalOf gives field 22 with the items given, each the bytes of a GoalItem, and goalItems with
	// one; areaOf and skillOf are the bytes of an item of an area and of a skill.
	goalOf := func(items ...[]byte) []byte {
		var inner []byte
		for _, it := range items {
			inner = slices.Concat(inner, []byte{0x0a, byte(len(it))}, it)
		}
		return slices.Concat([]byte{0xb2, 0x01, byte(len(inner))}, inner)
	}
	goalItems := func(item ...byte) []byte { return goalOf(item) }
	areaOf := func(a string) []byte { return slices.Concat([]byte{0x0a, byte(len(a))}, []byte(a)) }
	skillOf := func(s string) []byte { return slices.Concat([]byte{0x12, byte(len(s))}, []byte(s)) }
	for name, bad := range map[string][]byte{
		"kind 3":               slices.Concat([]byte{0x08, goalKind - 1}, at, items),
		"kind 1":               slices.Concat([]byte{0x08, 0x01}, at, items),
		"no time":              slices.Concat(kind, items),
		"no kind":              slices.Concat(at, items),
		"a task":               slices.Concat(kind, []byte{0x12, 0x01, 'x'}, at, items),
		"a template":           slices.Concat(kind, []byte{0x18, 0x00}, at, items),
		"an outcome":           slices.Concat(kind, at, []byte{0x58, 0x00}, items),
		"a skill":              slices.Concat(kind, []byte{0x3a, 0x01, 'a'}, at, items),
		"an item of the task":  slices.Concat(kind, at, item(1), items),
		"a correction":         slices.Concat(kind, at, []byte{0xa8, 0x01, 0x00}, items),
		"the goal twice":       slices.Concat(b, items),
		"an empty item":        slices.Concat(kind, at, goalItems()),
		"an item of both":      slices.Concat(kind, at, goalItems(0x0a, 0x01, 'a', 0x12, 0x01, 'b')),
		"an empty area":        slices.Concat(kind, at, goalItems(0x0a, 0x00)),
		"an area twice":        slices.Concat(kind, at, goalItems(0x0a, 0x01, 'a', 0x0a, 0x01, 'a')),
		"an area of no UTF-8":  slices.Concat(kind, at, goalItems(0x0a, 0x01, 0xff)),
		"the goal as a varint": slices.Concat(kind, at, []byte{0xb0, 0x01, 0x00}),
		"an item as a varint":  slices.Concat(kind, at, []byte{0xb2, 0x01, 0x02, 0x08, 0x00}),
		"an attempt with goal": slices.Concat(evidenceTop(), items),
		"an attempt of kind 3": slices.Concat(kindTop(goalKind-1), items),
		"four items":           slices.Concat(kind, at, goalOf(areaOf("a"), areaOf("b"), areaOf("c"), areaOf("d"))),
		"an item twice":        slices.Concat(kind, at, goalOf(areaOf("a"), skillOf(skill("a")), areaOf("a"))),
		"a skill of no module": slices.Concat(kind, at, goalOf(skillOf("s"))),
		"a task as a skill":    slices.Concat(kind, at, goalOf(skillOf(module+"/task/a"))),
	} {
		if _, err := lm.DecodeEvidence(bad); !errors.Is(err, lm.ErrCorrupt) {
			t.Errorf("a goal set with %s: %v, not ErrCorrupt", name, err)
		}
	}
	// A field it does not know it skips, as in any record.
	if e, err := lm.DecodeEvidence(slices.Concat(b, []byte{0xba, 0x06, 0x02, 'h', 'i'})); err != nil || !equalEvidence(e, goldenGoal()) {
		t.Errorf("a goal set with an unknown field: %+v, %v", e, err)
	}
	// And inside the goal set and its item: field 2 of the set and field 3 of an item, varints.
	unknownInside := slices.Concat(kind, at, []byte{0xb2, 0x01, 0x09, 0x10, 0x01, 0x0a, 0x05, 0x0a, 0x01, 'a', 0x18, 0x01})
	if e, err := lm.DecodeEvidence(unknownInside); err != nil || len(e.GoalItems) != 1 || e.GoalItems[0] != (lm.GoalItem{Area: "a"}) {
		t.Errorf("a goal set with unknown fields inside: %+v, %v", e, err)
	}
	// A skill item reads as one, and an area and a skill of one name are two items.
	if e, err := lm.DecodeEvidence(slices.Concat(kind, at, goalOf(skillOf(skill("a")), areaOf(skill("a"))))); err != nil ||
		len(e.GoalItems) != 2 || e.GoalItems[0] != (lm.GoalItem{Skill: skill("a")}) || e.GoalItems[1] != (lm.GoalItem{Area: skill("a")}) {
		t.Errorf("a goal of a skill and an area: %+v, %v", e, err)
	}
}
