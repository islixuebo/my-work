package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// MeetingDraft 是 AI 从文本中提取出的会议信息。
type MeetingDraft struct {
	Title     string `json:"title"`
	MetAt     string `json:"metAt"`
	Attendees string `json:"attendees"`
	Notes     string `json:"notes"`
}

const meetingExtractSystem = `你是会议信息提取助手。用户会提供一段会议通知、聊天记录、会议原文，或会议通知截图/图片。
请从中提取会议信息，只输出一个 JSON 对象，不要输出代码块标记或任何解释。
JSON 格式：{"title":"会议主题","metAt":"YYYY-MM-DDTHH:mm","attendees":"姓名1,姓名2","notes":"讨论要点"}。
规则：
- 用户会给出「当前时间」，相对日期（今天/明天/后天/下周三等）必须基于当前时间换算，禁止凭空编造年份。
- 无法确定的字段用空字符串，不要编造。
- 时间只有日期时补 T09:00；只有时间没有日期时 metAt 留空。
- attendees 用英文逗号分隔姓名。
- notes 保留原文关键信息，多条用换行加 "- " 前缀。`

// ExtractMeeting 调模型把自由文本/截图解析为结构化会议信息；image 为 data URL，可空。
func (c *Client) ExtractMeeting(ctx context.Context, text, image string) (*MeetingDraft, error) {
	now := time.Now()
	weekday := []string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}[now.Weekday()]
	user := fmt.Sprintf("当前时间：%s（%s）\n\n原文：\n%s",
		now.Format("2006-01-02 15:04"), weekday, text)
	msgs := []Message{
		{Role: "system", Content: meetingExtractSystem},
	}
	if image != "" {
		parts := []any{
			map[string]any{"type": "text", "text": user + "\n\n（附件为会议通知截图/图片，请先读出图片中的文字，再按上述规则提取会议信息；与会议无关的界面文字请忽略。）"},
			map[string]any{"type": "image_url", "image_url": map[string]string{"url": image}},
		}
		msgs = append(msgs, Message{Role: "user", Parts: parts})
	} else {
		msgs = append(msgs, Message{Role: "user", Content: user})
	}
	out, err := c.chat(ctx, msgs, 1200)
	if err != nil {
		return nil, err
	}
	raw := extractJSONObject(out)
	if raw == "" {
		return nil, fmt.Errorf("AI 未返回有效 JSON")
	}
	var d MeetingDraft
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		return nil, fmt.Errorf("解析 AI 结果失败: %w", err)
	}
	d.MetAt = normalizeMetAt(d.MetAt)
	return &d, nil
}

// extractJSONObject 去掉代码块包裹，截取第一个 { 到最后一个 } 的内容。
func extractJSONObject(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	start := strings.Index(s, "{")
	end := strings.LastIndex(s, "}")
	if start < 0 || end <= start {
		return ""
	}
	return strings.TrimSpace(s[start : end+1])
}

// normalizeMetAt 统一成 datetime-local 可用的 YYYY-MM-DDTHH:mm。
func normalizeMetAt(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, "/", "-")
	s = strings.Replace(s, " ", "T", 1)
	if len(s) >= 16 {
		s = s[:16]
	}
	return s
}
