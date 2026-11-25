package jira

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

var sprintIDRe = regexp.MustCompile(`id=(\d+)`)

// projectOf 从 issue key 提取项目前缀（如 SDCDN-6 → SDCDN）。
func projectOf(key string) string {
	if i := strings.LastIndex(key, "-"); i > 0 {
		return key[:i]
	}
	return ""
}

type Issue struct {
	Key            string          `json:"key"`
	Project        string          `json:"project"`
	Summary        string          `json:"summary"`
	Type           string          `json:"type"`
	Status         string          `json:"status"`
	StatusCategory string          `json:"statusCategory"`
	Priority       string          `json:"priority"`
	Assignee       string          `json:"assignee"`
	Reporter       string          `json:"reporter"`
	Duedate        string          `json:"duedate"`
	DeliveryDate   string          `json:"deliveryDate,omitempty"`
	ParentKey      string          `json:"parentKey,omitempty"`
	EpicKey        string          `json:"epicKey"`
	SprintID       int             `json:"sprintId"`
	System         string          `json:"system"`
	Version        string          `json:"version"`       // fixVersions 版本名，多个用「、」连接
	Raw            json.RawMessage `json:"raw,omitempty"` // JIRA 完整 fields 原始 JSON（所有字段）
}

// RawMap 把完整 fields JSON 转为可写入 Mongo 的 map。
func (i Issue) RawMap() map[string]any {
	if len(i.Raw) == 0 {
		return nil
	}
	var m map[string]any
	if json.Unmarshal(i.Raw, &m) != nil {
		return nil
	}
	return m
}

type searchResult struct {
	Issues []struct {
		Key    string          `json:"key"`
		Fields json.RawMessage `json:"fields"`
	} `json:"issues"`
}

type issueFields struct {
	Summary   string `json:"summary"`
	Issuetype struct {
		Name string `json:"name"`
	} `json:"issuetype"`
	Status struct {
		Name           string `json:"name"`
		StatusCategory struct {
			Key string `json:"key"`
		} `json:"statusCategory"`
	} `json:"status"`
	Priority struct {
		Name string `json:"name"`
	} `json:"priority"`
	Assignee struct {
		DisplayName string `json:"displayName"`
	} `json:"assignee"`
	Reporter struct {
		DisplayName string `json:"displayName"`
	} `json:"reporter"`
	Duedate      string          `json:"duedate"`
	DeliveryDate string          `json:"customfield_10300"` // 交付日（SDCDN 数字化需求）
	Parent       json.RawMessage `json:"parent"`            // 子任务的父任务
	Epic         json.RawMessage `json:"customfield_10107"`
	Sprint       json.RawMessage `json:"customfield_10108"`
	System       json.RawMessage `json:"customfield_10348"`
	FixVersions  []struct {
		Name string `json:"name"`
	} `json:"fixVersions"`
}

// versionNames 拼接 fixVersions 名称。
func versionNames(vs []struct {
	Name string `json:"name"`
}) string {
	names := make([]string, 0, len(vs))
	for _, v := range vs {
		if v.Name != "" {
			names = append(names, v.Name)
		}
	}
	return strings.Join(names, "、")
}

// parentKeyOf 提取父任务 key（{"id":"...","key":"XXX-1",...}）。
func parentKeyOf(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var obj struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil {
		return obj.Key
	}
	return ""
}

// epicKeyOf 兼容 Epic 字段两种形态：{"key":"..."} 对象 或 字符串。
func epicKeyOf(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var obj struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil && obj.Key != "" {
		return obj.Key
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	return ""
}

// systemOf 提取「系统」字段值，兼容 option 对象 {"value":"SINE"} 或字符串。
func systemOf(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var obj struct {
		Value string `json:"value"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil {
		return obj.Value
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	return ""
}

// sprintIDOf 兼容 Sprint 字段形态：
//   - 对象数组 [{"id":575,...}]
//   - 字符串数组 ["com.atlassian...Sprint@x[id=575,rapidViewId=...,name=WK26-47,...]"]（Jira Server 实际返回）
//
// 从中提取 id= 后面的数字。
func sprintIDOf(raw json.RawMessage) int {
	if len(raw) == 0 {
		return 0
	}
	// 形态一：对象数组
	var arr []struct {
		ID int `json:"id"`
	}
	if err := json.Unmarshal(raw, &arr); err == nil && len(arr) > 0 && arr[0].ID != 0 {
		return arr[0].ID
	}
	// 形态二：字符串数组，正则提取 id=数字
	var strs []string
	if err := json.Unmarshal(raw, &strs); err == nil {
		m := sprintIDRe.FindStringSubmatch(strings.Join(strs, ","))
		if len(m) == 2 {
			if id, e := strconv.Atoi(m[1]); e == nil {
				return id
			}
		}
	}
	return 0
}

func (c *Client) SprintIssues(sprintID int) ([]Issue, error) {
	return c.searchJQL(fmt.Sprintf("project = SDCDIGI AND sprint = %d ORDER BY key ASC", sprintID))
}

// SearchIssues 按任意 JQL 查询（增量同步等场景）。
func (c *Client) SearchIssues(jql string) ([]Issue, error) {
	return c.searchJQL(jql)
}

// IssuesByKeys 按 key 批量查询（关注任务详情用），JQL 引号包裹防特殊字符。
func (c *Client) IssuesByKeys(keys []string) ([]Issue, error) {
	if len(keys) == 0 {
		return []Issue{}, nil
	}
	quoted := make([]string, len(keys))
	for i, k := range keys {
		quoted[i] = `"` + k + `"`
	}
	return c.searchJQL("key in (" + strings.Join(quoted, ",") + ") ORDER BY key ASC")
}

// Transition 是任务的可用状态流转。
type Transition struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	To   struct {
		Name string `json:"name"`
	} `json:"to"`
}

// GetTransitions 获取任务可用的状态流转（改状态用）。
func (c *Client) GetTransitions(key string) ([]Transition, error) {
	b, err := c.do("/rest/api/2/issue/"+url.PathEscape(key)+"/transitions", url.Values{})
	if err != nil {
		return nil, err
	}
	var r struct {
		Transitions []Transition `json:"transitions"`
	}
	if e := json.Unmarshal(b, &r); e != nil {
		return nil, fmt.Errorf("解析 transitions 失败: %w", e)
	}
	return r.Transitions, nil
}

// ApplyTransition 执行状态流转。
func (c *Client) ApplyTransition(key, transitionID string) error {
	_, err := c.doJSON(http.MethodPost, "/rest/api/2/issue/"+url.PathEscape(key)+"/transitions",
		map[string]any{"transition": map[string]string{"id": transitionID}})
	return err
}

// UpdateFields 更新任务字段（summary/priority/duedate/description；assignee 需传账号 name）。
func (c *Client) UpdateFields(key string, fields map[string]any) error {
	_, err := c.doJSON(http.MethodPut, "/rest/api/2/issue/"+url.PathEscape(key),
		map[string]any{"fields": fields})
	return err
}

// CreateIssue 在 JIRA 创建问题，返回新问题的 key。
func (c *Client) CreateIssue(fields map[string]any) (string, error) {
	b, err := c.doJSON(http.MethodPost, "/rest/api/2/issue", map[string]any{"fields": fields})
	if err != nil {
		return "", err
	}
	var result struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(b, &result); err != nil || result.Key == "" {
		return "", fmt.Errorf("解析创建结果失败: %v", err)
	}
	return result.Key, nil
}

// ListPriorities JIRA 全局优先级列表（编辑下拉用）。
func (c *Client) ListPriorities() ([]Priority, error) {
	b, err := c.do("/rest/api/2/priority", url.Values{})
	if err != nil {
		return nil, err
	}
	var ps []Priority
	if e := json.Unmarshal(b, &ps); e != nil {
		return nil, fmt.Errorf("解析 priority 失败: %w", e)
	}
	return ps, nil
}

// Priority 是 JIRA 优先级。
type Priority struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// JiraVersion 是项目版本（fixVersions 用 ID 回写）。
type JiraVersion struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Archived    bool   `json:"archived,omitempty"`
	Released    bool   `json:"released,omitempty"`
	ReleaseDate string `json:"releaseDate,omitempty"`
}

// ListVersions 返回项目已有版本列表。
func (c *Client) ListVersions(project string) ([]JiraVersion, error) {
	b, err := c.do("/rest/api/2/project/"+url.PathEscape(project)+"/versions", nil)
	if err != nil {
		return nil, err
	}
	var vs []JiraVersion
	if err := json.Unmarshal(b, &vs); err != nil {
		return nil, fmt.Errorf("解析版本列表失败: %w", err)
	}
	return vs, nil
}

// CreateVersion 在项目中创建版本，返回带 ID 的版本对象。
func (c *Client) CreateVersion(project, name string) (*JiraVersion, error) {
	b, err := c.doJSON(http.MethodPost, "/rest/api/2/version", map[string]any{
		"project": project, "name": name, "description": "由个人工作台发布版本功能创建",
	})
	if err != nil {
		return nil, err
	}
	var v JiraVersion
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, fmt.Errorf("解析新建版本失败: %w", err)
	}
	return &v, nil
}

// AssignableUsers 返回任务可分配的用户（经办人选择用）。
// JIRA Server 该接口不支持 startAt 分页（每页返回相同结果），改用 username 服务端过滤。
// 项目内搜不到时回退 JIRA 全局用户搜索（user/picker，对显示名/中文匹配更友好），
// 是否可分配由 JIRA 在保存时校验。
func (c *Client) AssignableUsers(issueKey, query string) ([]AssigneeOption, error) {
	q := url.Values{}
	q.Set("issueKey", issueKey)
	q.Set("maxResults", "100")
	if query != "" {
		q.Set("username", query)
	}
	b, err := c.do("/rest/api/2/user/assignable/search", q)
	if err != nil {
		return nil, err
	}
	var users []AssigneeOption
	_ = json.Unmarshal(b, &users)
	if len(users) == 0 && query != "" {
		pq := url.Values{}
		pq.Set("query", query)
		pq.Set("maxResults", "20")
		if b2, err2 := c.do("/rest/api/2/user/picker", pq); err2 == nil {
			var pr struct {
				Users []struct {
					Name        string `json:"name"`
					DisplayName string `json:"displayName"`
				} `json:"users"`
			}
			if json.Unmarshal(b2, &pr) == nil {
				for _, u := range pr.Users {
					users = append(users, AssigneeOption{Name: u.Name, DisplayName: u.DisplayName})
				}
			}
		}
	}
	return users, nil
}

// AssigneeOption 是经办人下拉选项。
type AssigneeOption struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
}

// FindUserName 按显示名搜用户，返回账号 name（assignee 更新需要账号而非显示名）。
func (c *Client) FindUserName(displayName string) (string, error) {
	q := url.Values{}
	q.Set("username", displayName)
	b, err := c.do("/rest/api/2/user/search", q)
	if err != nil {
		return "", err
	}
	var users []struct {
		Name        string `json:"name"`
		DisplayName string `json:"displayName"`
	}
	if json.Unmarshal(b, &users) != nil || len(users) == 0 {
		return "", fmt.Errorf("未找到用户：%s", displayName)
	}
	return users[0].Name, nil
}

// searchJQL 带分页的 JQL 查询（SprintIssues/IssuesByKeys 共用）。
func (c *Client) searchJQL(jql string) ([]Issue, error) {
	var out []Issue
	start := 0
	for {
		q := url.Values{}
		q.Set("jql", jql)
		q.Set("startAt", fmt.Sprint(start))
		q.Set("maxResults", "100")
		q.Set("fields", "*all") // 请求全部字段，大表存原始 JSON
		b, err := c.doBulk("/rest/api/2/search", q)
		if err != nil {
			return nil, err
		}
		var sr searchResult
		if err := json.Unmarshal(b, &sr); err != nil {
			return nil, err
		}
		for _, it := range sr.Issues {
			var f issueFields
			if err := json.Unmarshal(it.Fields, &f); err != nil {
				continue
			}
			out = append(out, Issue{
				Key:            it.Key,
				Project:        projectOf(it.Key),
				Summary:        f.Summary,
				Type:           f.Issuetype.Name,
				Status:         f.Status.Name,
				StatusCategory: f.Status.StatusCategory.Key,
				Priority:       f.Priority.Name,
				Assignee:       f.Assignee.DisplayName,
				Reporter:       f.Reporter.DisplayName,
				Duedate:        f.Duedate,
				DeliveryDate:   f.DeliveryDate,
				ParentKey:      parentKeyOf(f.Parent),
				EpicKey:        epicKeyOf(f.Epic),
				SprintID:       sprintIDOf(f.Sprint),
				System:         systemOf(f.System),
				Version:        versionNames(f.FixVersions),
				Raw:            it.Fields,
			})
		}
		if len(sr.Issues) < 100 {
			break
		}
		start += 100
	}
	return out, nil
}
