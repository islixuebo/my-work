package ai

import (
	"context"
	"fmt"
	"strings"

	"jira-panel/internal/reconcile"
)

// EpicIssue Epic 摘要的数据行。
type EpicIssue struct {
	Key      string
	Summary  string
	Type     string
	Status   string
	Due      string
	Assignee string
}

const epicSummarySystem = "你是研发项目管理助手。根据用户提供的 JIRA Epic 任务列表，输出一段不超过 80 字的中文摘要：先概括该 Epic 在做什么，再点出完成进度与主要风险（如集中于某状态、逾期情况）。只输出摘要正文，不要标题、列表符号和解释。"

// BuildEpicSummaryPrompt 拼接 Epic 摘要 prompt（任务截断到 60 行、标题截断防超长）。
func BuildEpicSummaryPrompt(project, epicTitle string, issues []EpicIssue) string {
	var b strings.Builder
	title := epicTitle
	if title == "" {
		title = "（未提供 Epic 标题）"
	}
	fmt.Fprintf(&b, "项目 %s，Epic「%s」下共 %d 个任务：\n\n", project, title, len(issues))
	n := len(issues)
	if n > 60 {
		n = 60
	}
	for _, it := range issues[:n] {
		fmt.Fprintf(&b, "- %s [%s][%s] %s（负责人 %s，截止 %s）\n",
			it.Key, it.Type, it.Status, truncate(it.Summary, 60), it.Assignee, it.Due)
	}
	if len(issues) > n {
		fmt.Fprintf(&b, "-（其余 %d 条略）\n", len(issues)-n)
	}
	return b.String()
}

const riskSystem = "你是研发项目管理助手。根据用户提供的 JIRA 周计划核对数据，输出风险分析：用 3-5 条要点（每条一行，以 - 开头）指出主要风险，如逾期未完成、多次移出 Sprint、临近截止仍无进展等，每条末尾给一句处理建议。语言简洁客观，中文，不要开场白和总结。"

// BuildRiskPrompt 复用周报的核对数据源生成风险分析 prompt。
func BuildRiskPrompt(sprintName string, r reconcile.Result) string {
	var b strings.Builder
	name := sprintName
	if name == "" {
		name = "本周"
	}
	fmt.Fprintf(&b, "以下是 %s 的 JIRA 周计划核对数据：\n\n", name)
	fmt.Fprintf(&b, "统计：计划总数 %d / 完成 %d / 未完成 %d / 逾期 %d / 移走 %d / 新增 %d / 完成率 %s\n\n",
		r.KPI.Total, r.KPI.Completed, r.KPI.Undone, r.KPI.Overdue, r.KPI.Moved, r.KPI.Added, pct(r.KPI.CompletionRate))
	writeIssues(&b, "未完成", r.Undone)
	writeIssues(&b, "逾期", r.Overdue)
	if len(r.Moved) > 0 {
		b.WriteString("移走（原周→现周）：\n")
		for _, m := range r.Moved {
			fmt.Fprintf(&b, "- %s %s（%d→%d）截止 %s\n", m.Key, m.Summary, m.FromSprint, m.ToSprint, m.Duedate)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// EpicSummary 生成 Epic 分组摘要。
func (c *Client) EpicSummary(ctx context.Context, project, epicTitle string, issues []EpicIssue) (string, error) {
	return c.chat(ctx, []Message{
		{Role: "system", Content: epicSummarySystem},
		{Role: "user", Content: BuildEpicSummaryPrompt(project, epicTitle, issues)},
	}, 0)
}

// RiskAnalysis 基于周计划核对数据生成风险分析。
func (c *Client) RiskAnalysis(ctx context.Context, sprintName string, r reconcile.Result) (string, error) {
	return c.chat(ctx, []Message{
		{Role: "system", Content: riskSystem},
		{Role: "user", Content: BuildRiskPrompt(sprintName, r)},
	}, 0)
}

const meetingMinutesSystem = "你是会议纪要助手。根据用户提供的会议主题、时间、参会人和讨论要点，生成一份结构化的中文会议纪要。严格按以下四段输出，每段用二级标题：## 会议背景、## 讨论要点、## 会议决议、## 待办事项。待办事项用 - [ ] 开头的清单列出，尽量明确责任人。信息不足的段落写「无」。只输出纪要正文，不要开场白和解释。"

// BuildMeetingMinutesPrompt 拼接会议纪要 prompt。
func BuildMeetingMinutesPrompt(title, metAt, attendees, notes string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "会议主题：%s\n", valueOr(title, "（未填写）"))
	fmt.Fprintf(&b, "会议时间：%s\n", valueOr(metAt, "（未填写）"))
	fmt.Fprintf(&b, "参会人员：%s\n\n", valueOr(attendees, "（未填写）"))
	b.WriteString("会议讨论要点：\n")
	b.WriteString(valueOr(notes, "（未填写）"))
	return b.String()
}

func valueOr(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}

// MeetingMinutes 根据会议要点生成结构化纪要。
func (c *Client) MeetingMinutes(ctx context.Context, title, metAt, attendees, notes string) (string, error) {
	return c.chat(ctx, []Message{
		{Role: "system", Content: meetingMinutesSystem},
		{Role: "user", Content: BuildMeetingMinutesPrompt(title, metAt, attendees, notes)},
	}, 0)
}
