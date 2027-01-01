package protocol

import "time"

// Shared wire-level DTOs between eucli-link daemon server and thin CLIs (elink / elink-adm).
// Contains zero server runtime logic so both thin CLIs stay strictly decoupled from internal/server.

// HealthResponse is returned by the public read-only /health endpoint (never leaks auth keys).
type HealthResponse struct {
	Status  string `json:"status"`
	Version string `json:"version"`
	Ready   bool   `json:"ready"`
}

// PingResponse is returned by the Bearer-authenticated /api/v1/ping endpoint.
type PingResponse struct {
	OK      bool   `json:"ok"`
	Version string `json:"version"`
	Service string `json:"service"`
}

// AdminStatusResponse is served exclusively on the isolated loopback admin channel (/admin/v1/status).
type AdminStatusResponse struct {
	Channel        string `json:"channel"`
	Service        string `json:"service"`
	Version        string `json:"version"`
	ExternalListen string `json:"externalListen"`
	AuthConfigured bool   `json:"authConfigured"`
}

// ErrorEnvelope is the uniform JSON error payload returned by all server HTTP endpoints.
type ErrorEnvelope struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Account roles and status constants.
const (
	RoleUser  = "user"
	RoleAdmin = "admin"

	AccountStatusActive   = "active"
	AccountStatusDisabled = "disabled"

	GroupVisibilityPublic  = "public"
	GroupVisibilityPrivate = "private"

	EventTypeGroupMention  = "group_mention"
	EventTypeDirectMessage = "direct_message"
	EventTypeGroupInvite   = "group_invite"
	EventTypeForumComment  = "forum_comment"
	EventTypeForumReply    = "forum_reply"
)

// Account represents a unified platform account (immutable ID + username decoupled from mutable display info).
type Account struct {
	ID          string    `json:"id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"displayName"`
	Bio         string    `json:"bio,omitempty"`
	Role        string    `json:"role"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// ServerSettings holds runtime-configurable server governance parameters.
type ServerSettings struct {
	SiteName          string `json:"siteName"`
	AllowSelfRegister bool   `json:"allowSelfRegister"`
	MaxMessageLength  int    `json:"maxMessageLength"`
}

// Group represents a public or private invite-only group chat.
type Group struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Description  string    `json:"description,omitempty"`
	Visibility   string    `json:"visibility"`
	CreatorID    string    `json:"creatorId"`
	MemberCount  int       `json:"memberCount"`
	MessageCount int       `json:"messageCount"`
	Joined       bool      `json:"joined,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
}

// GroupMember represents an account's membership in a group.
type GroupMember struct {
	AccountID   string    `json:"accountId"`
	Username    string    `json:"username"`
	DisplayName string    `json:"displayName"`
	Role        string    `json:"role"`
	JoinedAt    time.Time `json:"joinedAt"`
}

// GroupMessage represents one message sent in a group chat, with structured @mention targets.
type GroupMessage struct {
	ID                 string    `json:"id"`
	Seq                int64     `json:"seq"`
	GroupID            string    `json:"groupId"`
	SenderID           string    `json:"senderId"`
	SenderUsername     string    `json:"senderUsername"`
	SenderDisplayName  string    `json:"senderDisplayName"`
	Content            string    `json:"content"`
	MentionedIDs       []string  `json:"mentionedIds,omitempty"`
	MentionedUsernames []string  `json:"mentionedUsernames,omitempty"`
	CreatedAt          time.Time `json:"createdAt"`
}

// DirectMessage represents one peer-to-peer private message between two accounts.
type DirectMessage struct {
	ID              string    `json:"id"`
	Seq             int64     `json:"seq"`
	FromID          string    `json:"fromId"`
	FromUsername    string    `json:"fromUsername"`
	FromDisplayName string    `json:"fromDisplayName"`
	ToID            string    `json:"toId"`
	ToUsername      string    `json:"toUsername"`
	ToDisplayName   string    `json:"toDisplayName"`
	Content         string    `json:"content"`
	CreatedAt       time.Time `json:"createdAt"`
}

// DMConversationSummary summarizes a direct message peer thread.
type DMConversationSummary struct {
	PeerID          string    `json:"peerId"`
	PeerUsername    string    `json:"peerUsername"`
	PeerDisplayName string    `json:"peerDisplayName"`
	MessageCount    int       `json:"messageCount"`
	LastMessage     string    `json:"lastMessage"`
	LastMessageAt   time.Time `json:"lastMessageAt"`
}

// AdminDMThreadSummary summarizes any pair of accounts' DM thread for global admin audit.
type AdminDMThreadSummary struct {
	AccountAID    string    `json:"accountAId"`
	AccountAUser  string    `json:"accountAUsername"`
	AccountBID    string    `json:"accountBId"`
	AccountBUser  string    `json:"accountBUsername"`
	MessageCount  int       `json:"messageCount"`
	LastMessage   string    `json:"lastMessage"`
	LastMessageAt time.Time `json:"lastMessageAt"`
}

// ForumBoard represents a public discussion board created by any account.
type ForumBoard struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	CreatorID   string    `json:"creatorId"`
	CreatorUser string    `json:"creatorUsername"`
	PostCount   int       `json:"postCount"`
	CreatedAt   time.Time `json:"createdAt"`
}

// ForumPost represents a public forum post inside a board.
type ForumPost struct {
	ID                string    `json:"id"`
	BoardID           string    `json:"boardId"`
	BoardName         string    `json:"boardName,omitempty"`
	Title             string    `json:"title"`
	Content           string    `json:"content"`
	AuthorID          string    `json:"authorId"`
	AuthorUsername    string    `json:"authorUsername"`
	AuthorDisplayName string    `json:"authorDisplayName"`
	CommentCount      int       `json:"commentCount"`
	CreatedAt         time.Time `json:"createdAt"`
}

// ForumComment represents either a top-level comment on a post (ParentCommentID == "")
// or a second-level reply to a top-level comment (ParentCommentID != "").
type ForumComment struct {
	ID                string         `json:"id"`
	PostID            string         `json:"postId"`
	ParentCommentID   string         `json:"parentCommentId,omitempty"`
	AuthorID          string         `json:"authorId"`
	AuthorUsername    string         `json:"authorUsername"`
	AuthorDisplayName string         `json:"authorDisplayName"`
	Content           string         `json:"content"`
	CreatedAt         time.Time      `json:"createdAt"`
	Replies           []ForumComment `json:"replies,omitempty"`
}

// ForumPostDetail returns a post with its structured 2-level comments and nested replies.
type ForumPostDetail struct {
	Post     ForumPost      `json:"post"`
	Comments []ForumComment `json:"comments"`
}

// InboxEvent is the unified account notification root record (pull-based MVP, push-ready schema).
type InboxEvent struct {
	ID            string     `json:"id"`
	AccountID     string     `json:"accountId"`
	Type          string     `json:"type"`
	ActorID       string     `json:"actorId"`
	ActorUsername string     `json:"actorUsername"`
	TargetType    string     `json:"targetType"`
	TargetID      string     `json:"targetId"`
	ReferenceID   string     `json:"referenceId,omitempty"`
	Summary       string     `json:"summary"`
	CreatedAt     time.Time  `json:"createdAt"`
	ReadAt        *time.Time `json:"readAt,omitempty"`
}
