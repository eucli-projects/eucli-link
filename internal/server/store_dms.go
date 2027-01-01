package server

import (
	"fmt"
	"sort"
	"time"

	"eucli-link/internal/exitcode"
	"eucli-link/internal/protocol"
)

// SendDirectMessage sends a private message to a target account and pushes a direct_message inbox event.
func (s *Store) SendDirectMessage(sender protocol.Account, req protocol.SendDMRequest) (protocol.DirectMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	content, err := s.validateContentLocked(req.Content, "私信内容")
	if err != nil {
		return protocol.DirectMessage{}, err
	}
	target, ok := s.findAccountByUsernameLocked(req.ToUsername)
	if !ok || target.Status != protocol.AccountStatusActive {
		return protocol.DirectMessage{}, exitcode.NotFoundErr("ACCOUNT_NOT_FOUND", fmt.Sprintf("目标账号 %q 不存在或未启用", req.ToUsername))
	}
	if target.ID == sender.ID {
		return protocol.DirectMessage{}, exitcode.InvalidArg("不能给自己发送私信")
	}

	dmID, err := generateID("dm_")
	if err != nil {
		return protocol.DirectMessage{}, exitcode.InternalErr("生成私信 ID 失败", err)
	}
	now := time.Now().UTC()
	stored := storedDirectMessage{
		ID:        dmID,
		Seq:       s.nextSeqLocked(),
		FromID:    sender.ID,
		ToID:      target.ID,
		Content:   content,
		CreatedAt: now,
	}
	s.data.DirectMsgs = append(s.data.DirectMsgs, stored)
	s.appendInboxEventLocked(
		target.ID,
		protocol.EventTypeDirectMessage,
		sender,
		"dm",
		sender.ID,
		dmID,
		fmt.Sprintf("%s 给你发来私信：%s", sender.Username, truncatePreview(content)),
	)
	if err := s.saveLocked(); err != nil {
		return protocol.DirectMessage{}, err
	}
	return protocol.DirectMessage{
		ID:              stored.ID,
		Seq:             stored.Seq,
		FromID:          sender.ID,
		FromUsername:    sender.Username,
		FromDisplayName: sender.DisplayName,
		ToID:            target.ID,
		ToUsername:      target.Username,
		ToDisplayName:   target.DisplayName,
		Content:         stored.Content,
		CreatedAt:       stored.CreatedAt,
	}, nil
}

// ListDMConversations returns peer conversation summaries visible to the calling account.
func (s *Store) ListDMConversations(viewer protocol.Account) []protocol.DMConversationSummary {
	s.mu.RLock()
	defer s.mu.RUnlock()
	byPeer := map[string]*protocol.DMConversationSummary{}
	for _, m := range s.data.DirectMsgs {
		var peerID string
		switch viewer.ID {
		case m.FromID:
			peerID = m.ToID
		case m.ToID:
			peerID = m.FromID
		default:
			continue
		}
		summary, exists := byPeer[peerID]
		if !exists {
			uName, dName := s.accountLabelLocked(peerID)
			summary = &protocol.DMConversationSummary{
				PeerID:          peerID,
				PeerUsername:    uName,
				PeerDisplayName: dName,
			}
			byPeer[peerID] = summary
		}
		summary.MessageCount++
		summary.LastMessage = truncatePreview(m.Content)
		summary.LastMessageAt = m.CreatedAt
	}
	out := make([]protocol.DMConversationSummary, 0, len(byPeer))
	for _, v := range byPeer {
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].LastMessageAt.After(out[j].LastMessageAt)
	})
	return out
}

// ReadDirectMessages returns direct messages between viewer and peerUsername.
func (s *Store) ReadDirectMessages(viewer protocol.Account, peerUsername string, afterSeq int64, limit int) ([]protocol.DirectMessage, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	peer, ok := s.findAccountByUsernameLocked(peerUsername)
	if !ok {
		return nil, exitcode.NotFoundErr("ACCOUNT_NOT_FOUND", fmt.Sprintf("账号 %q 不存在", peerUsername))
	}
	return s.collectDMPairLocked(viewer.ID, peer.ID, afterSeq, normalizeLimit(limit)), nil
}

// AdminListDMThreads returns all peer DM threads across the server for admin audit.
func (s *Store) AdminListDMThreads() []protocol.AdminDMThreadSummary {
	s.mu.RLock()
	defer s.mu.RUnlock()
	byPair := map[string]*protocol.AdminDMThreadSummary{}
	for _, m := range s.data.DirectMsgs {
		aID, bID := canonicalPair(m.FromID, m.ToID)
		key := aID + "|" + bID
		summary, exists := byPair[key]
		if !exists {
			uA, _ := s.accountLabelLocked(aID)
			uB, _ := s.accountLabelLocked(bID)
			summary = &protocol.AdminDMThreadSummary{
				AccountAID:   aID,
				AccountAUser: uA,
				AccountBID:   bID,
				AccountBUser: uB,
			}
			byPair[key] = summary
		}
		summary.MessageCount++
		summary.LastMessage = truncatePreview(m.Content)
		summary.LastMessageAt = m.CreatedAt
	}
	out := make([]protocol.AdminDMThreadSummary, 0, len(byPair))
	for _, v := range byPair {
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].LastMessageAt.After(out[j].LastMessageAt)
	})
	return out
}

// AdminReadDirectMessages reads the DM conversation between any two accounts for admin audit.
func (s *Store) AdminReadDirectMessages(userA, userB string, limit int) ([]protocol.DirectMessage, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	accA, okA := s.findAccountByUsernameLocked(userA)
	if !okA {
		return nil, exitcode.NotFoundErr("ACCOUNT_NOT_FOUND", fmt.Sprintf("账号 %q 不存在", userA))
	}
	accB, okB := s.findAccountByUsernameLocked(userB)
	if !okB {
		return nil, exitcode.NotFoundErr("ACCOUNT_NOT_FOUND", fmt.Sprintf("账号 %q 不存在", userB))
	}
	return s.collectDMPairLocked(accA.ID, accB.ID, 0, normalizeLimit(limit)), nil
}

func (s *Store) collectDMPairLocked(idA, idB string, afterSeq int64, limit int) []protocol.DirectMessage {
	out := make([]protocol.DirectMessage, 0)
	for _, m := range s.data.DirectMsgs {
		match := (m.FromID == idA && m.ToID == idB) || (m.FromID == idB && m.ToID == idA)
		if !match || m.Seq <= afterSeq {
			continue
		}
		fUser, fDisp := s.accountLabelLocked(m.FromID)
		tUser, tDisp := s.accountLabelLocked(m.ToID)
		out = append(out, protocol.DirectMessage{
			ID:              m.ID,
			Seq:             m.Seq,
			FromID:          m.FromID,
			FromUsername:    fUser,
			FromDisplayName: fDisp,
			ToID:            m.ToID,
			ToUsername:      tUser,
			ToDisplayName:   tDisp,
			Content:         m.Content,
			CreatedAt:       m.CreatedAt,
		})
	}
	if len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out
}

func canonicalPair(a, b string) (string, string) {
	if a <= b {
		return a, b
	}
	return b, a
}
