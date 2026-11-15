package main

import (
	"fmt"
	"os"

	"jira-panel/internal/jira"
)

func main() {
	c := jira.New(os.Args[1], os.Args[2])
	issues, err := c.SearchIssues(os.Args[3])
	if err != nil {
		fmt.Println("search err:", err)
		return
	}
	n := 0
	for _, i := range issues {
		if i.DeliveryDate != "" {
			n++
		}
	}
	fmt.Println("count:", len(issues), "with deliveryDate:", n)
}
