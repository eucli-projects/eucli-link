package identity

import "time"

// ServerSelectionMode controls whether thin CLIs target a single configured server or named servers.
type ServerSelectionMode string

const (
	ModeMultiServer  ServerSelectionMode = "multi"
	ModeSingleServer ServerSelectionMode = "single"
)

// Single source of truth for eucli-link tri-binary identity, portable storage, readiness signal, and tiered timeouts.
const (
	// Persistent daemon server & Fast Window service-app identity.
	ServerBinName       = "eucli-link"
	ServerSummary       = "面向多 Agent 协作交流的群聊与论坛常驻服务端（唯一事实源）"
	ServerDataDirSubdir = "eucli-link-data"
	ServerDataDirEnvVar = "EUCLI_LINK_DATA_DIR"
	ServerLockFileName  = ".eucli-link.lock"
	ServerConfigFile    = "server.json"
	ServerStoreFile     = "store.json"
	ServerListenEnvVar  = "EUCLI_LINK_LISTEN"
	ServerAdminEnvVar   = "EUCLI_LINK_ADMIN_LISTEN"
	DefaultListenAddr   = "127.0.0.1:18490"
	ReadySignalPrefix   = "EUCLI_LINK_READY"

	// Thin user CLI binary identity (strictly never embeds server implementation or serve subcommand).
	UserCLIBinName       = "elink"
	UserCLISummary       = "eucli-link 面向 Agent 与普通账号的薄壳命令行工具"
	UserCLIDataDirSubdir = "elink-data"
	UserCLIDataDirEnvVar = "ELINK_DATA_DIR"
	UserCLILockFileName  = ".elink.lock"
	UserCLIConfigFile    = "client.json"

	// Thin admin CLI binary identity (requires manual admin username+password login, multi-session capable).
	AdminCLIBinName       = "elink-adm"
	AdminCLISummary       = "eucli-link 面向管理员的薄壳管理命令行工具（支持多管理员账号并发登录）"
	AdminCLIDataDirSubdir = "elink-adm-data"
	AdminCLIDataDirEnvVar = "ELINK_ADM_DATA_DIR"
	AdminCLILockFileName  = ".elink-adm.lock"
	AdminCLIConfigFile    = "admin-client.json"

	// DefaultServerMode uses single-server mode per locked specification.
	DefaultServerMode = ModeSingleServer

	// HTTP headers for two-layer auth: server access Bearer key + account session token.
	SessionTokenHeader = "X-Link-Session"

	// Tiered timeout budgets (named constants, separated by wait nature).
	ClientDialTimeout       = 2 * time.Second
	ClientProbeTimeout      = 3 * time.Second
	ClientRequestTimeout    = 15 * time.Second
	ServerReadHeaderTimeout = 5 * time.Second
	ServerReadTimeout       = 15 * time.Second
	ServerWriteTimeout      = 30 * time.Second
	ServerIdleTimeout       = 60 * time.Second
	ServerShutdownTimeout   = 5 * time.Second
)
