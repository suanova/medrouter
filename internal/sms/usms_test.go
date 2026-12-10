package sms

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// captureForm returns a server that records the POSTed form and answers with
// the given body.
func captureForm(t *testing.T, response string) (*httptest.Server, *http.Request, *map[string]string) {
	t.Helper()
	var seen http.Request
	form := map[string]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = *r
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse form: %v", err)
		}
		form = map[string]string{}
		for key := range r.PostForm {
			form[key] = r.PostForm.Get(key)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(response))
	}))
	t.Cleanup(server.Close)
	return server, &seen, &form
}

func TestSendPostsDocumentedRequest(t *testing.T) {
	server, seen, formPtr := captureForm(t, `{"Action":"SendUSMSMessageResponse","RetCode":0,"Message":"提交发送成功","SessionNo":"abc"}`)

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

	if seen.Method != http.MethodPost {
		t.Fatalf("method = %s, the SDK sends form-encoded POST", seen.Method)
	}
	form := *formPtr
	required := []string{
		"Action", "PublicKey", "Signature", "ProjectId",
		"PhoneNumbers.0", "TemplateId", "TemplateParams.0", "SigContent",
	}
	for _, key := range required {
		if form[key] == "" {
			t.Fatalf("request is missing %q (got %v)", key, form)
		}
	}
	if form["Action"] != "SendUSMSMessage" {
		t.Fatalf("Action = %q", form["Action"])
	}
	// The gateway documents "(86)13812345678"; a leading "+" is rejected.
	if form["PhoneNumbers.0"] != "(86)13812345678" {
		t.Fatalf("phone = %q", form["PhoneNumbers.0"])
	}
	if form["TemplateParams.0"] != "123456" {
		t.Fatalf("template params.0 = %q", form["TemplateParams.0"])
	}
	// The default is a one-variable template; a second parameter is rejected
	// by the gateway (RetCode 18003).
	if _, ok := form["TemplateParams.1"]; ok {
		t.Fatalf("unconfigured template must not receive TemplateParams.1, got %q", form["TemplateParams.1"])
	}
	// The SDK computes the UAPI signature; a 40-char hex string proves it ran.
	if len(form["Signature"]) != 40 {
		t.Fatalf("Signature = %q", form["Signature"])
	}
}

func TestSendRendersConfiguredTemplateParams(t *testing.T) {
	server, _, formPtr := captureForm(t, `{"Action":"SendUSMSMessageResponse","RetCode":0,"Message":"ok"}`)

	client := NewUSMSClient(USMSConfig{
		Endpoint:       server.URL,
		PublicKey:      "pk",
		PrivateKey:     "sk",
		TemplateID:     "UTA1",
		TemplateParams: []string{"{code}", "constant", "{minutes}"},
		Timeout:        time.Second,
	})
	if err := client.Send(context.Background(), Message{Phone: "+8613812345678", Code: "654321", Minutes: 5}); err != nil {
		t.Fatalf("Send: %v", err)
	}

	want := map[string]string{
		"TemplateParams.0": "654321",
		"TemplateParams.1": "constant",
		"TemplateParams.2": "5",
	}
	for key, value := range want {
		if got := (*formPtr)[key]; got != value {
			t.Fatalf("%s = %q, want %q", key, got, value)
		}
	}
}

func TestSendSurfacesRetCode(t *testing.T) {
	server, _, _ := captureForm(t, `{"Action":"SendUSMSMessageResponse","RetCode":16031,"Message":"签名未审核"}`)

	client := NewUSMSClient(USMSConfig{
		Endpoint:   server.URL,
		PublicKey:  "pk",
		PrivateKey: "sk",
		TemplateID: "UTA1",
		Timeout:    time.Second,
	})
	err := client.Send(context.Background(), Message{Phone: "+8613812345678", Code: "123456", Minutes: 10})
	if err == nil {
		t.Fatal("expected an error for a rejected send")
	}
	if !strings.Contains(err.Error(), "16031") || !strings.Contains(err.Error(), "签名未审核") {
		t.Fatalf("error should carry the vendor code and message, got %v", err)
	}
}

func TestSendOmitsEmptyProjectID(t *testing.T) {
	server, _, formPtr := captureForm(t, `{"Action":"SendUSMSMessageResponse","RetCode":0,"Message":"ok"}`)

	client := NewUSMSClient(USMSConfig{
		Endpoint:   server.URL,
		PublicKey:  "pk",
		PrivateKey: "sk",
		TemplateID: "UTA1",
		Timeout:    time.Second,
	})
	if err := client.Send(context.Background(), Message{Phone: "+8613812345678", Code: "123456", Minutes: 10}); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if got, ok := (*formPtr)["ProjectId"]; ok {
		t.Fatalf("ProjectId must be omitted when unconfigured, got %q", got)
	}
}

func TestSendHonoursCancelledContext(t *testing.T) {
	client := NewUSMSClient(USMSConfig{
		Endpoint:   "http://127.0.0.1:1",
		PublicKey:  "pk",
		PrivateKey: "sk",
		TemplateID: "UTA1",
		Timeout:    time.Second,
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := client.Send(ctx, Message{Phone: "+8613812345678", Code: "123456", Minutes: 10})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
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

func TestGatewayPhoneUsesDocumentedFormat(t *testing.T) {
	cases := map[string]string{
		"+8613812345678":  "(86)13812345678",
		"+85261234567":    "(852)61234567",
		"+14155550123":    "(1)4155550123",
		"+886912345678":   "(886)912345678",
		"13812345678":     "13812345678",
		"(86)13812345678": "(86)13812345678",
	}
	for in, want := range cases {
		if got := gatewayPhone(in); got != want {
			t.Errorf("gatewayPhone(%q) = %q, want %q", in, got, want)
		}
	}
}
