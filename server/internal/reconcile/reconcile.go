package reconcile

import "time"

type Issue struct {
	Key            string
	Summary        string
	StatusCategory string
	Duedate        string
	SprintID       int
}

type MovedIssue struct {
	Issue
	FromSprint int
	ToSprint   int
}

type KPI struct {
	Total          int
	Completed      int
	Undone         int
	Overdue        int
	Moved          int
	Added          int
	CompletionRate *float64
}

type Result struct {
	Completed []Issue
	Undone    []Issue
	Moved     []MovedIssue
	Added     []Issue
	Removed   []Issue
	Overdue   []Issue
	KPI       KPI
}

func Reconcile(baseline, current []Issue, today time.Time) Result {
	ty, tm, td := today.Date()
	todayNorm := time.Date(ty, tm, td, 0, 0, 0, 0, time.UTC)

	bMap := make(map[string]Issue, len(baseline))
	for _, i := range baseline {
		bMap[i.Key] = i
	}
	cMap := make(map[string]Issue, len(current))
	for _, i := range current {
		cMap[i.Key] = i
	}
	var r Result
	for _, bi := range baseline {
		ci, ok := cMap[bi.Key]
		if !ok {
			r.Removed = append(r.Removed, bi)
			continue
		}
		if ci.StatusCategory == "done" {
			r.Completed = append(r.Completed, ci)
		} else {
			r.Undone = append(r.Undone, ci)
		}
		if ci.SprintID != bi.SprintID {
			r.Moved = append(r.Moved, MovedIssue{Issue: ci, FromSprint: bi.SprintID, ToSprint: ci.SprintID})
		}
	}
	for _, ci := range current {
		if _, ok := bMap[ci.Key]; !ok {
			r.Added = append(r.Added, ci)
		}
		if ci.Duedate != "" && ci.StatusCategory != "done" {
			if len(ci.Duedate) >= 10 {
				if d, err := time.Parse("2006-01-02", ci.Duedate[:10]); err == nil && d.Before(todayNorm) {
					r.Overdue = append(r.Overdue, ci)
				}
			}
		}
	}
	total := len(baseline)
	r.KPI = KPI{
		Total:     total,
		Completed: len(r.Completed),
		Undone:    len(r.Undone),
		Overdue:   len(r.Overdue),
		Moved:     len(r.Moved),
		Added:     len(r.Added),
	}
	if total > 0 {
		rate := float64(r.KPI.Completed) / float64(total)
		r.KPI.CompletionRate = &rate
	}
	return r
}

func CurrentSprint(sprints []Sprint, today time.Time) (Sprint, bool) {
	// 归一化到 UTC 日历日期，避免调用方本地时区与 time.Parse 的 UTC 日期错开一天。
	ty, tm, td := today.Date()
	todayNorm := time.Date(ty, tm, td, 0, 0, 0, 0, time.UTC)

	var fallback Sprint
	fallbackSet := false
	latestClosed := Sprint{}
	latestClosedEnd := time.Time{}

	for _, s := range sprints {
		if len(s.StartDate) < 10 || len(s.EndDate) < 10 {
			continue
		}
		start, err1 := time.Parse("2006-01-02", s.StartDate[:10])
		end, err2 := time.Parse("2006-01-02", s.EndDate[:10])
		if err1 != nil || err2 != nil {
			continue
		}
		endInclusive := end.AddDate(0, 0, 1)
		if !todayNorm.Before(start) && todayNorm.Before(endInclusive) {
			return s, true
		}
		if s.State == "future" && !fallbackSet {
			fallback = s
			fallbackSet = true
		}
		if s.State == "closed" && end.After(latestClosedEnd) {
			latestClosed = s
			latestClosedEnd = end
		}
	}
	if fallbackSet {
		return fallback, true
	}
	if !latestClosedEnd.IsZero() {
		return latestClosed, true
	}
	return Sprint{}, false
}

// Sprint 与 jira.Sprint 字段对齐（避免 reconcile 包反向依赖 jira 包）。
type Sprint struct {
	ID        int
	Name      string
	State     string
	StartDate string
	EndDate   string
}

