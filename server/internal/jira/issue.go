package jira

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

var sprintIDRe = regexp.MustCompile(`id=(\d+)`)

type Issue struct {
	Key            string `json:"key"`
	Summary        string `json:"summary"`
	Type           string `json:"type"`
	Status         string `json:"status"`
	StatusCategory string `json:"statusCategory"`
	Priority       string `json:"priority"`
	Assignee       string `json:"assignee"`
	Duedate        string `json:"duedate"`
	EpicKey        string `json:"epicKey"`
	SprintID       int    `json:"sprintId"`
}

type searchResult struct {
	Issues []struct {
		Key    string `json:"key"`
		Fields struct {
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
			Duedate string          `json:"duedate"`
			Epic    json.RawMessage `json:"customfield_10107"`
			Sprint  json.RawMessage `json:"customfield_10108"`
		} `json:"fields"`
	} `json:"issues"`
}

// epicKeyOf 兼容 Epic 字段两种形态：{"key":"..."} 对象 或 字符串。
func epicKeyOf(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var obj struct{ Key string `json:"key"` }
	if err := json.Unmarshal(raw, &obj); err == nil && obj.Key != "" {
		return obj.Key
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
	var out []Issue
	start := 0
	for {
		jql := fmt.Sprintf("project = SDCDIGI AND sprint = %d ORDER BY key ASC", sprintID)
		q := url.Values{}
		q.Set("jql", jql)
		q.Set("startAt", fmt.Sprint(start))
		q.Set("maxResults", "100")
		q.Set("fields", "summary,issuetype,status,priority,assignee,duedate,customfield_10107,customfield_10108")
		b, err := c.do("/rest/api/2/search", q)
		if err != nil {
			return nil, err
		}
		var sr searchResult
		if err := json.Unmarshal(b, &sr); err != nil {
			return nil, err
		}
		for _, it := range sr.Issues {
			out = append(out, Issue{
				Key:            it.Key,
				Summary:        it.Fields.Summary,
				Type:           it.Fields.Issuetype.Name,
				Status:         it.Fields.Status.Name,
				StatusCategory: it.Fields.Status.StatusCategory.Key,
				Priority:       it.Fields.Priority.Name,
				Assignee:       it.Fields.Assignee.DisplayName,
				Duedate:        it.Fields.Duedate,
				EpicKey:        epicKeyOf(it.Fields.Epic),
				SprintID:       sprintIDOf(it.Fields.Sprint),
			})
		}
		if len(sr.Issues) < 100 {
			break
		}
		start += 100
	}
	return out, nil
}
