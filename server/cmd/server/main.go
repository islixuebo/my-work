package main

import (
	"context"
	"log"
	"os"

	"jira-panel/internal/api"
	"jira-panel/internal/config"
	"jira-panel/internal/jira"
	"jira-panel/internal/store"

	"github.com/gin-gonic/gin"
)

func main() {
	mongoURI := os.Getenv("MONGO_URI")
	if mongoURI == "" {
		mongoURI = "mongodb://localhost:27017"
	}
	st, err := store.New(mongoURI)
	if err != nil {
		log.Fatalf("连接 MongoDB 失败: %v", err)
	}

	seed, err := config.Load("")
	if err != nil {
		log.Printf("警告: 读取 jira.json 种子失败: %v", err)
		seed = &config.JiraConfig{}
	}
	jc := jira.New(seed.BaseURL, seed.Token)
	if cfg, _ := st.GetJiraConfig(context.Background()); cfg != nil {
		jc.SetCredentials(cfg.BaseURL, cfg.PAT)
	} else if seed.BaseURL != "" && seed.Token != "" {
		initCfg := &store.JiraConfig{BaseURL: seed.BaseURL, PAT: seed.Token}
		if err := st.SaveJiraConfig(context.Background(), initCfg); err != nil {
			log.Printf("警告: 初始化 app_config 失败: %v", err)
		}
	}

	h, err := api.NewHandler(jc, st)
	if err != nil {
		log.Fatalf("初始化 AI 账号加密失败: %v", err)
	}

	r := gin.Default()
	h.RegisterRoutes(r)
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8081"
	}
	log.Printf("listen %s", addr)
	if err := r.Run(addr); err != nil {
		log.Fatal(err)
	}
}
