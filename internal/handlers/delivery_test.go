package handlers

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/url"
	"testing"

	"souvenir-claim-app/internal/config"
)

func TestBuildDingTalkWebhookURLAt_SignsWithoutDoubleEncoding(t *testing.T) {
	cfg := config.DingTalkConfig{
		Enabled:     true,
		WebhookURL:  "https://oapi.dingtalk.com/robot/send?access_token=test-token",
		Secret:      "SEC1234567890",
		SignEnabled: true,
	}

	const timestampMillis int64 = 1710000000000
	got, err := buildDingTalkWebhookURLAt(cfg, timestampMillis)
	if err != nil {
		t.Fatalf("buildDingTalkWebhookURLAt returned error: %v", err)
	}

	parsed, err := url.Parse(got)
	if err != nil {
		t.Fatalf("parse signed webhook url: %v", err)
	}
	query := parsed.Query()

	if gotTimestamp := query.Get("timestamp"); gotTimestamp != "1710000000000" {
		t.Fatalf("unexpected timestamp: %q", gotTimestamp)
	}

	stringToSign := "1710000000000\n" + cfg.Secret
	mac := hmac.New(sha256.New, []byte(cfg.Secret))
	_, _ = mac.Write([]byte(stringToSign))
	expectedSign := base64.StdEncoding.EncodeToString(mac.Sum(nil))

	if gotSign := query.Get("sign"); gotSign != expectedSign {
		t.Fatalf("unexpected sign value: got %q want %q", gotSign, expectedSign)
	}
}

func TestParseBulkRecipientLine(t *testing.T) {
	tests := []struct {
		name           string
		line           string
		wantEmail      string
		wantName       string
		wantDepartment string
		wantErr        bool
	}{
		{
			name:           "comma separated",
			line:           "zhangsan@example.com,张三,安全运营部",
			wantEmail:      "zhangsan@example.com",
			wantName:       "张三",
			wantDepartment: "安全运营部",
		},
		{
			name:           "chinese comma separated",
			line:           "lisi@example.com，李四，技术部",
			wantEmail:      "lisi@example.com",
			wantName:       "李四",
			wantDepartment: "技术部",
		},
		{
			name:           "tab separated",
			line:           "wangwu@example.com\t王五\t人力资源部",
			wantEmail:      "wangwu@example.com",
			wantName:       "王五",
			wantDepartment: "人力资源部",
		},
		{
			name:           "user reported sample",
			line:           "erlee.l@dbappsecurity.com.cn,姓名1,部门",
			wantEmail:      "erlee.l@dbappsecurity.com.cn",
			wantName:       "姓名1",
			wantDepartment: "部门",
		},
		{
			name:           "with invisible characters",
			line:           "\uFEFFerlee_fat@163.com,\u200B姓名2,\u00A0部门",
			wantEmail:      "erlee_fat@163.com",
			wantName:       "姓名2",
			wantDepartment: "部门",
		},
		{
			name:    "invalid format",
			line:    "bad-format-line",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			email, name, department, err := parseBulkRecipientLine(tc.line)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if email != tc.wantEmail || name != tc.wantName || department != tc.wantDepartment {
				t.Fatalf("unexpected parse result: got (%q, %q, %q)", email, name, department)
			}
		})
	}
}

func TestSplitBulkRecipientLines(t *testing.T) {
	content := "\uFEFFerlee.l@dbappsecurity.com.cn,姓名1,部门\u2028erlee_fat@163.com,姓名2,部门\r\nxuan_yl96@163.com,姓名3,部门\r"
	got := splitBulkRecipientLines(content)
	if len(got) != 3 {
		t.Fatalf("unexpected line count: got %d want 3", len(got))
	}
	want := []string{
		"erlee.l@dbappsecurity.com.cn,姓名1,部门",
		"erlee_fat@163.com,姓名2,部门",
		"xuan_yl96@163.com,姓名3,部门",
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("unexpected line %d: got %q want %q", index, got[index], want[index])
		}
	}
}
