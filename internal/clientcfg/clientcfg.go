package clientcfg

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"eucli-link/internal/datadir"
	"eucli-link/internal/exitcode"
	"eucli-link/internal/identity"
)

const supportedSchemaVersion = 1

var accountNameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)

// ServerEntry stores the single configured server URL and Bearer access key.
type ServerEntry struct {
	URL string `json:"url"`
	Key string `json:"key"`
}

// AccountSession stores one locally logged-in account session (never stores plaintext passwords).
type AccountSession struct {
	AccountID string `json:"accountId"`
	Username  string `json:"username"`
	Role      string `json:"role"`
	Token     string `json:"token"`
}

// MaskedAccountSession is safe for human text and JSON display without leaking session tokens.
type MaskedAccountSession struct {
	AccountID   string `json:"accountId"`
	Username    string `json:"username"`
	Role        string `json:"role"`
	TokenMasked string `json:"tokenMasked"`
}

// MaskedServerEntry is safe for display without exposing plaintext server keys.
type MaskedServerEntry struct {
	URL           string `json:"url"`
	KeyMasked     string `json:"keyMasked"`
	KeyConfigured bool   `json:"keyConfigured"`
}

// Config is the portable thin-CLI config storing single-server target + multi-account local roster.
type Config struct {
	SchemaVersion int                       `json:"schemaVersion"`
	Version       int64                     `json:"version"`
	Single        *ServerEntry              `json:"single,omitempty"`
	Accounts      map[string]AccountSession `json:"accounts,omitempty"`
}

// TargetInput explicitly distinguishes unset flags from explicitly empty flag values.
type TargetInput struct {
	URLSet bool
	URL    string
	KeySet bool
	Key    string
}

// ResolvedTarget holds the concrete server URL and Bearer key selected for one CLI invocation.
type ResolvedTarget struct {
	URL    string
	Key    string
	Source string
}

// Store manages atomic, locked read/write access to portable thin-CLI config.
type Store struct {
	dir        datadir.Resolved
	configFile string
	binName    string
}

func NewStore(dir datadir.Resolved) *Store {
	cfgFile := dir.ConfigFile
	if cfgFile == "" {
		cfgFile = identity.UserCLIConfigFile
	}
	binName := identity.UserCLIBinName
	if cfgFile == identity.AdminCLIConfigFile {
		binName = identity.AdminCLIBinName
	}
	return &Store{dir: dir, configFile: cfgFile, binName: binName}
}

func (s *Store) Path() string {
	return filepath.Join(s.dir.Path, s.configFile)
}

func defaultConfig() Config {
	return Config{
		SchemaVersion: supportedSchemaVersion,
		Version:       0,
		Accounts:      map[string]AccountSession{},
	}
}

// Load reads the CLI config JSON; returns empty default config if absent.
func (s *Store) Load() (Config, error) {
	raw, err := os.ReadFile(s.Path())
	if err != nil {
		if os.IsNotExist(err) {
			return defaultConfig(), nil
		}
		return Config{}, exitcode.ConfigErr("CONFIG_READ_FAILED", fmt.Sprintf("读取客户端配置失败：%v", err), err)
	}
	var cfg Config
	if uerr := json.Unmarshal(raw, &cfg); uerr != nil {
		return Config{}, exitcode.ConfigErr("CONFIG_CORRUPTED", fmt.Sprintf("客户端配置文件 JSON 损坏：%v", uerr), uerr)
	}
	if cfg.SchemaVersion != supportedSchemaVersion {
		return Config{}, exitcode.ConfigErr("CONFIG_CORRUPTED", fmt.Sprintf("不支持的客户端配置版本：%d（期望 %d）", cfg.SchemaVersion, supportedSchemaVersion), nil)
	}
	if cfg.Version < 0 {
		return Config{}, exitcode.ConfigErr("CONFIG_CORRUPTED", "客户端配置版本号非法（不得为负数）", nil)
	}
	if cfg.Accounts == nil {
		cfg.Accounts = map[string]AccountSession{}
	}
	return cfg, nil
}

// SetSingle configures the sole server target (URL + access key) with optimistic locking and dry-run.
func (s *Store) SetSingle(rawURL, rawKey string, expectedVersion *int64, dryRun bool) (Config, error) {
	entry, err := normalizeEntry(rawURL, rawKey)
	if err != nil {
		return Config{}, err
	}
	return s.mutate(expectedVersion, dryRun, func(cfg *Config) error {
		cfg.Single = &entry
		return nil
	})
}

// ClearSingle clears the stored server connection entry.
func (s *Store) ClearSingle(expectedVersion *int64, dryRun bool) (Config, error) {
	return s.mutate(expectedVersion, dryRun, func(cfg *Config) error {
		cfg.Single = nil
		return nil
	})
}

// UpsertAccount stores or updates one named account session in the local multi-account roster.
func (s *Store) UpsertAccount(username, accountID, token, role string) (Config, error) {
	cleanUser, err := validateAccountName(username)
	if err != nil {
		return Config{}, err
	}
	key := strings.ToLower(cleanUser)
	if strings.TrimSpace(token) == "" {
		return Config{}, exitcode.InvalidArg("账号会话令牌不能为空")
	}
	return s.mutate(nil, false, func(cfg *Config) error {
		cfg.Accounts[key] = AccountSession{
			AccountID: strings.TrimSpace(accountID),
			Username:  cleanUser,
			Role:      strings.TrimSpace(role),
			Token:     strings.TrimSpace(token),
		}
		return nil
	})
}

// RemoveAccount removes one saved account session from the local roster.
func (s *Store) RemoveAccount(username string) (Config, error) {
	cleanUser, err := validateAccountName(username)
	if err != nil {
		return Config{}, err
	}
	key := strings.ToLower(cleanUser)
	return s.mutate(nil, false, func(cfg *Config) error {
		if _, ok := cfg.Accounts[key]; !ok {
			return exitcode.NotFoundErr("ACCOUNT_SESSION_NOT_FOUND", fmt.Sprintf("本地未找到已保存账号 %q", cleanUser))
		}
		delete(cfg.Accounts, key)
		return nil
	})
}

func (s *Store) mutate(expectedVersion *int64, dryRun bool, fn func(*Config) error) (Config, error) {
	if dryRun {
		cfg, err := s.Load()
		if err != nil {
			return Config{}, err
		}
		if expectedVersion != nil && cfg.Version != *expectedVersion {
			return Config{}, exitcode.ConflictErr(
				"VERSION_CONFLICT",
				fmt.Sprintf("客户端配置版本冲突：期望 %d，当前实际 %d", *expectedVersion, cfg.Version),
			)
		}
		if err := fn(&cfg); err != nil {
			return Config{}, err
		}
		cfg.Version++
		return cfg, nil
	}

	var result Config
	err := s.dir.WithWriteLock(func() error {
		cfg, err := s.Load()
		if err != nil {
			return err
		}
		if expectedVersion != nil && cfg.Version != *expectedVersion {
			return exitcode.ConflictErr(
				"VERSION_CONFLICT",
				fmt.Sprintf("客户端配置版本冲突：期望 %d，当前实际 %d", *expectedVersion, cfg.Version),
			)
		}
		if err := fn(&cfg); err != nil {
			return err
		}
		cfg.Version++
		result = cfg
		encoded, merr := json.MarshalIndent(cfg, "", "  ")
		if merr != nil {
			return exitcode.InternalErr("序列化客户端配置失败", merr)
		}
		encoded = append(encoded, '\n')
		return s.dir.AtomicWrite(s.configFile, encoded, 0o600)
	})
	return result, err
}

// ResolveTarget resolves the sole single-server connection target (with optional --url/--key override).
func (c Config) ResolveTarget(binName string, in TargetInput) (ResolvedTarget, error) {
	if in.URLSet && strings.TrimSpace(in.URL) == "" {
		return ResolvedTarget{}, exitcode.InvalidArg("显式指定的 --url 不能为空")
	}
	if in.KeySet && strings.TrimSpace(in.Key) == "" {
		return ResolvedTarget{}, exitcode.InvalidArg("显式指定的 --key/--key-file 不能为空")
	}
	var base ServerEntry
	if c.Single != nil {
		base = *c.Single
	}
	finalURL := base.URL
	if in.URLSet {
		finalURL = in.URL
	}
	finalKey := base.Key
	if in.KeySet {
		finalKey = in.Key
	}
	if finalURL == "" || finalKey == "" {
		return ResolvedTarget{}, exitcode.ConfigErr(
			"SERVER_NOT_CONFIGURED",
			fmt.Sprintf("尚未配置服务端连接信息；请先运行 %s config set --url <地址> --key-file -", binName),
			nil,
		)
	}
	entry, err := normalizeEntry(finalURL, finalKey)
	if err != nil {
		return ResolvedTarget{}, err
	}
	src := "single"
	if in.URLSet || in.KeySet {
		src = "flag-override"
	}
	return ResolvedTarget{URL: entry.URL, Key: entry.Key, Source: src}, nil
}

// ResolveAccount explicitly resolves a named account session (strictly forbids implicit default account).
func (c Config) ResolveAccount(binName string, accountSet bool, accountName string) (AccountSession, error) {
	if !accountSet || strings.TrimSpace(accountName) == "" {
		return AccountSession{}, exitcode.New(
			exitcode.InvalidArgument,
			"ACCOUNT_REQUIRED",
			fmt.Sprintf("严禁隐式默认账号：必须显式指定 --account <账号名>；查看本地已保存账号：%s", binName),
		)
	}
	cleanUser, err := validateAccountName(accountName)
	if err != nil {
		return AccountSession{}, err
	}
	sess, ok := c.Accounts[strings.ToLower(cleanUser)]
	if !ok {
		return AccountSession{}, exitcode.NotFoundErr(
			"ACCOUNT_SESSION_NOT_FOUND",
			fmt.Sprintf("本地未找到已保存账号 %q；请先注册或登录", cleanUser),
		)
	}
	return sess, nil
}

// MaskedSingle returns the masked single server entry (nil if unset).
func (c Config) MaskedSingle() *MaskedServerEntry {
	if c.Single == nil {
		return nil
	}
	return &MaskedServerEntry{
		URL:           c.Single.URL,
		KeyMasked:     MaskKey(c.Single.Key),
		KeyConfigured: strings.TrimSpace(c.Single.Key) != "",
	}
}

// MaskedAccounts returns a deterministically sorted slice of locally saved accounts with masked tokens.
func (c Config) MaskedAccounts() []MaskedAccountSession {
	keys := make([]string, 0, len(c.Accounts))
	for k := range c.Accounts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]MaskedAccountSession, 0, len(keys))
	for _, k := range keys {
		a := c.Accounts[k]
		out = append(out, MaskedAccountSession{
			AccountID:   a.AccountID,
			Username:    a.Username,
			Role:        a.Role,
			TokenMasked: MaskKey(a.Token),
		})
	}
	return out
}

// MaskKey hides secret material while preserving a small suffix hint.
func MaskKey(key string) string {
	trimmed := strings.TrimSpace(key)
	if trimmed == "" {
		return ""
	}
	if len(trimmed) <= 4 {
		return "****"
	}
	return "****" + trimmed[len(trimmed)-4:]
}

func validateAccountName(raw string) (string, error) {
	if raw != strings.TrimSpace(raw) || !accountNameRe.MatchString(raw) {
		return "", exitcode.InvalidArg(fmt.Sprintf("账号名 %q 非法：不得含首尾空白，仅允许字母、数字、点、短横线与下划线（1..64 位）", raw))
	}
	return raw, nil
}

func normalizeEntry(rawURL, rawKey string) (ServerEntry, error) {
	uStr := strings.TrimRight(strings.TrimSpace(rawURL), "/")
	parsed, err := url.Parse(uStr)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return ServerEntry{}, exitcode.InvalidArg(fmt.Sprintf("服务端地址 %q 非法：须为完整 http:// 或 https:// 地址", rawURL))
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" || parsed.User != nil {
		return ServerEntry{}, exitcode.InvalidArg(fmt.Sprintf("服务端地址 %q 不得包含 query、fragment 或内嵌凭据", rawURL))
	}
	if strings.ContainsAny(rawKey, "\r\n") {
		return ServerEntry{}, exitcode.InvalidArg("鉴权密钥不得包含换行符")
	}
	key := strings.TrimSpace(rawKey)
	if key == "" {
		return ServerEntry{}, exitcode.InvalidArg("鉴权密钥不能为空")
	}
	return ServerEntry{URL: uStr, Key: key}, nil
}
