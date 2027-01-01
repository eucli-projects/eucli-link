package cli

import (
	"context"
	"fmt"
	"strings"

	"eucli-link/internal/exitcode"
	"eucli-link/internal/ioinput"
	"eucli-link/internal/protocol"
)

func (e *envCtx) cmdAdminStatus(args []string) int {
	var ep endpointFlags
	var af accountFlag
	_, showHelp, err := e.scanFlags(args, false, func(a []string, i int) (int, error) {
		if n, cerr := ep.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		return af.consume(a, i)
	})
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s status --account <管理员账号> [--json]\n", e.binName)
		return exitcode.OK
	}
	in, err := ep.toTargetInput(ioinput.NewSession(e.stdin))
	if err != nil {
		return e.fail(err)
	}
	cli, _, err := e.resolveAuthClient(in, af)
	if err != nil {
		return e.fail(err)
	}
	defer cli.Close()
	ov, err := cli.AdminOverview(context.Background())
	if err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(ov)
	}
	_, _ = fmt.Fprintf(e.stdout, "%s %s (%s) key=%s\n站点: %s | 自助注册=%v | 单条上限=%d\n账号=%d(管理员=%d) 群聊=%d 消息=%d 私信=%d 板块=%d 帖子=%d 评论=%d 信箱=%d 活跃会话=%d\n",
		ov.Service, ov.Version, ov.Listen, ov.KeyMasked,
		ov.Settings.SiteName, ov.Settings.AllowSelfRegister, ov.Settings.MaxMessageLength,
		ov.AccountCount, ov.AdminCount, ov.GroupCount, ov.MessageCount, ov.DMCount,
		ov.BoardCount, ov.PostCount, ov.CommentCount, ov.InboxCount, ov.ActiveSessions)
	return exitcode.OK
}

func (e *envCtx) cmdAdminSettings(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		_, _ = fmt.Fprintf(e.stdout, "用法:\n  %s settings get --account <管理员账号>\n  %s settings set --account <管理员账号> [--site-name <名>] [--allow-self-register true|false] [--max-message-len <N>]\n", e.binName, e.binName)
		return exitcode.OK
	}
	switch args[0] {
	case "get":
		var ep endpointFlags
		var af accountFlag
		_, showHelp, err := e.scanFlags(args[1:], false, func(a []string, i int) (int, error) {
			if n, cerr := ep.consume(a, i); n > 0 || cerr != nil {
				return n, cerr
			}
			return af.consume(a, i)
		})
		if err != nil {
			return e.fail(err)
		}
		if showHelp {
			_, _ = fmt.Fprintf(e.stdout, "用法: %s settings get --account <管理员账号>\n", e.binName)
			return exitcode.OK
		}
		in, err := ep.toTargetInput(ioinput.NewSession(e.stdin))
		if err != nil {
			return e.fail(err)
		}
		cli, _, err := e.resolveAuthClient(in, af)
		if err != nil {
			return e.fail(err)
		}
		defer cli.Close()
		st, err := cli.AdminGetSettings(context.Background())
		if err != nil {
			return e.fail(err)
		}
		if e.opts.asJSON {
			return e.okJSON(st)
		}
		_, _ = fmt.Fprintf(e.stdout, "站点=%s | 自助注册=%v | 单条上限=%d\n", st.SiteName, st.AllowSelfRegister, st.MaxMessageLength)
		return exitcode.OK
	case "set":
		return e.cmdAdminSettingsSet(args[1:])
	default:
		return e.fail(exitcode.InvalidArg("未知 settings 子命令：" + args[0]))
	}
}

func (e *envCtx) cmdAdminSettingsSet(args []string) int {
	var ep endpointFlags
	var af accountFlag
	var siteSet, allowSet, maxSet bool
	var siteName string
	var allowReg bool
	var maxLen int
	_, showHelp, err := e.scanFlags(args, false, func(a []string, i int) (int, error) {
		if n, cerr := ep.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if n, cerr := af.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if v, n, cerr := parseStrictValueFlag(a, i, "--site-name", true); n > 0 || cerr != nil {
			siteSet, siteName = true, v
			return n, cerr
		}
		if b, m, cerr := parseBoolFlag(a[i], "--allow-self-register"); m {
			allowSet, allowReg = true, b
			return 1, cerr
		}
		if v, n, cerr := parsePositiveIntFlag(a, i, "--max-message-len"); n > 0 || cerr != nil {
			maxSet, maxLen = true, v
			return n, cerr
		}
		return 0, nil
	})
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s settings set --account <管理员账号> [--site-name <名>] [--allow-self-register=true|false] [--max-message-len <N>]\n", e.binName)
		return exitcode.OK
	}
	if !siteSet && !allowSet && !maxSet {
		return e.fail(exitcode.InvalidArg("请至少指定一项待修改配置"))
	}
	in, err := ep.toTargetInput(ioinput.NewSession(e.stdin))
	if err != nil {
		return e.fail(err)
	}
	cli, _, err := e.resolveAuthClient(in, af)
	if err != nil {
		return e.fail(err)
	}
	defer cli.Close()
	var req protocol.UpdateSettingsRequest
	if siteSet {
		req.SiteName = &siteName
	}
	if allowSet {
		req.AllowSelfRegister = &allowReg
	}
	if maxSet {
		req.MaxMessageLength = &maxLen
	}
	updated, err := cli.AdminUpdateSettings(context.Background(), req)
	if err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(updated)
	}
	_, _ = fmt.Fprintf(e.stdout, "已更新配置：站点=%s | 自助注册=%v | 单条上限=%d\n", updated.SiteName, updated.AllowSelfRegister, updated.MaxMessageLength)
	return exitcode.OK
}

func (e *envCtx) cmdAdminKey(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s key rotate --account <管理员账号> [--dry-run] [--json]\n", e.binName)
		return exitcode.OK
	}
	if args[0] != "rotate" {
		return e.fail(exitcode.InvalidArg("未知 key 子命令：" + args[0]))
	}
	var ep endpointFlags
	var af accountFlag
	var wf writeFlags
	_, showHelp, err := e.scanFlags(args[1:], false, func(a []string, i int) (int, error) {
		if n, cerr := ep.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if n, cerr := af.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		return wf.consume(a, i, "")
	})
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s key rotate --account <管理员账号> [--dry-run] [--json]\n", e.binName)
		return exitcode.OK
	}
	in, err := ep.toTargetInput(ioinput.NewSession(e.stdin))
	if err != nil {
		return e.fail(err)
	}
	cli, _, err := e.resolveAuthClient(in, af)
	if err != nil {
		return e.fail(err)
	}
	defer cli.Close()
	resp, err := cli.AdminRotateKey(context.Background(), wf.dryRun)
	if err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(resp)
	}
	if resp.DryRun {
		_, _ = fmt.Fprintf(e.stdout, "[预演] 将轮换服务端接入密钥（预览尾号：%s）\n", resp.KeyMasked)
		return exitcode.OK
	}
	_, _ = fmt.Fprintf(e.stdout, "已轮换服务端接入密钥（请妥善保存，旧密钥已立即失效）：\n%s\n", resp.NewKey)
	return exitcode.OK
}

func (e *envCtx) cmdAdminAccount(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		_, _ = fmt.Fprintf(e.stdout, `用法:
  %s account list         --account <管理员账号>
  %s account create-admin --account <管理员账号> --username <新管理员> (--password <密码> | --password-file <路径|->) [--display-name <昵称>] [--bio <简介>]
  %s account disable      --account <管理员账号> --target <目标账号>
  %s account enable       --account <管理员账号> --target <目标账号>
  %s account delete       --account <管理员账号> --target <目标账号>
`, e.binName, e.binName, e.binName, e.binName, e.binName)
		return exitcode.OK
	}
	switch args[0] {
	case "list":
		return e.cmdAdminAccountList(args[1:])
	case "create-admin":
		return e.cmdAdminAccountCreateAdmin(args[1:])
	case "disable":
		return e.cmdAdminAccountSetStatus(args[1:], protocol.AccountStatusDisabled)
	case "enable":
		return e.cmdAdminAccountSetStatus(args[1:], protocol.AccountStatusActive)
	case "delete":
		return e.cmdAdminAccountDelete(args[1:])
	default:
		return e.fail(exitcode.InvalidArg("未知 account 子命令：" + args[0]))
	}
}

func (e *envCtx) cmdAdminAccountList(args []string) int {
	var ep endpointFlags
	var af accountFlag
	_, showHelp, err := e.scanFlags(args, false, func(a []string, i int) (int, error) {
		if n, cerr := ep.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		return af.consume(a, i)
	})
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s account list --account <管理员账号>\n", e.binName)
		return exitcode.OK
	}
	in, err := ep.toTargetInput(ioinput.NewSession(e.stdin))
	if err != nil {
		return e.fail(err)
	}
	cli, _, err := e.resolveAuthClient(in, af)
	if err != nil {
		return e.fail(err)
	}
	defer cli.Close()
	list, err := cli.AdminListAccounts(context.Background())
	if err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(list)
	}
	for _, a := range list {
		_, _ = fmt.Fprintf(e.stdout, "%-16s role=%-5s status=%-8s name=%s\n", a.Username, a.Role, a.Status, a.DisplayName)
	}
	return exitcode.OK
}

func (e *envCtx) cmdAdminAccountCreateAdmin(args []string) int {
	var ep endpointFlags
	var af accountFlag
	var username, displayName, bio string
	passFlag := textOptionFlags{name: "password"}
	_, showHelp, err := e.scanFlags(args, false, func(a []string, i int) (int, error) {
		if n, cerr := ep.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if n, cerr := af.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if n, cerr := passFlag.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if v, n, cerr := parseStrictValueFlag(a, i, "--username", false); n > 0 || cerr != nil {
			username = v
			return n, cerr
		}
		if v, n, cerr := parseStrictValueFlag(a, i, "--display-name", true); n > 0 || cerr != nil {
			displayName = v
			return n, cerr
		}
		if v, n, cerr := parseStrictValueFlag(a, i, "--bio", true); n > 0 || cerr != nil {
			bio = v
			return n, cerr
		}
		return 0, nil
	})
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s account create-admin --account <管理员账号> --username <新管理员> (--password <密码> | --password-file <路径|->)\n", e.binName)
		return exitcode.OK
	}
	sess := ioinput.NewSession(e.stdin)
	in, err := ep.toTargetInput(sess)
	if err != nil {
		return e.fail(err)
	}
	password, ok, err := passFlag.read(sess)
	if err != nil {
		return e.fail(err)
	}
	if !ok {
		return e.fail(exitcode.InvalidArg("必须提供 --password 或 --password-file"))
	}
	cli, _, err := e.resolveAuthClient(in, af)
	if err != nil {
		return e.fail(err)
	}
	defer cli.Close()
	acc, err := cli.AdminCreateAdminAccount(context.Background(), protocol.CreateAdminAccountRequest{
		Username:    username,
		Password:    password,
		DisplayName: displayName,
		Bio:         bio,
	})
	if err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(acc)
	}
	_, _ = fmt.Fprintf(e.stdout, "已创建管理员账号：%s (id=%s)\n", acc.Username, acc.ID)
	return exitcode.OK
}

func (e *envCtx) cmdAdminAccountSetStatus(args []string, status string) int {
	var ep endpointFlags
	var af accountFlag
	var target string
	_, showHelp, err := e.scanFlags(args, false, func(a []string, i int) (int, error) {
		if n, cerr := ep.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if n, cerr := af.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if v, n, cerr := parseStrictValueFlag(a, i, "--target", false); n > 0 || cerr != nil {
			target = v
			return n, cerr
		}
		return 0, nil
	})
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s account disable|enable --account <管理员账号> --target <目标账号>\n", e.binName)
		return exitcode.OK
	}
	if strings.TrimSpace(target) == "" {
		return e.fail(exitcode.InvalidArg("必须提供 --target"))
	}
	in, err := ep.toTargetInput(ioinput.NewSession(e.stdin))
	if err != nil {
		return e.fail(err)
	}
	cli, _, err := e.resolveAuthClient(in, af)
	if err != nil {
		return e.fail(err)
	}
	defer cli.Close()
	acc, err := cli.AdminSetAccountStatus(context.Background(), target, status)
	if err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(acc)
	}
	_, _ = fmt.Fprintf(e.stdout, "账号 %s 状态已更新为 %s\n", acc.Username, acc.Status)
	return exitcode.OK
}

func (e *envCtx) cmdAdminAccountDelete(args []string) int {
	var ep endpointFlags
	var af accountFlag
	var target string
	_, showHelp, err := e.scanFlags(args, false, func(a []string, i int) (int, error) {
		if n, cerr := ep.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if n, cerr := af.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if v, n, cerr := parseStrictValueFlag(a, i, "--target", false); n > 0 || cerr != nil {
			target = v
			return n, cerr
		}
		return 0, nil
	})
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s account delete --account <管理员账号> --target <目标账号>\n", e.binName)
		return exitcode.OK
	}
	if strings.TrimSpace(target) == "" {
		return e.fail(exitcode.InvalidArg("必须提供 --target"))
	}
	in, err := ep.toTargetInput(ioinput.NewSession(e.stdin))
	if err != nil {
		return e.fail(err)
	}
	cli, _, err := e.resolveAuthClient(in, af)
	if err != nil {
		return e.fail(err)
	}
	defer cli.Close()
	if err := cli.AdminDeleteAccount(context.Background(), target); err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(map[string]any{"deleted": target})
	}
	_, _ = fmt.Fprintf(e.stdout, "已删除账号：%s\n", target)
	return exitcode.OK
}
