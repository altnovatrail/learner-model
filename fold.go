package learnermodel

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"
)

// The state is a fold of the evidence log: Recompute folds the whole log from the empty
// state, and Append is one step of the fold over the cache, the same step. So the state an
// appended piece of evidence gives is the state recomputed from the log, bit for bit, as long as
// the cache is kept without loss, which the codec does.

// Append appends a piece of evidence to a state — the cache api keeps — against the graphs of the
// current versions of the modules, and gives the new state and the evidence with the start band
// the step took: the module's, when it has a state, and the evidence's own otherwise. api writes
// both in one transaction. The zero State is the empty one; the state Append gives is of
// StateKind and shares no memory with s, while the evidence it gives shares e's lists.
//
// The step reads only the graph of the evidence's module, and gives the evidence of a skill that
// graph retired to each skill that replaced it, in full. A module whose entry says it has no
// current version moves nothing: its evidence waits in the log. Evidence with no answer moves
// nothing either, and gives a module no state; nor does evidence whose key or skill tags came from
// AI, or whose provenance is not given or one this version does not know. A goal set, which
// GoalSet gives, is no evidence of a skill or a level: Append gives the state as it was, of
// StateKind, and the evidence as it is, and reads no graph for it.
//
// It refuses, with ErrInvalid:
//   - a state of a kind outside 1 to StateKind, unless it is the zero State, one not in its
//     canonical order, one with a skill of a stability below τ₀, and one EncodeState would
//     refuse;
//   - evidence of a kind below 1, evidence EncodeEvidence would refuse but for a later kind — a
//     goal set GoalSet would not give among it —, and evidence but a goal set whose task ID names
//     no module, whose task is not of a difficulty from 1 to 5, or whose task band or start band is
//     at a place below 1;
//   - a choice without its number of options or with fewer than two, an item with reasons of
//     submissions that was never submitted, and an item with an answer, in evidence that weighs,
//     and no slot;
//   - a module with no entry in g, and a graph whose module is not its entry's, whose lists — its
//     skills, the bands each is taught at, its retired skills and the replacements of each — are
//     not in the order NewGraph gives, or with a retired skill that is still a skill or a
//     replacement that is not one.
func Append(s State, e Evidence, g Graphs) (State, Evidence, error) {
	if err := checkInputState(s); err != nil {
		return State{}, Evidence{}, err
	}
	in, err := checkInput(e, g, nil)
	if err != nil {
		return State{}, Evidence{}, err
	}
	out := cloneState(s)
	e = out.append(e, in)
	return out, e, nil
}

// Recompute folds the evidence log, in the order of its numbers, from the empty state, against
// the graphs of the current versions of the modules: Append of each piece of evidence in turn. Its
// errors are Append's, with the index of the evidence in log, from 0. It checks the graph of each
// module once.
func Recompute(log []Evidence, g Graphs) (State, error) {
	s := State{Kind: StateKind}
	checked := map[string]bool{}
	for i, e := range log {
		in, err := checkInput(e, g, checked)
		if err != nil {
			return State{}, &detailError{err, "at index " + strconv.Itoa(i) + " of the log"}
		}
		s.append(e, in)
	}
	return s, nil
}

// NoBound is the moment of ReplayBefore and GoalBefore that takes every record of the log, whatever
// its time.
const NoBound int64 = math.MaxInt64

// ReplayBefore replays the evidence log up to a moment, for the history of the cognitive map: the
// fold, from the empty state, of the records of log whose time — PracticeTime, of an attempt its
// last action, of a correction or a goal set when the adult made it — is before the moment, in
// whole seconds of Unix time, UTC, or of every record with NoBound. It takes them in the order of
// the log, not of their times, which can go backward, against the graphs of the current versions
// of the modules, so that the evidence of a skill a graph retired goes to the skills that replaced
// it, as Recompute gives it. The log is the one api folds: the records it decodes, without the
// evidence of a package withdrawn for a wrong key.
//
// Where Recompute fails on a record Append refuses, ReplayBefore leaves it out and goes on, as api
// leaves it out when it folds the log into its cache by Append: a graph Append refuses leaves out
// every record of its module. It refuses nothing and tells nothing of what it left out. So with
// NoBound, or a moment after every record, it gives the state api's cache holds, and Read of it at
// the moment gives the state of the skills then — the retention and the review dates among them.
// It writes nothing anywhere: the state is computed anew from the log at each call.
func ReplayBefore(log []Evidence, g Graphs, moment int64) State {
	s := State{Kind: StateKind}
	checked := map[string]bool{}
	for _, e := range log {
		if !before(e.PracticeTime, moment) {
			continue
		}
		if in, err := checkInput(e, g, checked); err == nil {
			s.append(e, in)
		}
	}
	return s
}

// before tells whether a record of a time t counts up to a moment: it is before it, or the moment
// is NoBound.
func before(t, moment int64) bool {
	return moment == NoBound || t < moment
}

// input is evidence as the step reads it, once checked: its module, its items paired with their
// answers by place, and the module's entry in the graphs; or a goal set, which has none of them.
type input struct {
	module  string
	items   []item
	graph   ModuleGraph
	goalSet bool
}

// append is the step of the fold on s, which it changes in place, and gives the evidence with the
// start band it took.
func (s *State) append(e Evidence, in input) Evidence {
	s.Kind = StateKind
	if in.goalSet {
		return e
	}
	i, ok := s.moduleIndex(in.module)
	if ok {
		e.StartBand = s.Modules[i].StartBand
	}
	if !in.graph.Current {
		return e
	}
	if ok {
		s.Modules[i].step(e, in.items, &in.graph.Graph)
		return e
	}
	ms := newModule(in.module, e.StartBand)
	if ms.step(e, in.items, &in.graph.Graph) {
		s.Modules = slices.Insert(s.Modules, i, ms)
	}
	return e
}

// newModule is a module before its first evidence, at θ₀ of its start band — a band below it —,
// as both the step and reading take it: the trial series gives θ from θ₀ anew, so the
// start changes no bit of the state, but the step's P of the first evidence is the P reading
// gives.
func newModule(module string, start BandRef) ModuleState {
	return ModuleState{Module: module, StartBand: start, Level: startLevel(start.Place)}
}

// moduleIndex finds a module's state, or where it would stand.
func (s *State) moduleIndex(id string) (int, bool) {
	return slices.BinarySearchFunc(s.Modules, id, func(m ModuleState, id string) int { return strings.Compare(m.Module, id) })
}

// moduleOf gives the module of a full ID, `<publisher>/<name>/<kind>/<ID>`: its first two parts,
// none of the four empty, and the last the rest of the ID, slashes and all. The module is a part
// of the ID itself, so that reading a candidate copies nothing.
func moduleOf(id string) (string, bool) {
	publisher := strings.IndexByte(id, '/')
	if publisher <= 0 {
		return "", false
	}
	name := strings.IndexByte(id[publisher+1:], '/')
	if name <= 0 {
		return "", false
	}
	module := publisher + 1 + name
	kind := strings.IndexByte(id[module+1:], '/')
	if kind <= 0 || module+1+kind+1 == len(id) {
		return "", false
	}
	return id[:module], true
}

// checkInputState checks a state as the step needs it, beside what EncodeState checks: every skill
// has a stability of τ₀ or more, and a trial answer is one the step writes — a point on the scale,
// slots of known kinds, a verdict right or not yet and a positive weight — and the trial series is
// over once n ≥ 5, while before it the module's last evidence was in it.
func checkInputState(s State) error {
	if s.Kind == 0 && len(s.Modules) == 0 {
		return nil
	}
	if err := checkState(s); err != nil {
		return err
	}
	if err := canonicalState(s); err != nil {
		return invalid("a state " + err.Error())
	}
	for _, m := range s.Modules {
		if m.StartBand.Place < firstPlace {
			return invalid("module " + m.Module + " starts at band place " + itoa(m.StartBand.Place))
		}
		if len(m.Trial) > 0 && !m.inTrial() {
			return invalid("module " + m.Module + " keeps trial answers past the trial series")
		}
		// A module has a state once evidence moved it, and while the series lasts that was in it.
		if !m.LastInTrial && m.inTrial() {
			return invalid("module " + m.Module + " in the trial series, whose last evidence was not in it")
		}
		// The guard counts past the series only.
		if m.FailuresInARow != 0 && m.inTrial() {
			return invalid("module " + m.Module + " with a count of the guard of " + itoa(m.FailuresInARow))
		}
		// A skill has a state only once it has been practised, and its stability is then τ₀ or more.
		for _, sk := range m.Skills {
			if !(sk.Stability >= stabilityFloor) {
				return invalid("skill " + sk.Skill + " of a stability below τ₀")
			}
		}
		for _, a := range m.Trial {
			if err := checkTaskPoint("a trial answer of ", m.Module, a.BandPlace, a.Difficulty); err != nil {
				return err
			}
			if err := checkChoices(a.Slots); err != nil {
				return err
			}
			if !knownChecks(a.Slots) || (a.Verdict != VerdictCorrect && a.Verdict != VerdictNotYet) || len(a.Slots) == 0 {
				return invalid("a trial answer of " + m.Module + " with no answer the step reads")
			}
			if !(a.Weight > 0) {
				return invalid("a trial answer of " + m.Module + " of a weight that is not positive")
			}
		}
	}
	return nil
}

// checkInput checks evidence as the step needs it, and gives it as the step reads it. A module in
// checked has had its graph checked already, and checkInput marks the modules it checks there.
func checkInput(e Evidence, g Graphs, checked map[string]bool) (input, error) {
	t := e.Task
	if e.Kind < firstKind {
		return input{}, invalid("evidence of kind " + itoa(e.Kind))
	}
	if err := checkEvidenceContent(e); err != nil {
		return input{}, err
	}
	if e.HasGoalSet {
		return input{goalSet: true}, nil
	}
	module, ok := moduleOf(t.ID)
	if !ok {
		return input{}, invalid("task " + shownBytes(t.ID) + " names no module")
	}
	if err := checkTaskPoint("task ", t.ID, t.Band.Place, t.Difficulty); err != nil {
		return input{}, err
	}
	if e.StartBand.Place < firstPlace {
		return input{}, invalid("evidence of task " + t.ID + " starts at band place " + itoa(e.StartBand.Place))
	}
	items := pairItems(e)
	for _, it := range items {
		if err := checkChoices(it.task.Slots); err != nil {
			return input{}, err
		}
		if !it.answer.Submitted && len(it.answer.Unverdicted) > 0 {
			return input{}, invalid("item " + itoa(it.task.Place) + " of task " + t.ID + " has reasons of submissions and was never submitted")
		}
		// Evidence that weighs nothing is never read, so its answers need no slot.
		if it.answered && len(it.task.Slots) == 0 && weighs(t) {
			return input{}, invalid("item " + itoa(it.task.Place) + " of task " + t.ID + " has an answer and no slot")
		}
	}
	mg, ok := g[module]
	if !ok {
		return input{}, invalid("module " + module + " has no entry in the graphs")
	}
	if mg.Current && !checked[module] {
		if err := checkGraph(module, mg.Graph); err != nil {
			return input{}, err
		}
		if checked != nil {
			checked[module] = true
		}
	}
	return input{module: module, items: items, graph: mg}, nil
}

// checkTaskPoint refuses a point off the module's scale: a band place below 1, or a difficulty
// other than 1 to 5. It names what it refuses as kind + id, joined only when it refuses.
func checkTaskPoint(kind, id string, place, difficulty int32) error {
	if place < firstPlace {
		return invalid(kind + id + " in band place " + itoa(place))
	}
	if difficulty < minDifficulty || difficulty > maxDifficulty {
		return invalid(kind + id + " of difficulty " + itoa(difficulty))
	}
	return nil
}

func checkChoices(slots []Slot) error {
	for _, s := range slots {
		if s.Check == CheckKindChoice && (!s.HasOptions || s.Options < minChoiceOptions) {
			return invalid("a choice of " + itoa(s.Options) + " options")
		}
	}
	return nil
}

// checkGraph checks what the step relies on in a graph: its module, and skills and the bands
// each is taught at, retired skills and the replacements of each in their order, as NewGraph
// gives them; and that the retired skills are no skills of the graph and their replacements are.
func checkGraph(module string, g Graph) error {
	if g.Module != module {
		return invalid("the graph of module " + g.Module + " in the entry of " + module)
	}
	if err := ascending("skills of the graph of "+module, g.Skills, func(a, b Skill) int { return strings.Compare(a.ID, b.ID) }); err != nil {
		return invalid(err.Error())
	}
	for _, s := range g.Skills {
		if err := ascending("bands skill "+s.ID+" is taught at", s.BandsTaught, cmp.Compare[int32]); err != nil {
			return invalid(err.Error())
		}
		// A band it is taught at is a band of the graph: NewGraph derives them from its tasks, and a
		// graph with no bands, which a module with no tasks may have, teaches at none.
		for _, p := range s.BandsTaught {
			if p < firstPlace || int(p) > len(g.Bands) {
				return invalid("skill " + s.ID + " taught at band place " + itoa(p) + ", which the graph of " + module + " does not have")
			}
		}
	}
	if err := ascending("retired skills of the graph of "+module, g.Retired, func(a, b RetiredSkill) int { return strings.Compare(a.ID, b.ID) }); err != nil {
		return invalid(err.Error())
	}
	// The transfer is one step: a retired skill is no skill, and each replacement is one.
	for _, r := range g.Retired {
		if err := ascending("replacements of retired skill "+r.ID, r.ReplacedBy, strings.Compare); err != nil {
			return invalid(err.Error())
		}
		if _, ok := graphSkill(&g, r.ID); ok {
			return invalid("retired skill " + r.ID + " is still a skill of the graph of " + module)
		}
		for _, id := range r.ReplacedBy {
			if _, ok := graphSkill(&g, id); !ok {
				return invalid("retired skill " + r.ID + " replaced by " + id + ", which the graph of " + module + " does not have")
			}
		}
	}
	return nil
}

// cloneState copies a state deeply, so that the copy shares no memory with it.
func cloneState(s State) State {
	out := State{Kind: s.Kind}
	for _, m := range s.Modules {
		m.Trial = slices.Clone(m.Trial)
		for i := range m.Trial {
			m.Trial[i].Slots = slices.Clone(m.Trial[i].Slots)
		}
		m.Traps = slices.Clone(m.Traps)
		m.Skills = slices.Clone(m.Skills)
		for i := range m.Skills {
			m.Skills[i].Traps = slices.Clone(m.Skills[i].Traps)
		}
		out.Modules = append(out.Modules, m)
	}
	return out
}
