package ai

import (
	"fmt"
	"strings"

	"jira-panel/internal/reconcile"
)

// BuildReportPrompt 把核对结果拼成结构化 prompt，不含任何凭证。
func BuildReportPrompt(sprintName string, r reconcile.Result) string {
	var b strings.Builder
	name := sprintName
	if name == "" {
		name = "本周"
	}
	fmt.Fprintf(&b, "以下是 %s 的 JIRA 周计划核对数据：\n\n", name)
	fmt.Fprintf(&b, "统计：计划总数 %d / 完成 %d / 未完成 %d / 逾期 %d / 移走 %d / 新增 %d / 完成率 %s\n\n",
		r.KPI.Total, r.KPI.Completed, r.KPI.Undone, r.KPI.Overdue, r.KPI.Moved, r.KPI.Added, pct(r.KPI.CompletionRate))

	writeIssues(&b, "已完成", r.Completed)
	writeIssues(&b, "未完成", r.Undone)
	writeIssues(&b, "逾期", r.Overdue)
	writeIssues(&b, "新增", r.Added)
	// 移走项单独标注 原周→现周
	if len(r.Moved) > 0 {
		b.WriteString("移走（原周→现周）：\n")
		for _, m := range r.Moved {
			fmt.Fprintf(&b, "- %s %s（%d→%d）截止 %s\n", m.Key, m.Summary, m.FromSprint, m.ToSprint, m.Duedate)
		}
		b.WriteString("\n")
	}

	b.WriteString("请基于以上数据生成周报，严格输出三段：\n")
	b.WriteString("## 本周进展\n## 风险与问题\n## 下周计划\n")
	return b.String()
}

func writeIssues(b *strings.Builder, label string, issues []reconcile.Issue) {
	if len(issues) == 0 {
		fmt.Fprintf(b, "%s：无\n\n", label)
		return
	}
	fmt.Fprintf(b, "%s：\n", label)
	for _, it := range issues {
		fmt.Fprintf(b, "- %s %s（截止 %s）\n", it.Key, it.Summary, it.Duedate)
	}
	b.WriteString("\n")
}

func pct(r *float64) string {
	if r == nil {
		return "N/A"
	}
	return fmt.Sprintf("%.0f%%", *r*100)
}
