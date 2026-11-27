package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"jira-panel/internal/reconcile"
	"jira-panel/internal/sine"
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

// SineRisk 是 SINE 看板风险分析条目。
type SineRisk struct {
	Level  string `json:"level"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

const sineRiskSystem = "你是 SINE 软件交付平台的数据分析助手。根据用户提供的访问统计看板数据，输出 3-5 条风险与建议。只输出 JSON 数组，不要代码块和解释，格式为 [{\"level\":\"high|mid|low|info\",\"title\":\"不超过12字的标题\",\"detail\":\"现象+可执行建议，不超过60字\"}]。"

// BuildSineRiskPrompt 把看板关键指标压缩成 AI 风险分析 prompt。
func BuildSineRiskPrompt(d *sine.Dashboard) string {
	var b strings.Builder
	fmt.Fprintf(&b, "统计范围：%s；生成时间：%s\n", d.TimeRange, d.GeneratedAt)
	fmt.Fprintf(&b, "KPI：总访问 %d / 活跃用户 %d / 覆盖所室 %d / 功能模块 %d / 查询占比 %.1f%% / 通用型功能 %d\n",
		d.KPI.TotalVisits, d.KPI.ActiveUsers, d.KPI.RoomCount, d.KPI.FeatureCount, d.KPI.QueryPct, d.KPI.UniversalCount)
	fmt.Fprintf(&b, "结论：%s\n\n", d.KPI.Conclusion)
	b.WriteString("所室 TOP5（访问/用户/占比/人均/头部用户占比）：\n")
	for i, r := range d.Rooms {
		if i >= 5 {
			break
		}
		fmt.Fprintf(&b, "- %s：%d / %d / %.1f%% / %.1f / %.1f%%\n", r.Name, r.Visits, r.Users, r.Share, r.Avg, r.TopUserShare)
	}
	b.WriteString("\n功能 TOP5（访问/占比/用户/所室数/HHI/类型）：\n")
	for i, f := range d.Features {
		if i >= 5 {
			break
		}
		fmt.Fprintf(&b, "- %s：%d / %.1f%% / %d / %d / %.2f / %s\n", f.Label, f.Visits, f.Share, f.Users, f.RoomCount, f.HHI, f.Kind)
	}
	b.WriteString("\n操作大类：\n")
	for _, c := range d.OpCategories {
		fmt.Fprintf(&b, "- %s：%d / %.1f%%\n", c.Name, c.Visits, c.Share)
	}
	b.WriteString("\n已有规则诊断：\n")
	for _, r := range d.Risks {
		fmt.Fprintf(&b, "- [%s] %s：%s\n", r.Level, r.Title, r.Detail)
	}
	return b.String()
}

// SineRiskAnalysis 基于当前看板数据生成 AI 风险分析。
func (c *Client) SineRiskAnalysis(ctx context.Context, d *sine.Dashboard) ([]SineRisk, error) {
	out, err := c.chat(ctx, []Message{
		{Role: "system", Content: sineRiskSystem},
		{Role: "user", Content: BuildSineRiskPrompt(d)},
	}, 0)
	if err != nil {
		return nil, err
	}
	s := strings.TrimSpace(out)
	if i := strings.Index(s, "["); i >= 0 {
		if j := strings.LastIndex(s, "]"); j > i {
			s = s[i : j+1]
		}
	}
	var risks []SineRisk
	if err := json.Unmarshal([]byte(s), &risks); err != nil {
		return nil, fmt.Errorf("解析 AI 风险结果失败: %w", err)
	}
	if len(risks) == 0 {
		return nil, fmt.Errorf("AI 未返回风险条目")
	}
	return risks, nil
}

// MeetingMinutes 根据会议要点生成结构化纪要。
func (c *Client) MeetingMinutes(ctx context.Context, title, metAt, attendees, notes string) (string, error) {
	return c.chat(ctx, []Message{
		{Role: "system", Content: meetingMinutesSystem},
		{Role: "user", Content: BuildMeetingMinutesPrompt(title, metAt, attendees, notes)},
	}, 0)
}
