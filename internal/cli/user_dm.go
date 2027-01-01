package cli

import (
	"context"
	"fmt"
	"strings"

	"eucli-link/internal/exitcode"
	"eucli-link/internal/ioinput"
	"eucli-link/internal/protocol"
)

func (e *envCtx) cmdUserDM(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		_, _ = fmt.Fprintf(e.stdout, `用法:
  %s dm send --account <u> --to <对方账号> (--content <文本> | --content-file <路径|->)
  %s dm list --account <u>
  %s dm read --account <u> --with <对方账号> [--after <seq>] [--limit <N>]
`, e.binName, e.binName, e.binName)
		return exitcode.OK
	}
	switch args[0] {
	case "send":
		return e.cmdUserDMSend(args[1:])
	case "list":
		return e.cmdUserDMList(args[1:])
	case "read":
		return e.cmdUserDMRead(args[1:])
	default:
		return e.fail(exitcode.InvalidArg("未知 dm 子命令：" + args[0]))
	}
}

func (e *envCtx) cmdUserDMSend(args []string) int {
	var ep endpointFlags
	var af accountFlag
	var toUser string
	contentFlag := textOptionFlags{name: "content"}
	_, showHelp, err := e.scanFlags(args, false, func(a []string, i int) (int, error) {
		if n, cerr := ep.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if n, cerr := af.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if n, cerr := contentFlag.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if v, n, cerr := parseStrictValueFlag(a, i, "--to", false); n > 0 || cerr != nil {
			toUser = v
			return n, cerr
		}
		return 0, nil
	})
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s dm send --account <u> --to <对方账号> (--content <文本> | --content-file <路径|->)\n", e.binName)
		return exitcode.OK
	}
	if strings.TrimSpace(toUser) == "" {
		return e.fail(exitcode.InvalidArg("必须提供 --to"))
	}
	sess := ioinput.NewSession(e.stdin)
	in, err := ep.toTargetInput(sess)
	if err != nil {
		return e.fail(err)
	}
	content, ok, err := contentFlag.read(sess)
	if err != nil {
		return e.fail(err)
	}
	if !ok {
		return e.fail(exitcode.InvalidArg("必须提供 --content 或 --content-file"))
	}
	cli, _, err := e.resolveAuthClient(in, af)
	if err != nil {
		return e.fail(err)
	}
	defer cli.Close()
	dm, err := cli.SendDM(context.Background(), protocol.SendDMRequest{
		ToUsername: toUser,
		Content:    content,
	})
	if err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(dm)
	}
	_, _ = fmt.Fprintf(e.stdout, "已发送私信给 %s：%s (seq=%d)\n", dm.ToUsername, dm.ID, dm.Seq)
	return exitcode.OK
}

func (e *envCtx) cmdUserDMList(args []string) int {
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
		_, _ = fmt.Fprintf(e.stdout, "用法: %s dm list --account <u>\n", e.binName)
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
	convs, err := cli.ListDMConversations(context.Background())
	if err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(convs)
	}
	for _, c := range convs {
		_, _ = fmt.Fprintf(e.stdout, "%-16s msgs=%-4d last=%s\n", c.PeerUsername, c.MessageCount, c.LastMessage)
	}
	return exitcode.OK
}

func (e *envCtx) cmdUserDMRead(args []string) int {
	var ep endpointFlags
	var af accountFlag
	var peer string
	var afterSeq int64
	var limit int
	_, showHelp, err := e.scanFlags(args, false, func(a []string, i int) (int, error) {
		if n, cerr := ep.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if n, cerr := af.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if v, n, cerr := parseStrictValueFlag(a, i, "--with", false); n > 0 || cerr != nil {
			peer = v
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
		_, _ = fmt.Fprintf(e.stdout, "用法: %s dm read --account <u> --with <对方账号> [--after <seq>] [--limit <N>]\n", e.binName)
		return exitcode.OK
	}
	if strings.TrimSpace(peer) == "" {
		return e.fail(exitcode.InvalidArg("必须提供 --with"))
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
	msgs, err := cli.ReadDMs(context.Background(), peer, afterSeq, limit)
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
