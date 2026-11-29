package sinedb

import "strings"

type routeInfo struct {
	ModuleCode  string
	ModuleLabel string
	SubCode     string
	SubLabel    string
}

var otherRoute = routeInfo{ModuleCode: "other", ModuleLabel: "其他", SubCode: "other", SubLabel: "其他"}

// routeBySegment 按路径末级关键字归类；同名子模块保留不同编码（core / movement）。
var routeBySegment = map[string]routeInfo{
	"access-statistics":    {ModuleCode: "ops", ModuleLabel: "运维管理", SubCode: "access-statistics", SubLabel: "访问统计"},
	"users":                {ModuleCode: "user", ModuleLabel: "用户管理", SubCode: "user", SubLabel: "用户管理"},
	"user":                 {ModuleCode: "user", ModuleLabel: "用户管理", SubCode: "user", SubLabel: "用户管理"},
	"npi":                  {ModuleCode: "project", ModuleLabel: "项目管理", SubCode: "npi", SubLabel: "NPI管理"},
	"test-task-plan":       {ModuleCode: "project", ModuleLabel: "项目管理", SubCode: "test-task-plan", SubLabel: "测试任务计划"},
	"sw-pid-config":        {ModuleCode: "project", ModuleLabel: "项目管理", SubCode: "sw-pid-config", SubLabel: "软件PID配置"},
	"test-requirement":     {ModuleCode: "project", ModuleLabel: "项目管理", SubCode: "test-requirement", SubLabel: "测试需求"},
	"odf":                  {ModuleCode: "project", ModuleLabel: "项目管理", SubCode: "odf", SubLabel: "ODF管理"},
	"client-type":          {ModuleCode: "project", ModuleLabel: "项目管理", SubCode: "client-type", SubLabel: "客户类型"},
	"non-product":          {ModuleCode: "project", ModuleLabel: "项目管理", SubCode: "non-product", SubLabel: "非产品项目"},
	"mnt":                  {ModuleCode: "project", ModuleLabel: "项目管理", SubCode: "mnt", SubLabel: "MNT机芯管理"},
	"dplus":                {ModuleCode: "project", ModuleLabel: "项目管理", SubCode: "dplus", SubLabel: "DPLUS"},
	"sn":                   {ModuleCode: "project", ModuleLabel: "项目管理", SubCode: "sn", SubLabel: "SN管理"},
	"home":                 {ModuleCode: "home", ModuleLabel: "首页", SubCode: "home", SubLabel: "首页"},
	"software-requirement": {ModuleCode: "config", ModuleLabel: "配置管理", SubCode: "software-requirement", SubLabel: "软件需求配置"},
	"common":               {ModuleCode: "config", ModuleLabel: "配置管理", SubCode: "common", SubLabel: "公共接口"},
	"system-config":        {ModuleCode: "config", ModuleLabel: "配置管理", SubCode: "system-config", SubLabel: "系统配置"},
	"core":                 {ModuleCode: "config", ModuleLabel: "配置管理", SubCode: "core", SubLabel: "机芯配置"},
	"movement":             {ModuleCode: "config", ModuleLabel: "配置管理", SubCode: "movement", SubLabel: "机芯配置"},
	"country":              {ModuleCode: "config", ModuleLabel: "配置管理", SubCode: "country", SubLabel: "国家配置"},
	"mid-key":              {ModuleCode: "config", ModuleLabel: "配置管理", SubCode: "mid-key", SubLabel: "Mid Key"},
	"smt":                  {ModuleCode: "delivery", ModuleLabel: "交付管理", SubCode: "smt", SubLabel: "抄写SMT"},
	"smt-copy-log":         {ModuleCode: "delivery", ModuleLabel: "交付管理", SubCode: "smt-copy-log", SubLabel: "抄写日志"},
	"product":              {ModuleCode: "product-sales", ModuleLabel: "产品销售管理", SubCode: "product", SubLabel: "产品名称"},
	"order":                {ModuleCode: "product-sales", ModuleLabel: "产品销售管理", SubCode: "order", SubLabel: "订单销售"},
	"price":                {ModuleCode: "product-sales", ModuleLabel: "产品销售管理", SubCode: "price", SubLabel: "产品价格"},
	"summary":              {ModuleCode: "product-sales", ModuleLabel: "产品销售管理", SubCode: "summary", SubLabel: "产品销售汇总"},
	"config":               {ModuleCode: "config", ModuleLabel: "配置管理", SubCode: "other", SubLabel: "系统/其他"},
	"ops":                  {ModuleCode: "ops", ModuleLabel: "运维管理", SubCode: "other", SubLabel: "系统/其他"},
}

// routeFromPath 从后往前找已知路径段，命中第一个即返回。
func routeFromPath(path string) routeInfo {
	normalized := strings.ToLower(strings.TrimSpace(strings.SplitN(path, "?", 2)[0]))
	parts := strings.Split(strings.Trim(normalized, "/"), "/")
	for i := len(parts) - 1; i >= 0; i-- {
		if r, ok := routeBySegment[parts[i]]; ok {
			return r
		}
	}
	return otherRoute
}

// operationFrom 把 HTTP 方法与路径关键字映射到看板操作大类。
func operationFrom(method, path string) string {
	m := strings.ToUpper(strings.TrimSpace(method))
	p := strings.ToLower(strings.TrimSpace(strings.SplitN(path, "?", 2)[0]))

	hasAny := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(p, w) {
				return true
			}
		}
		return false
	}
	if m == "DELETE" || hasAny("/delete", "/remove", "/cancel") {
		return "删除"
	}
	if hasAny("/import") {
		return "导入"
	}
	if hasAny("/export") {
		return "导出"
	}
	if hasAny("/approve", "/audit") {
		return "审批"
	}
	if m == "GET" || hasAny("/list", "/page", "/search", "/query", "/tree", "/detail", "/get", "/options", "/statistics") {
		return "查询"
	}
	return "新建/编辑"
}

// OpCategories 返回 DB 直连模块的操作归类字典，传给 sine.Aggregate 复用聚合逻辑。
func OpCategories() map[string]string {
	return map[string]string{
		"查询":    "查询",
		"新建/编辑": "新建/编辑",
		"导入":    "导入导出",
		"导出":    "导入导出",
		"审批":    "审批",
		"删除":    "删除",
		"其他":    "其他",
	}
}
