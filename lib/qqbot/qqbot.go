package qqbot

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	DefaultTokenURL   = "https://bots.qq.com/app/getAppAccessToken"
	DefaultAPIBaseURL = "https://api.sgroup.qq.com"
	SandboxAPIBaseURL = "https://sandbox.api.sgroup.qq.com"
)

// QQBot QQ 官方机器人推送客户端
type QQBot struct {
	AppID      string
	AppSecret  string
	TokenURL   string
	BaseURL    string
	HTTPClient *http.Client

	mu          sync.Mutex
	accessToken string
	expiresAt   time.Time
}

type tokenRequest struct {
	AppID        string `json:"appId"`
	ClientSecret string `json:"clientSecret"`
}

type tokenResponse struct {
	AccessToken string          `json:"access_token"`
	ExpiresIn   json.RawMessage `json:"expires_in"`
	Code        int             `json:"code"`
	Message     string          `json:"message"`
}

type v2MessageRequest struct {
	Content string `json:"content"`
	MsgType int    `json:"msg_type"`
}

type channelMessageRequest struct {
	Content string `json:"content"`
}

type apiErrorResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// NewQQBot 创建 QQ 官方机器人客户端实例
func NewQQBot(appID, appSecret string, sandbox bool) *QQBot {
	baseURL := DefaultAPIBaseURL
	if sandbox {
		baseURL = SandboxAPIBaseURL
	}
	return &QQBot{
		AppID:      appID,
		AppSecret:  appSecret,
		TokenURL:   DefaultTokenURL,
		BaseURL:    baseURL,
		HTTPClient: &http.Client{Timeout: 10 * time.Second},
	}
}

func (b *QQBot) httpClient() *http.Client {
	if b.HTTPClient != nil {
		return b.HTTPClient
	}
	return &http.Client{Timeout: 10 * time.Second}
}

func parseExpiresIn(raw json.RawMessage) int {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return 7200
	}
	s = strings.Trim(s, `"`)
	if v, err := strconv.Atoi(s); err == nil && v > 0 {
		return v
	}
	return 7200
}

// GetAccessToken 获取（或复用缓存的）QQ 机器人访问凭证
func (b *QQBot) GetAccessToken() (string, error) {
	if b.AppID == "" || b.AppSecret == "" {
		return "", fmt.Errorf("qqbot 缺少 appId 或 appSecret")
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	// 提前 60 秒刷新 token
	if b.accessToken != "" && time.Now().Add(60*time.Second).Before(b.expiresAt) {
		return b.accessToken, nil
	}

	tokenURL := b.TokenURL
	if tokenURL == "" {
		tokenURL = DefaultTokenURL
	}

	payload, err := json.Marshal(tokenRequest{
		AppID:        b.AppID,
		ClientSecret: b.AppSecret,
	})
	if err != nil {
		return "", fmt.Errorf("序列化 token 请求失败: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, tokenURL, bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("创建 token 请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := b.httpClient().Do(req)
	if err != nil {
		return "", fmt.Errorf("请求 access_token 失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("读取 access_token 响应失败: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("获取 access_token HTTP 状态码异常(%d): %s", resp.StatusCode, string(body))
	}

	var tokenResp tokenResponse
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return "", fmt.Errorf("解析 access_token 响应失败: %w", err)
	}
	if tokenResp.AccessToken == "" {
		return "", fmt.Errorf("获取 access_token 失败: code=%d message=%s body=%s", tokenResp.Code, tokenResp.Message, string(body))
	}

	expiresIn := parseExpiresIn(tokenResp.ExpiresIn)
	b.accessToken = tokenResp.AccessToken
	b.expiresAt = time.Now().Add(time.Duration(expiresIn) * time.Second)
	return b.accessToken, nil
}

// SendC2CMessage 向指定用户发送单聊（C2C）文本消息
func (b *QQBot) SendC2CMessage(openID, content string) error {
	if openID == "" {
		return fmt.Errorf("qqbot 单聊 openid 不能为空")
	}
	endpoint := fmt.Sprintf("%s/v2/users/%s/messages", b.baseURL(), url.PathEscape(openID))
	return b.postMessage(endpoint, v2MessageRequest{
		Content: content,
		MsgType: 0,
	})
}

// SendGroupMessage 向指定 QQ 群发送群聊文本消息
func (b *QQBot) SendGroupMessage(groupOpenID, content string) error {
	if groupOpenID == "" {
		return fmt.Errorf("qqbot 群 group_openid 不能为空")
	}
	endpoint := fmt.Sprintf("%s/v2/groups/%s/messages", b.baseURL(), url.PathEscape(groupOpenID))
	return b.postMessage(endpoint, v2MessageRequest{
		Content: content,
		MsgType: 0,
	})
}

// SendChannelMessage 向指定频道子频道发送文本消息
func (b *QQBot) SendChannelMessage(channelID, content string) error {
	if channelID == "" {
		return fmt.Errorf("qqbot 子频道 channel_id 不能为空")
	}
	endpoint := fmt.Sprintf("%s/channels/%s/messages", b.baseURL(), url.PathEscape(channelID))
	return b.postMessage(endpoint, channelMessageRequest{
		Content: content,
	})
}

func (b *QQBot) baseURL() string {
	if b.BaseURL != "" {
		return strings.TrimRight(b.BaseURL, "/")
	}
	return DefaultAPIBaseURL
}

func (b *QQBot) postMessage(endpoint string, payload any) error {
	token, err := b.GetAccessToken()
	if err != nil {
		return err
	}

	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("序列化消息失败: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("创建消息请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Authorization", "QQBot "+token)

	resp, err := b.httpClient().Do(req)
	if err != nil {
		return fmt.Errorf("发送消息请求失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("读取消息响应失败: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var apiErr apiErrorResponse
		if json.Unmarshal(body, &apiErr) == nil && apiErr.Message != "" {
			return fmt.Errorf("qqbot API 返回错误(status=%d, code=%d): %s", resp.StatusCode, apiErr.Code, apiErr.Message)
		}
		return fmt.Errorf("qqbot API 返回错误(status=%d): %s", resp.StatusCode, string(body))
	}

	fmt.Println("qqbot 消息发送成功:", string(body))
	return nil
}
