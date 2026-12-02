package handler

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"yingce/backend/internal/logging"
	"yingce/backend/internal/outbound"
	"yingce/backend/internal/requestid"
)

func TestCanvasRequestIDSurvivesOutboundRequest(t *testing.T) {
	t.Setenv("CANVAS_ALLOWED_PRIVATE_UPSTREAM_HOSTS", "127.0.0.1")
	t.Setenv("NO_PROXY", "127.0.0.1")
	var logs bytes.Buffer
	before := slog.Default()
	t.Cleanup(func() { slog.SetDefault(before) })
	logging.Setup(logging.Config{Output: &logs})
	downstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, r.Header.Get(requestid.Header))
	}))
	defer downstream.Close()
	router := gin.New()
	router.Use(RequestCorrelationMiddleware(), logging.AccessLog(nil))
	router.POST("/call", func(c *gin.Context) {
		req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodGet, downstream.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := outbound.OutboundHTTPClient(time.Second * 3).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		c.Data(http.StatusOK, "text/plain", data)
	})
	supplied := "req-0123456789abcdef01234567"
	seen := map[string]bool{}
	for range 2 {
		req := httptest.NewRequest(http.MethodPost, "/call", nil)
		req.Header.Set(requestid.Header, supplied)
		req.Header.Set("X-Canvas-Trace-ID", "operation-1")
		out := httptest.NewRecorder()
		router.ServeHTTP(out, req)
		id := out.Header().Get(requestid.Header)
		if !regexp.MustCompile(`^req-[0-9a-f]{24}$`).MatchString(id) || id == supplied || seen[id] || out.Body.String() != id || out.Header().Get("X-Canvas-Trace-ID") != "operation-1" || !strings.Contains(logs.String(), "request_id="+id) {
			t.Fatalf("unexpected correlation: headers=%v downstream=%q logs=%q", out.Header(), out.Body.String(), logs.String())
		}
		seen[id] = true
	}
}
