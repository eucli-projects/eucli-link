package cli

import (
	"context"
	"fmt"
	"strings"

	"eucli-link/internal/exitcode"
	"eucli-link/internal/ioinput"
	"eucli-link/internal/protocol"
)

func (e *envCtx) cmdUserAccount(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		_, _ = fmt.Fprintf(e.stdout, `用法:
  %s account register --username <账号名> [--display-name <昵称>] [--bio <简介>] [--no-save]
  %s account list
  %s account remove <账号名>
  %s account profile --account <账号名> [--display-name <昵称>] [--bio <简介>]
  %s account directory --account <账号名>
`, e.binName, e.binName, e.binName, e.binName, e.binName)
		return exitcode.OK
	}
	switch args[0] {
	case "register":
		return e.cmdUserAccountRegister(args[1:])
	case "list":
		return e.cmdUserAccountList(args[1:])
	case "remove":
		return e.cmdUserAccountRemove(args[1:])
	case "profile":
		return e.cmdUserAccountProfile(args[1:])
	case "directory":
		return e.cmdUserAccountDirectory(args[1:])
	default:
		return e.fail(exitcode.InvalidArg("未知 account 子命令：" + args[0]))
	}
}

func (e *envCtx) cmdUserAccountRegister(args []string) int {
	var ep endpointFlags
	var username, displayName, bio string
	var noSave bool
	_, showHelp, err := e.scanFlags(args, false, func(a []string, i int) (int, error) {
		if n, cerr := ep.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if b, m, cerr := parseBoolFlag(a[i], "--no-save"); m {
			noSave = b
			return 1, cerr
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
		_, _ = fmt.Fprintf(e.stdout, "用法: %s account register --username <账号名> [--display-name <昵称>] [--bio <简介>] [--no-save]\n", e.binName)
		return exitcode.OK
	}
	if strings.TrimSpace(username) == "" {
		return e.fail(exitcode.InvalidArg("必须提供 --username"))
	}
	sess := ioinput.NewSession(e.stdin)
	in, err := ep.toTargetInput(sess)
	if err != nil {
		return e.fail(err)
	}
	cli, _, _, err := e.resolveClient(in)
	if err != nil {
		return e.fail(err)
	}
	defer cli.Close()
	resp, err := cli.Register(context.Background(), protocol.RegisterRequest{
		Username:    username,
		DisplayName: displayName,
		Bio:         bio,
	})
	if err != nil {
		return e.fail(err)
	}
	if !noSave {
		_, st, serr := e.resolveStore()
		if serr != nil {
			return e.fail(serr)
		}
		if _, uerr := st.UpsertAccount(resp.Account.Username, resp.Account.ID, resp.SessionToken, resp.Account.Role); uerr != nil {
			return e.fail(uerr)
		}
	}
	if e.opts.asJSON {
		return e.okJSON(map[string]any{
			"account": resp.Account,
			"saved":   !noSave,
		})
	}
	_, _ = fmt.Fprintf(e.stdout, "已注册并登录账号：%s (%s, id=%s)\n", resp.Account.Username, resp.Account.DisplayName, resp.Account.ID)
	return exitcode.OK
}

func (e *envCtx) cmdUserAccountList(args []string) int {
	_, showHelp, err := e.scanFlags(args, false, nil)
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s account list [--json]\n", e.binName)
		return exitcode.OK
	}
	_, st, err := e.resolveStore()
	if err != nil {
		return e.fail(err)
	}
	cfg, err := st.Load()
	if err != nil {
		return e.fail(err)
	}
	accounts := cfg.MaskedAccounts()
	if e.opts.asJSON {
		return e.okJSON(accounts)
	}
	if len(accounts) == 0 {
		_, _ = fmt.Fprintln(e.stdout, "本地尚未保存任何账号")
		return exitcode.OK
	}
	for _, a := range accounts {
		_, _ = fmt.Fprintf(e.stdout, "%-16s role=%-6s id=%-22s token=%s\n", a.Username, a.Role, a.AccountID, a.TokenMasked)
	}
	return exitcode.OK
}

func (e *envCtx) cmdUserAccountRemove(args []string) int {
	pos, showHelp, err := e.scanFlags(args, true, nil)
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s account remove <账号名>\n", e.binName)
		return exitcode.OK
	}
	if len(pos) != 1 {
		return e.fail(exitcode.InvalidArg("account remove 需要且仅需 1 个账号名参数"))
	}
	_, st, err := e.resolveStore()
	if err != nil {
		return e.fail(err)
	}
	if _, err := st.RemoveAccount(pos[0]); err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(map[string]any{"removed": pos[0]})
	}
	_, _ = fmt.Fprintf(e.stdout, "已从本地移除账号会话：%s\n", pos[0])
	return exitcode.OK
}

func (e *envCtx) cmdUserAccountProfile(args []string) int {
	var ep endpointFlags
	var af accountFlag
	var displaySet, bioSet bool
	var displayVal, bioVal string
	_, showHelp, err := e.scanFlags(args, false, func(a []string, i int) (int, error) {
		if n, cerr := ep.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if n, cerr := af.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if v, n, cerr := parseStrictValueFlag(a, i, "--display-name", true); n > 0 || cerr != nil {
			displaySet, displayVal = true, v
			return n, cerr
		}
		if v, n, cerr := parseStrictValueFlag(a, i, "--bio", true); n > 0 || cerr != nil {
			bioSet, bioVal = true, v
			return n, cerr
		}
		return 0, nil
	})
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s account profile --account <账号名> [--display-name <昵称>] [--bio <简介>]\n", e.binName)
		return exitcode.OK
	}
	sess := ioinput.NewSession(e.stdin)
	in, err := ep.toTargetInput(sess)
	if err != nil {
		return e.fail(err)
	}
	cli, _, err := e.resolveAuthClient(in, af)
	if err != nil {
		return e.fail(err)
	}
	defer cli.Close()

	var acc protocol.Account
	if !displaySet && !bioSet {
		acc, err = cli.GetMe(context.Background())
	} else {
		var req protocol.UpdateProfileRequest
		if displaySet {
			req.DisplayName = &displayVal
		}
		if bioSet {
			req.Bio = &bioVal
		}
		acc, err = cli.UpdateProfile(context.Background(), req)
	}
	if err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(acc)
	}
	_, _ = fmt.Fprintf(e.stdout, "%s (%s) id=%s role=%s bio=%s\n", acc.Username, acc.DisplayName, acc.ID, acc.Role, acc.Bio)
	return exitcode.OK
}

func (e *envCtx) cmdUserAccountDirectory(args []string) int {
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
		_, _ = fmt.Fprintf(e.stdout, "用法: %s account directory --account <账号名> [--json]\n", e.binName)
		return exitcode.OK
	}
	sess := ioinput.NewSession(e.stdin)
	in, err := ep.toTargetInput(sess)
	if err != nil {
		return e.fail(err)
	}
	cli, _, err := e.resolveAuthClient(in, af)
	if err != nil {
		return e.fail(err)
	}
	defer cli.Close()
	accounts, err := cli.ListDirectory(context.Background())
	if err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(accounts)
	}
	for _, a := range accounts {
		_, _ = fmt.Fprintf(e.stdout, "%-16s %-16s role=%-5s bio=%s\n", a.Username, a.DisplayName, a.Role, a.Bio)
	}
	return exitcode.OK
}
