package assistant

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/suanova/medrouter/internal/common"
)

func newTestService(t *testing.T, completer Completer) *Service {
	t.Helper()
	service := &Service{
		opts: Options{
			Enabled:         true,
			HourlyLimit:     3,
			DailyLimit:      5,
			GuestDailyLimit: 2,
			DailyModelCalls: 10,
		},
		knowledge: NewKnowledge(),
		completer: completer,
		hourly:    common.NewRateLimiter(3, time.Hour),
		daily:     common.NewRateLimiter(5, 24*time.Hour),
		guest:     common.NewRateLimiter(2, 24*time.Hour),
	}
	return service
}

// fakeCompleter records what it was asked and returns a canned answer.
type fakeCompleter struct {
	answer   string
	err      error
	system   string
	question string
	history  []Turn
	calls    int
}

func (f *fakeCompleter) Complete(_ context.Context, system string, history []Turn, question string) (string, error) {
	f.calls++
	f.system = system
	f.question = question
	f.history = history
	return f.answer, f.err
}

func TestBuiltInQuestionAnswersWithoutModel(t *testing.T) {
	completer := &fakeCompleter{answer: "should not be used"}
	service := newTestService(t, completer)

	reply, err := service.Ask(context.Background(), Request{TopicID: "studio", Locale: "zh"})
	if err != nil {
		t.Fatalf("ask: %v", err)
	}
	if completer.calls != 0 {
		t.Fatalf("a built-in question must not call the model, got %d calls", completer.calls)
	}
	if reply.Source != "guide" {
		t.Fatalf("source = %q", reply.Source)
	}
	if !strings.Contains(reply.Answer, "工作室") {
		t.Fatalf("answer should be the Chinese studio entry, got %q", reply.Answer)
	}
	if len(reply.Links) == 0 || reply.Links[0].Path != "/studio" {
		t.Fatalf("links = %v", reply.Links)
	}
	if len(reply.Suggestions) == 0 {
		t.Fatal("a follow-up question should be offered")
	}
	for _, suggestion := range reply.Suggestions {
		if suggestion.TopicID == "studio" {
			t.Fatal("the question just answered must not be offered again")
		}
	}
}

func TestEverySuggestionResolvesToATopic(t *testing.T) {
	knowledge := NewKnowledge()
	for _, suggestion := range knowledge.Suggestions() {
		if _, ok := knowledge.Topic(suggestion.TopicID); !ok {
			t.Errorf("suggestion %q points at unknown topic %q", suggestion.QuestionEN, suggestion.TopicID)
		}
		if suggestion.QuestionEN == "" || suggestion.QuestionZH == "" {
			t.Errorf("suggestion %q is missing a translation", suggestion.TopicID)
		}
	}
}

func TestOffTopicQuestionIsRefusedWithoutModel(t *testing.T) {
	completer := &fakeCompleter{answer: "42"}
	service := newTestService(t, completer)

	reply, err := service.Ask(context.Background(), Request{Message: "帮我写一段 Python 快速排序", Locale: "zh"})
	if err != nil {
		t.Fatalf("ask: %v", err)
	}
	if completer.calls != 0 {
		t.Fatalf("an off-topic question must not reach the model, got %d calls", completer.calls)
	}
	if reply.Source != "refusal" {
		t.Fatalf("source = %q, want refusal", reply.Source)
	}
	if !strings.Contains(reply.Answer, "MedRouter") {
		t.Fatalf("refusal should name the scope, got %q", reply.Answer)
	}
}

func TestDomainMentionWithoutKeywordFallsBackToOverview(t *testing.T) {
	completer := &fakeCompleter{answer: "MedRouter 是一个模型目录。"}
	service := newTestService(t, completer)

	reply, err := service.Ask(context.Background(), Request{Message: "MedRouter 是什么", Locale: "zh"})
	if err != nil {
		t.Fatalf("ask: %v", err)
	}
	if reply.Source != "model" {
		t.Fatalf("source = %q, want model", reply.Source)
	}
	if !strings.Contains(completer.question, "快速开始") {
		t.Fatalf("the overview entry should be in the context, got %q", completer.question)
	}
}

func TestModelAnswerCarriesCuratedLinksOnly(t *testing.T) {
	completer := &fakeCompleter{answer: "在工作室里一键启动，详见 https://evil.example.com/steal"}
	service := newTestService(t, completer)

	reply, err := service.Ask(context.Background(), Request{Message: "工作室怎么部署模型", Locale: "zh"})
	if err != nil {
		t.Fatalf("ask: %v", err)
	}
	for _, link := range reply.Links {
		if strings.HasPrefix(link.Path, "http") {
			t.Fatalf("a link must never be an absolute URL, got %q", link.Path)
		}
		if _, ok := service.knowledge.Topic("studio"); !ok {
			t.Fatal("studio topic missing")
		}
	}
	if len(reply.Links) == 0 {
		t.Fatal("the studio entry declares links; they should be offered")
	}
}

func TestModelFailureFallsBackToGuide(t *testing.T) {
	completer := &fakeCompleter{err: errors.New("connection refused")}
	service := newTestService(t, completer)

	reply, err := service.Ask(context.Background(), Request{Message: "数据集怎么下载", Locale: "zh"})
	if err != nil {
		t.Fatalf("a dead endpoint must not surface as an error: %v", err)
	}
	if reply.Source != "fallback" {
		t.Fatalf("source = %q, want fallback", reply.Source)
	}
	if !strings.Contains(reply.Answer, "数据集") {
		t.Fatalf("answer = %q", reply.Answer)
	}
}

func TestNoModelConfiguredStillAnswers(t *testing.T) {
	service := newTestService(t, nil)

	reply, err := service.Ask(context.Background(), Request{Message: "怎么注册", Locale: "en"})
	if err != nil {
		t.Fatalf("ask: %v", err)
	}
	if reply.Source != "guide" {
		t.Fatalf("source = %q", reply.Source)
	}
	if !strings.Contains(strings.ToLower(reply.Answer), "verification code") {
		t.Fatalf("English locale should get the English entry, got %q", reply.Answer)
	}
}

func TestQuotaIsPerAccount(t *testing.T) {
	service := newTestService(t, &fakeCompleter{answer: "ok"})

	for i := 0; i < 3; i++ {
		if _, err := service.Ask(context.Background(), Request{Message: "工作室怎么用", UserID: 7}); err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
	}
	if _, err := service.Ask(context.Background(), Request{Message: "工作室怎么用", UserID: 7}); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("fourth question should be limited, got %v", err)
	}
	// Another account has its own budget.
	if _, err := service.Ask(context.Background(), Request{Message: "工作室怎么用", UserID: 8}); err != nil {
		t.Fatalf("another user should not be limited: %v", err)
	}
	// Built-in questions stay free.
	if _, err := service.Ask(context.Background(), Request{TopicID: "studio", UserID: 7}); err != nil {
		t.Fatalf("built-in question should not consume quota: %v", err)
	}
}

func TestGuestQuotaIsPerIP(t *testing.T) {
	service := newTestService(t, &fakeCompleter{answer: "ok"})
	for i := 0; i < 2; i++ {
		if _, err := service.Ask(context.Background(), Request{Message: "工作室怎么用", IP: "1.2.3.4"}); err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
	}
	// A spent visitor budget reports the daily limit, not "too fast": the window
	// is a day long, so telling them to slow down would invite pointless retries.
	if _, err := service.Ask(context.Background(), Request{Message: "工作室怎么用", IP: "1.2.3.4"}); !errors.Is(err, ErrDailyLimit) {
		t.Fatalf("third guest question should report the daily limit, got %v", err)
	}
	if _, err := service.Ask(context.Background(), Request{Message: "工作室怎么用", IP: "5.6.7.8"}); err != nil {
		t.Fatalf("a different IP has its own budget: %v", err)
	}
}

func TestDailyModelCapFallsBackToGuide(t *testing.T) {
	completer := &fakeCompleter{answer: "模型回答"}
	service := newTestService(t, completer)
	service.opts.DailyModelCalls = 1

	first, err := service.Ask(context.Background(), Request{Message: "工作室怎么用", UserID: 1})
	if err != nil {
		t.Fatalf("ask: %v", err)
	}
	if first.Source != "model" {
		t.Fatalf("first answer source = %q", first.Source)
	}
	second, err := service.Ask(context.Background(), Request{Message: "工作室怎么用", UserID: 2})
	if err != nil {
		t.Fatalf("ask: %v", err)
	}
	if second.Source != "guide" {
		t.Fatalf("after the cap the guide must answer, source = %q", second.Source)
	}
	if completer.calls != 1 {
		t.Fatalf("model calls = %d, want 1", completer.calls)
	}
}

func TestQuestionLimits(t *testing.T) {
	service := newTestService(t, nil)
	if _, err := service.Ask(context.Background(), Request{Message: "   "}); !errors.Is(err, ErrEmptyMessage) {
		t.Fatalf("blank question should be rejected, got %v", err)
	}
	if _, err := service.Ask(context.Background(), Request{Message: strings.Repeat("磨", maxQuestionRunes+1)}); !errors.Is(err, ErrQuestionTooLong) {
		t.Fatalf("overlong question should be rejected, got %v", err)
	}
}

func TestDisabledServiceRefuses(t *testing.T) {
	service := &Service{opts: Options{}, knowledge: NewKnowledge()}
	if _, err := service.Ask(context.Background(), Request{TopicID: "start"}); !errors.Is(err, ErrDisabled) {
		t.Fatalf("disabled service should refuse, got %v", err)
	}
}

// Operators run the deployment, so the question budgets do not apply to them:
// demoing the widget or answering a customer over a call must not be cut short
// by an hourly counter.
func TestAdminIsNotMetered(t *testing.T) {
	service := newTestService(t, &fakeCompleter{answer: "ok"})
	service.opts.HourlyLimit, service.opts.DailyLimit, service.opts.GuestDailyLimit = 1, 1, 1
	service.hourly = common.NewRateLimiter(1, time.Hour)
	service.daily = common.NewRateLimiter(1, 24*time.Hour)
	service.guest = common.NewRateLimiter(1, 24*time.Hour)

	for i := 0; i < 6; i++ {
		if _, err := service.Ask(context.Background(), Request{Message: "工作室怎么用", UserID: 9, Admin: true}); err != nil {
			t.Fatalf("admin question %d: %v", i+1, err)
		}
	}
	// An ordinary account with the same budgets is still stopped.
	service.Ask(context.Background(), Request{Message: "工作室怎么用", UserID: 10})
	if _, err := service.Ask(context.Background(), Request{Message: "工作室怎么用", UserID: 10}); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("a normal account should still be limited, got %v", err)
	}
}

func TestCommercialModelAnswerComesFromGuide(t *testing.T) {
	service := newTestService(t, nil)

	reply, err := service.Ask(context.Background(), Request{Message: "怎么获取商业授权的模型或数据集？", Locale: "zh"})
	if err != nil {
		t.Fatalf("ask: %v", err)
	}
	if reply.Source != "guide" {
		t.Fatalf("source = %q, want guide", reply.Source)
	}
	if !strings.Contains(reply.Answer, "申请授权") {
		t.Fatalf("answer should mention the licence entry, got %q", reply.Answer)
	}
	found := false
	for _, link := range reply.Links {
		if strings.HasPrefix(link.Path, "/models?license=") {
			found = true
		}
	}
	if !found {
		t.Fatalf("links should include the commercial licence filter, got %v", reply.Links)
	}
}
