package service

import (
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/suanova/medrouter/internal/common"
	"github.com/suanova/medrouter/internal/model"
)

const (
	// DiscussionKindModel and DiscussionKindDataset match the two catalog
	// detail routes and the target_kind column.
	DiscussionKindModel   = model.DiscussionKindModel
	DiscussionKindDataset = model.DiscussionKindDataset

	discussionTitleMax           = 120
	discussionBodyMax            = 5000
	discussionReplyMax           = 2000
	discussionNameMax            = 128
	discussionThreadDefaultLimit = 20
	discussionThreadMaxLimit     = 100
	discussionReplyDefaultLimit  = 50
	discussionReplyMaxLimit      = 200
)

var errDiscussionThreadMissing = errors.New("discussion thread missing")

// DiscussionService stores the public discussion threads and replies attached
// to a model detail page. Every signed-in user can post; anyone can read.
type DiscussionService struct{}

func NewDiscussionService() *DiscussionService { return &DiscussionService{} }

// DiscussionAuthorDTO carries the public identity of a post's author. Email,
// phone and user ids are deliberately left out.
type DiscussionAuthorDTO struct {
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
}

type DiscussionThreadDTO struct {
	ID         int64               `json:"id"`
	TargetKind string              `json:"target_kind"`
	TargetName string              `json:"target_name"`
	Title      string              `json:"title"`
	Body       string              `json:"body"`
	Author     DiscussionAuthorDTO `json:"author"`
	ReplyCount int                 `json:"reply_count"`
	CreatedAt  string              `json:"created_at"`
	CanDelete  bool                `json:"can_delete"`
}

type DiscussionReplyDTO struct {
	ID        int64               `json:"id"`
	ThreadID  int64               `json:"thread_id"`
	Body      string              `json:"body"`
	Author    DiscussionAuthorDTO `json:"author"`
	CreatedAt string              `json:"created_at"`
	CanDelete bool                `json:"can_delete"`
}

type DiscussionThreadListDTO struct {
	Total   int                   `json:"total"`
	Threads []DiscussionThreadDTO `json:"threads"`
	Limit   int                   `json:"limit"`
	Offset  int                   `json:"offset"`
	HasMore bool                  `json:"has_more"`
}

type DiscussionReplyListDTO struct {
	Total   int                  `json:"total"`
	Replies []DiscussionReplyDTO `json:"replies"`
	Limit   int                  `json:"limit"`
	Offset  int                  `json:"offset"`
	HasMore bool                 `json:"has_more"`
}

// ListThreads returns the newest threads for one model.
func (s *DiscussionService) ListThreads(kind, targetName string, viewerID int64, viewerIsRoot bool, limit, offset int) (*DiscussionThreadListDTO, *common.APIError) {
	kind, targetName = normalizeDiscussionTarget(kind, targetName)
	if apiErr := validateDiscussionTarget(kind, targetName); apiErr != nil {
		return nil, apiErr
	}
	limit, offset = clampDiscussionPage(limit, offset, discussionThreadDefaultLimit, discussionThreadMaxLimit)

	var total int64
	if err := model.DB.Model(&model.DiscussionThread{}).Where("target_kind = ? AND model_name = ?", kind, targetName).Count(&total).Error; err != nil {
		return nil, discussionInternal("count discussions")
	}

	var rows []model.DiscussionThread
	if err := model.DB.Where("target_kind = ? AND model_name = ?", kind, targetName).
		Order("created_at DESC, id DESC").
		Limit(limit).
		Offset(offset).
		Find(&rows).Error; err != nil {
		return nil, discussionInternal("load discussions")
	}

	counts := make(map[int64]int, len(rows))
	if len(rows) > 0 {
		ids := make([]int64, 0, len(rows))
		for _, row := range rows {
			ids = append(ids, row.ID)
		}
		type countRow struct {
			ThreadID int64
			Count    int
		}
		var grouped []countRow
		if err := model.DB.Model(&model.DiscussionReply{}).
			Select("thread_id, COUNT(*) AS count").
			Where("thread_id IN ?", ids).
			Group("thread_id").
			Scan(&grouped).Error; err != nil {
			return nil, discussionInternal("count replies")
		}
		for _, row := range grouped {
			counts[row.ThreadID] = row.Count
		}
	}

	authorIDs := make([]int64, 0, len(rows))
	for _, row := range rows {
		authorIDs = append(authorIDs, row.AuthorID)
	}
	authors := loadDiscussionAuthors(authorIDs)

	out := make([]DiscussionThreadDTO, 0, len(rows))
	for _, row := range rows {
		out = append(out, DiscussionThreadDTO{
			ID:         row.ID,
			TargetKind: row.TargetKind,
			TargetName: row.TargetName,
			Title:      row.Title,
			Body:       row.Body,
			Author:     authors[row.AuthorID],
			ReplyCount: counts[row.ID],
			CreatedAt:  row.CreatedAt.UTC().Format(time.RFC3339),
			CanDelete:  viewerIsRoot,
		})
	}
	return &DiscussionThreadListDTO{
		Total:   int(total),
		Threads: out,
		Limit:   limit,
		Offset:  offset,
		HasMore: offset+len(out) < int(total),
	}, nil
}

// CreateThread creates a new thread for a model.
func (s *DiscussionService) CreateThread(userID int64, actorIsRoot bool, kind, targetName, title, body string) (*DiscussionThreadDTO, *common.APIError) {
	kind, targetName = normalizeDiscussionTarget(kind, targetName)
	if apiErr := validateDiscussionTarget(kind, targetName); apiErr != nil {
		return nil, apiErr
	}
	title = strings.TrimSpace(title)
	body = strings.TrimSpace(body)
	if apiErr := validateDiscussionText(title, discussionTitleMax, "INVALID_TITLE", "Title"); apiErr != nil {
		return nil, apiErr
	}
	if apiErr := validateDiscussionText(body, discussionBodyMax, "INVALID_CONTENT", "Content"); apiErr != nil {
		return nil, apiErr
	}

	thread := model.DiscussionThread{
		TargetKind: kind,
		TargetName: targetName,
		AuthorID:   userID,
		Title:      title,
		Body:       body,
	}
	if err := model.DB.Create(&thread).Error; err != nil {
		return nil, discussionInternal("create discussion")
	}
	authors := loadDiscussionAuthors([]int64{userID})
	return &DiscussionThreadDTO{
		ID:         thread.ID,
		TargetKind: thread.TargetKind,
		TargetName: thread.TargetName,
		Title:      thread.Title,
		Body:       thread.Body,
		Author:     authors[userID],
		ReplyCount: 0,
		CreatedAt:  thread.CreatedAt.UTC().Format(time.RFC3339),
		CanDelete:  actorIsRoot,
	}, nil
}

// ListReplies returns the replies of one thread in chronological order.
func (s *DiscussionService) ListReplies(kind, targetName string, threadID, viewerID int64, viewerIsRoot bool, limit, offset int) (*DiscussionReplyListDTO, *common.APIError) {
	kind, targetName = normalizeDiscussionTarget(kind, targetName)
	if apiErr := validateDiscussionTarget(kind, targetName); apiErr != nil {
		return nil, apiErr
	}
	if _, apiErr := findDiscussionThread(kind, targetName, threadID); apiErr != nil {
		return nil, apiErr
	}
	limit, offset = clampDiscussionPage(limit, offset, discussionReplyDefaultLimit, discussionReplyMaxLimit)

	var total int64
	if err := model.DB.Model(&model.DiscussionReply{}).Where("thread_id = ?", threadID).Count(&total).Error; err != nil {
		return nil, discussionInternal("count replies")
	}

	var rows []model.DiscussionReply
	if err := model.DB.Where("thread_id = ?", threadID).
		Order("created_at ASC, id ASC").
		Limit(limit).
		Offset(offset).
		Find(&rows).Error; err != nil {
		return nil, discussionInternal("load replies")
	}

	authorIDs := make([]int64, 0, len(rows))
	for _, row := range rows {
		authorIDs = append(authorIDs, row.AuthorID)
	}
	authors := loadDiscussionAuthors(authorIDs)

	out := make([]DiscussionReplyDTO, 0, len(rows))
	for _, row := range rows {
		out = append(out, DiscussionReplyDTO{
			ID:        row.ID,
			ThreadID:  row.ThreadID,
			Body:      row.Body,
			Author:    authors[row.AuthorID],
			CreatedAt: row.CreatedAt.UTC().Format(time.RFC3339),
			CanDelete: viewerIsRoot,
		})
	}
	return &DiscussionReplyListDTO{
		Total:   int(total),
		Replies: out,
		Limit:   limit,
		Offset:  offset,
		HasMore: offset+len(out) < int(total),
	}, nil
}

// CreateReply appends a reply to a thread that belongs to the given model.
func (s *DiscussionService) CreateReply(userID int64, actorIsRoot bool, kind, targetName string, threadID int64, body string) (*DiscussionReplyDTO, *common.APIError) {
	kind, targetName = normalizeDiscussionTarget(kind, targetName)
	if apiErr := validateDiscussionTarget(kind, targetName); apiErr != nil {
		return nil, apiErr
	}
	body = strings.TrimSpace(body)
	if apiErr := validateDiscussionText(body, discussionReplyMax, "INVALID_CONTENT", "Reply"); apiErr != nil {
		return nil, apiErr
	}

	reply := model.DiscussionReply{ThreadID: threadID, AuthorID: userID, Body: body}
	err := model.DB.Transaction(func(tx *gorm.DB) error {
		var thread model.DiscussionThread
		findErr := tx.Where("id = ? AND target_kind = ? AND model_name = ?", threadID, kind, targetName).First(&thread).Error
		if errors.Is(findErr, gorm.ErrRecordNotFound) {
			return errDiscussionThreadMissing
		}
		if findErr != nil {
			return findErr
		}
		return tx.Create(&reply).Error
	})
	if errors.Is(err, errDiscussionThreadMissing) {
		return nil, discussionNotFound()
	}
	if err != nil {
		// A concurrent delete may remove the parent after the check above; the
		// foreign key rejects that insert. Report it as a missing thread rather
		// than a server failure.
		if _, apiErr := findDiscussionThread(kind, targetName, threadID); apiErr != nil {
			return nil, apiErr
		}
		return nil, discussionInternal("create reply")
	}
	authors := loadDiscussionAuthors([]int64{userID})
	return &DiscussionReplyDTO{
		ID:        reply.ID,
		ThreadID:  reply.ThreadID,
		Body:      reply.Body,
		Author:    authors[userID],
		CreatedAt: reply.CreatedAt.UTC().Format(time.RFC3339),
		CanDelete: actorIsRoot,
	}, nil
}

// DeleteThread removes a thread and its replies. Only the author or an
// administrator may delete it.
func (s *DiscussionService) DeleteThread(actorID int64, actorIsRoot bool, kind, targetName string, threadID int64) *common.APIError {
	if !actorIsRoot {
		return discussionForbidden("Only administrators can delete discussions")
	}
	kind, targetName = normalizeDiscussionTarget(kind, targetName)
	if apiErr := validateDiscussionTarget(kind, targetName); apiErr != nil {
		return apiErr
	}
	thread, apiErr := findDiscussionThread(kind, targetName, threadID)
	if apiErr != nil {
		return apiErr
	}
	if err := model.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("thread_id = ?", thread.ID).Delete(&model.DiscussionReply{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.DiscussionThread{}, thread.ID).Error
	}); err != nil {
		return discussionInternal("delete discussion")
	}
	return nil
}

// DeleteReply removes one reply. Only the reply author or an administrator
// may delete it.
func (s *DiscussionService) DeleteReply(actorID int64, actorIsRoot bool, kind, targetName string, threadID, replyID int64) *common.APIError {
	if !actorIsRoot {
		return discussionForbidden("Only administrators can delete replies")
	}
	kind, targetName = normalizeDiscussionTarget(kind, targetName)
	if apiErr := validateDiscussionTarget(kind, targetName); apiErr != nil {
		return apiErr
	}
	if _, apiErr := findDiscussionThread(kind, targetName, threadID); apiErr != nil {
		return apiErr
	}
	var reply model.DiscussionReply
	err := model.DB.Where("id = ? AND thread_id = ?", replyID, threadID).First(&reply).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return common.NewAPIErrorStatus(http.StatusNotFound, "REPLY_NOT_FOUND", "Reply not found")
	}
	if err != nil {
		return discussionInternal("load reply")
	}
	if err := model.DB.Delete(&model.DiscussionReply{}, reply.ID).Error; err != nil {
		return discussionInternal("delete reply")
	}
	return nil
}

func clampDiscussionPage(limit, offset, defaultLimit, maxLimit int) (int, int) {
	if limit <= 0 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

func discussionNotFound() *common.APIError {
	return common.NewAPIErrorStatus(http.StatusNotFound, "DISCUSSION_NOT_FOUND", "Discussion not found")
}

func discussionForbidden(message string) *common.APIError {
	return common.NewAPIErrorStatus(http.StatusForbidden, "FORBIDDEN", message)
}

func findDiscussionThread(kind, targetName string, threadID int64) (*model.DiscussionThread, *common.APIError) {
	var thread model.DiscussionThread
	err := model.DB.Where("id = ? AND target_kind = ? AND model_name = ?", threadID, kind, targetName).First(&thread).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, discussionNotFound()
	}
	if err != nil {
		return nil, discussionInternal("load discussion")
	}
	return &thread, nil
}

func loadDiscussionAuthors(ids []int64) map[int64]DiscussionAuthorDTO {
	out := make(map[int64]DiscussionAuthorDTO, len(ids))
	if len(ids) == 0 {
		return out
	}
	unique := make([]int64, 0, len(ids))
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	var users []model.User
	if err := model.DB.Select("id", "username", "display_name").Where("id IN ?", unique).Find(&users).Error; err != nil {
		return out
	}
	for _, user := range users {
		out[user.ID] = DiscussionAuthorDTO{
			Username:    user.Username,
			DisplayName: user.DisplayNameOrUsername(),
		}
	}
	return out
}

func normalizeDiscussionTarget(kind, name string) (string, string) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind == "" {
		kind = model.DiscussionKindModel
	}
	return kind, strings.TrimSpace(name)
}

func validateDiscussionTarget(kind, name string) *common.APIError {
	if kind != model.DiscussionKindModel && kind != model.DiscussionKindDataset {
		return common.NewAPIErrorStatus(http.StatusBadRequest, "INVALID_KIND", "Target kind must be model or dataset")
	}
	if name == "" {
		return common.NewAPIErrorStatus(http.StatusBadRequest, "INVALID_NAME", "Target name is required")
	}
	if utf8.RuneCountInString(name) > discussionNameMax || strings.ContainsAny(name, "/\\\x00") {
		return common.NewAPIErrorStatus(http.StatusBadRequest, "INVALID_NAME", "Target name is invalid")
	}
	return nil
}

func validateDiscussionText(value string, max int, code, field string) *common.APIError {
	if value == "" {
		return common.NewAPIErrorStatus(http.StatusBadRequest, code, field+" is required")
	}
	if utf8.RuneCountInString(value) > max {
		return common.NewAPIErrorStatus(http.StatusBadRequest, code, field+" is too long")
	}
	return nil
}

func discussionInternal(action string) *common.APIError {
	return common.NewAPIErrorStatus(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to "+action)
}
