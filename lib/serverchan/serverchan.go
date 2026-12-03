package serverchan

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const defaultTitle = "M-Team 登录保活通知"

var sctpKeyPattern = regexp.MustCompile(`^sctp(\d+)t`)

// ServerChan 方糖酱（Server酱 Turbo / Server酱³）推送客户端
type ServerChan struct {
	SendKey    string
	Channel    string
	OpenID     string
	Endpoint   string
	HTTPClient *http.Client
}

type sendRequest struct {
	Title   string `json:"title"`
	Desp    string `json:"desp,omitempty"`
	Channel string `json:"channel,omitempty"`
	OpenID  string `json:"openid,omitempty"`
}

type sendResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// NewServerChan 创建方糖酱推送实例
func NewServerChan(sendKey, channel, openID string) *ServerChan {
	return &ServerChan{
		SendKey:    strings.TrimSpace(sendKey),
		Channel:    strings.TrimSpace(channel),
		OpenID:     strings.TrimSpace(openID),
		HTTPClient: &http.Client{Timeout: 10 * time.Second},
	}
}

func (s *ServerChan) httpClient() *http.Client {
	if s.HTTPClient != nil {
		return s.HTTPClient
	}
	return &http.Client{Timeout: 10 * time.Second}
}

// BuildEndpoint 根据 SendKey 自动识别 Server酱·Turbo 版或 Server酱³ 推送地址
func (s *ServerChan) BuildEndpoint() (string, error) {
	if s.Endpoint != "" {
		return s.Endpoint, nil
	}
	if s.SendKey == "" {
		return "", fmt.Errorf("serverchan 缺少 SendKey")
	}

	escapedKey := url.PathEscape(s.SendKey)
	if strings.HasPrefix(s.SendKey, "sctp") {
		matches := sctpKeyPattern.FindStringSubmatch(s.SendKey)
		if len(matches) < 2 {
			return "", fmt.Errorf("无效的 Server酱³ SendKey 格式")
		}
		uid := matches[1]
		return fmt.Sprintf("https://%s.push.ft07.com/send/%s.send", uid, escapedKey), nil
	}
	return fmt.Sprintf("https://sctapi.ftqq.com/%s.send", escapedKey), nil
}

// Send 发送消息到方糖酱（支持 Markdown 正文）
func (s *ServerChan) Send(title, desp string) error {
	endpoint, err := s.BuildEndpoint()
	if err != nil {
		return err
	}

	title = strings.TrimSpace(strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(title))
	if title == "" {
		title = defaultTitle
	}
	// Server酱正文支持 Markdown，将单换行转为双换行以确保分段展示清晰
	markdownDesp := strings.ReplaceAll(strings.ReplaceAll(desp, "\r\n", "\n"), "\n", "\n\n")

	payload := sendRequest{
		Title:   title,
		Desp:    markdownDesp,
		Channel: s.Channel,
		OpenID:  s.OpenID,
	}

	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("序列化方糖酱消息失败: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("创建方糖酱请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/json;charset=utf-8")

	resp, err := s.httpClient().Do(req)
	if err != nil {
		return fmt.Errorf("方糖酱 HTTP 请求失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("读取方糖酱响应失败: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("方糖酱 API 返回 HTTP 错误(%d): %s", resp.StatusCode, string(body))
	}

	var apiResp sendResponse
	if err := json.Unmarshal(body, &apiResp); err != nil {
		return fmt.Errorf("解析方糖酱响应失败: %w, body=%s", err, string(body))
	}
	if apiResp.Code != 0 {
		return fmt.Errorf("方糖酱推送失败(code=%d): %s", apiResp.Code, apiResp.Message)
	}

	fmt.Println("方糖酱消息发送成功:", string(body))
	return nil
}
