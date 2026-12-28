package assistant

import (
	"sort"
	"strings"
	"unicode"
)

// match is one retrieved topic and how strongly it scored.
type match struct {
	Topic Topic
	Score int
}

// Search returns the topics a question is about, best first.
//
// Matching is deliberately literal: every keyword is tested as a substring of
// the normalised question. Chinese needs no tokenizer for this, English is
// lowercased first, and the result is explainable — an operator can see why a
// question matched instead of debugging an embedding index.
func (k *Knowledge) Search(question string, limit int) []match {
	normalized := normalizeQuestion(question)
	if normalized == "" {
		return nil
	}
	matches := make([]match, 0, len(topics))
	for _, topic := range topics {
		score := 0
		for _, keyword := range topic.Keywords {
			// Keywords are normalised the same way, so "sign up" still
			// matches a question written as "signup".
			term := normalizeQuestion(keyword)
			if term == "" || !strings.Contains(normalized, term) {
				continue
			}
			// A longer term is more specific: "模型库" should outweigh "模型",
			// and "fine-tune" should outweigh "train".
			score += len([]rune(term))
		}
		if score > 0 {
			matches = append(matches, match{Topic: topic, Score: score})
		}
	}
	// Stable so equally scored topics keep the curated order, which is the
	// order an operator expects to see in the answer.
	sort.SliceStable(matches, func(i, j int) bool { return matches[i].Score > matches[j].Score })
	if limit > 0 && len(matches) > limit {
		matches = matches[:limit]
	}
	return matches
}

// HasDomainSignal reports whether the question even mentions this product or
// one of its features. It gates the case where retrieval found nothing but the
// user is clearly asking about MedRouter in words the keywords do not cover.
func (k *Knowledge) HasDomainSignal(question string) bool {
	normalized := normalizeQuestion(question)
	if normalized == "" {
		return false
	}
	for _, term := range domainTerms {
		if strings.Contains(normalized, term) {
			return true
		}
	}
	for _, term := range directLicensingTerms {
		if strings.Contains(normalized, term) {
			return true
		}
	}
	hasCommercial := false
	for _, term := range commercialTerms {
		if strings.Contains(normalized, term) {
			hasCommercial = true
			break
		}
	}
	if !hasCommercial {
		return false
	}
	for _, term := range commercialContextTerms {
		if strings.Contains(normalized, term) {
			return true
		}
	}
	return false
}

// normalizeQuestion lowercases and drops punctuation so a keyword still
// matches when the user writes "怎么用？" or "How do I use it?".
func normalizeQuestion(question string) string {
	var builder strings.Builder
	for _, r := range strings.ToLower(question) {
		if unicode.IsPunct(r) || unicode.IsSymbol(r) || unicode.IsSpace(r) {
			continue
		}
		builder.WriteRune(r)
	}
	return builder.String()
}

// collectLinks merges the links of the given topics, keeping the first
// occurrence of each path. The model never sees this list, so an answer can
// only offer destinations this package declares.
func collectLinks(matches []match, limit int) []Link {
	seen := make(map[string]struct{}, len(matches)*2)
	links := make([]Link, 0, len(matches)*2)
	for _, item := range matches {
		for _, link := range item.Topic.Links {
			if _, ok := seen[link.Path]; ok {
				continue
			}
			seen[link.Path] = struct{}{}
			links = append(links, link)
			if limit > 0 && len(links) >= limit {
				return links
			}
		}
	}
	return links
}
