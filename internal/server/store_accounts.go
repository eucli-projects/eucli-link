package server

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"eucli-link/internal/exitcode"
	"eucli-link/internal/protocol"
)

func toPublicAccount(a storedAccount) protocol.Account {
	return protocol.Account{
		ID:          a.ID,
		Username:    a.Username,
		DisplayName: a.DisplayName,
		Bio:         a.Bio,
		Role:        a.Role,
		Status:      a.Status,
		CreatedAt:   a.CreatedAt,
		UpdatedAt:   a.UpdatedAt,
	}
}

func validateUsername(raw string) (string, error) {
	if raw != strings.TrimSpace(raw) || !usernamePattern.MatchString(raw) {
		return "", exitcode.InvalidArg(fmt.Sprintf("账号名 %q 非法：仅允许字母、数字、点、短横线与下划线（1..64 位）", raw))
	}
	return raw, nil
}

func (s *Store) findAccountByUsernameLocked(username string) (storedAccount, bool) {
	target := strings.ToLower(strings.TrimSpace(username))
	for _, a := range s.data.Accounts {
		if strings.ToLower(a.Username) == target {
			return a, true
		}
	}
	return storedAccount{}, false
}

func (s *Store) accountLabelLocked(accountID string) (username, displayName string) {
	if a, ok := s.data.Accounts[accountID]; ok {
		return a.Username, a.DisplayName
	}
	return accountID, accountID
}

// RegisterUserAccount self-registers a normal user account and issues an active session token.
func (s *Store) RegisterUserAccount(req protocol.RegisterRequest) (protocol.AuthResponse, error) {
	cleanUser, err := validateUsername(req.Username)
	if err != nil {
		return protocol.AuthResponse{}, err
	}
	display := strings.TrimSpace(req.DisplayName)
	if display == "" {
		display = cleanUser
	}
	bio := strings.TrimSpace(req.Bio)

	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.data.Settings.AllowSelfRegister {
		return protocol.AuthResponse{}, exitcode.ForbiddenErr("当前服务端已关闭普通账号自助注册")
	}
	if _, exists := s.findAccountByUsernameLocked(cleanUser); exists {
		return protocol.AuthResponse{}, exitcode.ConflictErr("ACCOUNT_EXISTS", fmt.Sprintf("账号名 %q 已被注册", cleanUser))
	}

	accID, err := generateID("acc_")
	if err != nil {
		return protocol.AuthResponse{}, exitcode.InternalErr("生成账号 ID 失败", err)
	}
	tok, err := generateToken("usr_")
	if err != nil {
		return protocol.AuthResponse{}, exitcode.InternalErr("生成会话令牌失败", err)
	}
	now := time.Now().UTC()
	acc := storedAccount{
		ID:          accID,
		Username:    cleanUser,
		DisplayName: display,
		Bio:         bio,
		Role:        protocol.RoleUser,
		Status:      protocol.AccountStatusActive,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	s.data.Accounts[accID] = acc
	s.data.Sessions[tok] = storedSession{Token: tok, AccountID: accID, CreatedAt: now}
	if err := s.saveLocked(); err != nil {
		delete(s.data.Accounts, accID)
		delete(s.data.Sessions, tok)
		return protocol.AuthResponse{}, err
	}
	return protocol.AuthResponse{
		Account:      toPublicAccount(acc),
		SessionToken: tok,
	}, nil
}

// CreateAdminAccount manually creates a password-protected admin account (local init-admin or admin API).
func (s *Store) CreateAdminAccount(req protocol.CreateAdminAccountRequest) (protocol.Account, error) {
	cleanUser, err := validateUsername(req.Username)
	if err != nil {
		return protocol.Account{}, err
	}
	passHash, err := HashPassword(req.Password)
	if err != nil {
		return protocol.Account{}, err
	}
	display := strings.TrimSpace(req.DisplayName)
	if display == "" {
		display = cleanUser
	}
	bio := strings.TrimSpace(req.Bio)

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.findAccountByUsernameLocked(cleanUser); exists {
		return protocol.Account{}, exitcode.ConflictErr("ACCOUNT_EXISTS", fmt.Sprintf("账号名 %q 已被注册", cleanUser))
	}
	accID, err := generateID("acc_")
	if err != nil {
		return protocol.Account{}, exitcode.InternalErr("生成管理员账号 ID 失败", err)
	}
	now := time.Now().UTC()
	acc := storedAccount{
		ID:           accID,
		Username:     cleanUser,
		DisplayName:  display,
		Bio:          bio,
		Role:         protocol.RoleAdmin,
		Status:       protocol.AccountStatusActive,
		PasswordHash: passHash,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	s.data.Accounts[accID] = acc
	if err := s.saveLocked(); err != nil {
		delete(s.data.Accounts, accID)
		return protocol.Account{}, err
	}
	return toPublicAccount(acc), nil
}

// AdminLogin verifies admin username + password and issues a fresh concurrent session token.
func (s *Store) AdminLogin(username, password string) (protocol.AuthResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	acc, ok := s.findAccountByUsernameLocked(username)
	if !ok || acc.Role != protocol.RoleAdmin {
		return protocol.AuthResponse{}, exitcode.AuthErr("管理员账号不存在或密码错误")
	}
	if acc.Status != protocol.AccountStatusActive {
		return protocol.AuthResponse{}, exitcode.ForbiddenErr("该管理员账号已被禁用")
	}
	if !VerifyPassword(acc.PasswordHash, password) {
		return protocol.AuthResponse{}, exitcode.AuthErr("管理员账号不存在或密码错误")
	}
	tok, err := generateToken("adm_")
	if err != nil {
		return protocol.AuthResponse{}, exitcode.InternalErr("生成管理员会话令牌失败", err)
	}
	s.data.Sessions[tok] = storedSession{Token: tok, AccountID: acc.ID, CreatedAt: time.Now().UTC()}
	if err := s.saveLocked(); err != nil {
		delete(s.data.Sessions, tok)
		return protocol.AuthResponse{}, err
	}
	return protocol.AuthResponse{
		Account:      toPublicAccount(acc),
		SessionToken: tok,
	}, nil
}

// RevokeSession revokes only the specified session token (other sessions remain active).
func (s *Store) RevokeSession(token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.data.Sessions[token]; !ok {
		return nil
	}
	delete(s.data.Sessions, token)
	return s.saveLocked()
}

// AuthenticateSession resolves a session token into an active account.
func (s *Store) AuthenticateSession(token string) (protocol.Account, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sess, ok := s.data.Sessions[token]
	if !ok {
		return protocol.Account{}, exitcode.AuthErr("账号会话无效或已登出")
	}
	acc, exists := s.data.Accounts[sess.AccountID]
	if !exists {
		return protocol.Account{}, exitcode.AuthErr("会话对应账号不存在")
	}
	if acc.Status != protocol.AccountStatusActive {
		return protocol.Account{}, exitcode.ForbiddenErr("该账号已被管理员禁用")
	}
	return toPublicAccount(acc), nil
}

// UpdateProfile updates mutable displayName and bio while preserving immutable account ID and username.
func (s *Store) UpdateProfile(accountID string, req protocol.UpdateProfileRequest) (protocol.Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	acc, ok := s.data.Accounts[accountID]
	if !ok {
		return protocol.Account{}, exitcode.NotFoundErr("ACCOUNT_NOT_FOUND", "账号不存在")
	}
	prev := acc
	if req.DisplayName != nil {
		trimmed := strings.TrimSpace(*req.DisplayName)
		if trimmed == "" {
			return protocol.Account{}, exitcode.InvalidArg("展示昵称不能为空")
		}
		acc.DisplayName = trimmed
	}
	if req.Bio != nil {
		acc.Bio = strings.TrimSpace(*req.Bio)
	}
	acc.UpdatedAt = time.Now().UTC()
	s.data.Accounts[accountID] = acc
	if err := s.saveLocked(); err != nil {
		s.data.Accounts[accountID] = prev
		return protocol.Account{}, err
	}
	return toPublicAccount(acc), nil
}

// ListAccounts returns accounts sorted deterministically by creation time then username.
func (s *Store) ListAccounts(activeOnly bool) []protocol.Account {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]protocol.Account, 0, len(s.data.Accounts))
	for _, a := range s.data.Accounts {
		if activeOnly && a.Status != protocol.AccountStatusActive {
			continue
		}
		out = append(out, toPublicAccount(a))
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.Before(out[j].CreatedAt)
		}
		return out[i].Username < out[j].Username
	})
	return out
}

func (s *Store) countActiveAdminsLocked(excludeID string) int {
	n := 0
	for _, a := range s.data.Accounts {
		if a.ID == excludeID {
			continue
		}
		if a.Role == protocol.RoleAdmin && a.Status == protocol.AccountStatusActive {
			n++
		}
	}
	return n
}

// SetAccountStatus enables or disables a target account, protecting the last active admin.
func (s *Store) SetAccountStatus(username, status string) (protocol.Account, error) {
	if status != protocol.AccountStatusActive && status != protocol.AccountStatusDisabled {
		return protocol.Account{}, exitcode.InvalidArg("账号状态仅支持 active 或 disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	acc, ok := s.findAccountByUsernameLocked(username)
	if !ok {
		return protocol.Account{}, exitcode.NotFoundErr("ACCOUNT_NOT_FOUND", fmt.Sprintf("账号 %q 不存在", username))
	}
	if status == protocol.AccountStatusDisabled && acc.Role == protocol.RoleAdmin && s.countActiveAdminsLocked(acc.ID) == 0 {
		return protocol.Account{}, exitcode.ConflictErr("LAST_ADMIN_PROTECTED", "禁止禁用最后一名活跃管理员账号")
	}
	prev := acc
	acc.Status = status
	acc.UpdatedAt = time.Now().UTC()
	s.data.Accounts[acc.ID] = acc
	if err := s.saveLocked(); err != nil {
		s.data.Accounts[acc.ID] = prev
		return protocol.Account{}, err
	}
	return toPublicAccount(acc), nil
}

// DeleteAccount removes an account and its active sessions, protecting the last active admin.
func (s *Store) DeleteAccount(username string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	acc, ok := s.findAccountByUsernameLocked(username)
	if !ok {
		return exitcode.NotFoundErr("ACCOUNT_NOT_FOUND", fmt.Sprintf("账号 %q 不存在", username))
	}
	if acc.Role == protocol.RoleAdmin && s.countActiveAdminsLocked(acc.ID) == 0 {
		return exitcode.ConflictErr("LAST_ADMIN_PROTECTED", "禁止删除最后一名活跃管理员账号")
	}
	delete(s.data.Accounts, acc.ID)
	for tok, sess := range s.data.Sessions {
		if sess.AccountID == acc.ID {
			delete(s.data.Sessions, tok)
		}
	}
	return s.saveLocked()
}

// GetSettings returns a copy of current server settings.
func (s *Store) GetSettings() protocol.ServerSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.Settings
}

// UpdateSettings updates server governance settings atomically.
func (s *Store) UpdateSettings(req protocol.UpdateSettingsRequest) (protocol.ServerSettings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	prev := s.data.Settings
	next := prev
	if req.SiteName != nil {
		name := strings.TrimSpace(*req.SiteName)
		if name == "" {
			return protocol.ServerSettings{}, exitcode.InvalidArg("站点名称不能为空")
		}
		next.SiteName = name
	}
	if req.AllowSelfRegister != nil {
		next.AllowSelfRegister = *req.AllowSelfRegister
	}
	if req.MaxMessageLength != nil {
		if *req.MaxMessageLength < 64 || *req.MaxMessageLength > 100000 {
			return protocol.ServerSettings{}, exitcode.InvalidArg("单条消息长度上限须在 64..100000 之间")
		}
		next.MaxMessageLength = *req.MaxMessageLength
	}
	s.data.Settings = next
	if err := s.saveLocked(); err != nil {
		s.data.Settings = prev
		return protocol.ServerSettings{}, err
	}
	return next, nil
}

// Overview returns global server telemetry for admin CLI and desktop view.
func (s *Store) Overview(listen, keyMasked, version string) protocol.AdminOverviewResponse {
	s.mu.RLock()
	defer s.mu.RUnlock()
	admins := 0
	for _, a := range s.data.Accounts {
		if a.Role == protocol.RoleAdmin {
			admins++
		}
	}
	return protocol.AdminOverviewResponse{
		Service:        "eucli-link",
		Version:        version,
		Listen:         listen,
		KeyMasked:      keyMasked,
		Settings:       s.data.Settings,
		AccountCount:   len(s.data.Accounts),
		AdminCount:     admins,
		GroupCount:     len(s.data.Groups),
		MessageCount:   len(s.data.GroupMessages),
		DMCount:        len(s.data.DirectMsgs),
		BoardCount:     len(s.data.Boards),
		PostCount:      len(s.data.Posts),
		CommentCount:   len(s.data.Comments),
		InboxCount:     len(s.data.InboxEvents),
		ActiveSessions: len(s.data.Sessions),
	}
}
