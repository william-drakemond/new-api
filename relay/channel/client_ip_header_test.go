package channel

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

func TestSetClientIPHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("sets real TCP remote addr for private and loopback upstreams", func(t *testing.T) {
		for _, target := range []string{
			"http://127.0.0.1:4010/v1/responses",
			"http://10.88.3.185:4000/v1/responses",
			"http://172.17.0.1:4010/v1/responses",
			"http://100.106.223.0:4000/v1/responses",
			"http://localhost:4010/v1/responses",
		} {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			c.Request.RemoteAddr = "10.88.198.4:54321"
			c.Request.Header.Set("X-Forwarded-For", "10.88.165.206")
			c.Request.Header.Set(ClientIPHeader, "10.88.165.206")

			h := http.Header{}
			h.Set(ClientIPHeader, "10.88.165.206")
			u, _ := url.Parse(target)
			setClientIPHeader(c, u, h)
			if got := h.Get(ClientIPHeader); got != "10.88.198.4" {
				t.Fatalf("target %s: got %q, want %q", target, got, "10.88.198.4")
			}
		}
	})

	t.Run("unmaps ipv4-mapped ipv6 remote addr", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		c.Request.RemoteAddr = "[::ffff:192.168.10.30]:51234"

		h := http.Header{}
		u, _ := url.Parse("http://127.0.0.1:4010/v1/responses")
		setClientIPHeader(c, u, h)
		if got := h.Get(ClientIPHeader); got != "192.168.10.30" {
			t.Fatalf("got %q, want %q", got, "192.168.10.30")
		}
	})

	t.Run("strips header for public upstreams", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		c.Request.RemoteAddr = "10.88.198.4:54321"

		h := http.Header{}
		h.Set(ClientIPHeader, "10.88.198.4")
		u, _ := url.Parse("https://api.openai.com/v1/responses")
		setClientIPHeader(c, u, h)
		if got := h.Get(ClientIPHeader); got != "" {
			t.Fatalf("expected header stripped for public upstream, got %q", got)
		}
	})
}

func TestDoRequestForwardsClientIPHeader(t *testing.T) {
	service.InitHttpClient()
	gin.SetMode(gin.TestMode)

	var gotHeader string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeader = r.Header.Get(ClientIPHeader)
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader([]byte(`{}`)))
	c.Request.RemoteAddr = "10.88.165.206:61000"
	c.Request.Header.Set("X-Forwarded-For", "10.88.1.1")

	req, err := http.NewRequest(http.MethodPost, upstream.URL+"/v1/responses", bytes.NewReader([]byte(`{}`)))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set(ClientIPHeader, "10.88.9.9")

	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{}}
	resp, err := DoRequest(c, req, info)
	if err != nil {
		t.Fatalf("DoRequest: %v", err)
	}
	_ = resp.Body.Close()
	if gotHeader != "10.88.165.206" {
		t.Fatalf("upstream got %s=%q, want %q", ClientIPHeader, gotHeader, "10.88.165.206")
	}
}
