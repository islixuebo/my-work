package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"jira-panel/internal/reconcile"
)

func TestNormalizeBase(t *testing.T) {
	cases := map[string]string{
		"https://api.deepseek.com":      "https://api.deepseek.com/v1",
		"https://api.deepseek.com/":     "https://api.deepseek.com/v1",
		"https://api.deepseek.com/v1":   "https://api.deepseek.com/v1",
		"https://proxy.example.com/v1/": "https://proxy.example.com/v1",
		"":                              defaultBase + "/v1",
	}
	for in, want := range cases {
		if got := normalizeBase(in); got != want {
			t.Errorf("normalizeBase(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTestConnection(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer sk-test" {
			t.Errorf("auth = %s", r.Header.Get("Authorization"))
		}
		var req chatRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Model != "deepseek-chat" || req.Stream {
			t.Errorf("req = %+v", req)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"ok"}}]}`)
	}))
	defer srv.Close()

	reply, err := New(srv.URL, "sk-test", "deepseek-chat").Test(context.Background())
	if err != nil || reply != "ok" {
		t.Fatalf("reply=%q err=%v", reply, err)
	}
}

func TestChatErrors(t *testing.T) {
	t.Run("401", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":{"message":"invalid api key"}}`)
		}))
		defer srv.Close()
		_, err := New(srv.URL, "bad", "").Test(context.Background())
		if err == nil || !strings.Contains(err.Error(), "401") {
			t.Fatalf("want 401 err, got %v", err)
		}
	})
	t.Run("api error field", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, `{"error":{"message":"insufficient balance"}}`)
		}))
		defer srv.Close()
		_, err := New(srv.URL, "k", "").Test(context.Background())
		if err == nil || !strings.Contains(err.Error(), "insufficient balance") {
			t.Fatalf("want api error, got %v", err)
		}
	})
	t.Run("empty choices", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, `{"choices":[]}`)
		}))
		defer srv.Close()
		_, err := New(srv.URL, "k", "").Test(context.Background())
		if err == nil || !strings.Contains(err.Error(), "空") {
			t.Fatalf("want empty choices err, got %v", err)
		}
	})
	t.Run("bad json", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, `not-json`)
		}))
		defer srv.Close()
		_, err := New(srv.URL, "k", "").Test(context.Background())
		if err == nil {
			t.Fatalf("want json err, got %v", err)
		}
	})
}

func TestListModels(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer sk-m" {
			t.Errorf("auth = %s", r.Header.Get("Authorization"))
		}
		_, _ = io.WriteString(w, `{"object":"list","data":[{"id":"deepseek-chat"},{"id":"deepseek-reasoner"},{"id":""}]}`)
	}))
	defer srv.Close()
	models, err := New(srv.URL, "sk-m", "").ListModels(context.Background())
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if len(models) != 2 || models[0] != "deepseek-chat" || models[1] != "deepseek-reasoner" {
		t.Errorf("models = %v", models)
	}
}

func TestCompleteSendsSystemAndPrompt(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req chatRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if len(req.Messages) != 2 || req.Messages[0].Role != "system" || req.Messages[1].Role != "user" {
			t.Errorf("messages = %+v", req.Messages)
		}
		if !strings.Contains(req.Messages[0].Content, "## 本周进展") {
			t.Errorf("system prompt missing sections: %s", req.Messages[0].Content)
		}
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"周报正文"}}]}`)
	}))
	defer srv.Close()
	got, err := New(srv.URL, "k", "m").Complete(context.Background(), "一些数据")
	if err != nil || got != "周报正文" {
		t.Fatalf("got=%q err=%v", got, err)
	}
}

func TestBuildReportPrompt(t *testing.T) {
	rate := 0.5
	r := reconcile.Result{
		Completed: []reconcile.Issue{{Key: "A-1", Summary: "完成项", Duedate: "2026-11-20"}},
		Overdue:   []reconcile.Issue{{Key: "A-2", Summary: "逾期项", Duedate: "2026-11-10"}},
		Moved:     []reconcile.MovedIssue{{Issue: reconcile.Issue{Key: "A-3", Summary: "移走项", Duedate: "2026-11-22"}, FromSprint: 1, ToSprint: 2}},
		KPI:       reconcile.KPI{Total: 2, Completed: 1, Overdue: 1, Moved: 1, CompletionRate: &rate},
	}
	p := BuildReportPrompt("WK26-47", r)
	for _, want := range []string{"WK26-47", "A-1", "A-2", "A-3", "1→2", "50%", "## 本周进展", "## 风险与问题", "## 下周计划", "未完成：无"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt 缺少 %q\n---\n%s", want, p)
		}
	}
	if strings.Contains(p, "sk-") || strings.Contains(p, "Bearer") {
		t.Errorf("prompt 不应含凭证: %s", p)
	}
}
