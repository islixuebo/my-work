package reconcile

import (
	"testing"
	"time"
)

func TestReconcile(t *testing.T) {
	base := []Issue{
		{Key: "A", StatusCategory: "new", SprintID: 1, Duedate: "2026-11-10"},
		{Key: "B", StatusCategory: "new", SprintID: 1, Duedate: "2026-11-30"},
	}
	cur := []Issue{
		{Key: "A", StatusCategory: "done", SprintID: 1, Duedate: "2026-11-10"}, // 完成
		{Key: "B", StatusCategory: "new", SprintID: 2, Duedate: "2026-11-30"},  // 移走(1->2)
		{Key: "C", StatusCategory: "new", SprintID: 1, Duedate: "2026-11-01"},  // 新增且逾期
	}
	today := time.Date(2026, 11, 15, 0, 0, 0, 0, time.Local)
	r := Reconcile(base, cur, today)
	if len(r.Completed) != 1 || r.Completed[0].Key != "A" {
		t.Fatalf("completed 错误: %+v", r.Completed)
	}
	if len(r.Moved) != 1 || r.Moved[0].ToSprint != 2 || r.Moved[0].FromSprint != 1 {
		t.Fatalf("moved 错误: %+v", r.Moved)
	}
	if len(r.Added) != 1 || r.Added[0].Key != "C" {
		t.Fatalf("added 错误: %+v", r.Added)
	}
	if len(r.Overdue) != 1 || r.Overdue[0].Key != "C" {
		t.Fatalf("overdue 错误: %+v", r.Overdue)
	}
	if r.KPI.Total != 2 || r.KPI.Completed != 1 || r.KPI.Moved != 1 || r.KPI.Added != 1 || r.KPI.Overdue != 1 {
		t.Fatalf("KPI 错误: %+v", r.KPI)
	}
	if r.KPI.CompletionRate == nil || *r.KPI.CompletionRate != 0.5 {
		t.Fatalf("完成率错误: %+v", r.KPI.CompletionRate)
	}
}

func TestCurrentSprint(t *testing.T) {
	sprints := []Sprint{
		{ID: 1, Name: "WK26-46", State: "closed", StartDate: "2026-11-09", EndDate: "2026-11-13"},
		{ID: 2, Name: "WK26-47", State: "active", StartDate: "2026-11-16", EndDate: "2026-11-20"},
		{ID: 3, Name: "WK26-48", State: "future", StartDate: "2026-11-23", EndDate: "2026-11-27"},
	}
	// 落在 active sprint 内
	s, ok := CurrentSprint(sprints, time.Date(2026, 11, 17, 0, 0, 0, 0, time.Local))
	if !ok || s.ID != 2 {
		t.Fatalf("当前周应为 WK26-47(id=2), got %+v ok=%v", s, ok)
	}
	// 落在间隙 -> 取最近 future
	s, ok = CurrentSprint(sprints, time.Date(2026, 11, 14, 0, 0, 0, 0, time.Local))
	if !ok || s.ID != 3 {
		t.Fatalf("间隙应取 future WK26-48(id=3), got %+v ok=%v", s, ok)
	}
	// 全部过去 -> 取最近 closed
	s, ok = CurrentSprint(sprints[:1], time.Date(2026, 11, 15, 0, 0, 0, 0, time.Local))
	if !ok || s.ID != 1 {
		t.Fatalf("全过去应取最近 closed(id=1), got %+v ok=%v", s, ok)
	}
}
