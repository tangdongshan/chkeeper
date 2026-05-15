package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// Notifier 告警通知接口
type Notifier interface {
	Send(title, message string) error
}

// AlertService 告警通知服务
type AlertService struct {
	notifiers map[string]Notifier
}

func NewAlertService() *AlertService {
	return &AlertService{
		notifiers: make(map[string]Notifier),
	}
}

func (s *AlertService) AddNotifier(name string, n Notifier) {
	s.notifiers[name] = n
}

func (s *AlertService) NotifyAll(title, message string) []string {
	var results []string
	for name, n := range s.notifiers {
		if err := n.Send(title, message); err != nil {
			results = append(results, fmt.Sprintf("FAILED %s: %v", name, err))
		} else {
			results = append(results, fmt.Sprintf("OK %s", name))
		}
	}
	return results
}

// ========== 飞书 ==========

type FeishuNotifier struct {
	WebhookURL string
}

func (n *FeishuNotifier) Send(title, message string) error {
	body := map[string]interface{}{
		"msg_type": "interactive",
		"card": map[string]interface{}{
			"header": map[string]interface{}{
				"title":    map[string]string{"content": "CHKeeper 告警"},
				"template": "red",
			},
			"elements": []map[string]interface{}{
				{"tag": "markdown", "content": fmt.Sprintf("**%s**\n%s", title, message)},
				{"tag": "note", "elements": []map[string]string{
					{"tag": "plain_text", "content": time.Now().Format("2006-01-02 15:04:05")},
				}},
			},
		},
	}
	return sendWebhook(n.WebhookURL, body)
}

// ========== 钉钉 ==========

type DingTalkNotifier struct {
	WebhookURL string
}

func (n *DingTalkNotifier) Send(title, message string) error {
	body := map[string]interface{}{
		"msgtype": "markdown",
		"markdown": map[string]string{
			"title": title,
			"text":  fmt.Sprintf("## %s\n\n%s\n\n> 时间: %s", title, message, time.Now().Format("2006-01-02 15:04:05")),
		},
	}
	return sendWebhook(n.WebhookURL, body)
}

// ========== 企业微信 ==========

type WeComNotifier struct {
	WebhookURL string
}

func (n *WeComNotifier) Send(title, message string) error {
	body := map[string]interface{}{
		"msgtype": "markdown",
		"markdown": map[string]string{
			"content": fmt.Sprintf("## CHKeeper 告警\n**%s**\n%s\n> %s", title, message, time.Now().Format("2006-01-02 15:04:05")),
		},
	}
	return sendWebhook(n.WebhookURL, body)
}

func sendWebhook(url string, body interface{}) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	resp, err := http.Post(url, "application/json", bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("webhook error: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("webhook failed: HTTP %d", resp.StatusCode)
	}
	return nil
}
