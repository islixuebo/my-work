// Package sine 封装对 SINE 管理端访问统计接口的取数：登录鉴权、分页拉全量、按账号查部门。
package sine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	// DefaultLoginPath 是 SINE 登录接口默认路径，可在配置页覆盖。
	DefaultLoginPath = "/sine/manager/api/auth/login"
	accessStatsPath  = "/sine/manager/api/ops/access-statistics"
	adminUsersPath   = "/sine/manager/api/admin/users"
	pageSize         = 100
	maxPages         = 1000
)

// Client 是 SINE HTTP 客户端。
type Client struct {
	baseURL   string
	loginPath string
	username  string
	password  string
	token     string // 直接粘贴的 token/cookie，非空时跳过登录
	http      *http.Client
}

func New(baseURL, loginPath, username, password, token string) *Client {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if loginPath == "" {
		loginPath = DefaultLoginPath
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = proxyFor(baseURL)
	return &Client{
		baseURL: baseURL, loginPath: loginPath,
		username: username, password: password, token: token,
		http: &http.Client{Timeout: 30 * time.Second, Transport: transport},
	}
}

// proxyFor 显式使用 SINE 目标对应的代理环境变量，避免 NO_PROXY 把 .tcl.com 排除后直连超时。
func proxyFor(rawURL string) func(*http.Request) (*url.URL, error) {
	target, err := url.Parse(rawURL)
	if err != nil || target.Scheme == "" {
		return http.ProxyFromEnvironment
	}
	names := []string{"HTTP_PROXY", "http_proxy"}
	if strings.EqualFold(target.Scheme, "https") {
		names = []string{"HTTPS_PROXY", "https_proxy"}
	}
	for _, name := range names {
		value := strings.TrimSpace(os.Getenv(name))
		if value == "" {
			continue
		}
		proxyURL, err := url.Parse(value)
		if err == nil && proxyURL.Scheme != "" && proxyURL.Host != "" {
			return func(*http.Request) (*url.URL, error) { return proxyURL, nil }
		}
	}
	return http.ProxyFromEnvironment
}

// 原始三级结构（对齐 SINE /ops/access-statistics 响应）。
type RawRecord struct {
	Module         string         `json:"module"`
	ModuleLabel    string         `json:"moduleLabel"`
	VisitCount     int64          `json:"visitCount"`
	SubModuleCount int            `json:"subModuleCount"`
	UserCount      int            `json:"userCount"`
	SubModules     []RawSubModule `json:"subModules"`
}
type RawSubModule struct {
	SubModule      string    `json:"subModule"`
	SubModuleLabel string    `json:"subModuleLabel"`
	VisitCount     int64     `json:"visitCount"`
	UserCount      int       `json:"userCount"`
	Users          []RawUser `json:"users"`
}
type RawUser struct {
	Username   string         `json:"username"`
	CnName     string         `json:"cnName"`
	VisitCount int64          `json:"visitCount"`
	PathCount  int            `json:"pathCount"`
	Operations []RawOperation `json:"operations"`
}
type RawOperation struct {
	Path          string `json:"path"`
	Method        string `json:"method"`
	Operation     string `json:"operation"`
	VisitCount    int64  `json:"visitCount"`
	LastVisitTime string `json:"lastVisitTime"`
}

// DeptInfo 是从用户管理接口解析出的部门信息。
type DeptInfo struct {
	Room   string // 三级：所室
	Center string // 二级：中心
	Group  string // 一级
}

var successCodes = map[int]bool{0: true, 200: true, 220000: true}

// Login 返回可用于后续请求的 token。配了 token 时直接复用，跳过登录。
func (c *Client) Login(ctx context.Context) (string, error) {
	if c.token != "" {
		return strings.TrimSpace(c.token), nil
	}
	if c.username == "" || c.password == "" {
		return "", fmt.Errorf("未配置 SINE 账号密码，也未填写 Token")
	}
	body, _ := json.Marshal(map[string]string{"username": c.username, "password": c.password})
	resp, err := c.do(ctx, http.MethodPost, c.loginPath, bytes.NewReader(body), "")
	if err != nil {
		return "", err
	}
	var root map[string]any
	if err := json.Unmarshal(resp, &root); err != nil {
		return "", fmt.Errorf("解析登录响应失败: %w", err)
	}
	if code, ok := intValue(root["code"]); ok && !successCodes[code] {
		return "", fmt.Errorf("登录失败: code=%d %s", code, messageOf(root))
	}
	token := findToken(root)
	if token == "" {
		return "", fmt.Errorf("登录响应中未找到 token（请检查登录接口路径或改用 Token 配置）")
	}
	c.token = token
	return token, nil
}

// FetchAll 分页拉取指定时间范围的全部访问记录。
func (c *Client) FetchAll(ctx context.Context, token, timeRange string) ([]RawRecord, error) {
	if timeRange == "" {
		timeRange = "7d"
	}
	all := make([]RawRecord, 0)
	total := -1
	for page := 1; page <= maxPages; page++ {
		body, _ := json.Marshal(map[string]any{
			"pageNum": page, "pageSize": pageSize, "timeRange": timeRange,
		})
		resp, err := c.do(ctx, http.MethodPost, accessStatsPath, bytes.NewReader(body), token)
		if err != nil {
			return nil, err
		}
		var root map[string]any
		if err := json.Unmarshal(resp, &root); err != nil {
			return nil, fmt.Errorf("解析访问统计响应失败: %w", err)
		}
		if code, ok := intValue(root["code"]); ok && !successCodes[code] {
			return nil, fmt.Errorf("访问统计接口错误: code=%d %s", code, messageOf(root))
		}
		data := objectOf(root["data"])
		if total < 0 {
			total, _ = intValue(data["total"])
		}
		records := arrayOf(data["records"])
		if len(records) == 0 {
			break
		}
		for _, item := range records {
			var rec RawRecord
			b, _ := json.Marshal(item)
			if json.Unmarshal(b, &rec) == nil {
				all = append(all, rec)
			}
		}
		if total >= 0 && len(all) >= total {
			break
		}
	}
	return all, nil
}

// FetchDept 按精确账号查用户部门（pageSize 不能大，按 filter 单查）。
func (c *Client) FetchDept(ctx context.Context, token, username string) (*DeptInfo, error) {
	q := url.Values{}
	q.Set("pageNum", "1")
	q.Set("pageSize", "10")
	q.Set("filter", username)
	resp, err := c.do(ctx, http.MethodGet, adminUsersPath+"?"+q.Encode(), nil, token)
	if err != nil {
		return nil, err
	}
	var root map[string]any
	if err := json.Unmarshal(resp, &root); err != nil {
		return nil, fmt.Errorf("解析用户接口响应失败: %w", err)
	}
	if code, ok := intValue(root["code"]); ok && !successCodes[code] {
		return nil, fmt.Errorf("用户接口错误: code=%d", code)
	}
	data := root["data"]
	rows := arrayOf(objectOf(data)["records"])
	if len(rows) == 0 {
		rows = arrayOf(objectOf(data)["list"])
	}
	if len(rows) == 0 {
		rows = arrayOf(data)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	deps := arrayOf(objectOf(rows[0])["departments"])
	strs := make([]string, 0, len(deps))
	for _, d := range deps {
		switch v := d.(type) {
		case string:
			strs = append(strs, v)
		case map[string]any:
			if name, ok := v["name"].(string); ok {
				strs = append(strs, name)
			}
		}
	}
	info := &DeptInfo{}
	if len(strs) > 0 {
		info.Group = strs[0]
	}
	if len(strs) > 1 {
		info.Center = strs[1]
	}
	if len(strs) > 2 {
		info.Room = strs[2]
	}
	return info, nil
}

func (c *Client) do(ctx context.Context, method, path string, body io.Reader, token string) ([]byte, error) {
	if path != "" && !strings.HasPrefix(path, "http") {
		path = c.baseURL + "/" + strings.TrimLeft(path, "/")
	}
	req, err := http.NewRequestWithContext(ctx, method, path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json;charset=UTF-8")
	req.Header.Set("Accept", "application/json")
	if token != "" {
		auth := strings.TrimSpace(token)
		switch {
		case strings.HasPrefix(strings.ToLower(auth), "bearer "):
			req.Header.Set("Authorization", auth)
		case strings.Contains(auth, "="):
			req.Header.Set("Cookie", auth)
		default:
			req.Header.Set("Cookie", "sine_prod_session_id="+auth)
		}
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw))[:min(len(strings.TrimSpace(string(raw))), 160)])
	}
	return raw, nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// —— 宽松响应解析：兼容不同 SINE 版本的字段命名 ——

func objectOf(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}
func arrayOf(v any) []any {
	if a, ok := v.([]any); ok {
		return a
	}
	return nil
}
func intValue(v any) (int, bool) {
	switch n := v.(type) {
	case float64:
		return int(n), true
	case json.Number:
		i, e := n.Int64()
		return int(i), e == nil
	case int:
		return n, true
	case string:
		var i int
		_, e := fmt.Sscanf(n, "%d", &i)
		return i, e == nil
	}
	return 0, false
}
func messageOf(root map[string]any) string {
	for _, k := range []string{"msg", "message", "errorMsg"} {
		if s, ok := root[k].(string); ok {
			return s
		}
	}
	return ""
}
func findToken(root map[string]any) string {
	keys := []string{"token", "accessToken", "access_token", "jwt"}
	for _, k := range keys {
		if s, ok := root[k].(string); ok && s != "" {
			return s
		}
	}
	for _, k := range []string{"data", "result"} {
		if sub := objectOf(root[k]); len(sub) > 0 {
			if t := findToken(sub); t != "" {
				return t
			}
		}
	}
	return ""
}
