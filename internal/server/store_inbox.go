package server

import (
	"fmt"
	"sort"
	"time"

	"eucli-link/internal/exitcode"
	"eucli-link/internal/protocol"
)

// appendInboxEventLocked appends one structured notification record into the target account's inbox.
// Kept purely event-centric so future outbound push delivery can subscribe without changing core storage.
func (s *Store) appendInboxEventLocked(accountID, eventType string, actor protocol.Account, targetType, targetID, refID, summary string) {
	evtID, err := generateID("evt_")
	if err != nil {
		return
	}
	s.data.InboxEvents = append(s.data.InboxEvents, protocol.InboxEvent{
		ID:            evtID,
		AccountID:     accountID,
		Type:          eventType,
		ActorID:       actor.ID,
		ActorUsername: actor.Username,
		TargetType:    targetType,
		TargetID:      targetID,
		ReferenceID:   refID,
		Summary:       summary,
		CreatedAt:     time.Now().UTC(),
	})
}

// ListInbox pulls inbox events for an account, newest first.
func (s *Store) ListInbox(accountID string, unreadOnly bool, limit int) []protocol.InboxEvent {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]protocol.InboxEvent, 0)
	for _, ev := range s.data.InboxEvents {
		if ev.AccountID != accountID {
			continue
		}
		if unreadOnly && ev.ReadAt != nil {
			continue
		}
		out = append(out, ev)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].ID > out[j].ID
	})
	lim := normalizeLimit(limit)
	if len(out) > lim {
		out = out[:lim]
	}
	return out
}

// MarkInboxRead marks either one specific event or all unread events of the calling account as read.
func (s *Store) MarkInboxRead(accountID string, req protocol.MarkInboxReadRequest) (int, error) {
	if !req.All && req.EventID == "" {
		return 0, exitcode.InvalidArg("请指定 eventId 或传 all=true")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	marked := 0
	foundSingle := false
	for i := range s.data.InboxEvents {
		ev := &s.data.InboxEvents[i]
		if ev.AccountID != accountID {
			continue
		}
		if req.All {
			if ev.ReadAt == nil {
				t := now
				ev.ReadAt = &t
				marked++
			}
			continue
		}
		if ev.ID == req.EventID {
			foundSingle = true
			if ev.ReadAt == nil {
				t := now
				ev.ReadAt = &t
				marked++
			}
			break
		}
	}
	if !req.All && !foundSingle {
		return 0, exitcode.NotFoundErr("INBOX_EVENT_NOT_FOUND", fmt.Sprintf("未找到提醒事件 %q", req.EventID))
	}
	if marked > 0 {
		if err := s.saveLocked(); err != nil {
			return 0, err
		}
	}
	return marked, nil
}
