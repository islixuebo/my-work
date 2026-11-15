package jira

import "encoding/json"

// Project 是 JIRA 项目基本信息。
type Project struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// ListProjects 拉取全部项目（key/name），「项目中文名」来源。
func (c *Client) ListProjects() ([]Project, error) {
	b, err := c.do("/rest/api/2/project", nil)
	if err != nil {
		return nil, err
	}
	var ps []Project
	if err := json.Unmarshal(b, &ps); err != nil {
		return nil, err
	}
	return ps, nil
}
