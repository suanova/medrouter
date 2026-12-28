package assistant

import (
	"strings"
	"testing"
)

func TestSearchRanksTheSpecificEntryFirst(t *testing.T) {
	knowledge := NewKnowledge()

	matches := knowledge.Search("模型库怎么按科室筛选？", 3)
	if len(matches) == 0 || matches[0].Topic.ID != "models-browse" {
		t.Fatalf("expected models-browse first, got %v", topicIDs(matches))
	}

	matches = knowledge.Search("数据集的文件怎么下载", 3)
	if len(matches) == 0 || matches[0].Topic.ID != "datasets" {
		t.Fatalf("expected datasets first, got %v", topicIDs(matches))
	}
}

func TestSearchIgnoresPunctuationAndCase(t *testing.T) {
	knowledge := NewKnowledge()

	chinese := knowledge.Search("怎么用？！", 3)
	if len(chinese) == 0 || chinese[0].Topic.ID != "start" {
		t.Fatalf("punctuation broke matching: %v", topicIDs(chinese))
	}

	english := knowledge.Search("How do I sign up?", 3)
	if len(english) == 0 || english[0].Topic.ID != "account" {
		t.Fatalf("expected account first, got %v", topicIDs(english))
	}
}

// Retrieval may accidentally match a generic word ("排序" also appears in the
// library's sort control); the domain gate is what keeps such a question out,
// and the service refuses before spending a model call.
func TestUnrelatedQuestionsAreGated(t *testing.T) {
	knowledge := NewKnowledge()
	for _, question := range []string{
		"帮我写一段快速排序",
		"今天天气怎么样",
		"为什么我的膝盖疼",
		"what's the weather like today",
		"帮我写一份采购合同",
		"How do I purchase a bicycle?",
	} {
		if knowledge.HasDomainSignal(question) {
			t.Errorf("%q must not pass the domain gate", question)
		}
	}
	if matches := knowledge.Search("what's the weather like today", 3); len(matches) != 0 {
		t.Errorf("weather question matched %v", topicIDs(matches))
	}
}

func TestDomainGateAcceptsFeatureQuestions(t *testing.T) {
	knowledge := NewKnowledge()
	for _, question := range []string{
		"MedRouter 是什么",
		"数据集怎么下载",
		"工作室能跑几个任务",
		"what models are available",
		"how do I deploy a model",
	} {
		if !knowledge.HasDomainSignal(question) {
			t.Errorf("%q should pass the domain gate", question)
		}
	}
}

func TestCommercialModelQuestionsHitTheTopic(t *testing.T) {
	knowledge := NewKnowledge()
	for _, question := range []string{
		"我想获取一个商业授权的模型，怎么联系发布方？",
		"商业数据集怎么申请授权？",
		"怎么申请授权",
		"怎么联系发布方",
		"How can I buy a commercial model?",
	} {
		if !knowledge.HasDomainSignal(question) {
			t.Errorf("%q should pass the domain gate", question)
		}
		matches := knowledge.Search(question, 3)
		if len(matches) == 0 || matches[0].Topic.ID != "commercial-models" {
			t.Errorf("%q: expected commercial-models first, got %v", question, topicIDs(matches))
		}
	}
}

func TestCollectLinksDeduplicatesAndKeepsOrder(t *testing.T) {
	knowledge := NewKnowledge()
	studio, _ := knowledge.Topic("studio")
	start, _ := knowledge.Topic("start")

	links := collectLinks([]match{{Topic: studio}, {Topic: start}, {Topic: studio}}, 4)
	seen := map[string]bool{}
	for _, link := range links {
		if seen[link.Path] {
			t.Fatalf("duplicate path %q in %v", link.Path, links)
		}
		seen[link.Path] = true
	}
	if links[0].Path != "/studio" {
		t.Fatalf("the strongest match should lead, got %v", links)
	}
}

func TestEveryLinkIsAnAppRouteWithBothLabels(t *testing.T) {
	for _, topic := range NewKnowledge().All() {
		if topic.ID == "" || topic.TitleEN == "" || topic.TitleZH == "" {
			t.Errorf("topic %q is missing an id or a title", topic.ID)
		}
		if topic.BodyEN == "" || topic.BodyZH == "" {
			t.Errorf("topic %q is missing an answer in one language", topic.ID)
		}
		if len(topic.Keywords) == 0 {
			t.Errorf("topic %q has no keywords and can never be retrieved", topic.ID)
		}
		for _, link := range topic.Links {
			if !strings.HasPrefix(link.Path, "/") {
				t.Errorf("topic %q link %q must be a site-relative path", topic.ID, link.Path)
			}
			if link.LabelEN == "" || link.LabelZH == "" {
				t.Errorf("topic %q link %q is missing a label", topic.ID, link.Path)
			}
		}
	}
}

func topicIDs(matches []match) []string {
	ids := make([]string, 0, len(matches))
	for _, item := range matches {
		ids = append(ids, item.Topic.ID)
	}
	return ids
}
