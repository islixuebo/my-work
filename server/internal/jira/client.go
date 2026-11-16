package jira

import (
	"bytes"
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
	http  *http.Client // 交互接口：3s 快速失败，降级用本地快照/缓存
	bulk  *http.Client // 同步分页：大页约 1.2MB，3s 容易截断导致 JSON 解析失败
}

func New(base, token string) *Client {
	return &Client{
		base: base, token: token,
		http: &http.Client{Timeout: 3 * time.Second},
		bulk: &http.Client{Timeout: 30 * time.Second},
	}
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
	return c.doWith(c.http, apiPath, query)
}

// doBulk 用于同步分页查询，避免大页在 3s 内读不完被截断。
func (c *Client) doBulk(apiPath string, query url.Values) ([]byte, error) {
	return c.doWith(c.bulk, apiPath, query)
}

func (c *Client) doWith(cli *http.Client, apiPath string, query url.Values) ([]byte, error) {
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
	resp, err := cli.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		msg := body
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return nil, fmt.Errorf("jira http %d: %s", resp.StatusCode, string(msg))
	}
	return body, nil
}

// doJSON 通用带 body 请求（POST/PUT），供任务编辑反传 JIRA 用。
func (c *Client) doJSON(method, apiPath string, body any) ([]byte, error) {
	c.mu.RLock()
	base, token := c.base, c.token
	c.mu.RUnlock()
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, base+apiPath, rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		msg := respBody
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return nil, fmt.Errorf("jira http %d: %s", resp.StatusCode, string(msg))
	}
	return respBody, nil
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
