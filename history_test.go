package learnermodel_test

import (
	"cmp"
	"math/rand/v2"
	"slices"
	"testing"

	lm "github.com/altnovatrail/learner-model"
)

// The history of the cognitive map: the log replayed up to a moment, and the goal for the tutor
// read at a moment with the time each item has stood in it. Every value here is synthetic.

// earlier is the records of log whose time is before the moment, in the order of the log.
func earlier(log []lm.Evidence, moment int64) []lm.Evidence {
	var out []lm.Evidence
	for _, e := range log {
		if e.PracticeTime < moment {
			out = append(out, e)
		}
	}
	return out
}

// apiFold folds a log as api folds it into its cache: Append of each record in turn, with the state
// through its bytes, leaving out a record Append refuses.
func apiFold(t *testing.T, log []lm.Evidence, g lm.Graphs) lm.State {
	t.Helper()
	s := lm.State{Kind: lm.StateKind}
	for _, e := range log {
		next, _, err := lm.Append(s, e, g)
		if err != nil {
			continue
		}
		if s, err = lm.DecodeState(encodeState(t, next)); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

// A week in the middle of a journal: the replay up to its end gives what Recompute gives of the
// records before it, which, with times that only grow, are a prefix of the log; a record at the
// moment itself is the next week's. With no bound, or a moment past every record, it gives the
// state of the whole log, as the cache holds it; before every record, the empty state.
func TestReplayBeforeWeek(t *testing.T) {
	prefixes := 0
	for _, j := range goldenJournals {
		t.Run(j.name, func(t *testing.T) {
			g := j.graphs(t)
			log := j.journal()
			mid := len(log) / 2
			if mid == 0 {
				t.Fatal("a journal of one record has no middle")
			}
			moment := log[mid].PracticeTime
			want := recompute(t, earlier(log, moment), g)
			if got := lm.ReplayBefore(log, g, moment); !sameState(t, got, want) {
				t.Errorf("the week up to record %d gives\n%x\nRecompute of the records before it\n%x", mid, encodeState(t, got), encodeState(t, want))
			}
			if got := lm.ReplayBefore(log, g, moment+1); !sameState(t, got, recompute(t, earlier(log, moment+1), g)) {
				t.Errorf("a moment a second after record %d", mid)
			}
			// Where the times only grow, the records before the moment are a prefix of the log, and
			// the record at the moment is the next week's.
			byTime := func(a, b lm.Evidence) int { return cmp.Compare(a.PracticeTime, b.PracticeTime) }
			if slices.IsSortedFunc(log, byTime) && log[mid-1].PracticeTime < moment {
				prefixes++
				if !sameState(t, want, recompute(t, log[:mid], g)) {
					t.Errorf("the week up to record %d is not Recompute of the log before it", mid)
				}
			}
			whole := recompute(t, log, g)
			first, last := slices.MinFunc(log, byTime).PracticeTime, slices.MaxFunc(log, byTime).PracticeTime
			for _, m := range []int64{lm.NoBound, last + 1} {
				if got := lm.ReplayBefore(log, g, m); !sameState(t, got, whole) || !sameState(t, got, apiFold(t, log, g)) {
					t.Errorf("up to %d the replay is not the state of the whole log", m)
				}
			}
			if got := lm.ReplayBefore(log, g, first); got.Kind != lm.StateKind || len(got.Modules) != 0 {
				t.Errorf("before every record the replay gives %+v", got)
			}
		})
	}
	if prefixes == 0 {
		t.Error("no golden journal has times that only grow")
	}
}

// Records in the order of the log, whose times go backward now and then: the replay takes those
// before the moment in that order, as Recompute of them does, at any moment.
func TestReplayBeforeBackwardTimes(t *testing.T) {
	// logs random logs of 1 to maxEvidence pieces, as the property of appending has them, each read
	// at moments of them; each next piece comes up to maxStep seconds later, less stepBack.
	const (
		logs        = 30
		logStream   = 17
		maxEvidence = 40
		maxStep     = 200000
		stepBack    = 60000
		moments     = 5
	)
	backward := false
	for seed := range uint64(logs) {
		r := rand.New(rand.NewPCG(seed, logStream))
		w := newWorld(t, r)
		var log []lm.Evidence
		at := int64(epoch)
		for n := range 1 + r.IntN(maxEvidence) {
			step := int64(r.IntN(maxStep)) - stepBack
			backward = backward || step < 0
			at += step
			log = append(log, journalEvidence(t, r, w, n, at))
		}
		for range moments {
			moment := log[r.IntN(len(log))].PracticeTime + int64(r.IntN(2))
			want := recompute(t, earlier(log, moment), w.graphs)
			if got := lm.ReplayBefore(log, w.graphs, moment); !sameState(t, got, want) {
				t.Fatalf("seed %d, moment %d: the replay gives\n%x\nRecompute of the records before it\n%x", seed, moment, encodeState(t, got), encodeState(t, want))
			}
		}
	}
	if !backward {
		t.Fatal("no log has a time that goes backward")
	}
}

// A skill retired in the records before the moment goes to its replacements by the graph of the
// current version, as the log would had it named them.
func TestReplayBeforeTransfer(t *testing.T) {
	add, sub, addition2 := skill("addition"), skill("subtraction"), skill("addition2")
	g := versionGraphs(t, []string{addition2, sub}, nil, nil, lm.RetiredSkill{ID: add, ReplacedBy: []string{addition2}})
	log := transferLog([]string{add}, []string{add, sub}, []string{sub}, []string{add}, []string{add, sub}, []string{sub})
	const week = 4 // the records before the week's end
	moment := log[week].PracticeTime
	got := lm.ReplayBefore(log, g, moment)
	want := recompute(t, renamed(log[:week], map[string][]string{add: {addition2}}), g)
	if !sameState(t, got, want) {
		t.Errorf("the week of a retired skill gives\n%+v\nthe log of the current skills\n%+v", got, want)
	}
	var skills []string
	for _, sk := range got.Modules[0].Skills {
		skills = append(skills, sk.Skill)
	}
	if !slices.Equal(skills, []string{addition2, sub}) {
		t.Errorf("the week has skills %v, not the replacement and subtraction", skills)
	}
}

// A record Append refuses is left out, as api's fold leaves it out, where Recompute fails on it:
// evidence of a module with no entry in the graphs, of a task off the scale, of no kind, and a goal
// set with an item twice; the replay goes on past each.
func TestReplayBeforeLeavesOutRefused(t *testing.T) {
	g := foldGraphs(t)
	log := goldenJournals[0].journal()
	mid := len(log) / 2
	at := log[mid].PracticeTime
	stranger := log[mid]
	stranger.Task.ID = "example/stranger/task/a"
	offScale := log[mid]
	offScale.Task.Difficulty = lm.MaxDifficulty + 1
	noKind := log[mid]
	noKind.Kind = 0
	twice := lm.GoalSet([]lm.GoalItem{{Area: "logic"}, {Area: "logic"}}, at)
	refused := []lm.Evidence{stranger, offScale, noKind, twice}
	for _, e := range refused {
		if _, _, err := lm.Append(lm.State{}, e, g); err == nil {
			t.Fatalf("Append takes %+v", e)
		}
	}
	with := slices.Concat(log[:mid], refused, log[mid:])
	if _, err := lm.Recompute(with, g); err == nil {
		t.Fatal("Recompute takes the refused records")
	}
	for _, m := range []int64{at, at + 1, lm.NoBound} {
		want := recompute(t, earlier(log, m), g)
		if got := lm.ReplayBefore(with, g, m); !sameState(t, got, want) || !sameState(t, got, apiFold(t, earlier(with, m), g)) {
			t.Errorf("up to %d the refused records move the replay", m)
		}
	}
}

// The goal for the tutor at a moment: the last goal set before it, each item since the goal set
// from which it has stood without a break.
func TestGoalBefore(t *testing.T) {
	a, b, c := lm.GoalItem{Area: "logic"}, lm.GoalItem{Skill: skill("subtraction")}, lm.GoalItem{Area: "numbers"}
	set := func(at int64, items ...lm.GoalItem) lm.Evidence { return lm.GoalSet(items, at) }
	since := func(pairs ...any) []lm.GoalItemSince {
		var out []lm.GoalItemSince
		for i := 0; i < len(pairs); i += 2 {
			out = append(out, lm.GoalItemSince{Item: pairs[i].(lm.GoalItem), SetAt: pairs[i+1].(int64)})
		}
		return out
	}
	const (
		t1 = int64(epoch + iota*day) // a and b
		t2                           // reordered
		t3                           // a removed
		t4                           // a set again, first
		t5                           // the goal removed
		t6                           // c
	)
	attempt := page(pageSpec{items: 4, right: 3, primary: []string{skill("addition")}, at: t1 + 1})
	refused := set(t3+1, c, c)
	log := []lm.Evidence{set(t1, a, b), attempt, set(t2, b, a), set(t3, b), refused, set(t4, a, b), set(t5), set(t6, c)}
	for _, step := range []struct {
		name   string
		moment int64
		want   []lm.GoalItemSince
	}{
		{"before any goal", t1 - 1, nil},
		{"at the first goal set itself", t1, nil},
		{"after the first", t1 + 1, since(a, t1, b, t1)},
		{"reordered", t2 + 1, since(b, t1, a, t1)},
		{"an item removed, and a goal set refused after it", t3 + day/2, since(b, t1)},
		{"an item set again", t4 + 1, since(a, t4, b, t1)},
		{"the goal removed", t5 + 1, nil},
		{"a new goal", t6 + 1, since(c, t6)},
		{"no bound", lm.NoBound, since(c, t6)},
	} {
		if got := lm.GoalBefore(log, step.moment); !slices.Equal(got, step.want) {
			t.Errorf("%s: %+v, not %+v", step.name, got, step.want)
		}
	}
	// A log with no goal set, golden journals among them, has no goal.
	for _, j := range goldenJournals {
		if got := lm.GoalBefore(j.journal(), lm.NoBound); got != nil {
			t.Errorf("%s: a log with no goal set gives %+v", j.name, got)
		}
	}
	if got := lm.GoalBefore(nil, lm.NoBound); got != nil {
		t.Errorf("the empty log gives %+v", got)
	}
	// The order of the log, not of the times: a goal set written after another, with an earlier
	// time, is the goal past both, and before the later time the only one.
	back := []lm.Evidence{set(t2, a), set(t1, a, b)}
	if got := lm.GoalBefore(back, lm.NoBound); !slices.Equal(got, since(a, t2, b, t1)) {
		t.Errorf("past both goal sets: %+v", got)
	}
	if got := lm.GoalBefore(back, t2); !slices.Equal(got, since(a, t1, b, t1)) {
		t.Errorf("before the later time: %+v", got)
	}
	// The goal read from the log decoded from its bytes, as api reads it.
	var decoded []lm.Evidence
	for _, e := range log {
		if e.HasGoalSet && len(e.GoalItems) == 2 && e.GoalItems[0] == e.GoalItems[1] {
			continue
		}
		d, err := lm.DecodeEvidence(goalBytes(t, e))
		if err != nil {
			t.Fatal(err)
		}
		decoded = append(decoded, d)
	}
	if got := lm.GoalBefore(decoded, t4+1); !slices.Equal(got, since(a, t4, b, t1)) {
		t.Errorf("the decoded log gives %+v", got)
	}
}

// The bound is strict: a record at the moment itself, midnight on a Monday, is the next week's.
func TestReplayBeforeBound(t *testing.T) {
	g := workbookGraphs(t)
	add := []string{skill("addition")}
	const monday = int64(epoch + 7*day)
	log := []lm.Evidence{
		page(pageSpec{items: 4, right: 4, primary: add, at: monday - 1}),
		page(pageSpec{items: 4, right: 4, primary: add, at: monday}),
	}
	for moment, want := range map[int64]int64{monday - 1: 0, monday: 1, monday + 1: 2, lm.NoBound: 2} {
		var got int64
		if s := lm.ReplayBefore(log, g, moment); len(s.Modules) > 0 {
			got = s.Modules[0].Skills[0].EvidenceCount
		}
		if got != want {
			t.Errorf("up to %d the replay counts %d pieces of evidence, not %d", moment, got, want)
		}
	}
}
