package cli

import (
	"fmt"
	"io"

	"eucli-link/internal/datadir"
	"eucli-link/internal/exitcode"
	"eucli-link/internal/identity"
)

// RunAdmin executes the thin admin CLI (elink-adm) with multi-admin concurrent login support.
func RunAdmin(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	env := &envCtx{
		binName:  identity.AdminCLIBinName,
		dataSpec: datadir.AdminCLISpec(),
		stdin:    stdin,
		stdout:   stdout,
		stderr:   stderr,
	}
	rest, showHelp, showVersion, err := parseRootFlags(env.binName, args, &env.opts)
	if err != nil {
		return env.fail(err)
	}
	if showVersion {
		return env.cmdVersion(rest, func() { printAdminHelp(env.stdout) })
	}
	if showHelp || len(rest) == 0 {
		printAdminHelp(env.stdout)
		return exitcode.OK
	}

	sub, subArgs := rest[0], rest[1:]
	switch sub {
	case "help":
		if len(subArgs) > 0 {
			return env.fail(exitcode.InvalidArg("help 不接受多余参数：" + subArgs[0]))
		}
		printAdminHelp(env.stdout)
		return exitcode.OK
	case "version":
		return env.cmdVersion(subArgs, func() { printAdminHelp(env.stdout) })
	case "guide":
		return env.cmdGuide(subArgs)
	case "config":
		return env.cmdConfig(subArgs)
	case "ping":
		return env.cmdPing(subArgs)
	case "login":
		return env.cmdAdminLogin(subArgs)
	case "logout":
		return env.cmdAdminLogout(subArgs)
	case "sessions":
		return env.cmdAdminSessions(subArgs)
	case "status":
		return env.cmdAdminStatus(subArgs)
	case "settings":
		return env.cmdAdminSettings(subArgs)
	case "key":
		return env.cmdAdminKey(subArgs)
	case "account":
		return env.cmdAdminAccount(subArgs)
	case "group":
		return env.cmdAdminGroup(subArgs)
	case "dm":
		return env.cmdAdminDM(subArgs)
	case "forum":
		return env.cmdAdminForum(subArgs)
	case "speak":
		return env.cmdAdminSpeak(subArgs)
	case "serve":
		return env.forbidHiddenServe()
	default:
		return env.fail(exitcode.InvalidArg(fmt.Sprintf("未知子命令 %q；运行 %s --help 查看用法", sub, env.binName)))
	}
}

func printAdminHelp(w io.Writer) {
	_, _ = fmt.Fprintf(w, `%s %s - %s

用法:
  %s [全局选项] <命令> [子命令] [参数...]

命令:
  config    管理单服务端连接（show | set | clear）
  ping      验证服务端可达与接入密钥
  login     使用管理员账号密码登录（支持多账号并发在线）
  logout    登出指定管理员会话（仅撤销该账号令牌）
  sessions  列出本地同时生效的全部管理员会话
  status    查看服务端全局统计与运行概览
  settings  查看或修改服务端配置（get | set）
  key       轮换服务端接入密钥（rotate [--dry-run]）
  account   账号治理（list | create-admin | disable | enable | delete）
  group     群聊全局审计与治理（list | messages | delete）
  dm        私信全局审计（list | read）
  forum     论坛治理（board list|delete | post list|delete | comment delete）
  speak     以管理员自身账号直接参与发言（group | dm | forum）
  guide     阅读离线体系指南（无参列目录 / <主题名> / all）
  version   输出当前版本号
  help      显示帮助信息

全局选项:
  --data-dir <DIR>  覆写便携数据目录（默认 <exe目录>/%s，环境变量 %s）
  --json            以结构化 JSON 输出结果与错误
  -v, --version     输出版本号
  -h, --help        显示帮助信息

约束说明:
  - 管理员操作必须显式指定 --account <管理员账号>（多账号并存互不覆盖）。
  - 本工具为纯薄壳 CLI，严禁内嵌 serve，服务未启动时不会后台自拉起。
`, identity.AdminCLIBinName, exitcode.AppVersion(), identity.AdminCLISummary,
		identity.AdminCLIBinName, identity.AdminCLIDataDirSubdir, identity.AdminCLIDataDirEnvVar)
}
