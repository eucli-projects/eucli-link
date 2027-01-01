package cli

import (
	"context"
	"fmt"
	"strings"

	"eucli-link/internal/exitcode"
	"eucli-link/internal/ioinput"
	"eucli-link/internal/protocol"
)

func (e *envCtx) cmdAdminLogin(args []string) int {
	var ep endpointFlags
	var username string
	passFlag := textOptionFlags{name: "password"}
	_, showHelp, err := e.scanFlags(args, false, func(a []string, i int) (int, error) {
		if n, cerr := ep.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if n, cerr := passFlag.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if v, n, cerr := parseStrictValueFlag(a, i, "--username", false); n > 0 || cerr != nil {
			username = v
			return n, cerr
		}
		return 0, nil
	})
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s login --username <管理员账号> (--password <密码> | --password-file <路径|->)\n", e.binName)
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
	password, ok, err := passFlag.read(sess)
	if err != nil {
		return e.fail(err)
	}
	if !ok || strings.TrimSpace(password) == "" {
		return e.fail(exitcode.InvalidArg("必须提供 --password 或 --password-file"))
	}
	cli, _, _, err := e.resolveClient(in)
	if err != nil {
		return e.fail(err)
	}
	defer cli.Close()
	resp, err := cli.AdminLogin(context.Background(), protocol.AdminLoginRequest{
		Username: username,
		Password: password,
	})
	if err != nil {
		return e.fail(err)
	}
	_, st, err := e.resolveStore()
	if err != nil {
		return e.fail(err)
	}
	if _, err := st.UpsertAccount(resp.Account.Username, resp.Account.ID, resp.SessionToken, resp.Account.Role); err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(map[string]any{"account": resp.Account, "loggedIn": true})
	}
	_, _ = fmt.Fprintf(e.stdout, "管理员 %s (%s) 登录成功（已并入多账号会话池）\n", resp.Account.Username, resp.Account.DisplayName)
	return exitcode.OK
}

func (e *envCtx) cmdAdminLogout(args []string) int {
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
		_, _ = fmt.Fprintf(e.stdout, "用法: %s logout --account <管理员账号>\n", e.binName)
		return exitcode.OK
	}
	in, err := ep.toTargetInput(ioinput.NewSession(e.stdin))
	if err != nil {
		return e.fail(err)
	}
	cli, accSess, err := e.resolveAuthClient(in, af)
	if err != nil {
		return e.fail(err)
	}
	defer cli.Close()
	if err := cli.Logout(context.Background()); err != nil {
		return e.fail(err)
	}
	_, st, err := e.resolveStore()
	if err != nil {
		return e.fail(err)
	}
	if _, err := st.RemoveAccount(accSess.Username); err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(map[string]any{"loggedOut": accSess.Username})
	}
	_, _ = fmt.Fprintf(e.stdout, "已登出管理员账号：%s\n", accSess.Username)
	return exitcode.OK
}

func (e *envCtx) cmdAdminSessions(args []string) int {
	_, showHelp, err := e.scanFlags(args, false, nil)
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s sessions [--json]\n", e.binName)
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
	sessions := cfg.MaskedAccounts()
	if e.opts.asJSON {
		return e.okJSON(sessions)
	}
	if len(sessions) == 0 {
		_, _ = fmt.Fprintln(e.stdout, "当前无已登录管理员会话")
		return exitcode.OK
	}
	for _, s := range sessions {
		_, _ = fmt.Fprintf(e.stdout, "%-16s role=%-6s id=%-22s token=%s\n", s.Username, s.Role, s.AccountID, s.TokenMasked)
	}
	return exitcode.OK
}
