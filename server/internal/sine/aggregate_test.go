package sine

import (
	"strings"
	"testing"
)

// fixture 构造一份可控的三级数据：2 模块、3 子模块（含 config 下 core/movement 同名）、跨模块用户。
func fixture() ([]RawRecord, map[string]DeptInfo) {
	rec := []RawRecord{
		{Module: "project", ModuleLabel: "项目管理", VisitCount: 120, SubModules: []RawSubModule{
			{SubModule: "npi", SubModuleLabel: "NPI管理", VisitCount: 100, Users: []RawUser{
				{Username: "u1", CnName: "用户一", VisitCount: 80, Operations: []RawOperation{
					{Operation: "查询列表", VisitCount: 60}, {Operation: "新建/编辑", VisitCount: 20},
				}},
				{Username: "u2", CnName: "用户二", VisitCount: 20, Operations: []RawOperation{
					{Operation: "查询", VisitCount: 20},
				}},
			}},
			{SubModule: "other", SubModuleLabel: "其他", VisitCount: 20, Users: []RawUser{
				{Username: "u1", CnName: "用户一", VisitCount: 20, Operations: []RawOperation{
					{Operation: "导出", VisitCount: 20},
				}},
			}},
		}},
		{Module: "config", ModuleLabel: "配置管理", VisitCount: 12, SubModules: []RawSubModule{
			{SubModule: "core", SubModuleLabel: "机芯配置", VisitCount: 8, Users: []RawUser{
				{Username: "u3", CnName: "用户三", VisitCount: 8, Operations: []RawOperation{
					{Operation: "查询树形数据", VisitCount: 8},
				}},
			}},
			{SubModule: "movement", SubModuleLabel: "机芯配置", VisitCount: 4, Users: []RawUser{
				{Username: "u1", CnName: "用户一", VisitCount: 4, Operations: []RawOperation{
					{Operation: "保存", VisitCount: 4},
				}},
			}},
		}},
	}
	dept := map[string]DeptInfo{
		"u1": {Room: "产品一所", Center: "产品中心", Group: "研发"},
		"u2": {Room: "显示器质量所", Center: "质量中心", Group: "研发"},
		"u3": {Room: "JDM所", Center: "产品中心", Group: "研发"},
	}
	return rec, dept
}

func TestAggregateBasics(t *testing.T) {
	rec, dept := fixture()
	d := Aggregate(rec, dept, "7d", nil)

	if d.KPI.TotalVisits != 132 {
		t.Fatalf("总访问量 = %d, want 132", d.KPI.TotalVisits)
	}
	if d.KPI.ActiveUsers != 3 {
		t.Fatalf("去重用户 = %d, want 3", d.KPI.ActiveUsers)
	}
	if d.KPI.FeatureCount != 4 {
		t.Fatalf("功能数 = %d, want 4（core/movement 必须分开）", d.KPI.FeatureCount)
	}
	if len(d.Features) != 4 {
		t.Fatalf("功能画像行数 = %d, want 4", len(d.Features))
	}
	// 明细合计 == 总量
	var sum int64
	for _, row := range Flatten(rec, dept, nil) {
		sum += row.Visits
	}
	if sum != d.KPI.TotalVisits {
		t.Fatalf("明细合计 %d != 总量 %d", sum, d.KPI.TotalVisits)
	}
}

func TestAggregateCoreMovementDistinct(t *testing.T) {
	rec, dept := fixture()
	d := Aggregate(rec, dept, "7d", nil)
	keys := map[string]bool{}
	for _, f := range d.Features {
		keys[f.Key] = true
	}
	if !keys["config|core"] || !keys["config|movement"] {
		t.Fatalf("core/movement 未按编码区分: %v", keys)
	}
}

func TestAggregateBoldRoom(t *testing.T) {
	rec, dept := fixture()
	// 显示器质量所 含「质量」→ 加粗；产品一所/产品中心不含「产品所」三字 → 不加粗
	dept["u1"] = DeptInfo{Room: "产品所"}
	d := Aggregate(rec, dept, "7d", nil)
	for _, rm := range d.Rooms {
		want := strings.Contains(rm.Name, "产品所") || strings.Contains(rm.Name, "质量")
		if rm.Bold != want {
			t.Fatalf("所室 %s bold=%v, want %v", rm.Name, rm.Bold, want)
		}
	}
}

func TestAggregateUnknownDept(t *testing.T) {
	rec, _ := fixture() // 不传 deptMap，全部归入未知
	d := Aggregate(rec, nil, "7d", nil)
	if len(d.Rooms) != 1 || d.Rooms[0].Name != "未知" {
		t.Fatalf("无部门映射时应全部归入未知, got %v", d.Rooms)
	}
	if d.Meta.UnknownUsers != 3 {
		t.Fatalf("未知用户数 = %d, want 3", d.Meta.UnknownUsers)
	}
}

func TestAggregateNoNaN(t *testing.T) {
	d := Aggregate(nil, nil, "7d", nil)
	if d.KPI.TotalVisits != 0 || d.KPI.QueryPct != 0 {
		t.Fatalf("空数据应全 0, got %+v", d.KPI)
	}
	if d.KPI.Conclusion == "" {
		t.Fatal("空数据应有结论文案")
	}
}
