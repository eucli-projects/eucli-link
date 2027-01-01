package server

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"eucli-link/internal/exitcode"
	"eucli-link/internal/protocol"
)

func (s *Store) groupMessageCountLocked(groupID string) int {
	n := 0
	for _, m := range s.data.GroupMessages {
		if m.GroupID == groupID {
			n++
		}
	}
	return n
}

func (s *Store) toPublicGroupLocked(g storedGroup, viewerID string) protocol.Group {
	_, joined := g.Members[viewerID]
	return protocol.Group{
		ID:           g.ID,
		Name:         g.Name,
		Description:  g.Description,
		Visibility:   g.Visibility,
		CreatorID:    g.CreatorID,
		MemberCount:  len(g.Members),
		MessageCount: s.groupMessageCountLocked(g.ID),
		Joined:       joined,
		CreatedAt:    g.CreatedAt,
	}
}

// CreateGroup creates a public or private invite-only group and automatically adds creator as member.
func (s *Store) CreateGroup(creator protocol.Account, req protocol.CreateGroupRequest) (protocol.Group, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return protocol.Group{}, exitcode.InvalidArg("群聊名称不能为空")
	}
	vis := strings.ToLower(strings.TrimSpace(req.Visibility))
	if vis == "" {
		vis = protocol.GroupVisibilityPublic
	}
	if vis != protocol.GroupVisibilityPublic && vis != protocol.GroupVisibilityPrivate {
		return protocol.Group{}, exitcode.InvalidArg("群聊可见性仅支持 public 或 private")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	grpID, err := generateID("grp_")
	if err != nil {
		return protocol.Group{}, exitcode.InternalErr("生成群聊 ID 失败", err)
	}
	now := time.Now().UTC()
	g := storedGroup{
		ID:          grpID,
		Name:        name,
		Description: strings.TrimSpace(req.Description),
		Visibility:  vis,
		CreatorID:   creator.ID,
		Members:     map[string]time.Time{creator.ID: now},
		CreatedAt:   now,
	}
	s.data.Groups[grpID] = g
	if err := s.saveLocked(); err != nil {
		delete(s.data.Groups, grpID)
		return protocol.Group{}, err
	}
	return s.toPublicGroupLocked(g, creator.ID), nil
}

// ListGroups returns visible groups for a regular account (public + joined private) or all groups for admin audit.
func (s *Store) ListGroups(viewer protocol.Account, scope string, adminGlobal bool) []protocol.Group {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]protocol.Group, 0, len(s.data.Groups))
	for _, g := range s.data.Groups {
		_, isMember := g.Members[viewer.ID]
		if !adminGlobal {
			if g.Visibility == protocol.GroupVisibilityPrivate && !isMember {
				continue
			}
			if scope == "joined" && !isMember {
				continue
			}
			if scope == "public" && g.Visibility != protocol.GroupVisibilityPublic {
				continue
			}
		}
		out = append(out, s.toPublicGroupLocked(g, viewer.ID))
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.Before(out[j].CreatedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// JoinGroup adds an account to a public group; strictly rejects uninvited joins to private groups.
func (s *Store) JoinGroup(actor protocol.Account, groupID string) (protocol.Group, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.data.Groups[groupID]
	if !ok {
		return protocol.Group{}, exitcode.NotFoundErr("GROUP_NOT_FOUND", fmt.Sprintf("群聊 %q 不存在", groupID))
	}
	if _, already := g.Members[actor.ID]; already {
		return s.toPublicGroupLocked(g, actor.ID), nil
	}
	if g.Visibility == protocol.GroupVisibilityPrivate && actor.Role != protocol.RoleAdmin {
		return protocol.Group{}, exitcode.ForbiddenErr("私密群聊仅允许成员或管理员邀请加入")
	}
	g.Members[actor.ID] = time.Now().UTC()
	s.data.Groups[groupID] = g
	if err := s.saveLocked(); err != nil {
		delete(g.Members, actor.ID)
		s.data.Groups[groupID] = g
		return protocol.Group{}, err
	}
	return s.toPublicGroupLocked(g, actor.ID), nil
}

// InviteGroupMember invites a target account into a group (allowed for existing members or admins)
// and appends a group_invite event into the target's unread inbox.
func (s *Store) InviteGroupMember(actor protocol.Account, groupID, targetUsername string) (protocol.GroupMember, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.data.Groups[groupID]
	if !ok {
		return protocol.GroupMember{}, exitcode.NotFoundErr("GROUP_NOT_FOUND", fmt.Sprintf("群聊 %q 不存在", groupID))
	}
	if _, isMember := g.Members[actor.ID]; !isMember && actor.Role != protocol.RoleAdmin {
		return protocol.GroupMember{}, exitcode.ForbiddenErr("仅群成员或管理员可邀请他人入群")
	}
	target, found := s.findAccountByUsernameLocked(targetUsername)
	if !found || target.Status != protocol.AccountStatusActive {
		return protocol.GroupMember{}, exitcode.NotFoundErr("ACCOUNT_NOT_FOUND", fmt.Sprintf("目标账号 %q 不存在或未启用", targetUsername))
	}
	now := time.Now().UTC()
	if _, already := g.Members[target.ID]; !already {
		g.Members[target.ID] = now
		s.data.Groups[groupID] = g
		if target.ID != actor.ID {
			s.appendInboxEventLocked(
				target.ID,
				protocol.EventTypeGroupInvite,
				actor,
				"group",
				g.ID,
				g.ID,
				fmt.Sprintf("%s 邀请你加入群聊「%s」", actor.Username, g.Name),
			)
		}
		if err := s.saveLocked(); err != nil {
			return protocol.GroupMember{}, err
		}
	}
	return protocol.GroupMember{
		AccountID:   target.ID,
		Username:    target.Username,
		DisplayName: target.DisplayName,
		Role:        target.Role,
		JoinedAt:    g.Members[target.ID],
	}, nil
}

// LeaveGroup removes the calling account from a group.
func (s *Store) LeaveGroup(actor protocol.Account, groupID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.data.Groups[groupID]
	if !ok {
		return exitcode.NotFoundErr("GROUP_NOT_FOUND", fmt.Sprintf("群聊 %q 不存在", groupID))
	}
	if _, isMember := g.Members[actor.ID]; !isMember {
		return exitcode.NotFoundErr("NOT_GROUP_MEMBER", "你不在该群聊中")
	}
	delete(g.Members, actor.ID)
	s.data.Groups[groupID] = g
	return s.saveLocked()
}

// ListGroupMembers lists members of a group (private groups require membership or admin role).
func (s *Store) ListGroupMembers(viewer protocol.Account, groupID string, adminGlobal bool) ([]protocol.GroupMember, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	g, ok := s.data.Groups[groupID]
	if !ok {
		return nil, exitcode.NotFoundErr("GROUP_NOT_FOUND", fmt.Sprintf("群聊 %q 不存在", groupID))
	}
	if !adminGlobal && g.Visibility == protocol.GroupVisibilityPrivate {
		if _, isMember := g.Members[viewer.ID]; !isMember {
			return nil, exitcode.ForbiddenErr("无权查看私密群聊成员")
		}
	}
	out := make([]protocol.GroupMember, 0, len(g.Members))
	for accID, joinedAt := range g.Members {
		acc, exists := s.data.Accounts[accID]
		if !exists {
			continue
		}
		out = append(out, protocol.GroupMember{
			AccountID:   acc.ID,
			Username:    acc.Username,
			DisplayName: acc.DisplayName,
			Role:        acc.Role,
			JoinedAt:    joinedAt,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].JoinedAt.Equal(out[j].JoinedAt) {
			return out[i].JoinedAt.Before(out[j].JoinedAt)
		}
		return out[i].Username < out[j].Username
	})
	return out, nil
}

// SendGroupMessage posts a message in a group, resolves @mentions, and writes group_mention inbox events.
func (s *Store) SendGroupMessage(sender protocol.Account, groupID string, req protocol.SendGroupMessageRequest) (protocol.GroupMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	content, err := s.validateContentLocked(req.Content, "消息内容")
	if err != nil {
		return protocol.GroupMessage{}, err
	}
	g, ok := s.data.Groups[groupID]
	if !ok {
		return protocol.GroupMessage{}, exitcode.NotFoundErr("GROUP_NOT_FOUND", fmt.Sprintf("群聊 %q 不存在", groupID))
	}
	if _, isMember := g.Members[sender.ID]; !isMember {
		if sender.Role != protocol.RoleAdmin {
			return protocol.GroupMessage{}, exitcode.ForbiddenErr("请先加入该群聊后再发言")
		}
		g.Members[sender.ID] = time.Now().UTC()
		s.data.Groups[groupID] = g
	}

	mentionedIDs, mentionedUsers := s.resolveMentionTargetsLocked(content, req.Mentions, sender.ID, g)
	msgID, err := generateID("msg_")
	if err != nil {
		return protocol.GroupMessage{}, exitcode.InternalErr("生成消息 ID 失败", err)
	}
	now := time.Now().UTC()
	stored := storedGroupMessage{
		ID:           msgID,
		Seq:          s.nextSeqLocked(),
		GroupID:      g.ID,
		SenderID:     sender.ID,
		Content:      content,
		MentionedIDs: mentionedIDs,
		CreatedAt:    now,
	}
	s.data.GroupMessages = append(s.data.GroupMessages, stored)
	for _, targetID := range mentionedIDs {
		s.appendInboxEventLocked(
			targetID,
			protocol.EventTypeGroupMention,
			sender,
			"group",
			g.ID,
			msgID,
			fmt.Sprintf("%s 在群聊「%s」提到了你：%s", sender.Username, g.Name, truncatePreview(content)),
		)
	}
	if err := s.saveLocked(); err != nil {
		return protocol.GroupMessage{}, err
	}
	return protocol.GroupMessage{
		ID:                 stored.ID,
		Seq:                stored.Seq,
		GroupID:            stored.GroupID,
		SenderID:           sender.ID,
		SenderUsername:     sender.Username,
		SenderDisplayName:  sender.DisplayName,
		Content:            stored.Content,
		MentionedIDs:       mentionedIDs,
		MentionedUsernames: mentionedUsers,
		CreatedAt:          stored.CreatedAt,
	}, nil
}

func (s *Store) resolveMentionTargetsLocked(content string, explicit []string, senderID string, g storedGroup) ([]string, []string) {
	candidates := ExtractMentions(content)
	for _, raw := range explicit {
		clean := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(raw), "@"))
		if clean != "" {
			candidates = append(candidates, clean)
		}
	}
	seenID := map[string]bool{}
	var ids, users []string
	for _, uname := range candidates {
		acc, ok := s.findAccountByUsernameLocked(uname)
		if !ok || acc.Status != protocol.AccountStatusActive || acc.ID == senderID || seenID[acc.ID] {
			continue
		}
		if g.Visibility == protocol.GroupVisibilityPrivate {
			if _, inGroup := g.Members[acc.ID]; !inGroup {
				continue
			}
		}
		seenID[acc.ID] = true
		ids = append(ids, acc.ID)
		users = append(users, acc.Username)
	}
	return ids, users
}

// ListGroupMessages returns messages in a group after optional sequence cursor.
func (s *Store) ListGroupMessages(viewer protocol.Account, groupID string, afterSeq int64, limit int, adminGlobal bool) ([]protocol.GroupMessage, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	g, ok := s.data.Groups[groupID]
	if !ok {
		return nil, exitcode.NotFoundErr("GROUP_NOT_FOUND", fmt.Sprintf("群聊 %q 不存在", groupID))
	}
	if !adminGlobal && g.Visibility == protocol.GroupVisibilityPrivate {
		if _, isMember := g.Members[viewer.ID]; !isMember {
			return nil, exitcode.ForbiddenErr("无权阅读私密群聊消息")
		}
	}
	lim := normalizeLimit(limit)
	out := make([]protocol.GroupMessage, 0)
	for _, m := range s.data.GroupMessages {
		if m.GroupID != groupID || m.Seq <= afterSeq {
			continue
		}
		uName, dName := s.accountLabelLocked(m.SenderID)
		mentionUsers := make([]string, 0, len(m.MentionedIDs))
		for _, mid := range m.MentionedIDs {
			mu, _ := s.accountLabelLocked(mid)
			mentionUsers = append(mentionUsers, mu)
		}
		out = append(out, protocol.GroupMessage{
			ID:                 m.ID,
			Seq:                m.Seq,
			GroupID:            m.GroupID,
			SenderID:           m.SenderID,
			SenderUsername:     uName,
			SenderDisplayName:  dName,
			Content:            m.Content,
			MentionedIDs:       m.MentionedIDs,
			MentionedUsernames: mentionUsers,
			CreatedAt:          m.CreatedAt,
		})
	}
	if len(out) > lim {
		out = out[len(out)-lim:]
	}
	return out, nil
}

// DeleteGroup deletes a group and its messages (admin governance).
func (s *Store) DeleteGroup(groupID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.data.Groups[groupID]; !ok {
		return exitcode.NotFoundErr("GROUP_NOT_FOUND", fmt.Sprintf("群聊 %q 不存在", groupID))
	}
	delete(s.data.Groups, groupID)
	kept := s.data.GroupMessages[:0]
	for _, m := range s.data.GroupMessages {
		if m.GroupID != groupID {
			kept = append(kept, m)
		}
	}
	s.data.GroupMessages = kept
	return s.saveLocked()
}
