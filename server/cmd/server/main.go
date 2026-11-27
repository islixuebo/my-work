package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"strings"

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
	// 应用挂载在 /opera 下：在 Gin 路由匹配前把 /opera/api/* 重写为 /api/*，
	// 否则 Gin 会先按原路径匹配路由（Use 中间件执行太晚）。
	handler := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, "/opera/api/") {
			req.URL.Path = strings.TrimPrefix(req.URL.Path, "/opera")
		}
		r.ServeHTTP(w, req)
	})
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8081"
	}
	log.Printf("listen %s", addr)
	if err := http.ListenAndServe(addr, handler); err != nil {
		log.Fatal(err)
	}
}
