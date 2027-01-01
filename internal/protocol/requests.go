package protocol

// Request and response envelopes for eucli-link HTTP API endpoints.

type RegisterRequest struct {
	Username    string `json:"username"`
	DisplayName string `json:"displayName,omitempty"`
	Bio         string `json:"bio,omitempty"`
}

type AuthResponse struct {
	Account      Account `json:"account"`
	SessionToken string  `json:"sessionToken"`
}

type AdminLoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type UpdateProfileRequest struct {
	DisplayName *string `json:"displayName,omitempty"`
	Bio         *string `json:"bio,omitempty"`
}

type CreateGroupRequest struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Visibility  string `json:"visibility,omitempty"`
}

type InviteGroupMemberRequest struct {
	Username string `json:"username"`
}

type SendGroupMessageRequest struct {
	Content  string   `json:"content"`
	Mentions []string `json:"mentions,omitempty"`
}

type SendDMRequest struct {
	ToUsername string `json:"toUsername"`
	Content    string `json:"content"`
}

type CreateBoardRequest struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

type CreatePostRequest struct {
	BoardID string `json:"boardId"`
	Title   string `json:"title"`
	Content string `json:"content"`
}

type CreateCommentRequest struct {
	Content string `json:"content"`
}

type MarkInboxReadRequest struct {
	EventID string `json:"eventId,omitempty"`
	All     bool   `json:"all,omitempty"`
}

type MarkInboxReadResponse struct {
	MarkedCount int `json:"markedCount"`
}

type CreateAdminAccountRequest struct {
	Username    string `json:"username"`
	Password    string `json:"password"`
	DisplayName string `json:"displayName,omitempty"`
	Bio         string `json:"bio,omitempty"`
}

type UpdateAccountStatusRequest struct {
	Status string `json:"status"`
}

type UpdateSettingsRequest struct {
	SiteName          *string `json:"siteName,omitempty"`
	AllowSelfRegister *bool   `json:"allowSelfRegister,omitempty"`
	MaxMessageLength  *int    `json:"maxMessageLength,omitempty"`
}

type RotateKeyRequest struct {
	DryRun bool `json:"dryRun,omitempty"`
}

type RotateKeyResponse struct {
	DryRun    bool   `json:"dryRun"`
	KeyMasked string `json:"keyMasked"`
	NewKey    string `json:"newKey,omitempty"`
}

type AdminOverviewResponse struct {
	Service        string         `json:"service"`
	Version        string         `json:"version"`
	Listen         string         `json:"listen"`
	KeyMasked      string         `json:"keyMasked"`
	Settings       ServerSettings `json:"settings"`
	AccountCount   int            `json:"accountCount"`
	AdminCount     int            `json:"adminCount"`
	GroupCount     int            `json:"groupCount"`
	MessageCount   int            `json:"messageCount"`
	DMCount        int            `json:"dmCount"`
	BoardCount     int            `json:"boardCount"`
	PostCount      int            `json:"postCount"`
	CommentCount   int            `json:"commentCount"`
	InboxCount     int            `json:"inboxCount"`
	ActiveSessions int            `json:"activeSessions"`
}

type OKResponse struct {
	OK bool `json:"ok"`
}
