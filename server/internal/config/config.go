package config

import (
	"encoding/json"
	"os"
)

// JiraConfig 是 ~/.codebuddy/config/jira.json 的种子结构（首次初始化 app_config 用）。
type JiraConfig struct {
	BaseURL   string `json:"base_url"`
	AuthType  string `json:"auth_type"`
	Token     string `json:"token"`
	UserEmail string `json:"user_email"`
}

// Load 读取 jira.json 种子。path 为空时用当前用户 home 下的默认路径。
func Load(path string) (*JiraConfig, error) {
	if path == "" {
		home, _ := os.UserHomeDir()
		path = home + "/.codebuddy/config/jira.json"
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c JiraConfig
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	return &c, nil
}
