package cli

import (
	"context"
	"fmt"

	"eucli-link/internal/exitcode"
	"eucli-link/internal/ioinput"
	"eucli-link/internal/protocol"
)

func (e *envCtx) cmdUserInbox(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		_, _ = fmt.Fprintf(e.stdout, `用法:
  %s inbox list --account <u> [--unread-only] [--limit <N>]
  %s inbox read --account <u> (--event <事件ID> | --all)
`, e.binName, e.binName)
		return exitcode.OK
	}
	switch args[0] {
	case "list":
		return e.cmdUserInboxList(args[1:])
	case "read":
		return e.cmdUserInboxRead(args[1:])
	default:
		return e.fail(exitcode.InvalidArg("未知 inbox 子命令：" + args[0]))
	}
}

func (e *envCtx) cmdUserInboxList(args []string) int {
	var ep endpointFlags
	var af accountFlag
	var unreadOnly bool
	var limit int
	_, showHelp, err := e.scanFlags(args, false, func(a []string, i int) (int, error) {
		if n, cerr := ep.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if n, cerr := af.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if b, m, cerr := parseBoolFlag(a[i], "--unread-only"); m {
			unreadOnly = b
			return 1, cerr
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
		_, _ = fmt.Fprintf(e.stdout, "用法: %s inbox list --account <u> [--unread-only] [--limit <N>]\n", e.binName)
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
	events, err := cli.ListInbox(context.Background(), unreadOnly, limit)
	if err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(events)
	}
	if len(events) == 0 {
		_, _ = fmt.Fprintln(e.stdout, "暂无提醒事件")
		return exitcode.OK
	}
	for _, ev := range events {
		state := "未读"
		if ev.ReadAt != nil {
			state = "已读"
		}
		_, _ = fmt.Fprintf(e.stdout, "[%s] %-14s %-20s %s\n", state, ev.Type, ev.ID, ev.Summary)
	}
	return exitcode.OK
}

func (e *envCtx) cmdUserInboxRead(args []string) int {
	var ep endpointFlags
	var af accountFlag
	var eventID string
	var all bool
	_, showHelp, err := e.scanFlags(args, false, func(a []string, i int) (int, error) {
		if n, cerr := ep.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if n, cerr := af.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if b, m, cerr := parseBoolFlag(a[i], "--all"); m {
			all = b
			return 1, cerr
		}
		if v, n, cerr := parseStrictValueFlag(a, i, "--event", false); n > 0 || cerr != nil {
			eventID = v
			return n, cerr
		}
		return 0, nil
	})
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s inbox read --account <u> (--event <事件ID> | --all)\n", e.binName)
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
	resp, err := cli.MarkInboxRead(context.Background(), protocol.MarkInboxReadRequest{EventID: eventID, All: all})
	if err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(resp)
	}
	_, _ = fmt.Fprintf(e.stdout, "已标记 %d 条提醒为已读\n", resp.MarkedCount)
	return exitcode.OK
}
