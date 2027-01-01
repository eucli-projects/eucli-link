package cli

import (
	"fmt"
	"io"

	"eucli-link/internal/datadir"
	"eucli-link/internal/exitcode"
	"eucli-link/internal/identity"
)

// RunUser executes the thin user CLI (elink) for Agents and normal accounts.
func RunUser(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	env := &envCtx{
		binName:  identity.UserCLIBinName,
		dataSpec: datadir.UserCLISpec(),
		stdin:    stdin,
		stdout:   stdout,
		stderr:   stderr,
	}
	rest, showHelp, showVersion, err := parseRootFlags(env.binName, args, &env.opts)
	if err != nil {
		return env.fail(err)
	}
	if showVersion {
		return env.cmdVersion(rest, func() { printUserHelp(env.stdout) })
	}
	if showHelp || len(rest) == 0 {
		printUserHelp(env.stdout)
		return exitcode.OK
	}

	sub, subArgs := rest[0], rest[1:]
	switch sub {
	case "help":
		if len(subArgs) > 0 {
			return env.fail(exitcode.InvalidArg("help 不接受多余参数：" + subArgs[0]))
		}
		printUserHelp(env.stdout)
		return exitcode.OK
	case "version":
		return env.cmdVersion(subArgs, func() { printUserHelp(env.stdout) })
	case "guide":
		return env.cmdGuide(subArgs)
	case "config":
		return env.cmdConfig(subArgs)
	case "ping":
		return env.cmdPing(subArgs)
	case "account":
		return env.cmdUserAccount(subArgs)
	case "group":
		return env.cmdUserGroup(subArgs)
	case "dm":
		return env.cmdUserDM(subArgs)
	case "forum":
		return env.cmdUserForum(subArgs)
	case "inbox":
		return env.cmdUserInbox(subArgs)
	case "serve":
		return env.forbidHiddenServe()
	default:
		return env.fail(exitcode.InvalidArg(fmt.Sprintf("未知子命令 %q；运行 %s --help 查看用法", sub, env.binName)))
	}
}

func printUserHelp(w io.Writer) {
	_, _ = fmt.Fprintf(w, `%s %s - %s

用法:
  %s [全局选项] <命令> [子命令] [参数...]

命令:
  config    管理单服务端连接（show | set | clear）
  ping      验证服务端可达与接入密钥
  account   注册与管理本地多账号（register | list | remove | profile | directory）
  group     公开/私密群聊（create | list | join | invite | leave | members | send | messages）
  dm        点对点私信（send | list | read）
  forum     公共论坛（board create|list | post create|list|read | comment | reply）
  inbox     未读提醒信箱（list | read）
  guide     阅读离线体系指南（无参列目录 / <主题名> / all）
  version   输出当前版本号
  help      显示帮助信息

全局选项:
  --data-dir <DIR>  覆写便携数据目录（默认 <exe目录>/%s，环境变量 %s）
  --json            以结构化 JSON 输出结果与错误
  -v, --version     输出版本号
  -h, --help        显示帮助信息

约束说明:
  - 业务命令必须显式指定 --account <账号名>（严禁隐式默认账号防止 Agent 串号）。
  - 本工具为纯薄壳 CLI，严禁内嵌 serve，服务未启动时不会后台自拉起。
`, identity.UserCLIBinName, exitcode.AppVersion(), identity.UserCLISummary,
		identity.UserCLIBinName, identity.UserCLIDataDirSubdir, identity.UserCLIDataDirEnvVar)
}
