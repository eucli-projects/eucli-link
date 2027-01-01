package server

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"eucli-link/internal/datadir"
	"eucli-link/internal/exitcode"
	"eucli-link/internal/identity"
	"eucli-link/internal/protocol"
)

const (
	storeSchemaV1          = 1
	defaultSiteName        = "eucli-link"
	defaultMaxMessageLen   = 8000
	defaultListLimit       = 100
	maxListLimit           = 500
	maxSummaryPreviewRunes = 120
)

var (
	usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)
	mentionTokenRe  = regexp.MustCompile(`(?:^|[^a-zA-Z0-9._-])@([a-zA-Z0-9][a-zA-Z0-9._-]{0,63})`)
)

type storedAccount struct {
	ID           string    `json:"id"`
	Username     string    `json:"username"`
	DisplayName  string    `json:"displayName"`
	Bio          string    `json:"bio,omitempty"`
	Role         string    `json:"role"`
	Status       string    `json:"status"`
	PasswordHash string    `json:"passwordHash,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

type storedSession struct {
	Token     string    `json:"token"`
	AccountID string    `json:"accountId"`
	CreatedAt time.Time `json:"createdAt"`
}

type storedGroup struct {
	ID          string               `json:"id"`
	Name        string               `json:"name"`
	Description string               `json:"description,omitempty"`
	Visibility  string               `json:"visibility"`
	CreatorID   string               `json:"creatorId"`
	Members     map[string]time.Time `json:"members"`
	CreatedAt   time.Time            `json:"createdAt"`
}

type storedGroupMessage struct {
	ID           string    `json:"id"`
	Seq          int64     `json:"seq"`
	GroupID      string    `json:"groupId"`
	SenderID     string    `json:"senderId"`
	Content      string    `json:"content"`
	MentionedIDs []string  `json:"mentionedIds,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
}

type storedDirectMessage struct {
	ID        string    `json:"id"`
	Seq       int64     `json:"seq"`
	FromID    string    `json:"fromId"`
	ToID      string    `json:"toId"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"createdAt"`
}

type storedBoard struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	CreatorID   string    `json:"creatorId"`
	CreatedAt   time.Time `json:"createdAt"`
}

type storedPost struct {
	ID        string    `json:"id"`
	BoardID   string    `json:"boardId"`
	Title     string    `json:"title"`
	Content   string    `json:"content"`
	AuthorID  string    `json:"authorId"`
	CreatedAt time.Time `json:"createdAt"`
}

type storedComment struct {
	ID              string    `json:"id"`
	PostID          string    `json:"postId"`
	ParentCommentID string    `json:"parentCommentId,omitempty"`
	AuthorID        string    `json:"authorId"`
	Content         string    `json:"content"`
	CreatedAt       time.Time `json:"createdAt"`
}

type storeSnapshot struct {
	SchemaVersion int                      `json:"schemaVersion"`
	NextSeq       int64                    `json:"nextSeq"`
	Settings      protocol.ServerSettings  `json:"settings"`
	Accounts      map[string]storedAccount `json:"accounts"`
	Sessions      map[string]storedSession `json:"sessions"`
	Groups        map[string]storedGroup   `json:"groups"`
	GroupMessages []storedGroupMessage     `json:"groupMessages"`
	DirectMsgs    []storedDirectMessage    `json:"directMessages"`
	Boards        map[string]storedBoard   `json:"boards"`
	Posts         map[string]storedPost    `json:"posts"`
	Comments      map[string]storedComment `json:"comments"`
	InboxEvents   []protocol.InboxEvent    `json:"inboxEvents"`
}

// Store is the single authoritative persisted state engine of eucli-link.
type Store struct {
	mu      sync.RWMutex
	dir     datadir.Resolved
	persist bool
	data    storeSnapshot
}

func defaultSnapshot() storeSnapshot {
	return storeSnapshot{
		SchemaVersion: storeSchemaV1,
		NextSeq:       0,
		Settings: protocol.ServerSettings{
			SiteName:          defaultSiteName,
			AllowSelfRegister: true,
			MaxMessageLength:  defaultMaxMessageLen,
		},
		Accounts: map[string]storedAccount{},
		Sessions: map[string]storedSession{},
		Groups:   map[string]storedGroup{},
		Boards:   map[string]storedBoard{},
		Posts:    map[string]storedPost{},
		Comments: map[string]storedComment{},
	}
}

// OpenStore loads persisted store.json (or creates a clean in-memory baseline when absent).
func OpenStore(dir datadir.Resolved) (*Store, error) {
	storePath := filepath.Join(dir.Path, identity.ServerStoreFile)
	snap := defaultSnapshot()
	raw, err := os.ReadFile(storePath)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, exitcode.ConfigErr("STORE_READ_FAILED", fmt.Sprintf("读取数据存储失败：%v", err), err)
		}
		return &Store{dir: dir, persist: true, data: snap}, nil
	}
	if uerr := json.Unmarshal(raw, &snap); uerr != nil {
		return nil, exitcode.ConfigErr("STORE_CORRUPTED", fmt.Sprintf("数据存储 store.json 损坏：%v", uerr), uerr)
	}
	if snap.SchemaVersion != storeSchemaV1 {
		return nil, exitcode.ConfigErr("STORE_VERSION_UNSUPPORTED", fmt.Sprintf("不支持的数据存储版本：%d（期望 %d）", snap.SchemaVersion, storeSchemaV1), nil)
	}
	ensureSnapshotMaps(&snap)
	return &Store{dir: dir, persist: true, data: snap}, nil
}

// NewMemoryStore creates an ephemeral in-memory store for isolated unit tests.
func NewMemoryStore() *Store {
	return &Store{persist: false, data: defaultSnapshot()}
}

func ensureSnapshotMaps(snap *storeSnapshot) {
	if snap.Accounts == nil {
		snap.Accounts = map[string]storedAccount{}
	}
	if snap.Sessions == nil {
		snap.Sessions = map[string]storedSession{}
	}
	if snap.Groups == nil {
		snap.Groups = map[string]storedGroup{}
	}
	if snap.Boards == nil {
		snap.Boards = map[string]storedBoard{}
	}
	if snap.Posts == nil {
		snap.Posts = map[string]storedPost{}
	}
	if snap.Comments == nil {
		snap.Comments = map[string]storedComment{}
	}
	if snap.Settings.MaxMessageLength <= 0 {
		snap.Settings.MaxMessageLength = defaultMaxMessageLen
	}
	if strings.TrimSpace(snap.Settings.SiteName) == "" {
		snap.Settings.SiteName = defaultSiteName
	}
}

// saveLocked persists store.json atomically (caller MUST hold s.mu write lock).
func (s *Store) saveLocked() error {
	if !s.persist {
		return nil
	}
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return exitcode.InternalErr("序列化数据存储失败", err)
	}
	raw = append(raw, '\n')
	return s.dir.AtomicWrite(identity.ServerStoreFile, raw, 0o600)
}

func (s *Store) nextSeqLocked() int64 {
	s.data.NextSeq++
	return s.data.NextSeq
}

// ExtractMentions deterministically extracts unique lowercase @username targets from message content.
func ExtractMentions(content string) []string {
	matches := mentionTokenRe.FindAllStringSubmatch(content, -1)
	if len(matches) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(matches))
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(m[1]))
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}

func truncatePreview(s string) string {
	clean := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", " "), "\n", " "))
	runes := []rune(clean)
	if len(runes) <= maxSummaryPreviewRunes {
		return clean
	}
	return string(runes[:maxSummaryPreviewRunes]) + "..."
}

func normalizeLimit(limit int) int {
	if limit <= 0 {
		return defaultListLimit
	}
	if limit > maxListLimit {
		return maxListLimit
	}
	return limit
}

func (s *Store) validateContentLocked(content, fieldName string) (string, error) {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return "", exitcode.InvalidArg(fieldName + " 不能为空")
	}
	if len([]rune(trimmed)) > s.data.Settings.MaxMessageLength {
		return "", exitcode.InvalidArg(fmt.Sprintf("%s 长度超出服务端上限（%d 字符）", fieldName, s.data.Settings.MaxMessageLength))
	}
	return trimmed, nil
}
