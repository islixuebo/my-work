package sinedb

import (
	"context"
	"sort"
	"strings"
	"time"

	"jira-panel/internal/sine"
)

type moduleGroup struct {
	route routeInfo
	subs  map[string]*subGroup
}

type subGroup struct {
	route routeInfo
	users map[string]*sine.RawUser
}

// BuildDashboard 直连查询并把聚合行转换为原看板同结构的数据。
func BuildDashboard(ctx context.Context, cfg Config, start, end time.Time) (*sine.Dashboard, error) {
	cli, err := New(cfg)
	if err != nil {
		return nil, err
	}
	defer cli.Close()

	rows, err := cli.Fetch(ctx, start, end)
	if err != nil {
		return nil, err
	}

	modules := map[string]*moduleGroup{}
	depts := map[string]sine.DeptInfo{}
	for _, r := range rows {
		route := routeFromPath(r.Path)
		op := operationFrom(r.Method, r.Path)

		m := modules[route.ModuleCode]
		if m == nil {
			m = &moduleGroup{route: route, subs: map[string]*subGroup{}}
			modules[route.ModuleCode] = m
		}
		subKey := route.SubCode
		s := m.subs[subKey]
		if s == nil {
			s = &subGroup{route: route, users: map[string]*sine.RawUser{}}
			m.subs[subKey] = s
		}
		u := s.users[r.Username]
		if u == nil {
			name := strings.TrimSpace(r.CnName)
			if name == "" {
				name = r.Username
			}
			u = &sine.RawUser{Username: r.Username, CnName: name, Operations: []sine.RawOperation{}}
			s.users[r.Username] = u
		}
		u.Operations = append(u.Operations, sine.RawOperation{
			Path: r.Path, Method: r.Method, Operation: op, VisitCount: r.Visits,
		})

		if _, ok := depts[r.Username]; !ok {
			depts[r.Username] = deptFrom(r.CodePath, r.DeptName)
		}
	}

	moduleKeys := make([]string, 0, len(modules))
	for k := range modules {
		moduleKeys = append(moduleKeys, k)
	}
	sort.Strings(moduleKeys)

	records := make([]sine.RawRecord, 0, len(moduleKeys))
	for _, moduleKey := range moduleKeys {
		m := modules[moduleKey]
		subKeys := make([]string, 0, len(m.subs))
		for k := range m.subs {
			subKeys = append(subKeys, k)
		}
		sort.Strings(subKeys)

		rec := sine.RawRecord{
			Module: m.route.ModuleCode, ModuleLabel: m.route.ModuleLabel,
			SubModules: make([]sine.RawSubModule, 0, len(subKeys)),
		}
		moduleUsers := map[string]bool{}
		for _, subKey := range subKeys {
			s := m.subs[subKey]
			userKeys := make([]string, 0, len(s.users))
			for k := range s.users {
				userKeys = append(userKeys, k)
			}
			sort.Strings(userKeys)

			sub := sine.RawSubModule{
				SubModule: s.route.SubCode, SubModuleLabel: s.route.SubLabel,
				Users: make([]sine.RawUser, 0, len(userKeys)),
			}
			for _, userKey := range userKeys {
				u := s.users[userKey]
				moduleUsers[userKey] = true
				for _, op := range u.Operations {
					u.VisitCount += op.VisitCount
					sub.VisitCount += op.VisitCount
					rec.VisitCount += op.VisitCount
				}
				sub.Users = append(sub.Users, *u)
			}
			sub.UserCount = len(sub.Users)
			rec.SubModules = append(rec.SubModules, sub)
		}
		rec.SubModuleCount = len(rec.SubModules)
		rec.UserCount = len(moduleUsers)
		records = append(records, rec)
	}

	timeRange := start.Format("2006-01-02") + "~" + end.AddDate(0, 0, -1).Format("2006-01-02")
	dashboard := sine.Aggregate(records, depts, timeRange, OpCategories())
	dashboard.GeneratedAt = time.Now().Format("2006-01-02 15:04:05")
	return dashboard, nil
}

func deptFrom(codePath, fallback string) sine.DeptInfo {
	parts := strings.FieldsFunc(codePath, func(r rune) bool {
		return r == '/' || r == '\\' || r == '>'
	})
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	filtered := parts[:0]
	for _, p := range parts {
		if p != "" {
			filtered = append(filtered, p)
		}
	}
	if len(filtered) == 0 {
		name := strings.TrimSpace(fallback)
		if name == "" {
			name = "未知"
		}
		return sine.DeptInfo{Room: name}
	}
	info := sine.DeptInfo{Room: filtered[len(filtered)-1]}
	if len(filtered) >= 2 {
		info.Center = filtered[len(filtered)-2]
	}
	if len(filtered) >= 3 {
		info.Group = filtered[0]
	}
	return info
}
