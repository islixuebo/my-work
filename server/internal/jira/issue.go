package jira

import (
	"encoding/json"
	"fmt"
	"net/url"
)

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
			Duedate string `json:"duedate"`
			Epic    struct {
				Key string `json:"key"`
			} `json:"customfield_10107"`
			Sprint []struct {
				ID int `json:"id"`
			} `json:"customfield_10108"`
		} `json:"fields"`
	} `json:"issues"`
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
			sid := 0
			if len(it.Fields.Sprint) > 0 {
				sid = it.Fields.Sprint[0].ID
			}
			out = append(out, Issue{
				Key:            it.Key,
				Summary:        it.Fields.Summary,
				Type:           it.Fields.Issuetype.Name,
				Status:         it.Fields.Status.Name,
				StatusCategory: it.Fields.Status.StatusCategory.Key,
				Priority:       it.Fields.Priority.Name,
				Assignee:       it.Fields.Assignee.DisplayName,
				Duedate:        it.Fields.Duedate,
				EpicKey:        it.Fields.Epic.Key,
				SprintID:       sid,
			})
		}
		if len(sr.Issues) < 100 {
			break
		}
		start += 100
	}
	return out, nil
}
