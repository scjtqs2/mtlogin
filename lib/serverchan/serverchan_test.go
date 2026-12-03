package serverchan

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBuildEndpoint(t *testing.T) {
	cases := []struct {
		name    string
		key     string
		want    string
		wantErr bool
	}{
		{
			name: "turbo key",
			key:  "SCT123456abcdef",
			want: "https://sctapi.ftqq.com/SCT123456abcdef.send",
		},
		{
			name: "serverchan3 key",
			key:  "sctp9876tABCDEF12345",
			want: "https://9876.push.ft07.com/send/sctp9876tABCDEF12345.send",
		},
		{
			name:    "invalid sctp key",
			key:     "sctpinvalid",
			wantErr: true,
		},
		{
			name:    "empty key",
			key:     "",
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sc := NewServerChan(tc.key, "", "")
			got, err := sc.BuildEndpoint()
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil (endpoint=%q)", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestServerChanSendSuccess(t *testing.T) {
	var received sendRequest

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("expected POST, got %s", r.Method)
		}
		if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"message":"success","data":{"pushid":"1"}}`))
	}))
	defer srv.Close()

	sc := NewServerChan("SCT123", "9|66", "openid_1")
	sc.Endpoint = srv.URL

	if err := sc.Send("测试标题\n第二行", "line1\nline2"); err != nil {
		t.Fatalf("Send failed: %v", err)
	}
	if received.Title != "测试标题 第二行" {
		t.Fatalf("unexpected title: %q", received.Title)
	}
	if received.Desp != "line1\n\nline2" {
		t.Fatalf("unexpected desp: %q", received.Desp)
	}
	if received.Channel != "9|66" || received.OpenID != "openid_1" {
		t.Fatalf("unexpected channel/openid: %+v", received)
	}
}

func TestServerChanSendAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":40001,"message":"bad sendkey"}`))
	}))
	defer srv.Close()

	sc := NewServerChan("SCT_bad", "", "")
	sc.Endpoint = srv.URL

	if err := sc.Send("title", "body"); err == nil {
		t.Fatal("expected error, got nil")
	}
}
