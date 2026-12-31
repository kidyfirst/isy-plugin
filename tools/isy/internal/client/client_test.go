package client_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/atreus-go/tools/isy/internal/client"
)

func TestClientUnwrapsUnifiedEnvelope(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "register") {
			_, _ = w.Write([]byte(`{"code":0,"msg":"success","data":{"user_id":"usr_1","device_id":"dev_1","access_token":"tok_1","is_guest":true}}`))
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"code":502,"msg":"no auth","data":null}`))
	}))
	defer srv.Close()

	cli := client.New(srv.URL, "", time.Second)
	res, err := cli.RegisterDevice(context.Background(), "dev_12345678", "mac", "darwin")
	if err != nil {
		t.Fatalf("RegisterDevice failed: %v", err)
	}
	if res.UserID != "usr_1" || res.AccessToken != "tok_1" {
		t.Fatalf("unexpected register response: %+v", res)
	}

	if _, err := cli.GetDigest(context.Background(), 3, true); err == nil || !strings.Contains(err.Error(), "502") {
		t.Fatalf("expected error containing code 502, got %v", err)
	}
}
