package jira

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// Client 是 JIRA REST 客户端。base/token 用锁保护，支持运行时热更新。
type Client struct {
	mu    sync.RWMutex
	base  string
	token string
	http  *http.Client
}

func New(base, token string) *Client {
	// 3s 超时：JIRA 内网实测 0.1s；网络异常时快速失败降级用本地快照/缓存（原 30s 会卡死页面）
	return &Client{base: base, token: token, http: &http.Client{Timeout: 3 * time.Second}}
}

// SetCredentials 运行时热更新 JIRA 地址与 PAT。
func (c *Client) SetCredentials(base, token string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.base = base
	c.token = token
}

// Credentials 返回当前地址与 PAT（供脱敏展示）。
func (c *Client) Credentials() (string, string) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.base, c.token
}

func (c *Client) do(apiPath string, query url.Values) ([]byte, error) {
	c.mu.RLock()
	base, token := c.base, c.token
	c.mu.RUnlock()
	u := base + apiPath
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		msg := body
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return nil, fmt.Errorf("jira http %d: %s", resp.StatusCode, string(msg))
	}
	return body, nil
}

// Myself 用临时客户端验证给定凭据，不污染当前客户端（测试连接用）。
func Myself(base, token string) (string, error) {
	tmp := New(base, token)
	b, err := tmp.do("/rest/api/2/myself", nil)
	if err != nil {
		return "", err
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return "", err
	}
	name, _ := m["displayName"].(string)
	return name, nil
}

// CurrentUser 用当前客户端凭据查当前用户 displayName（与 issue_cache 的 assignee/reporter 存储格式一致）。
func (c *Client) CurrentUser() (string, error) {
	b, err := c.do("/rest/api/2/myself", nil)
	if err != nil {
		return "", err
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return "", err
	}
	name, _ := m["displayName"].(string)
	return name, nil
}
