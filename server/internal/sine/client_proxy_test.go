package sine

import (
	"net/http"
	"testing"
)

func TestNewUsesExplicitProxyIgnoringNoProxy(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:7890")
	t.Setenv("NO_PROXY", ".tcl.com")

	cli := New("https://idisplayvision.tcl.com", "", "", "", "")
	transport, ok := cli.http.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transport = %T, want *http.Transport", cli.http.Transport)
	}

	req, err := http.NewRequest(http.MethodPost, "https://idisplayvision.tcl.com/sine/manager/api/ops/access-statistics", nil)
	if err != nil {
		t.Fatal(err)
	}
	proxy, err := transport.Proxy(req)
	if err != nil {
		t.Fatal(err)
	}
	if proxy == nil || proxy.String() != "http://127.0.0.1:7890" {
		t.Fatalf("proxy = %v, want http://127.0.0.1:7890", proxy)
	}
}
