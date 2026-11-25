package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	defaultBase  = "https://api.deepseek.com"
	defaultModel = "deepseek-chat"
)

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content,omitempty"`
	// Parts 非空时序列化为多模态 content 数组（文本 + 图片），优先于 Content。
	Parts []any `json:"-"`
}

// MarshalJSON 兼容纯文本与多模态两种消息格式。
func (m Message) MarshalJSON() ([]byte, error) {
	type wire struct {
		Role    string `json:"role"`
		Content any    `json:"content"`
	}
	if len(m.Parts) > 0 {
		return json.Marshal(wire{Role: m.Role, Content: m.Parts})
	}
	return json.Marshal(wire{Role: m.Role, Content: m.Content})
}

// Usage 是一次模型调用返回的 token 用量。
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
	CachedTokens     int `json:"cached_tokens"`
}

type Client struct {
	baseURL string
	apiKey  string
	model   string
	http    *http.Client
	onUsage func(Usage)
}

// SetUsageHook 注册用量回调（每次成功调用后触发，用于写调用日志）。
func (c *Client) SetUsageHook(fn func(Usage)) { c.onUsage = fn }

func New(baseURL, apiKey, model string) *Client {
	return &Client{
		baseURL: normalizeBase(baseURL),
		apiKey:  apiKey,
		model:   model,
		http:    &http.Client{Timeout: 60 * time.Second},
	}
}

// normalizeBase 去尾斜杠；未以 /v1 结尾则补 /v1（兼容官方根地址与 OpenAI 格式中转）。
func normalizeBase(base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		base = defaultBase
	}
	if !strings.HasSuffix(base, "/v1") {
		base += "/v1"
	}
	return base
}

func (c *Client) modelName() string {
	if strings.TrimSpace(c.model) == "" {
		return defaultModel
	}
	return c.model
}

type chatRequest struct {
	Model     string    `json:"model"`
	Messages  []Message `json:"messages"`
	MaxTokens int       `json:"max_tokens,omitempty"`
	Stream    bool      `json:"stream"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
		PromptTokensDetails *struct {
			CachedTokens int `json:"cached_tokens"`
		} `json:"prompt_tokens_details"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// chat 调用 OpenAI 兼容的 /chat/completions，返回 assistant 文本。
func (c *Client) chat(ctx context.Context, msgs []Message, maxTokens int) (string, error) {
	body, err := json.Marshal(chatRequest{
		Model: c.modelName(), Messages: msgs, MaxTokens: maxTokens, Stream: false,
	})
	if err != nil {
		return "", err
	}
	url := c.baseURL + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("deepseek http %d: %s", resp.StatusCode, truncate(string(raw), 300))
	}
	var cr chatResponse
	if err := json.Unmarshal(raw, &cr); err != nil {
		return "", fmt.Errorf("解析响应失败: %v", err)
	}
	if cr.Error != nil && cr.Error.Message != "" {
		return "", fmt.Errorf("deepseek: %s", cr.Error.Message)
	}
	if len(cr.Choices) == 0 {
		return "", fmt.Errorf("deepseek 返回空 choices")
	}
	if cr.Usage != nil {
		u := Usage{
			PromptTokens:     cr.Usage.PromptTokens,
			CompletionTokens: cr.Usage.CompletionTokens,
			TotalTokens:      cr.Usage.TotalTokens,
		}
		if cr.Usage.PromptTokensDetails != nil {
			u.CachedTokens = cr.Usage.PromptTokensDetails.CachedTokens
		}
		if u.TotalTokens == 0 {
			u.TotalTokens = u.PromptTokens + u.CompletionTokens
		}
		if c.onUsage != nil {
			c.onUsage(u)
		}
	}
	return cr.Choices[0].Message.Content, nil
}

const systemPrompt = "你是一位研发团队的周报助手。根据用户提供的 JIRA 周计划核对数据，生成结构化中文周报。只输出周报正文，不要解释。要求输出三段：## 本周进展、## 风险与问题、## 下周计划。语气客观简洁，无数据的分组写「无」。"

// Test 用一句话验证账户与模型名均有效。
func (c *Client) Test(ctx context.Context) (string, error) {
	return c.chat(ctx, []Message{{Role: "user", Content: "请只回复 ok"}}, 16)
}

// ListModels 从上游 GET /v1/models 拉取可用模型 ID 列表（OpenAI 兼容）。
func (c *Client) ListModels(ctx context.Context) ([]string, error) {
	url := c.baseURL + "/models"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("deepseek http %d: %s", resp.StatusCode, truncate(string(raw), 300))
	}
	var mr struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &mr); err != nil {
		return nil, fmt.Errorf("解析模型列表失败: %v", err)
	}
	ids := make([]string, 0, len(mr.Data))
	for _, m := range mr.Data {
		if m.ID != "" {
			ids = append(ids, m.ID)
		}
	}
	return ids, nil
}

// Complete 传周报 prompt 生成周报正文。
func (c *Client) Complete(ctx context.Context, prompt string) (string, error) {
	return c.chat(ctx, []Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: prompt},
	}, 0)
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
