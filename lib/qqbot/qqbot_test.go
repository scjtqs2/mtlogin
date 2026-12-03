package qqbot

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestQQBotSendMessagesAndTokenCache(t *testing.T) {
	var tokenCalls int32
	var lastAuth string
	var lastPath string
	var lastBody map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/app/getAppAccessToken":
			atomic.AddInt32(&tokenCalls, 1)
			var req tokenRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatalf("decode token req: %v", err)
			}
			if req.AppID != "10001" || req.ClientSecret != "secret-key" {
				http.Error(w, "bad creds", http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"tok_123","expires_in":"7200"}`))
		case "/v2/users/user_open_1/messages", "/v2/groups/group_open_1/messages", "/channels/chan_1/messages":
			lastAuth = r.Header.Get("Authorization")
			lastPath = r.URL.Path
			lastBody = nil
			if err := json.NewDecoder(r.Body).Decode(&lastBody); err != nil {
				t.Fatalf("decode msg req: %v", err)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"msg_1","timestamp":1700000000}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	bot := NewQQBot("10001", "secret-key", false)
	bot.TokenURL = srv.URL + "/app/getAppAccessToken"
	bot.BaseURL = srv.URL

	if err := bot.SendC2CMessage("user_open_1", "hello c2c"); err != nil {
		t.Fatalf("SendC2CMessage failed: %v", err)
	}
	if lastAuth != "QQBot tok_123" || lastPath != "/v2/users/user_open_1/messages" {
		t.Fatalf("unexpected c2c request: auth=%q path=%q", lastAuth, lastPath)
	}
	if lastBody["content"] != "hello c2c" || lastBody["msg_type"].(float64) != 0 {
		t.Fatalf("unexpected c2c body: %#v", lastBody)
	}

	if err := bot.SendGroupMessage("group_open_1", "hello group"); err != nil {
		t.Fatalf("SendGroupMessage failed: %v", err)
	}
	if lastPath != "/v2/groups/group_open_1/messages" || lastBody["content"] != "hello group" {
		t.Fatalf("unexpected group request: path=%q body=%#v", lastPath, lastBody)
	}

	if err := bot.SendChannelMessage("chan_1", "hello channel"); err != nil {
		t.Fatalf("SendChannelMessage failed: %v", err)
	}
	if lastPath != "/channels/chan_1/messages" || lastBody["content"] != "hello channel" {
		t.Fatalf("unexpected channel request: path=%q body=%#v", lastPath, lastBody)
	}

	if got := atomic.LoadInt32(&tokenCalls); got != 1 {
		t.Fatalf("expected token to be cached (1 call), got %d", got)
	}
}

func TestQQBotAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/app/getAppAccessToken" {
			_, _ = w.Write([]byte(`{"access_token":"tok_err","expires_in":7200}`))
			return
		}
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"code":304003,"message":"invalid openid"}`))
	}))
	defer srv.Close()

	bot := NewQQBot("10001", "secret", false)
	bot.TokenURL = srv.URL + "/app/getAppAccessToken"
	bot.BaseURL = srv.URL

	err := bot.SendC2CMessage("bad_user", "hello")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestParseExpiresIn(t *testing.T) {
	cases := []struct {
		raw  string
		want int
	}{
		{`"7200"`, 7200},
		{`3600`, 3600},
		{`""`, 7200},
		{`null`, 7200},
	}
	for _, tc := range cases {
		if got := parseExpiresIn(json.RawMessage(tc.raw)); got != tc.want {
			t.Errorf("parseExpiresIn(%s) = %d, want %d", tc.raw, got, tc.want)
		}
	}
}
