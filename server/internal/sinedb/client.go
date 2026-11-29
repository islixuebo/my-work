// Package sinedb 提供 SINE 访问统计的 MySQL 直连只读取数。
package sinedb

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

// Config 是直连统计库的连接配置。
type Config struct {
	URL      string
	User     string
	Password string
}

// Configured 判断是否已填写完整连接信息。
func (c Config) Configured() bool {
	return c.URL != "" && c.User != "" && c.Password != ""
}

// Validate 返回可读的配置缺失提示。
func (c Config) Validate() error {
	var missing []string
	if c.URL == "" {
		missing = append(missing, "地址")
	}
	if c.User == "" {
		missing = append(missing, "账号")
	}
	if c.Password == "" {
		missing = append(missing, "密码")
	}
	if len(missing) > 0 {
		return fmt.Errorf("缺少数据库配置: %s（请在「配置管理 → SINE DB 统计」中填写）", strings.Join(missing, ", "))
	}
	return nil
}

// Client 是直连统计库的只读客户端。
type Client struct {
	db *sql.DB
}

// LogRow 是一条按账号/方法/路径聚合后的日志行。
type LogRow struct {
	Username string
	Method   string
	Path     string
	Visits   int64
	CnName   string
	CodePath string
	DeptName string
}

const accessLogQuery = `
SELECT l.username, l.method, l.path, COUNT(*) AS visits,
       COALESCE(NULLIF(u.cn_name, ''), NULLIF(u.en_name, ''), l.username) AS cn_name,
       COALESCE(d.code_path, '') AS code_path,
       COALESCE(d.name, '') AS dept_name
FROM sdc_logs.sine_user_api_access_log l
LEFT JOIN sdc_portal.local_user u ON u.username = l.username
LEFT JOIN sdc_portal.local_department d ON d.srdpm_id = u.srdpm_department_id
WHERE l.occurred_at >= ? AND l.occurred_at < ?
  AND l.delete_time IS NULL
GROUP BY l.username, l.method, l.path, cn_name, code_path, dept_name
ORDER BY visits DESC`

// New 建立连接池；sql.Open 不立即连接网络，数据库不可达只会在查询时报错。
func New(cfg Config) (*Client, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	dsn, err := dsn(cfg)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, fmt.Errorf("建立数据库连接失败: %w", err)
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(30 * time.Minute)
	return &Client{db: db}, nil
}

// Close 释放连接池。
func (c *Client) Close() error {
	if c == nil || c.db == nil {
		return nil
	}
	return c.db.Close()
}

// Fetch 查询 [start, end) 区间内的未删除访问日志聚合行。
func (c *Client) Fetch(ctx context.Context, start, end time.Time) ([]LogRow, error) {
	if err := c.db.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("数据库连接失败（请检查地址/账号与网络）: %w", err)
	}
	rows, err := c.db.QueryContext(ctx, accessLogQuery, start, end)
	if err != nil {
		return nil, fmt.Errorf("查询访问日志失败: %w", err)
	}
	defer rows.Close()

	out := make([]LogRow, 0)
	for rows.Next() {
		var r LogRow
		if err := rows.Scan(&r.Username, &r.Method, &r.Path, &r.Visits, &r.CnName, &r.CodePath, &r.DeptName); err != nil {
			return nil, fmt.Errorf("读取访问日志失败: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("读取访问日志失败: %w", err)
	}
	return out, nil
}

func dsn(cfg Config) (string, error) {
	addr := strings.TrimSpace(cfg.URL)
	if strings.Contains(addr, "@") {
		return addr, nil
	}
	addr = strings.TrimPrefix(addr, "tcp(")
	addr = strings.TrimSuffix(addr, ")")
	if !strings.Contains(addr, ":") {
		addr += ":3306"
	}
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = time.Local
	}
	c := mysql.NewConfig()
	c.Net = "tcp"
	c.Addr = addr
	c.User = cfg.User
	c.Passwd = cfg.Password
	c.ParseTime = true
	c.Loc = loc
	c.Timeout = 5 * time.Second
	c.ReadTimeout = 30 * time.Second
	c.WriteTimeout = 10 * time.Second
	return c.FormatDSN(), nil
}
