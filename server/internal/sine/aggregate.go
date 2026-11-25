package sine

import (
	"math"
	"sort"
	"strconv"
	"strings"
)

// 操作类型 → 五大类默认字典，可按配置覆盖（预留）。
var DefaultOpCategories = map[string]string{
	"查询列表":   "查询",
	"查询":     "查询",
	"查询树形数据": "查询",
	"对比":     "查询",
	"新建/编辑":  "新建/编辑",
	"更新":     "新建/编辑",
	"保存":     "新建/编辑",
	"导入":     "导入导出",
	"导出":     "导入导出",
	"审批":     "审批",
	"删除":     "删除",
}

// Detail 是一条扁平化明细（module→subModule→user→operation 展开）。
type Detail struct {
	Module      string
	ModuleLabel string
	SubKey      string // moduleCode|subCode，区分 config|core 与 config|movement
	SubLabel    string
	ModuleCode  string
	SubCode     string
	Username    string
	CnName      string
	Operation   string
	Visits      int64
	Dept        string
	Category    string
}

// Dashboard 是聚合后的看板数据。
type Dashboard struct {
	GeneratedAt  string             `json:"generatedAt"`
	TimeRange    string             `json:"timeRange"`
	KPI          KPI                `json:"kpi"`
	Rooms        []RoomProfile      `json:"rooms"`
	Features     []FeatureProfile   `json:"features"`
	Matrix       Matrix             `json:"matrix"`
	ReadWrite    ReadWrite          `json:"readWrite"`
	Risks        []Risk             `json:"risks"`
	OpCategories []OpCategoryTotal  `json:"opCategories"`
	Meta         Meta               `json:"meta"`
}

type Meta struct {
	RawModules    int `json:"rawModules"`
	RawSubModules int `json:"rawSubModules"`
	DetailRows    int `json:"detailRows"`
	UnknownUsers  int `json:"unknownUsers"`
}

type KPI struct {
	TotalVisits    int64   `json:"totalVisits"`
	ActiveUsers    int     `json:"activeUsers"`
	RoomCount      int     `json:"roomCount"`
	FeatureCount   int     `json:"featureCount"`
	QueryPct       float64 `json:"queryPct"`
	UniversalCount int     `json:"universalCount"`
	Conclusion     string  `json:"conclusion"`
}

type RoomProfile struct {
	Name           string      `json:"name"`
	Bold           bool        `json:"bold"`
	Users          int         `json:"users"`
	Visits         int64       `json:"visits"`
	Share          float64     `json:"share"`
	Avg            float64     `json:"avg"`
	AvgExTop1      float64     `json:"avgExTop1"`
	SubModuleCount int         `json:"subModuleCount"`
	TopSub         string      `json:"topSub"`
	TopVisits      int64       `json:"topVisits"`
	TopSubShare    float64     `json:"topSubShare"`
	TopUser        string      `json:"topUser"`
	TopUserVisits  int64       `json:"topUserVisits"`
	TopUserShare   float64     `json:"topUserShare"`
	EditPct        float64     `json:"editPct"`
	Modules        []NameValue `json:"modules"`
	TopSubs        []NameValue `json:"topSubs"`
	TopUsers       []NameValue `json:"topUsers"`
}

type FeatureProfile struct {
	Key          string  `json:"key"`
	Module       string  `json:"module"`
	Label        string  `json:"label"`
	Visits       int64   `json:"visits"`
	Share        float64 `json:"share"`
	Users        int     `json:"users"`
	RoomCount    int     `json:"roomCount"`
	HHI          float64 `json:"hhi"`
	TopRoom      string  `json:"topRoom"`
	TopRoomShare float64 `json:"topRoomShare"`
	TopUser      string  `json:"topUser"`
	TopUserShare float64 `json:"topUserShare"`
	QueryPct     float64 `json:"queryPct"`
	EditPct      float64 `json:"editPct"`
	MainOp       string  `json:"mainOp"`
	Kind         string  `json:"kind"` // 通用型 / 混合型 / 专用型
}

type MatrixFeature struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Module string `json:"module"`
}
type Matrix struct {
	Rooms    []string         `json:"rooms"`
	Features []MatrixFeature  `json:"features"`
	Cells    [][]int64        `json:"cells"` // [room][feature]
	Max      int64            `json:"max"`
}

type ReadWrite struct {
	Categories    []OpCategoryTotal `json:"categories"`
	FeatureEditTop []EditRate        `json:"featureEditTop"`
	RoomEditTop   []EditRate        `json:"roomEditTop"`
}
type OpCategoryTotal struct {
	Name   string  `json:"name"`
	Visits int64   `json:"visits"`
	Share  float64 `json:"share"`
}
type EditRate struct {
	Name    string  `json:"name"`
	EditPct float64 `json:"editPct"`
	Visits  int64   `json:"visits"`
}
type editRow struct {
	name string
	edit int64
	all  int64
}
type NameValue struct {
	Name  string  `json:"name"`
	Value int64   `json:"value"`
	Share float64 `json:"share"`
}
type Risk struct {
	Level  string `json:"level"` // high / mid / low / info
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

// Flatten 把三级原始记录展开为明细行；deptMap 缺失账号归入「未知」，按 moduleCode|subCode 区分子模块。
func Flatten(records []RawRecord, deptMap map[string]DeptInfo, opCats map[string]string) []Detail {
	if opCats == nil {
		opCats = DefaultOpCategories
	}
	out := make([]Detail, 0)
	for _, m := range records {
		for _, sm := range m.SubModules {
			subKey := m.Module + "|" + sm.SubModule
			label := sm.SubModuleLabel
			if label == "" {
				label = sm.SubModule
			}
			for _, u := range sm.Users {
				dept := "未知"
				if d, ok := deptMap[u.Username]; ok && d.Room != "" {
					dept = d.Room
				}
				name := u.CnName
				if strings.TrimSpace(name) == "" {
					name = u.Username
				}
				for _, op := range u.Operations {
					cat := opCats[op.Operation]
					if cat == "" {
						cat = "其他"
					}
					out = append(out, Detail{
						Module: m.ModuleLabel, ModuleCode: m.Module,
						SubKey: subKey, SubLabel: label, SubCode: sm.SubModule,
						Username: u.Username, CnName: name,
						Operation: op.Operation, Visits: op.VisitCount,
						Dept: dept, Category: cat,
					})
				}
			}
		}
	}
	return out
}

// Aggregate 对明细做多维聚合，生成完整看板数据。
func Aggregate(records []RawRecord, deptMap map[string]DeptInfo, timeRange string, opCats map[string]string) *Dashboard {
	if opCats == nil {
		opCats = DefaultOpCategories
	}
	details := Flatten(records, deptMap, opCats)
	d := &Dashboard{
		TimeRange: timeRange,
		Meta: Meta{
			RawModules: len(records),
			DetailRows: len(details),
		},
	}
	// 原始子模块数（累加 modules 自带计数，编码重名不去重，按需求「core/movement 算 2 个」）
	for _, m := range records {
		d.Meta.RawSubModules += len(m.SubModules)
	}

	var total int64
	users := map[string]bool{}
	rooms := map[string]bool{}
	subModules := map[string]bool{}
	for _, r := range details {
		total += r.Visits
		users[r.Username] = true
		subModules[r.SubKey] = true
		if r.Dept != "未知" {
			rooms[r.Dept] = true
		}
	}
	unknownUsers := map[string]bool{}
	for _, r := range details {
		if r.Dept == "未知" {
			unknownUsers[r.Username] = true
		}
	}
	d.Meta.UnknownUsers = len(unknownUsers)

	// —— 操作大类 ——
	catVisits := map[string]int64{}
	var queryVisits int64
	for _, r := range details {
		catVisits[r.Category] += r.Visits
		if r.Category == "查询" {
			queryVisits += r.Visits
		}
	}
	catOrder := []string{"查询", "新建/编辑", "导入导出", "审批", "删除", "其他"}
	for _, name := range catOrder {
		if v, ok := catVisits[name]; ok && v > 0 {
			d.OpCategories = append(d.OpCategories, OpCategoryTotal{Name: name, Visits: v, Share: pct(v, total)})
		}
	}

	// —— 所室画像 ——
	type roomAgg struct {
		visits   int64
		users    map[string]bool
		subs     map[string]bool
		userVis  map[string]int64
		subVis   map[string]int64
		modVis   map[string]int64
		editVis  int64
	}
	ra := map[string]*roomAgg{}
	for _, r := range details {
		a := ra[r.Dept]
		if a == nil {
			a = &roomAgg{users: map[string]bool{}, subs: map[string]bool{}, userVis: map[string]int64{}, subVis: map[string]int64{}, modVis: map[string]int64{}}
			ra[r.Dept] = a
		}
		a.visits += r.Visits
		a.users[r.Username] = true
		a.subs[r.SubKey] = true
		a.userVis[r.Username] += r.Visits
		a.subVis[r.SubLabel] += r.Visits
		a.modVis[r.Module] += r.Visits
		if r.Category != "查询" {
			a.editVis += r.Visits
		}
	}
	roomNames := make([]string, 0, len(ra))
	for name := range ra {
		roomNames = append(roomNames, name)
	}
	sort.Slice(roomNames, func(i, j int) bool { return ra[roomNames[i]].visits > ra[roomNames[j]].visits })
	for _, name := range roomNames {
		a := ra[name]
		topUser, topUV := maxKV(a.userVis)
		topSub, topSV := maxKV(a.subVis)
		p := RoomProfile{
			Name: name, Bold: strings.Contains(name, "产品所") || strings.Contains(name, "质量"),
			Users: len(a.users), Visits: a.visits, Share: pct(a.visits, total),
			Avg: div(float64(a.visits), float64(len(a.users))),
			SubModuleCount: len(a.subs),
			TopSub: topSub, TopVisits: topSV, TopSubShare: pct(topSV, a.visits),
			TopUser: topUser, TopUserVisits: topUV, TopUserShare: pct(topUV, a.visits),
			EditPct: pct(a.editVis, a.visits),
			Modules: topNameValues(a.modVis, 8), TopSubs: topNameValues(a.subVis, 8), TopUsers: topNameValues(a.userVis, 8),
		}
		if len(a.users) > 1 {
			p.AvgExTop1 = div(float64(a.visits-topUV), float64(len(a.users)-1))
		} else {
			p.AvgExTop1 = 0
		}
		d.Rooms = append(d.Rooms, p)
	}

	// —— 功能画像 ——
	type featAgg struct {
		visits    int64
		users     map[string]bool
		roomVis   map[string]int64
		userVis   map[string]int64
		opVis     map[string]int64
		queryVis  int64
		editVis   int64
		label     string
		module    string
	}
	fa := map[string]*featAgg{}
	for _, r := range details {
		a := fa[r.SubKey]
		if a == nil {
			a = &featAgg{users: map[string]bool{}, roomVis: map[string]int64{}, userVis: map[string]int64{}, opVis: map[string]int64{}, label: r.SubLabel, module: r.Module}
			fa[r.SubKey] = a
		}
		a.visits += r.Visits
		a.users[r.Username] = true
		a.roomVis[r.Dept] += r.Visits
		a.userVis[r.Username] += r.Visits
		a.opVis[r.Operation] += r.Visits
		if r.Category == "查询" {
			a.queryVis += r.Visits
		} else {
			a.editVis += r.Visits
		}
	}
	featKeys := make([]string, 0, len(fa))
	for k := range fa {
		featKeys = append(featKeys, k)
	}
	sort.Slice(featKeys, func(i, j int) bool { return fa[featKeys[i]].visits > fa[featKeys[j]].visits })
	for _, k := range featKeys {
		a := fa[k]
		hhi := float64(0)
		for _, v := range a.roomVis {
			share := div(float64(v), float64(a.visits))
			hhi += share * share
		}
		topRoom, topRV := maxKV(a.roomVis)
		topUser, topUV := maxKV(a.userVis)
		mainOp, _ := maxKV(a.opVis)
		kind := "混合型"
		if len(a.roomVis) >= 10 && hhi < 0.2 {
			kind = "通用型"
		} else if len(a.roomVis) <= 3 && hhi >= 0.5 {
			kind = "专用型"
		}
		d.Features = append(d.Features, FeatureProfile{
			Key: k, Module: a.module, Label: a.label, Visits: a.visits, Share: pct(a.visits, total),
			Users: len(a.users), RoomCount: len(a.roomVis), HHI: round(hhi),
			TopRoom: topRoom, TopRoomShare: pct(topRV, a.visits),
			TopUser: topUser, TopUserShare: pct(topUV, a.visits),
			QueryPct: pct(a.queryVis, a.visits), EditPct: pct(a.visits-a.queryVis, a.visits),
			MainOp: mainOp, Kind: kind,
		})
	}

	// —— 矩阵 ——
	featIndex := map[string]int{}
	for i, f := range d.Features {
		featIndex[f.Key] = i
		d.Matrix.Features = append(d.Matrix.Features, MatrixFeature{Key: f.Key, Label: f.Label, Module: f.Module})
	}
	for _, rm := range d.Rooms {
		d.Matrix.Rooms = append(d.Matrix.Rooms, rm.Name)
	}
	cell := make([][]int64, len(d.Matrix.Rooms))
	roomIndex := map[string]int{}
	for i, name := range d.Matrix.Rooms {
		roomIndex[name] = i
		cell[i] = make([]int64, len(d.Matrix.Features))
	}
	for _, r := range details {
		ri, ok1 := roomIndex[r.Dept]
		ci, ok2 := featIndex[r.SubKey]
		if ok1 && ok2 {
			cell[ri][ci] += r.Visits
			if cell[ri][ci] > d.Matrix.Max {
				d.Matrix.Max = cell[ri][ci]
			}
		}
	}
	d.Matrix.Cells = cell

	// —— 读写结构 TOP ——
	featEdit := make([]editRow, 0, len(fa))
	for _, k := range featKeys {
		a := fa[k]
		featEdit = append(featEdit, editRow{a.label, a.editVis, a.visits})
	}
	roomEdit := make([]editRow, 0, len(d.Rooms))
	for _, rm := range d.Rooms {
		roomEdit = append(roomEdit, editRow{rm.Name, ra[rm.Name].editVis, rm.Visits})
	}
	sort.Slice(featEdit, func(i, j int) bool {
		return div(float64(featEdit[i].edit), float64(featEdit[i].all)) > div(float64(featEdit[j].edit), float64(featEdit[j].all))
	})
	sort.Slice(roomEdit, func(i, j int) bool {
		return div(float64(roomEdit[i].edit), float64(roomEdit[i].all)) > div(float64(roomEdit[j].edit), float64(roomEdit[j].all))
	})
	d.ReadWrite.FeatureEditTop = toEditRates(featEdit, 10)
	d.ReadWrite.RoomEditTop = toEditRates(roomEdit, 10)

	// —— KPI ——
	universal := 0
	for _, f := range d.Features {
		if f.Kind == "通用型" {
			universal++
		}
	}
	queryPct := pct(queryVisits, total)
	d.KPI = KPI{
		TotalVisits: total, ActiveUsers: len(users), RoomCount: len(rooms),
		FeatureCount: len(subModules), QueryPct: queryPct, UniversalCount: universal,
	}
	d.KPI.Conclusion = conclusion(d.Rooms, total, len(users), len(rooms), queryPct)

	// —— 风险诊断 ——
	d.Risks = diagnose(d, details, total)

	// 稳定时间（由上层覆盖也可）
	d.GeneratedAt = ""
	return d
}

func conclusion(rooms []RoomProfile, total int64, userCount, roomCount int, queryPct float64) string {
	if total == 0 {
		return "所选时间范围内暂无访问数据。"
	}
	var top5 int64
	for i, rm := range rooms {
		if i >= 5 {
			break
		}
		top5 += rm.Visits
	}
	parts := []string{
		"全站访问 " + formatInt(total) + " 次，",
		formatInt(int64(userCount)) + " 名活跃用户覆盖 " + formatInt(int64(roomCount)) + " 个所室，",
		"查询占比 " + formatPct(queryPct) + "，使用以「查」为主；",
	}
	if len(rooms) >= 5 {
		parts = append(parts, "TOP5 所室集中 "+formatPct(pct(top5, total))+"。")
	}
	return strings.Join(parts, "")
}

func diagnose(d *Dashboard, details []Detail, total int64) []Risk {
	risks := make([]Risk, 0, 5)
	// 1. 头部集中
	var top5 int64
	lowRooms := 0
	for i, rm := range d.Rooms {
		if i < 5 {
			top5 += rm.Visits
		}
		if rm.Visits < 500 {
			lowRooms++
		}
	}
	c := pct(top5, total)
	level := "low"
	if c >= 85 {
		level = "high"
	} else if c >= 70 {
		level = "mid"
	}
	risks = append(risks, Risk{Level: level, Title: "头部集中",
		Detail: "TOP5 所室占比 " + formatPct(c) + "，" + formatInt(int64(lowRooms)) + " 个所室访问量不足 500，推广深度不均。"})

	// 2. 单点依赖
	single := 0
	worstName, worstDrop := "", float64(0)
	for _, rm := range d.Rooms {
		if rm.TopUserShare >= 50 {
			single++
			drop := pctF(rm.Avg-rm.AvgExTop1, rm.Avg)
			if drop > worstDrop {
				worstDrop, worstName = drop, rm.Name
			}
		}
	}
	level = "low"
	if single >= 5 {
		level = "high"
	} else if single >= 2 {
		level = "mid"
	}
	detail := formatInt(int64(single)) + " 个所室 TOP1 用户占比 ≥50%。"
	if worstName != "" {
		detail += " " + worstName + " 剔除头部后人均下降 " + formatPct(worstDrop) + "。"
	}
	risks = append(risks, Risk{Level: level, Title: "单点依赖", Detail: detail})

	// 3. 通用性弱
	level = "low"
	if d.KPI.UniversalCount <= 2 {
		level = "high"
	} else if d.KPI.UniversalCount <= 4 {
		level = "mid"
	}
	risks = append(risks, Risk{Level: level, Title: "功能通用性弱",
		Detail: "通用型子模块 " + formatInt(int64(d.KPI.UniversalCount)) + " 个（覆盖≥10所室且 HHI<0.2），多数功能绑定特定岗位。"})

	// 4. 功能绑定所室
	bound, boundName, boundRoom, boundShare := 0, "", "", float64(0)
	limit := 15
	if limit > len(d.Features) {
		limit = len(d.Features)
	}
	for i := 0; i < limit; i++ {
		f := d.Features[i]
		if f.TopRoomShare > 50 {
			bound++
			if f.TopRoomShare > boundShare {
				boundShare, boundName, boundRoom = f.TopRoomShare, f.Label, f.TopRoom
			}
		}
	}
	level = "low"
	if bound >= 6 {
		level = "high"
	} else if bound >= 3 {
		level = "mid"
	}
	detail = "访问 TOP15 子模块中 " + formatInt(int64(bound)) + " 个第一所室占比 >50%。"
	if boundName != "" {
		detail += " " + boundName + " " + formatPct(boundShare) + " 来自 " + boundRoom + "。"
	}
	risks = append(risks, Risk{Level: level, Title: "功能绑定所室", Detail: detail})

	// 5. 写入与治理
	approval, del, other := int64(0), int64(0), int64(0)
	for _, r := range details {
		switch r.Category {
		case "审批":
			approval += r.Visits
		case "删除":
			del += r.Visits
		case "其他":
			other += r.Visits
		}
	}
	unknown := int64(0)
	for _, r := range details {
		if r.Module == "未知" || r.ModuleCode == "unknown" {
			unknown += r.Visits
		}
	}
	risks = append(risks, Risk{Level: "info", Title: "写入与治理",
		Detail: "查询占比 " + formatPct(pct(countCategory(details, "查询"), total)) + "，审批 " + formatInt(approval) +
			" / 删除 " + formatInt(del) + " / 未分类 " + formatInt(other) + "，未知模块 " + formatInt(unknown) + " 次需排查埋点。"})

	return risks
}

func countCategory(details []Detail, cat string) int64 {
	var v int64
	for _, d := range details {
		if d.Category == cat {
			v += d.Visits
		}
	}
	return v
}

// —— 工具 ——

func pct(part, total int64) float64 {
	return pctF(float64(part), float64(total))
}
func pctF(part, total float64) float64 {
	if total <= 0 {
		return 0
	}
	return round(part / total * 100)
}
func div(a, b float64) float64 {
	if b == 0 || math.IsNaN(a) || math.IsNaN(b) {
		return 0
	}
	return round(a / b)
}
func round(f float64) float64 {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	return math.Round(f*10000) / 10000
}
func maxKV(m map[string]int64) (string, int64) {
	k, v := "", int64(0)
	for name, val := range m {
		if val > v {
			k, v = name, val
		}
	}
	return k, v
}
func topNameValues(m map[string]int64, n int) []NameValue {
	items := make([]NameValue, 0, len(m))
	var total int64
	for _, v := range m {
		total += v
	}
	for name, v := range m {
		items = append(items, NameValue{Name: name, Value: v, Share: pct(v, total)})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Value > items[j].Value })
	if len(items) > n {
		items = items[:n]
	}
	return items
}
func toEditRates(rows []editRow, n int) []EditRate {
	if len(rows) > n {
		rows = rows[:n]
	}
	out := make([]EditRate, 0, len(rows))
	for _, r := range rows {
		out = append(out, EditRate{Name: r.name, EditPct: pct(r.edit, r.all), Visits: r.all})
	}
	return out
}
func formatInt(v int64) string {
	return strconv.FormatInt(v, 10)
}
func formatPct(p float64) string {
	return strconv.FormatFloat(p, 'f', 1, 64) + "%"
}
