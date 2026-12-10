package sms

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The signature algorithm is verified against the worked example published
// with the UAPI documentation. If this vector ever stops matching, every
// request the service sends will be rejected, so the case is pinned rather
// than derived from our own implementation.
func TestSignMatchesDocumentedVector(t *testing.T) {
	params := map[string]string{
		"Action":    "DescribeUHostInstance",
		"Region":    "cn-bj2",
		"Limit":     "10",
		"PublicKey": "someone@example.com1296235120854146120",
	}
	const privateKey = "46f09bb9fab4f12dfc160dae12273d5332b5debe"
	const want = "4201919d267504385deb93af19e0197870fed36b"

	if got := Sign(params, privateKey); got != want {
		t.Fatalf("signature mismatch: got %s want %s", got, want)
	}
}

func TestSignIgnoresExistingSignature(t *testing.T) {
	params := map[string]string{
		"Action":    "SendUSMSMessage",
		"PublicKey": "pk",
		"Signature": "stale",
	}
	without := Sign(map[string]string{
		"Action":    "SendUSMSMessage",
		"PublicKey": "pk",
	}, "sk")
	if got := Sign(params, "sk"); got != without {
		t.Fatalf("Signature field leaked into the signed string: %s != %s", got, without)
	}
}

func TestSendBuildsDocumentedRequest(t *testing.T) {
	var captured map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured = map[string]string{}
		for key := range r.URL.Query() {
			captured[key] = r.URL.Query().Get(key)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"Action":"SendUSMSMessageResponse","RetCode":0,"Message":"提交发送成功","SessionNo":"abc"}`))
	}))
	defer server.Close()

	client := NewUSMSClient(USMSConfig{
		Endpoint:   server.URL,
		PublicKey:  "pk",
		PrivateKey: "sk",
		ProjectID:  "org-1",
		TemplateID: "UTA20210101xxxx",
		Signature:  "MedRouter",
		Timeout:    time.Second,
	})
	if err := client.Send(context.Background(), Message{Phone: "+8613812345678", Code: "123456", Minutes: 10}); err != nil {
		t.Fatalf("send: %v", err)
	}

	required := []string{
		"Action", "PublicKey", "Signature", "ProjectId",
		"PhoneNumbers.0", "TemplateId", "TemplateParams.0", "TemplateParams.1", "SigContent",
	}
	for _, key := range required {
		if _, ok := captured[key]; !ok {
			t.Fatalf("request is missing %q (got %v)", key, captured)
		}
	}
	if captured["Action"] != "SendUSMSMessage" {
		t.Fatalf("Action = %q", captured["Action"])
	}
	if captured["PhoneNumbers.0"] != "+8613812345678" {
		t.Fatalf("phone = %q", captured["PhoneNumbers.0"])
	}
	if captured["TemplateParams.0"] != "123456" || captured["TemplateParams.1"] != "10" {
		t.Fatalf("template params = %q,%q", captured["TemplateParams.0"], captured["TemplateParams.1"])
	}
	if captured["Signature"] == "" || captured["Signature"] == "stale" {
		t.Fatalf("signature not computed")
	}
}

func TestParseSendResponseRejectsNonZeroRetCode(t *testing.T) {
	body, _ := json.Marshal(map[string]any{
		"Action":  "SendUSMSMessageResponse",
		"RetCode": 16031,
		"Message": "签名未审核",
	})
	err := parseSendResponse(body)
	if err == nil {
		t.Fatal("expected an error for a rejected send")
	}
	if !strings.Contains(err.Error(), "16031") {
		t.Fatalf("error should carry the vendor code, got %v", err)
	}
}

func TestNewProviderFallsBackToNoopWithoutCredentials(t *testing.T) {
	provider := NewProvider(Options{})
	if _, ok := provider.(NoopProvider); !ok {
		t.Fatalf("expected NoopProvider, got %T", provider)
	}
	if err := provider.Send(context.Background(), Message{}); err == nil {
		t.Fatal("NoopProvider must fail rather than swallow the send")
	}

	debug := NewProvider(Options{Debug: true, SystemName: "MedRouter"})
	if _, ok := debug.(DebugProvider); !ok {
		t.Fatalf("debug mode must win over missing credentials, got %T", debug)
	}
	if err := debug.Send(context.Background(), Message{Phone: "+8613812345678", Code: "000000", Minutes: 10}); err != nil {
		t.Fatalf("debug provider should not fail: %v", err)
	}
}
