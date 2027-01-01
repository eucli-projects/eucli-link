package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"eucli-link/internal/protocol"
)

func (c *Client) AdminOverview(ctx context.Context) (protocol.AdminOverviewResponse, error) {
	var out protocol.AdminOverviewResponse
	err := c.request(ctx, http.MethodGet, "/api/v1/admin/overview", nil, &out)
	return out, err
}

func (c *Client) AdminGetSettings(ctx context.Context) (protocol.ServerSettings, error) {
	var out protocol.ServerSettings
	err := c.request(ctx, http.MethodGet, "/api/v1/admin/settings", nil, &out)
	return out, err
}

func (c *Client) AdminUpdateSettings(ctx context.Context, req protocol.UpdateSettingsRequest) (protocol.ServerSettings, error) {
	var out protocol.ServerSettings
	err := c.request(ctx, http.MethodPatch, "/api/v1/admin/settings", req, &out)
	return out, err
}

func (c *Client) AdminRotateKey(ctx context.Context, dryRun bool) (protocol.RotateKeyResponse, error) {
	var out protocol.RotateKeyResponse
	err := c.request(ctx, http.MethodPost, "/api/v1/admin/access-key/rotate", protocol.RotateKeyRequest{DryRun: dryRun}, &out)
	return out, err
}

func (c *Client) AdminListAccounts(ctx context.Context) ([]protocol.Account, error) {
	var out []protocol.Account
	err := c.request(ctx, http.MethodGet, "/api/v1/admin/accounts", nil, &out)
	return out, err
}

func (c *Client) AdminCreateAdminAccount(ctx context.Context, req protocol.CreateAdminAccountRequest) (protocol.Account, error) {
	var out protocol.Account
	err := c.request(ctx, http.MethodPost, "/api/v1/admin/accounts/admin", req, &out)
	return out, err
}

func (c *Client) AdminSetAccountStatus(ctx context.Context, username, status string) (protocol.Account, error) {
	var out protocol.Account
	err := c.request(ctx, http.MethodPatch, fmt.Sprintf("/api/v1/admin/accounts/%s/status", url.PathEscape(username)),
		protocol.UpdateAccountStatusRequest{Status: status}, &out)
	return out, err
}

func (c *Client) AdminDeleteAccount(ctx context.Context, username string) error {
	return c.request(ctx, http.MethodDelete, fmt.Sprintf("/api/v1/admin/accounts/%s", url.PathEscape(username)), nil, nil)
}

func (c *Client) AdminListGroups(ctx context.Context) ([]protocol.Group, error) {
	var out []protocol.Group
	err := c.request(ctx, http.MethodGet, "/api/v1/admin/groups", nil, &out)
	return out, err
}

func (c *Client) AdminListGroupMessages(ctx context.Context, groupID string, afterSeq int64, limit int) ([]protocol.GroupMessage, error) {
	q := url.Values{}
	if afterSeq > 0 {
		q.Set("after", strconv.FormatInt(afterSeq, 10))
	}
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	path := fmt.Sprintf("/api/v1/admin/groups/%s/messages", url.PathEscape(groupID))
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var out []protocol.GroupMessage
	err := c.request(ctx, http.MethodGet, path, nil, &out)
	return out, err
}

func (c *Client) AdminDeleteGroup(ctx context.Context, groupID string) error {
	return c.request(ctx, http.MethodDelete, fmt.Sprintf("/api/v1/admin/groups/%s", url.PathEscape(groupID)), nil, nil)
}

func (c *Client) AdminListDMThreads(ctx context.Context) ([]protocol.AdminDMThreadSummary, error) {
	var out []protocol.AdminDMThreadSummary
	err := c.request(ctx, http.MethodGet, "/api/v1/admin/dms", nil, &out)
	return out, err
}

func (c *Client) AdminReadDMs(ctx context.Context, userA, userB string, limit int) ([]protocol.DirectMessage, error) {
	q := url.Values{}
	q.Set("a", userA)
	q.Set("b", userB)
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	var out []protocol.DirectMessage
	err := c.request(ctx, http.MethodGet, "/api/v1/admin/dms/messages?"+q.Encode(), nil, &out)
	return out, err
}

func (c *Client) AdminDeleteBoard(ctx context.Context, boardID string) error {
	return c.request(ctx, http.MethodDelete, fmt.Sprintf("/api/v1/admin/forum/boards/%s", url.PathEscape(boardID)), nil, nil)
}

func (c *Client) AdminDeletePost(ctx context.Context, postID string) error {
	return c.request(ctx, http.MethodDelete, fmt.Sprintf("/api/v1/admin/forum/posts/%s", url.PathEscape(postID)), nil, nil)
}

func (c *Client) AdminDeleteComment(ctx context.Context, commentID string) error {
	return c.request(ctx, http.MethodDelete, fmt.Sprintf("/api/v1/admin/forum/comments/%s", url.PathEscape(commentID)), nil, nil)
}
