package jira

import (
	"encoding/json"
	"fmt"
	"net/url"
)

const boardID = 543

type Sprint struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	State     string `json:"state"`
	StartDate string `json:"startDate"`
	EndDate   string `json:"endDate"`
}

type sprintList struct {
	Values []Sprint `json:"values"`
}

func (c *Client) ListSprints() ([]Sprint, error) {
	var out []Sprint
	start := 0
	for {
		q := url.Values{}
		q.Set("startAt", fmt.Sprint(start))
		q.Set("maxResults", "100")
		q.Set("state", "active,future,closed")
		b, err := c.do(fmt.Sprintf("/rest/agile/1.0/board/%d/sprint", boardID), q)
		if err != nil {
			return nil, err
		}
		var sl sprintList
		if err := json.Unmarshal(b, &sl); err != nil {
			return nil, err
		}
		out = append(out, sl.Values...)
		if len(sl.Values) < 100 {
			break
		}
		start += 100
	}
	return out, nil
}
