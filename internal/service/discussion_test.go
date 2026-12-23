package service

import (
	"strings"
	"testing"

	"github.com/suanova/medrouter/internal/model"
)

func seedDiscussionUsers(t *testing.T) {
	t.Helper()
	users := []model.User{
		{ID: 1, Username: "alice", DisplayName: "Alice", PasswordHash: "x", Role: model.RoleCommon, Status: model.StatusEnabled, AuthVersion: 1},
		{ID: 2, Username: "bob", DisplayName: "Bob", PasswordHash: "x", Role: model.RoleCommon, Status: model.StatusEnabled, AuthVersion: 1},
		{ID: 3, Username: "root", DisplayName: "Root", PasswordHash: "x", Role: model.RoleRoot, Status: model.StatusEnabled, AuthVersion: 1},
	}
	for i := range users {
		if err := model.DB.Create(&users[i]).Error; err != nil {
			t.Fatalf("seed user: %v", err)
		}
	}
}

func TestDiscussionCreateListAndReply(t *testing.T) {
	favoriteTestDB(t)
	seedDiscussionUsers(t)
	svc := NewDiscussionService()

	thread, apiErr := svc.CreateThread(1, false, DiscussionKindModel, "biomedbert", "  使用问题  ", "  如何部署？  ")
	if apiErr != nil {
		t.Fatalf("CreateThread: %v", apiErr)
	}
	if thread.Title != "使用问题" || thread.Body != "如何部署？" {
		t.Fatalf("trimmed = %+v", thread)
	}
	if thread.Author.DisplayName != "Alice" || thread.CanDelete {
		t.Fatalf("author/canDelete = %+v", thread)
	}

	// Bob sees the thread but cannot delete it.
	list, apiErr := svc.ListThreads(DiscussionKindModel, "biomedbert", 2, false, 0, 0)
	if apiErr != nil {
		t.Fatalf("ListThreads: %v", apiErr)
	}
	if list.Total != 1 || len(list.Threads) != 1 || list.Threads[0].CanDelete {
		t.Fatalf("list for bob = %+v", list)
	}
	// Alice owns the thread but regular users cannot delete content.
	own, _ := svc.ListThreads(DiscussionKindModel, "biomedbert", 1, false, 0, 0)
	if own.Threads[0].CanDelete {
		t.Fatalf("author canDelete = true")
	}
	admin, _ := svc.ListThreads(DiscussionKindModel, "biomedbert", 3, true, 0, 0)
	if !admin.Threads[0].CanDelete {
		t.Fatalf("admin canDelete = false")
	}

	reply, apiErr := svc.CreateReply(2, false, DiscussionKindModel, "biomedbert", thread.ID, "我也有同样的问题")
	if apiErr != nil {
		t.Fatalf("CreateReply: %v", apiErr)
	}
	if reply.Author.DisplayName != "Bob" || reply.ThreadID != thread.ID {
		t.Fatalf("reply = %+v", reply)
	}

	list, _ = svc.ListThreads(DiscussionKindModel, "biomedbert", 1, false, 0, 0)
	if list.Threads[0].ReplyCount != 1 {
		t.Fatalf("reply count = %d", list.Threads[0].ReplyCount)
	}

	replies, apiErr := svc.ListReplies(DiscussionKindModel, "biomedbert", thread.ID, 1, false, 0, 0)
	if apiErr != nil {
		t.Fatalf("ListReplies: %v", apiErr)
	}
	if len(replies.Replies) != 1 || replies.Replies[0].Body != "我也有同样的问题" || replies.Replies[0].CanDelete {
		t.Fatalf("replies = %+v", replies)
	}

	// Another model's list is independent, and a thread cannot be reached
	// through the wrong model name.
	other, _ := svc.ListThreads(DiscussionKindModel, "other-model", 1, false, 0, 0)
	if other.Total != 0 || len(other.Threads) != 0 {
		t.Fatalf("other model = %+v", other)
	}
	if _, apiErr := svc.ListReplies(DiscussionKindModel, "other-model", thread.ID, 1, false, 0, 0); apiErr == nil || apiErr.Code != "DISCUSSION_NOT_FOUND" {
		t.Fatalf("wrong model error = %+v", apiErr)
	}
}

func TestDiscussionDeletePermissions(t *testing.T) {
	favoriteTestDB(t)
	seedDiscussionUsers(t)
	svc := NewDiscussionService()

	thread, _ := svc.CreateThread(1, false, DiscussionKindModel, "esm2", "标题", "内容")
	reply, _ := svc.CreateReply(2, false, DiscussionKindModel, "esm2", thread.ID, "回复")

	if apiErr := svc.DeleteReply(1, false, DiscussionKindModel, "esm2", thread.ID, reply.ID); apiErr == nil || apiErr.Code != "FORBIDDEN" {
		t.Fatalf("author delete reply = %+v", apiErr)
	}
	if apiErr := svc.DeleteReply(2, false, DiscussionKindModel, "esm2", thread.ID, reply.ID); apiErr == nil || apiErr.Code != "FORBIDDEN" {
		t.Fatalf("reply author delete reply = %+v", apiErr)
	}
	if apiErr := svc.DeleteThread(2, false, DiscussionKindModel, "esm2", thread.ID); apiErr == nil || apiErr.Code != "FORBIDDEN" {
		t.Fatalf("non-author delete thread = %+v", apiErr)
	}

	// A root administrator can delete anything.
	if apiErr := svc.DeleteReply(3, true, DiscussionKindModel, "esm2", thread.ID, reply.ID); apiErr != nil {
		t.Fatalf("root delete reply: %v", apiErr)
	}
	if apiErr := svc.DeleteThread(1, false, DiscussionKindModel, "esm2", thread.ID); apiErr == nil || apiErr.Code != "FORBIDDEN" {
		t.Fatalf("author delete thread = %+v", apiErr)
	}
	if apiErr := svc.DeleteThread(3, true, DiscussionKindModel, "esm2", thread.ID); apiErr != nil {
		t.Fatalf("admin delete thread: %v", apiErr)
	}
	list, _ := svc.ListThreads(DiscussionKindModel, "esm2", 1, false, 0, 0)
	if list.Total != 0 {
		t.Fatalf("after delete = %+v", list)
	}
}

func TestDiscussionValidation(t *testing.T) {
	favoriteTestDB(t)
	seedDiscussionUsers(t)
	svc := NewDiscussionService()

	if _, apiErr := svc.CreateThread(1, false, DiscussionKindModel, "esm2", " ", "内容"); apiErr == nil || apiErr.Code != "INVALID_TITLE" {
		t.Fatalf("empty title = %+v", apiErr)
	}
	if _, apiErr := svc.CreateThread(1, false, DiscussionKindModel, "esm2", "标题", " "); apiErr == nil || apiErr.Code != "INVALID_CONTENT" {
		t.Fatalf("empty body = %+v", apiErr)
	}
	if _, apiErr := svc.CreateThread(1, false, DiscussionKindModel, "esm2", strings.Repeat("长", discussionTitleMax+1), "内容"); apiErr == nil || apiErr.Code != "INVALID_TITLE" {
		t.Fatalf("long title = %+v", apiErr)
	}
	if _, apiErr := svc.CreateThread(1, false, DiscussionKindModel, "../bad", "标题", "内容"); apiErr == nil || apiErr.Code != "INVALID_NAME" {
		t.Fatalf("invalid model = %+v", apiErr)
	}

	thread, _ := svc.CreateThread(1, false, DiscussionKindModel, "esm2", "标题", "内容")
	if _, apiErr := svc.CreateReply(1, false, DiscussionKindModel, "esm2", thread.ID, ""); apiErr == nil || apiErr.Code != "INVALID_CONTENT" {
		t.Fatalf("empty reply = %+v", apiErr)
	}
	if _, apiErr := svc.CreateReply(1, false, DiscussionKindModel, "esm2", thread.ID+99, "回复"); apiErr == nil || apiErr.Code != "DISCUSSION_NOT_FOUND" {
		t.Fatalf("missing thread reply = %+v", apiErr)
	}
}
func TestDiscussionKindsAreIsolated(t *testing.T) {
	favoriteTestDB(t)
	seedDiscussionUsers(t)
	svc := NewDiscussionService()

	modelThread, apiErr := svc.CreateThread(1, false, DiscussionKindModel, "shared-name", "模型讨论", "内容")
	if apiErr != nil {
		t.Fatalf("CreateThread model: %v", apiErr)
	}
	datasetThread, apiErr := svc.CreateThread(1, false, DiscussionKindDataset, "shared-name", "数据集讨论", "内容")
	if apiErr != nil {
		t.Fatalf("CreateThread dataset: %v", apiErr)
	}

	models, _ := svc.ListThreads(DiscussionKindModel, "shared-name", 1, false, 0, 0)
	datasets, _ := svc.ListThreads(DiscussionKindDataset, "shared-name", 1, false, 0, 0)
	if models.Total != 1 || models.Threads[0].Title != "模型讨论" || models.Threads[0].TargetKind != DiscussionKindModel {
		t.Fatalf("models = %+v", models)
	}
	if datasets.Total != 1 || datasets.Threads[0].Title != "数据集讨论" || datasets.Threads[0].TargetKind != DiscussionKindDataset {
		t.Fatalf("datasets = %+v", datasets)
	}

	if _, apiErr := svc.ListReplies(DiscussionKindDataset, "shared-name", modelThread.ID, 1, false, 0, 0); apiErr == nil || apiErr.Code != "DISCUSSION_NOT_FOUND" {
		t.Fatalf("cross-kind thread access = %+v", apiErr)
	}
	if apiErr := svc.DeleteThread(3, true, DiscussionKindModel, "shared-name", datasetThread.ID); apiErr == nil || apiErr.Code != "DISCUSSION_NOT_FOUND" {
		t.Fatalf("cross-kind delete = %+v", apiErr)
	}
}

func TestDiscussionPagination(t *testing.T) {
	favoriteTestDB(t)
	seedDiscussionUsers(t)
	svc := NewDiscussionService()

	for _, title := range []string{"一", "二", "三"} {
		if _, apiErr := svc.CreateThread(1, false, DiscussionKindModel, "paged", title, "内容"); apiErr != nil {
			t.Fatalf("CreateThread %s: %v", title, apiErr)
		}
	}

	first, apiErr := svc.ListThreads(DiscussionKindModel, "paged", 1, false, 2, 0)
	if apiErr != nil {
		t.Fatalf("ListThreads page 1: %v", apiErr)
	}
	if first.Total != 3 || len(first.Threads) != 2 || !first.HasMore || first.Offset != 0 || first.Limit != 2 {
		t.Fatalf("page 1 = %+v", first)
	}
	second, _ := svc.ListThreads(DiscussionKindModel, "paged", 1, false, 2, 2)
	if second.Total != 3 || len(second.Threads) != 1 || second.HasMore {
		t.Fatalf("page 2 = %+v", second)
	}

	thread, _ := svc.CreateThread(1, false, DiscussionKindModel, "paged", "回复分页", "内容")
	for _, body := range []string{"r1", "r2", "r3"} {
		if _, apiErr := svc.CreateReply(2, false, DiscussionKindModel, "paged", thread.ID, body); apiErr != nil {
			t.Fatalf("CreateReply %s: %v", body, apiErr)
		}
	}
	replies, _ := svc.ListReplies(DiscussionKindModel, "paged", thread.ID, 1, false, 2, 0)
	if replies.Total != 3 || len(replies.Replies) != 2 || !replies.HasMore {
		t.Fatalf("replies page 1 = %+v", replies)
	}
	more, _ := svc.ListReplies(DiscussionKindModel, "paged", thread.ID, 1, false, 2, 2)
	if len(more.Replies) != 1 || more.HasMore || more.Replies[0].Body != "r3" {
		t.Fatalf("replies page 2 = %+v", more)
	}
}

func TestDeleteThreadCascadesReplies(t *testing.T) {
	favoriteTestDB(t)
	seedDiscussionUsers(t)
	svc := NewDiscussionService()

	thread, _ := svc.CreateThread(1, false, DiscussionKindModel, "cascade", "标题", "内容")
	if _, apiErr := svc.CreateReply(2, false, DiscussionKindModel, "cascade", thread.ID, "回复"); apiErr != nil {
		t.Fatalf("CreateReply: %v", apiErr)
	}
	if apiErr := svc.DeleteThread(3, true, DiscussionKindModel, "cascade", thread.ID); apiErr != nil {
		t.Fatalf("DeleteThread: %v", apiErr)
	}
	var count int64
	if err := model.DB.Model(&model.DiscussionReply{}).Where("thread_id = ?", thread.ID).Count(&count).Error; err != nil {
		t.Fatalf("count replies: %v", err)
	}
	if count != 0 {
		t.Fatalf("orphan replies = %d", count)
	}
}
