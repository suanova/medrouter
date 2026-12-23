package model

import "time"

// Discussion target kinds. They match the two catalog detail routes.
const (
	DiscussionKindModel   = "model"
	DiscussionKindDataset = "dataset"
)

// DiscussionThread is one post in a model's or dataset's "交流反馈"
// (discussion) tab. TargetName is the catalog identifier from /models/:name or
// /datasets/:name; the column keeps its original name model_name so existing
// databases migrate without a table rewrite. Bodies are plain text: the UI
// renders them with preserved line breaks and never as HTML.
type DiscussionThread struct {
	ID         int64     `gorm:"primaryKey" json:"id"`
	TargetKind string    `gorm:"size:16;not null;default:model;index:idx_discussion_threads_target,priority:1" json:"target_kind"`
	TargetName string    `gorm:"column:model_name;size:128;not null;index:idx_discussion_threads_target,priority:2" json:"target_name"`
	AuthorID   int64     `gorm:"not null;index" json:"-"`
	Title      string    `gorm:"size:200;not null" json:"title"`
	Body       string    `gorm:"type:text;not null" json:"body"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"-"`
}

func (DiscussionThread) TableName() string { return "discussion_threads" }

// DiscussionReply is one reply under a DiscussionThread. Replies are hard
// deleted together with their thread.
type DiscussionReply struct {
	ID        int64            `gorm:"primaryKey" json:"id"`
	ThreadID  int64            `gorm:"not null;index" json:"thread_id"`
	Thread    DiscussionThread `gorm:"foreignKey:ThreadID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE" json:"-"`
	AuthorID  int64            `gorm:"not null;index" json:"-"`
	Body      string           `gorm:"type:text;not null" json:"body"`
	CreatedAt time.Time        `json:"created_at"`
	UpdatedAt time.Time        `json:"-"`
}

func (DiscussionReply) TableName() string { return "discussion_replies" }
