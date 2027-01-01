package cli

import (
	"context"
	"fmt"
	"strings"

	"eucli-link/internal/exitcode"
	"eucli-link/internal/ioinput"
)

func (e *envCtx) cmdAdminGroup(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		_, _ = fmt.Fprintf(e.stdout, "用法:\n  %s group list --account <管理员账号>\n  %s group messages --account <管理员账号> --group <群ID> [--after <seq>] [--limit <N>]\n  %s group delete --account <管理员账号> --group <群ID>\n", e.binName, e.binName, e.binName)
		return exitcode.OK
	}
	switch args[0] {
	case "list":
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
			_, _ = fmt.Fprintf(e.stdout, "用法: %s group list --account <管理员账号>\n", e.binName)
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
		groups, err := cli.AdminListGroups(context.Background())
		if err != nil {
			return e.fail(err)
		}
		if e.opts.asJSON {
			return e.okJSON(groups)
		}
		for _, g := range groups {
			_, _ = fmt.Fprintf(e.stdout, "%-20s %-18s vis=%-7s members=%-3d msgs=%-4d\n", g.ID, g.Name, g.Visibility, g.MemberCount, g.MessageCount)
		}
		return exitcode.OK
	case "messages":
		return e.cmdAdminGroupMessages(args[1:])
	case "delete":
		return e.cmdAdminDeleteByFlag(args[1:], "--group", "群聊", func(ctx context.Context, id string, c adminDeleteFn) error {
			return c.group(ctx, id)
		})
	default:
		return e.fail(exitcode.InvalidArg("未知 group 子命令：" + args[0]))
	}
}

func (e *envCtx) cmdAdminGroupMessages(args []string) int {
	var ep endpointFlags
	var af accountFlag
	var groupID string
	var afterSeq int64
	var limit int
	_, showHelp, err := e.scanFlags(args, false, func(a []string, i int) (int, error) {
		if n, cerr := ep.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if n, cerr := af.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if v, n, cerr := parseStrictValueFlag(a, i, "--group", false); n > 0 || cerr != nil {
			groupID = v
			return n, cerr
		}
		if v, n, cerr := parseNonNegativeInt64Flag(a, i, "--after"); n > 0 || cerr != nil {
			if v != nil {
				afterSeq = *v
			}
			return n, cerr
		}
		if v, n, cerr := parsePositiveIntFlag(a, i, "--limit"); n > 0 || cerr != nil {
			limit = v
			return n, cerr
		}
		return 0, nil
	})
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s group messages --account <管理员账号> --group <群ID> [--after <seq>] [--limit <N>]\n", e.binName)
		return exitcode.OK
	}
	if strings.TrimSpace(groupID) == "" {
		return e.fail(exitcode.InvalidArg("必须提供 --group"))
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
	msgs, err := cli.AdminListGroupMessages(context.Background(), groupID, afterSeq, limit)
	if err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(msgs)
	}
	for _, m := range msgs {
		_, _ = fmt.Fprintf(e.stdout, "[#%d] %s: %s\n", m.Seq, m.SenderUsername, m.Content)
	}
	return exitcode.OK
}

func (e *envCtx) cmdAdminDM(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		_, _ = fmt.Fprintf(e.stdout, "用法:\n  %s dm list --account <管理员账号>\n  %s dm read --account <管理员账号> --a <账号A> --b <账号B> [--limit <N>]\n", e.binName, e.binName)
		return exitcode.OK
	}
	switch args[0] {
	case "list":
		return e.cmdAdminDMList(args[1:])
	case "read":
		return e.cmdAdminDMRead(args[1:])
	default:
		return e.fail(exitcode.InvalidArg("未知 dm 子命令：" + args[0]))
	}
}

func (e *envCtx) cmdAdminDMList(args []string) int {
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
		_, _ = fmt.Fprintf(e.stdout, "用法: %s dm list --account <管理员账号>\n", e.binName)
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
	threads, err := cli.AdminListDMThreads(context.Background())
	if err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(threads)
	}
	for _, th := range threads {
		_, _ = fmt.Fprintf(e.stdout, "%s <-> %s msgs=%d last=%s\n", th.AccountAUser, th.AccountBUser, th.MessageCount, th.LastMessage)
	}
	return exitcode.OK
}

func (e *envCtx) cmdAdminDMRead(args []string) int {
	var ep endpointFlags
	var af accountFlag
	var userA, userB string
	var limit int
	_, showHelp, err := e.scanFlags(args, false, func(a []string, i int) (int, error) {
		if n, cerr := ep.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if n, cerr := af.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if v, n, cerr := parseStrictValueFlag(a, i, "--a", false); n > 0 || cerr != nil {
			userA = v
			return n, cerr
		}
		if v, n, cerr := parseStrictValueFlag(a, i, "--b", false); n > 0 || cerr != nil {
			userB = v
			return n, cerr
		}
		if v, n, cerr := parsePositiveIntFlag(a, i, "--limit"); n > 0 || cerr != nil {
			limit = v
			return n, cerr
		}
		return 0, nil
	})
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s dm read --account <管理员账号> --a <账号A> --b <账号B> [--limit <N>]\n", e.binName)
		return exitcode.OK
	}
	if strings.TrimSpace(userA) == "" || strings.TrimSpace(userB) == "" {
		return e.fail(exitcode.InvalidArg("必须同时提供 --a 与 --b"))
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
	msgs, err := cli.AdminReadDMs(context.Background(), userA, userB, limit)
	if err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(msgs)
	}
	for _, m := range msgs {
		_, _ = fmt.Fprintf(e.stdout, "[#%d] %s -> %s: %s\n", m.Seq, m.FromUsername, m.ToUsername, m.Content)
	}
	return exitcode.OK
}

func (e *envCtx) cmdAdminForum(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		_, _ = fmt.Fprintf(e.stdout, "用法:\n  %s forum board list|delete --account <管理员账号> [--board <板块ID>]\n  %s forum post list|delete --account <管理员账号> [--post <帖子ID>]\n  %s forum comment delete --account <管理员账号> --comment <评论ID>\n", e.binName, e.binName, e.binName)
		return exitcode.OK
	}
	switch args[0] {
	case "board":
		if len(args) < 2 {
			return e.fail(exitcode.InvalidArg("请指定 board 子命令（list | delete）"))
		}
		if args[1] == "list" {
			return e.cmdUserForumBoard(args[1:])
		}
		if args[1] == "delete" {
			return e.cmdAdminDeleteByFlag(args[2:], "--board", "板块", func(ctx context.Context, id string, c adminDeleteFn) error {
				return c.board(ctx, id)
			})
		}
		return e.fail(exitcode.InvalidArg("未知 forum board 子命令：" + args[1]))
	case "post":
		if len(args) < 2 {
			return e.fail(exitcode.InvalidArg("请指定 post 子命令（list | read | delete）"))
		}
		if args[1] == "list" || args[1] == "read" {
			return e.cmdUserForumPost(args[1:])
		}
		if args[1] == "delete" {
			return e.cmdAdminDeleteByFlag(args[2:], "--post", "帖子", func(ctx context.Context, id string, c adminDeleteFn) error {
				return c.post(ctx, id)
			})
		}
		return e.fail(exitcode.InvalidArg("未知 forum post 子命令：" + args[1]))
	case "comment":
		if len(args) < 2 || args[1] != "delete" {
			return e.fail(exitcode.InvalidArg("forum comment 仅支持 delete 子命令"))
		}
		return e.cmdAdminDeleteByFlag(args[2:], "--comment", "评论", func(ctx context.Context, id string, c adminDeleteFn) error {
			return c.comment(ctx, id)
		})
	default:
		return e.fail(exitcode.InvalidArg("未知 forum 子命令：" + args[0]))
	}
}

func (e *envCtx) cmdAdminSpeak(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		_, _ = fmt.Fprintf(e.stdout, "用法:\n  %s speak group --account <管理员账号> --group <群ID> (--content <文本> | --content-file <路径|->) [--mention u1,u2]\n  %s speak dm --account <管理员账号> --to <目标账号> (--content <文本> | --content-file <路径|->)\n  %s speak forum <post|comment|reply> ...\n", e.binName, e.binName, e.binName)
		return exitcode.OK
	}
	switch args[0] {
	case "group":
		return e.cmdUserGroupSend(args[1:])
	case "dm":
		return e.cmdUserDMSend(args[1:])
	case "forum":
		return e.cmdUserForum(args[1:])
	default:
		return e.fail(exitcode.InvalidArg("未知 speak 子命令：" + args[0]))
	}
}

type adminDeleteFn struct {
	group   func(context.Context, string) error
	board   func(context.Context, string) error
	post    func(context.Context, string) error
	comment func(context.Context, string) error
}

func (e *envCtx) cmdAdminDeleteByFlag(args []string, flagName, label string, invoke func(context.Context, string, adminDeleteFn) error) int {
	var ep endpointFlags
	var af accountFlag
	var targetID string
	_, showHelp, err := e.scanFlags(args, false, func(a []string, i int) (int, error) {
		if n, cerr := ep.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if n, cerr := af.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if v, n, cerr := parseStrictValueFlag(a, i, flagName, false); n > 0 || cerr != nil {
			targetID = v
			return n, cerr
		}
		return 0, nil
	})
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s ... delete --account <管理员账号> %s <ID>\n", e.binName, flagName)
		return exitcode.OK
	}
	if strings.TrimSpace(targetID) == "" {
		return e.fail(exitcode.InvalidArg("必须提供 " + flagName))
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
	fns := adminDeleteFn{
		group:   cli.AdminDeleteGroup,
		board:   cli.AdminDeleteBoard,
		post:    cli.AdminDeletePost,
		comment: cli.AdminDeleteComment,
	}
	if err := invoke(context.Background(), targetID, fns); err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(map[string]any{"deleted": targetID})
	}
	_, _ = fmt.Fprintf(e.stdout, "已删除%s：%s\n", label, targetID)
	return exitcode.OK
}
