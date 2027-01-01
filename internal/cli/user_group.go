package cli

import (
	"context"
	"fmt"
	"strings"

	"eucli-link/internal/exitcode"
	"eucli-link/internal/ioinput"
	"eucli-link/internal/protocol"
)

func (e *envCtx) cmdUserGroup(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		_, _ = fmt.Fprintf(e.stdout, `用法:
  %s group create   --account <u> --name <名> [--visibility public|private] [--description <描述>]
  %s group list     --account <u> [--scope all|joined|public]
  %s group join     --account <u> --group <群ID>
  %s group invite   --account <u> --group <群ID> --target <目标账号>
  %s group leave    --account <u> --group <群ID>
  %s group members  --account <u> --group <群ID>
  %s group send     --account <u> --group <群ID> (--content <文本> | --content-file <路径|->) [--mention u1,u2]
  %s group messages --account <u> --group <群ID> [--after <seq>] [--limit <N>]
`, e.binName, e.binName, e.binName, e.binName, e.binName, e.binName, e.binName, e.binName)
		return exitcode.OK
	}
	switch args[0] {
	case "create":
		return e.cmdUserGroupCreate(args[1:])
	case "list":
		return e.cmdUserGroupList(args[1:])
	case "join":
		return e.cmdUserGroupJoin(args[1:])
	case "invite":
		return e.cmdUserGroupInvite(args[1:])
	case "leave":
		return e.cmdUserGroupLeave(args[1:])
	case "members":
		return e.cmdUserGroupMembers(args[1:])
	case "send":
		return e.cmdUserGroupSend(args[1:])
	case "messages":
		return e.cmdUserGroupMessages(args[1:])
	default:
		return e.fail(exitcode.InvalidArg("未知 group 子命令：" + args[0]))
	}
}

func (e *envCtx) cmdUserGroupCreate(args []string) int {
	var ep endpointFlags
	var af accountFlag
	var name, desc, vis string
	_, showHelp, err := e.scanFlags(args, false, func(a []string, i int) (int, error) {
		if n, cerr := ep.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if n, cerr := af.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if v, n, cerr := parseStrictValueFlag(a, i, "--name", true); n > 0 || cerr != nil {
			name = v
			return n, cerr
		}
		if v, n, cerr := parseStrictValueFlag(a, i, "--description", true); n > 0 || cerr != nil {
			desc = v
			return n, cerr
		}
		if v, n, cerr := parseStrictValueFlag(a, i, "--visibility", false); n > 0 || cerr != nil {
			vis = v
			return n, cerr
		}
		return 0, nil
	})
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s group create --account <u> --name <名> [--visibility public|private] [--description <描述>]\n", e.binName)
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
	grp, err := cli.CreateGroup(context.Background(), protocol.CreateGroupRequest{
		Name:        name,
		Description: desc,
		Visibility:  vis,
	})
	if err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(grp)
	}
	_, _ = fmt.Fprintf(e.stdout, "已创建群聊：%s (id=%s, visibility=%s)\n", grp.Name, grp.ID, grp.Visibility)
	return exitcode.OK
}

func (e *envCtx) cmdUserGroupList(args []string) int {
	var ep endpointFlags
	var af accountFlag
	var scope string
	_, showHelp, err := e.scanFlags(args, false, func(a []string, i int) (int, error) {
		if n, cerr := ep.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if n, cerr := af.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if v, n, cerr := parseStrictValueFlag(a, i, "--scope", false); n > 0 || cerr != nil {
			scope = v
			return n, cerr
		}
		return 0, nil
	})
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s group list --account <u> [--scope all|joined|public]\n", e.binName)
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
	groups, err := cli.ListGroups(context.Background(), scope)
	if err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(groups)
	}
	for _, g := range groups {
		_, _ = fmt.Fprintf(e.stdout, "%-20s %-18s vis=%-7s members=%-3d msgs=%-4d joined=%v\n", g.ID, g.Name, g.Visibility, g.MemberCount, g.MessageCount, g.Joined)
	}
	return exitcode.OK
}

func (e *envCtx) cmdUserGroupJoin(args []string) int {
	var ep endpointFlags
	var af accountFlag
	var groupID string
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
		return 0, nil
	})
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s group join --account <u> --group <群ID>\n", e.binName)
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
	grp, err := cli.JoinGroup(context.Background(), groupID)
	if err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(grp)
	}
	_, _ = fmt.Fprintf(e.stdout, "已加入群聊：%s (%s)\n", grp.Name, grp.ID)
	return exitcode.OK
}

func (e *envCtx) cmdUserGroupInvite(args []string) int {
	var ep endpointFlags
	var af accountFlag
	var groupID, target string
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
		_, _ = fmt.Fprintf(e.stdout, "用法: %s group invite --account <u> --group <群ID> --target <目标账号>\n", e.binName)
		return exitcode.OK
	}
	if strings.TrimSpace(groupID) == "" || strings.TrimSpace(target) == "" {
		return e.fail(exitcode.InvalidArg("必须同时提供 --group 与 --target"))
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
	member, err := cli.InviteGroupMember(context.Background(), groupID, target)
	if err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(member)
	}
	_, _ = fmt.Fprintf(e.stdout, "已邀请 %s 加入群聊 %s\n", member.Username, groupID)
	return exitcode.OK
}

func (e *envCtx) cmdUserGroupLeave(args []string) int {
	var ep endpointFlags
	var af accountFlag
	var groupID string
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
		return 0, nil
	})
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s group leave --account <u> --group <群ID>\n", e.binName)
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
	if err := cli.LeaveGroup(context.Background(), groupID); err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(map[string]any{"left": groupID})
	}
	_, _ = fmt.Fprintf(e.stdout, "已退出群聊：%s\n", groupID)
	return exitcode.OK
}

func (e *envCtx) cmdUserGroupMembers(args []string) int {
	var ep endpointFlags
	var af accountFlag
	var groupID string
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
		return 0, nil
	})
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s group members --account <u> --group <群ID>\n", e.binName)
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
	members, err := cli.ListGroupMembers(context.Background(), groupID)
	if err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(members)
	}
	for _, m := range members {
		_, _ = fmt.Fprintf(e.stdout, "%-16s %-16s role=%s\n", m.Username, m.DisplayName, m.Role)
	}
	return exitcode.OK
}

func (e *envCtx) cmdUserGroupSend(args []string) int {
	var ep endpointFlags
	var af accountFlag
	var groupID, mentionRaw string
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
		if v, n, cerr := parseStrictValueFlag(a, i, "--group", false); n > 0 || cerr != nil {
			groupID = v
			return n, cerr
		}
		if v, n, cerr := parseStrictValueFlag(a, i, "--mention", false); n > 0 || cerr != nil {
			mentionRaw = v
			return n, cerr
		}
		return 0, nil
	})
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s group send --account <u> --group <群ID> (--content <文本> | --content-file <路径|->) [--mention u1,u2]\n", e.binName)
		return exitcode.OK
	}
	if strings.TrimSpace(groupID) == "" {
		return e.fail(exitcode.InvalidArg("必须提供 --group"))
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
	var mentions []string
	if strings.TrimSpace(mentionRaw) != "" {
		for _, part := range strings.Split(mentionRaw, ",") {
			if p := strings.TrimSpace(part); p != "" {
				mentions = append(mentions, p)
			}
		}
	}
	cli, _, err := e.resolveAuthClient(in, af)
	if err != nil {
		return e.fail(err)
	}
	defer cli.Close()
	msg, err := cli.SendGroupMessage(context.Background(), groupID, protocol.SendGroupMessageRequest{
		Content:  content,
		Mentions: mentions,
	})
	if err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(msg)
	}
	_, _ = fmt.Fprintf(e.stdout, "已发送群消息：%s (seq=%d)\n", msg.ID, msg.Seq)
	return exitcode.OK
}

func (e *envCtx) cmdUserGroupMessages(args []string) int {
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
		_, _ = fmt.Fprintf(e.stdout, "用法: %s group messages --account <u> --group <群ID> [--after <seq>] [--limit <N>]\n", e.binName)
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
	msgs, err := cli.ListGroupMessages(context.Background(), groupID, afterSeq, limit)
	if err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(msgs)
	}
	for _, m := range msgs {
		_, _ = fmt.Fprintf(e.stdout, "[#%d] %s (%s): %s\n", m.Seq, m.SenderUsername, m.SenderDisplayName, m.Content)
	}
	return exitcode.OK
}
