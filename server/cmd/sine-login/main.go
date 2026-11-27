package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	managerBase = "https://idisplayvision.tcl.com"
	managerSSO  = managerBase + "/sine/manager/api/sso"
	portalBase  = "https://rd-mokadisplay.tcl.com:8080"
	portalLoginURL = portalBase + "/sine/portal/api/login"
)

var allowedHosts = map[string]bool{
	"idisplayvision.tcl.com":   true,
	"rd-mokadisplay.tcl.com": true,
}

func validateURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if u.Scheme != "https" || !allowedHosts[u.Hostname()] {
		return fmt.Errorf("不允许的跳转地址: %s", raw)
	}
	return nil
}

func newClient() *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	proxy := os.Getenv("HTTPS_PROXY")
	if proxy == "" {
		proxy = os.Getenv("https_proxy")
	}
	if proxy != "" {
		if u, err := url.Parse(proxy); err == nil {
			tr.Proxy = http.ProxyURL(u)
		}
	}
	return &http.Client{
		Timeout:   30 * time.Second,
		Transport: tr,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

type response struct {
	status     int
	location   string
	setCookies []string
	body       []byte
}

func request(client *http.Client, method, rawURL, cookie, contentType string, body io.Reader) (*response, error) {
	if err := validateURL(rawURL); err != nil {
		return nil, err
	}
	req, err := http.NewRequest(method, rawURL, body)
	if err != nil {
		return nil, err
	}
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	return &response{
		status:     resp.StatusCode,
		location:   resp.Header.Get("Location"),
		setCookies: resp.Header.Values("Set-Cookie"),
		body:       data,
	}, nil
}

func cookieValue(headers []string, name string) string {
	prefix := name + "="
	for _, h := range headers {
		for _, part := range strings.Split(h, ";") {
			part = strings.TrimSpace(part)
			if strings.HasPrefix(part, prefix) {
				return strings.TrimPrefix(part, prefix)
			}
		}
	}
	return ""
}

// portalLogin 返回门户会话与登录响应给出的 authorize 地址（若非空则跳过 sso 探测）。
func portalLogin(client *http.Client) (string, string, error) {
	if session := strings.TrimSpace(os.Getenv("SINE_PORTAL_SESSION")); session != "" {
		return session, "", nil
	}
	username := os.Getenv("SINE_USERNAME")
	password := os.Getenv("SINE_PASSWORD")
	if username == "" || password == "" {
		return "", "", fmt.Errorf("请设置 SINE_PORTAL_SESSION，或同时设置 SINE_USERNAME / SINE_PASSWORD")
	}
	form := url.Values{}
	form.Set("username", username)
	form.Set("password", base64.StdEncoding.EncodeToString([]byte(password)))
	resp, err := request(client, http.MethodPost, portalLoginURL, "", "application/x-www-form-urlencoded;charset=UTF-8", strings.NewReader(form.Encode()))
	if err != nil {
		return "", "", err
	}
	var out struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    string `json:"data"`
	}
	if err := json.Unmarshal(resp.body, &out); err != nil {
		return "", "", fmt.Errorf("解析门户登录响应失败: %w", err)
	}
	if out.Code != 220000 {
		return "", "", fmt.Errorf("门户登录失败: code=%d %s", out.Code, out.Message)
	}
	session := cookieValue(resp.setCookies, "prod-session")
	if session == "" {
		return "", "", fmt.Errorf("门户登录响应中未找到 prod-session")
	}
	return session, out.Data, nil
}

func saveToWorkbench(cookie string) error {
	token := os.Getenv("WORKBENCH_TOKEN")
	if token == "" {
		return nil
	}
	base := os.Getenv("WORKBENCH_BASE_URL")
	if base == "" {
		base = "http://localhost:5174/opera"
	}
	username := os.Getenv("SINE_USERNAME")
	if username == "" {
		username = "lixuebo"
	}
	payload, err := json.Marshal(map[string]string{
		"baseUrl":   managerBase,
		"loginPath": "/sine/manager/api/auth/login",
		"username":  username,
		"token":     cookie,
	})
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 30 * time.Second}
	req, err := http.NewRequest(http.MethodPut, strings.TrimRight(base, "/")+"/api/sine/config", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("保存工作台配置失败: HTTP %d %s", resp.StatusCode, string(body))
	}
	log.Printf("已写入工作台 SINE 配置")
	return nil
}

func main() {
	client := newClient()
	session, authorizeURL, err := portalLogin(client)
	if err != nil {
		log.Fatal(err)
	}
	if authorizeURL == "" {
		resp, err := request(client, http.MethodGet, managerSSO, "", "", nil)
		if err != nil {
			log.Fatal(err)
		}
		if resp.status != http.StatusFound || resp.location == "" {
			log.Fatalf("sso 探测失败: HTTP %d", resp.status)
		}
		authorizeURL = resp.location
	}
	resp, err := request(client, http.MethodGet, authorizeURL, "prod-session="+session, "", nil)
	if err != nil {
		log.Fatal(err)
	}
	if resp.status != http.StatusFound || resp.location == "" {
		log.Fatalf("oauth2 authorize 失败: HTTP %d %s", resp.status, string(resp.body))
	}
	resp, err = request(client, http.MethodGet, resp.location, "", "", nil)
	if err != nil {
		log.Fatal(err)
	}
	cookie := cookieValue(resp.setCookies, "sine_prod_session_id")
	if cookie == "" {
		log.Fatalf("sso callback 未下发 sine_prod_session_id: HTTP %d", resp.status)
	}
	if err := saveToWorkbench(cookie); err != nil {
		log.Fatal(err)
	}
	fmt.Println(cookie)
}
