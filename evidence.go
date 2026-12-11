package learnermodel

import "slices"

// EvidenceKind is the kind of evidence this version writes. It reads every kind up to it, and a
// later one too, skipping what it does not know. Kind 2 adds LeadingQuestionOnRequest, which
// kind 1 does not record, kind 3 LevelSetByAdult, which kinds 1 and 2 do not, kind 4 the goal
// set, HasGoalSet and GoalItems, which only a goal set writes, and kind 5 RungsRaisedCount, which
// kinds 1 to 4 do not record. A goal set is the one record an earlier version refuses rather than
// reads: it names no task, and a version before kind 4 requires one.
const EvidenceKind = 5

// firstKind is the first kind of evidence and of state: a kind below it is no kind.
const firstKind = 1

// leadingQuestionKind is the kind that adds LeadingQuestionOnRequest, field 20: the writer writes
// it from this kind on, the reader requires it there and refuses it below.
const leadingQuestionKind = 2

// correctionKind is the kind that adds LevelSetByAdult, field 21, as leadingQuestionKind adds
// field 20.
const correctionKind = 3

// goalKind is the kind that adds the goal set, field 22: a goal set is of this kind or later, and
// the reader refuses field 22 below it. Unlike fields 20 and 21, only a goal set writes it.
const goalKind = 4

// rungsRaisedKind is the kind that adds RungsRaisedCount, field 23, as leadingQuestionKind adds
// field 20: every record of an attempt writes it from this kind on, a goal set never.
const rungsRaisedKind = 5

// maxGoalItems is the most items a goal for the tutor has.
const maxGoalItems = 3

// OutcomeKind is how an attempt ended. A value this version does not know is kept as its number and
// weighs nothing.
type OutcomeKind int32

const (
	OutcomeUnspecified OutcomeKind = iota
	OutcomeFirstSubmission
	OutcomeAfterHint
	OutcomeWithSketch
	OutcomeSolutionShown
	OutcomeLeftUnfinished
	OutcomeUnchecked
	// OutcomeAnswersUsedUp is a task with answer options whose last answer was wrong too, closed by
	// the program: a failure, which its items' first verdicts already carry.
	OutcomeAnswersUsedUp
)

// Outcome is the outcome of an attempt, with the rung of the hint after which it ended, when
// HasRung: from 1, for OutcomeAfterHint.
type Outcome struct {
	Kind    OutcomeKind
	Rung    int32
	HasRung bool
}

// Verdict is an item's verdict: right or not yet. A value this version does not know is kept as
// its number, and its item reads as one with no answer.
type Verdict int32

const (
	VerdictUnspecified Verdict = iota
	VerdictCorrect
	VerdictNotYet
)

// UnverdictedReason is why a submission gave no verdict.
type UnverdictedReason int32

const (
	UnverdictedUnspecified UnverdictedReason = iota
	UnverdictedUnreadableBlank
	UnverdictedUnreadableOther
	UnverdictedUnchecked
)

// ItemAnswer is what happened to one item in the attempt, by its place.
type ItemAnswer struct {
	Place     int32
	Submitted bool
	// Unverdicted is why each submission before the first verdict gave none, in their order.
	Unverdicted []UnverdictedReason
	// FirstVerdict is the item's first verdict, when HasFirstVerdict, and WrongBeforeFirst the
	// number of wrong answers in the attempt before the submission that gave it.
	FirstVerdict     Verdict
	HasFirstVerdict  bool
	WrongBeforeFirst int32
	// FinalVerdict is the item's verdict at the end, when HasFinalVerdict.
	FinalVerdict    Verdict
	HasFinalVerdict bool
	// WrongBeforeFirstCorrect is the number of wrong answers in the attempt before the item's
	// first correct verdict, when HasFirstCorrect.
	WrongBeforeFirstCorrect int32
	HasFirstCorrect         bool
}

// FoundTrap is a trap the program found in the attempt by a wrong value.
type FoundTrap struct {
	ID         string
	Skills     []string // its skills in the trap catalog of the attempt's version, by full ID
	ItemPlaces []int32  // where it was found, ascending
}

// Evidence is the evidence of one finished attempt: its observations, not the model's conclusions,
// so that a later version recomputes the state from it. Two records of the log are no attempt but
// take its form: an adult's correction of a module's level, LevelCorrection, and a goal for the
// tutor set, GoalSet.
type Evidence struct {
	Kind      int32
	Task      Task
	StartBand BandRef
	Outcome   Outcome
	// PracticeTime is the time of the attempt's last action, in whole seconds of Unix time, UTC; of a
	// correction or a goal set, when the adult made it.
	PracticeTime       int64
	TechniqueOnStep    bool
	TechniqueOnRequest bool
	// LeadingQuestionOnRequest is whether a hint the learner asked for gave the task's leading
	// question, which a hint gives only before the first wrong answer. Kind 1 does not record it, and
	// it is false there.
	LeadingQuestionOnRequest bool
	ExplainAgainCount        int32
	// RungsRaisedCount is how many rungs of the hint ladder the learner raised by "More hint", with
	// no wrong answer. The model does not read it. Kinds 1 to 4 do not record it, and it is 0 there.
	RungsRaisedCount    int32
	SolutionSeenBefore  bool
	HasSolutionSeenFact bool // false for a template, whose instances differ
	// Items holds what happened to each item; the slots and the item's own skills are in Task.
	Items []ItemAnswer
	Traps []FoundTrap // ordered by ID byte by byte
	// LevelSetByAdult tells that the evidence is no attempt but an adult's correction of the
	// module's level, as LevelCorrection gives it. Kinds 1 and 2 do not record it, and it is
	// false there.
	LevelSetByAdult bool
	// HasGoalSet tells that the evidence is no attempt but a goal for the tutor set, as GoalSet
	// gives it, and GoalItems are its items in order, none when the goal was removed. Kinds 1 to 3
	// do not record it.
	HasGoalSet bool
	GoalItems  []GoalItem
}

// GoalItem is an item of the goal for the tutor: an area, by its code in the module format's
// closed list, or a skill, by its full ID. Exactly one of the two is set.
type GoalItem struct {
	Area  string
	Skill string
}

// levelKind is the kind of entry the ID of a correction's task names in place of a task's: no
// kind of the format's, so that it names no entry of a module.
const levelKind = "/level/"

// LevelCorrection gives the evidence of an adult's correction of the level of a module, by its
// full ID: the band the adult set, by its place and ID in the module's current
// version, at a time in whole seconds of Unix time, UTC, with the start band api gives any evidence
// of the module, by BandByGrade. Append sets the module's level in that band in one step, or keeps
// it when it stands there already, ends the trial series and starts the guard's count anew, so
// that a repeat changes nothing; a band above the version's highest is the highest. Its task is
// no task: its ID is `<module>/level/<band ID>`, its band the band set and its difficulty 3, the
// band's middle, where the level goes, and the adult its provenance; it has no skills and no
// items, so that a version before kind 3, which does not know LevelSetByAdult, reads it as
// evidence with no answer, which moves nothing.
func LevelCorrection(module string, band, start BandRef, at int64) Evidence {
	return Evidence{
		Kind: EvidenceKind,
		Task: Task{
			ID: module + levelKind + band.ID, Band: band, Difficulty: middleDifficulty,
			KeyProvenance: ProvenanceAdult, SkillTagsProvenance: ProvenanceAdult,
		},
		StartBand:       start,
		PracticeTime:    at,
		LevelSetByAdult: true,
	}
}

// GoalSet gives the evidence of a goal for the tutor set: its items in order, the first the most
// important, none when the goal is removed, at a time in whole seconds of Unix time, UTC. It names
// no task, no module and no band, and holds nothing of an attempt: the model does not read it, and
// Append and Recompute take it and move nothing, with no graph; what the goal was at a moment is
// read from these records of the log. EncodeEvidence and Append refuse, and DecodeEvidence reads
// as corrupt, more than three items, an item twice, an item that is neither an area nor a skill or
// is both, and a skill that is no full skill ID, `<publisher>/<module>/skill/<ID>`: whether an area
// is on the format's list, and a skill in a graph, api checks. A version before kind 4 refuses the
// record — DecodeEvidence with ErrCorrupt, for it lacks a task, and Append with ErrInvalid, for its
// task names no module —, so that it never reads it as an attempt.
func GoalSet(items []GoalItem, at int64) Evidence {
	return Evidence{Kind: EvidenceKind, PracticeTime: at, HasGoalSet: true, GoalItems: items}
}

// GoalItemSince is an item of the goal for the tutor and since when it has stood in the goal
// without a break: SetAt is the time of the goal set that put it there, in whole seconds of Unix
// time, UTC.
type GoalItemSince struct {
	Item  GoalItem
	SetAt int64
}

// GoalBefore reads the goal for the tutor in force at a moment from the evidence log: the items of
// the last goal set of log, in the order of the log, whose time is before the moment, in whole
// seconds of Unix time, UTC, or of the last one with NoBound; each item with the time of the goal
// set from which it has stood in the goal without a break, so that a goal set that only reorders
// the items keeps their times, and an item removed and set again has the time it was set again.
// With no goal set before the moment, or the last one empty — the goal removed —, there is no goal
// and it gives none. It reads only the goal sets of the log, as ReplayBefore takes the records, and
// leaves out a goal set Append refuses; it reads no graph, and an item stays as it was set, its
// skill retired or its module gone too. It writes nothing anywhere.
func GoalBefore(log []Evidence, moment int64) []GoalItemSince {
	var goal []GoalItemSince
	for _, e := range log {
		if !e.HasGoalSet || !before(e.PracticeTime, moment) {
			continue
		}
		if _, err := checkInput(e, nil, nil); err != nil {
			continue
		}
		var next []GoalItemSince
		for _, it := range e.GoalItems {
			since := e.PracticeTime
			if i := slices.IndexFunc(goal, func(g GoalItemSince) bool { return g.Item == it }); i >= 0 {
				since = goal[i].SetAt
			}
			next = append(next, GoalItemSince{Item: it, SetAt: since})
		}
		goal = next
	}
	return goal
}
