package path

import (
	"fmt"
	"slices"
	"time"

	"github.com/Toms-Uluks/go-beyond-your-stack/internal/profile"
)

// recapMinutes is the length of the warm-up after a break.
const recapMinutes = 5

// Progress is where the developer stands on their path today.
type Progress struct {
	Total            int    `json:"total"`
	Done             int    `json:"done"`
	Percent          int    `json:"percent"`
	RemainingMinutes int    `json:"remaining_minutes"`
	Next             *Step  `json:"next,omitempty"`
	Today            []Step `json:"today"`
	// DoneToday are steps finished today; they count against today's budget.
	DoneToday []Step `json:"done_today"`
	// Recap is a short warm-up on the last finished step, offered after a break.
	Recap *Step `json:"recap,omitempty"`
	// MissedDays is how many whole days passed without a finished step.
	MissedDays int       `json:"missed_days"`
	FinishBy   time.Time `json:"finish_by"`
	Message    string    `json:"message"`
	Complete   bool      `json:"complete"`
}

// Track works out progress for a profile on a path at a point in time.
//
// Missing days never piles up a backlog: today is always one session of the
// developer's daily budget. A break of two days or more starts with a short
// recap of the last finished step, and the finish date moves back.
func Track(p Path, prof *profile.Profile, now time.Time) Progress {
	budget := prof.MinutesPerDay
	if budget <= 0 {
		budget = profile.DefaultMinutesPerDay
	}
	today := dayOf(now)
	pr := Progress{Total: len(p.Steps), Today: []Step{}, DoneToday: []Step{}}

	var lastDone *Step
	var lastDoneAt time.Time
	usedToday := 0
	for i, s := range p.Steps {
		at, done := prof.Progress.Done[s.ID]
		if !done {
			pr.RemainingMinutes += s.Minutes
			if pr.Next == nil {
				pr.Next = &p.Steps[i]
			}
			continue
		}
		pr.Done++
		if dayOf(at).Equal(today) {
			pr.DoneToday = append(pr.DoneToday, s)
			usedToday += s.Minutes
		}
		if at.After(lastDoneAt) {
			lastDone, lastDoneAt = &p.Steps[i], at
		}
	}
	if pr.Total > 0 {
		pr.Percent = pr.Done * 100 / pr.Total
	}
	if pr.Next == nil {
		pr.Complete = pr.Total > 0
		pr.Message = "Path complete. Change your goal or add a skill to keep going."
		if pr.Total == 0 {
			pr.Message = "Nothing to learn for this goal: you already have every skill it needs."
		}
		return pr
	}

	if !prof.Progress.LastActive.IsZero() {
		gapDays := int(today.Sub(dayOf(prof.Progress.LastActive)).Hours() / 24)
		if gapDays >= 2 {
			pr.MissedDays = gapDays - 1
		}
	}

	left := budget - usedToday
	if pr.MissedDays >= 2 && lastDone != nil && len(pr.DoneToday) == 0 {
		recap := *lastDone
		recap.Title = "Recap: " + lastDone.Title
		recap.Minutes = recapMinutes
		pr.Recap = &recap
		left -= recapMinutes
	}
	for _, s := range p.Steps {
		if prof.IsDone(s.ID) {
			continue
		}
		if s.Minutes > left && (len(pr.Today) > 0 || len(pr.DoneToday) > 0) {
			break
		}
		pr.Today = append(pr.Today, s)
		left -= s.Minutes
		if left <= 0 {
			break
		}
	}

	pr.FinishBy = finishDate(p, prof, today, budget, usedToday)
	pr.Message = message(pr, budget)
	return pr
}

// finishDate simulates daily sessions over the remaining steps.
func finishDate(p Path, prof *profile.Profile, today time.Time, budget, usedToday int) time.Time {
	day := today
	left := budget - usedToday
	started := usedToday > 0
	for _, s := range p.Steps {
		if prof.IsDone(s.ID) {
			continue
		}
		if s.Minutes > left && started {
			day = day.AddDate(0, 0, 1)
			left = budget
		}
		left -= s.Minutes
		started = true
	}
	return day
}

func message(pr Progress, budget int) string {
	switch {
	case pr.MissedDays >= 2:
		return fmt.Sprintf("Welcome back: %d days off. No catch-up pile: today is still %d minutes, starting with a quick recap. Finish moves to %s.",
			pr.MissedDays, budget, pr.FinishBy.Format("Mon 2 Jan"))
	case pr.MissedDays == 1:
		return fmt.Sprintf("You missed yesterday. That's fine: today is a normal %d-minute session. Finish moves to %s.",
			budget, pr.FinishBy.Format("Mon 2 Jan"))
	case len(pr.DoneToday) > 0 && len(pr.Today) == 0:
		return "Today's session is done. See you tomorrow."
	case pr.Done == 0:
		return fmt.Sprintf("Start with %q. At %d minutes a day you finish on %s.",
			pr.Next.Title, budget, pr.FinishBy.Format("Mon 2 Jan"))
	default:
		return fmt.Sprintf("Next up: %q. On track to finish %s.", pr.Next.Title, pr.FinishBy.Format("Mon 2 Jan"))
	}
}

func dayOf(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// Diff explains what changed between two versions of a path.
type Diff struct {
	Added      []Step `json:"added"`
	Dropped    []Step `json:"dropped"`
	Kept       int    `json:"kept"`
	DoneKept   int    `json:"done_kept"`
	DoneLost   []Step `json:"done_lost"`
	Reordered  bool   `json:"reordered"`
	NextBefore string `json:"next_before,omitempty"`
	NextAfter  string `json:"next_after,omitempty"`
}

// Changed reports whether anything is different.
func (d Diff) Changed() bool {
	return len(d.Added) > 0 || len(d.Dropped) > 0 || d.Reordered
}

// Compare explains how a path changed, and what that means for progress:
// finished steps that are still on the path stay finished.
func Compare(before, after Path, prof *profile.Profile) Diff {
	d := Diff{Added: []Step{}, Dropped: []Step{}, DoneLost: []Step{}}
	inAfter := map[string]bool{}
	for _, s := range after.Steps {
		inAfter[s.ID] = true
	}
	inBefore := map[string]bool{}
	for _, s := range before.Steps {
		inBefore[s.ID] = true
		if !inAfter[s.ID] {
			d.Dropped = append(d.Dropped, s)
			if prof.IsDone(s.ID) {
				d.DoneLost = append(d.DoneLost, s)
			}
		}
	}
	var keptBefore, keptAfter []string
	for _, s := range before.Steps {
		if inAfter[s.ID] {
			keptBefore = append(keptBefore, s.ID)
		}
	}
	for _, s := range after.Steps {
		if !inBefore[s.ID] {
			d.Added = append(d.Added, s)
			continue
		}
		keptAfter = append(keptAfter, s.ID)
		d.Kept++
		if prof.IsDone(s.ID) {
			d.DoneKept++
		}
	}
	d.Reordered = !slices.Equal(keptBefore, keptAfter)
	for _, s := range before.Steps {
		if !prof.IsDone(s.ID) {
			d.NextBefore = s.Title
			break
		}
	}
	for _, s := range after.Steps {
		if !prof.IsDone(s.ID) {
			d.NextAfter = s.Title
			break
		}
	}
	return d
}
