package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"eucli-link/internal/protocol"
)

func (c *Client) Register(ctx context.Context, req protocol.RegisterRequest) (protocol.AuthResponse, error) {
	var out protocol.AuthResponse
	err := c.request(ctx, http.MethodPost, "/api/v1/auth/register", req, &out)
	return out, err
}

func (c *Client) AdminLogin(ctx context.Context, req protocol.AdminLoginRequest) (protocol.AuthResponse, error) {
	var out protocol.AuthResponse
	err := c.request(ctx, http.MethodPost, "/api/v1/auth/admin-login", req, &out)
	return out, err
}

func (c *Client) Logout(ctx context.Context) error {
	return c.request(ctx, http.MethodPost, "/api/v1/auth/logout", nil, nil)
}

func (c *Client) GetMe(ctx context.Context) (protocol.Account, error) {
	var out protocol.Account
	err := c.request(ctx, http.MethodGet, "/api/v1/accounts/me", nil, &out)
	return out, err
}

func (c *Client) UpdateProfile(ctx context.Context, req protocol.UpdateProfileRequest) (protocol.Account, error) {
	var out protocol.Account
	err := c.request(ctx, http.MethodPatch, "/api/v1/accounts/me", req, &out)
	return out, err
}

func (c *Client) ListDirectory(ctx context.Context) ([]protocol.Account, error) {
	var out []protocol.Account
	err := c.request(ctx, http.MethodGet, "/api/v1/accounts", nil, &out)
	return out, err
}

func (c *Client) CreateGroup(ctx context.Context, req protocol.CreateGroupRequest) (protocol.Group, error) {
	var out protocol.Group
	err := c.request(ctx, http.MethodPost, "/api/v1/groups", req, &out)
	return out, err
}

func (c *Client) ListGroups(ctx context.Context, scope string) ([]protocol.Group, error) {
	path := "/api/v1/groups"
	if scope != "" {
		path += "?scope=" + url.QueryEscape(scope)
	}
	var out []protocol.Group
	err := c.request(ctx, http.MethodGet, path, nil, &out)
	return out, err
}

func (c *Client) JoinGroup(ctx context.Context, groupID string) (protocol.Group, error) {
	var out protocol.Group
	err := c.request(ctx, http.MethodPost, fmt.Sprintf("/api/v1/groups/%s/join", url.PathEscape(groupID)), nil, &out)
	return out, err
}

func (c *Client) InviteGroupMember(ctx context.Context, groupID, username string) (protocol.GroupMember, error) {
	var out protocol.GroupMember
	err := c.request(ctx, http.MethodPost, fmt.Sprintf("/api/v1/groups/%s/invite", url.PathEscape(groupID)),
		protocol.InviteGroupMemberRequest{Username: username}, &out)
	return out, err
}

func (c *Client) LeaveGroup(ctx context.Context, groupID string) error {
	return c.request(ctx, http.MethodPost, fmt.Sprintf("/api/v1/groups/%s/leave", url.PathEscape(groupID)), nil, nil)
}

func (c *Client) ListGroupMembers(ctx context.Context, groupID string) ([]protocol.GroupMember, error) {
	var out []protocol.GroupMember
	err := c.request(ctx, http.MethodGet, fmt.Sprintf("/api/v1/groups/%s/members", url.PathEscape(groupID)), nil, &out)
	return out, err
}

func (c *Client) SendGroupMessage(ctx context.Context, groupID string, req protocol.SendGroupMessageRequest) (protocol.GroupMessage, error) {
	var out protocol.GroupMessage
	err := c.request(ctx, http.MethodPost, fmt.Sprintf("/api/v1/groups/%s/messages", url.PathEscape(groupID)), req, &out)
	return out, err
}

func (c *Client) ListGroupMessages(ctx context.Context, groupID string, afterSeq int64, limit int) ([]protocol.GroupMessage, error) {
	q := url.Values{}
	if afterSeq > 0 {
		q.Set("after", strconv.FormatInt(afterSeq, 10))
	}
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	path := fmt.Sprintf("/api/v1/groups/%s/messages", url.PathEscape(groupID))
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var out []protocol.GroupMessage
	err := c.request(ctx, http.MethodGet, path, nil, &out)
	return out, err
}

func (c *Client) SendDM(ctx context.Context, req protocol.SendDMRequest) (protocol.DirectMessage, error) {
	var out protocol.DirectMessage
	err := c.request(ctx, http.MethodPost, "/api/v1/dms", req, &out)
	return out, err
}

func (c *Client) ListDMConversations(ctx context.Context) ([]protocol.DMConversationSummary, error) {
	var out []protocol.DMConversationSummary
	err := c.request(ctx, http.MethodGet, "/api/v1/dms", nil, &out)
	return out, err
}

func (c *Client) ReadDMs(ctx context.Context, withUsername string, afterSeq int64, limit int) ([]protocol.DirectMessage, error) {
	q := url.Values{}
	if afterSeq > 0 {
		q.Set("after", strconv.FormatInt(afterSeq, 10))
	}
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	path := fmt.Sprintf("/api/v1/dms/%s", url.PathEscape(withUsername))
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var out []protocol.DirectMessage
	err := c.request(ctx, http.MethodGet, path, nil, &out)
	return out, err
}

func (c *Client) CreateBoard(ctx context.Context, req protocol.CreateBoardRequest) (protocol.ForumBoard, error) {
	var out protocol.ForumBoard
	err := c.request(ctx, http.MethodPost, "/api/v1/forum/boards", req, &out)
	return out, err
}

func (c *Client) ListBoards(ctx context.Context) ([]protocol.ForumBoard, error) {
	var out []protocol.ForumBoard
	err := c.request(ctx, http.MethodGet, "/api/v1/forum/boards", nil, &out)
	return out, err
}

func (c *Client) CreatePost(ctx context.Context, req protocol.CreatePostRequest) (protocol.ForumPost, error) {
	var out protocol.ForumPost
	err := c.request(ctx, http.MethodPost, "/api/v1/forum/posts", req, &out)
	return out, err
}

func (c *Client) ListPosts(ctx context.Context, boardID string, limit int) ([]protocol.ForumPost, error) {
	q := url.Values{}
	if boardID != "" {
		q.Set("board", boardID)
	}
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	path := "/api/v1/forum/posts"
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var out []protocol.ForumPost
	err := c.request(ctx, http.MethodGet, path, nil, &out)
	return out, err
}

func (c *Client) ReadPost(ctx context.Context, postID string) (protocol.ForumPostDetail, error) {
	var out protocol.ForumPostDetail
	err := c.request(ctx, http.MethodGet, fmt.Sprintf("/api/v1/forum/posts/%s", url.PathEscape(postID)), nil, &out)
	return out, err
}

func (c *Client) CreateComment(ctx context.Context, postID string, req protocol.CreateCommentRequest) (protocol.ForumComment, error) {
	var out protocol.ForumComment
	err := c.request(ctx, http.MethodPost, fmt.Sprintf("/api/v1/forum/posts/%s/comments", url.PathEscape(postID)), req, &out)
	return out, err
}

func (c *Client) CreateReply(ctx context.Context, commentID string, req protocol.CreateCommentRequest) (protocol.ForumComment, error) {
	var out protocol.ForumComment
	err := c.request(ctx, http.MethodPost, fmt.Sprintf("/api/v1/forum/comments/%s/replies", url.PathEscape(commentID)), req, &out)
	return out, err
}

func (c *Client) ListInbox(ctx context.Context, unreadOnly bool, limit int) ([]protocol.InboxEvent, error) {
	q := url.Values{}
	if unreadOnly {
		q.Set("unreadOnly", "true")
	}
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	path := "/api/v1/inbox"
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var out []protocol.InboxEvent
	err := c.request(ctx, http.MethodGet, path, nil, &out)
	return out, err
}

func (c *Client) MarkInboxRead(ctx context.Context, req protocol.MarkInboxReadRequest) (protocol.MarkInboxReadResponse, error) {
	var out protocol.MarkInboxReadResponse
	err := c.request(ctx, http.MethodPost, "/api/v1/inbox/read", req, &out)
	return out, err
}
