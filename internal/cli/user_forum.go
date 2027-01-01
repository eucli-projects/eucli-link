package cli

import (
	"context"
	"fmt"
	"strings"

	"eucli-link/internal/exitcode"
	"eucli-link/internal/ioinput"
	"eucli-link/internal/protocol"
)

func (e *envCtx) cmdUserForum(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		_, _ = fmt.Fprintf(e.stdout, `用法:
  %s forum board create --account <u> --name <板块名> [--description <描述>]
  %s forum board list   --account <u>
  %s forum post create  --account <u> --board <板块ID> --title <标题> (--content <正文> | --content-file <路径|->)
  %s forum post list    --account <u> [--board <板块ID>] [--limit <N>]
  %s forum post read    --account <u> --post <帖子ID>
  %s forum comment      --account <u> --post <帖子ID> (--content <正文> | --content-file <路径|->)
  %s forum reply        --account <u> --comment <评论ID> (--content <正文> | --content-file <路径|->)
`, e.binName, e.binName, e.binName, e.binName, e.binName, e.binName, e.binName)
		return exitcode.OK
	}
	switch args[0] {
	case "board":
		return e.cmdUserForumBoard(args[1:])
	case "post":
		return e.cmdUserForumPost(args[1:])
	case "comment":
		return e.cmdUserForumComment(args[1:])
	case "reply":
		return e.cmdUserForumReply(args[1:])
	default:
		return e.fail(exitcode.InvalidArg("未知 forum 子命令：" + args[0]))
	}
}

func (e *envCtx) cmdUserForumBoard(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		_, _ = fmt.Fprintf(e.stdout, "用法:\n  %s forum board create --account <u> --name <板块名> [--description <描述>]\n  %s forum board list --account <u>\n", e.binName, e.binName)
		return exitcode.OK
	}
	switch args[0] {
	case "create":
		return e.cmdUserForumBoardCreate(args[1:])
	case "list":
		return e.cmdUserForumBoardList(args[1:])
	default:
		return e.fail(exitcode.InvalidArg("未知 forum board 子命令：" + args[0]))
	}
}

func (e *envCtx) cmdUserForumBoardCreate(args []string) int {
	var ep endpointFlags
	var af accountFlag
	var name, desc string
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
		return 0, nil
	})
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s forum board create --account <u> --name <板块名> [--description <描述>]\n", e.binName)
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
	b, err := cli.CreateBoard(context.Background(), protocol.CreateBoardRequest{Name: name, Description: desc})
	if err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(b)
	}
	_, _ = fmt.Fprintf(e.stdout, "已创建板块：%s (id=%s)\n", b.Name, b.ID)
	return exitcode.OK
}

func (e *envCtx) cmdUserForumBoardList(args []string) int {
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
		_, _ = fmt.Fprintf(e.stdout, "用法: %s forum board list --account <u>\n", e.binName)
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
	boards, err := cli.ListBoards(context.Background())
	if err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(boards)
	}
	for _, b := range boards {
		_, _ = fmt.Fprintf(e.stdout, "%-20s %-18s posts=%-4d by=%s\n", b.ID, b.Name, b.PostCount, b.CreatorUser)
	}
	return exitcode.OK
}

func (e *envCtx) cmdUserForumPost(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		_, _ = fmt.Fprintf(e.stdout, "用法:\n  %s forum post create --account <u> --board <板块ID> --title <标题> (--content <正文> | --content-file <路径|->)\n  %s forum post list --account <u> [--board <板块ID>] [--limit <N>]\n  %s forum post read --account <u> --post <帖子ID>\n", e.binName, e.binName, e.binName)
		return exitcode.OK
	}
	switch args[0] {
	case "create":
		return e.cmdUserForumPostCreate(args[1:])
	case "list":
		return e.cmdUserForumPostList(args[1:])
	case "read":
		return e.cmdUserForumPostRead(args[1:])
	default:
		return e.fail(exitcode.InvalidArg("未知 forum post 子命令：" + args[0]))
	}
}

func (e *envCtx) cmdUserForumPostCreate(args []string) int {
	var ep endpointFlags
	var af accountFlag
	var boardID, title string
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
		if v, n, cerr := parseStrictValueFlag(a, i, "--board", false); n > 0 || cerr != nil {
			boardID = v
			return n, cerr
		}
		if v, n, cerr := parseStrictValueFlag(a, i, "--title", true); n > 0 || cerr != nil {
			title = v
			return n, cerr
		}
		return 0, nil
	})
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s forum post create --account <u> --board <板块ID> --title <标题> (--content <正文> | --content-file <路径|->)\n", e.binName)
		return exitcode.OK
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
	p, err := cli.CreatePost(context.Background(), protocol.CreatePostRequest{BoardID: boardID, Title: title, Content: content})
	if err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(p)
	}
	_, _ = fmt.Fprintf(e.stdout, "已发布帖子：%s (id=%s)\n", p.Title, p.ID)
	return exitcode.OK
}

func (e *envCtx) cmdUserForumPostList(args []string) int {
	var ep endpointFlags
	var af accountFlag
	var boardID string
	var limit int
	_, showHelp, err := e.scanFlags(args, false, func(a []string, i int) (int, error) {
		if n, cerr := ep.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if n, cerr := af.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if v, n, cerr := parseStrictValueFlag(a, i, "--board", false); n > 0 || cerr != nil {
			boardID = v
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
		_, _ = fmt.Fprintf(e.stdout, "用法: %s forum post list --account <u> [--board <板块ID>] [--limit <N>]\n", e.binName)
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
	posts, err := cli.ListPosts(context.Background(), boardID, limit)
	if err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(posts)
	}
	for _, p := range posts {
		_, _ = fmt.Fprintf(e.stdout, "%-20s [%s] %s (by %s, comments=%d)\n", p.ID, p.BoardName, p.Title, p.AuthorUsername, p.CommentCount)
	}
	return exitcode.OK
}

func (e *envCtx) cmdUserForumPostRead(args []string) int {
	var ep endpointFlags
	var af accountFlag
	var postID string
	_, showHelp, err := e.scanFlags(args, false, func(a []string, i int) (int, error) {
		if n, cerr := ep.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if n, cerr := af.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		if v, n, cerr := parseStrictValueFlag(a, i, "--post", false); n > 0 || cerr != nil {
			postID = v
			return n, cerr
		}
		return 0, nil
	})
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s forum post read --account <u> --post <帖子ID>\n", e.binName)
		return exitcode.OK
	}
	if strings.TrimSpace(postID) == "" {
		return e.fail(exitcode.InvalidArg("必须提供 --post"))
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
	detail, err := cli.ReadPost(context.Background(), postID)
	if err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(detail)
	}
	_, _ = fmt.Fprintf(e.stdout, "# %s (%s)\n作者: %s | 板块: %s\n\n%s\n", detail.Post.Title, detail.Post.ID, detail.Post.AuthorUsername, detail.Post.BoardName, detail.Post.Content)
	for _, c := range detail.Comments {
		_, _ = fmt.Fprintf(e.stdout, "\n- [%s] %s: %s\n", c.ID, c.AuthorUsername, c.Content)
		for _, r := range c.Replies {
			_, _ = fmt.Fprintf(e.stdout, "  └─ [%s] %s: %s\n", r.ID, r.AuthorUsername, r.Content)
		}
	}
	return exitcode.OK
}

func (e *envCtx) cmdUserForumComment(args []string) int {
	var ep endpointFlags
	var af accountFlag
	var postID string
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
		if v, n, cerr := parseStrictValueFlag(a, i, "--post", false); n > 0 || cerr != nil {
			postID = v
			return n, cerr
		}
		return 0, nil
	})
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s forum comment --account <u> --post <帖子ID> (--content <正文> | --content-file <路径|->)\n", e.binName)
		return exitcode.OK
	}
	if strings.TrimSpace(postID) == "" {
		return e.fail(exitcode.InvalidArg("必须提供 --post"))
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
	c, err := cli.CreateComment(context.Background(), postID, protocol.CreateCommentRequest{Content: content})
	if err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(c)
	}
	_, _ = fmt.Fprintf(e.stdout, "已发表评论：%s\n", c.ID)
	return exitcode.OK
}

func (e *envCtx) cmdUserForumReply(args []string) int {
	var ep endpointFlags
	var af accountFlag
	var commentID string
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
		if v, n, cerr := parseStrictValueFlag(a, i, "--comment", false); n > 0 || cerr != nil {
			commentID = v
			return n, cerr
		}
		return 0, nil
	})
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s forum reply --account <u> --comment <评论ID> (--content <正文> | --content-file <路径|->)\n", e.binName)
		return exitcode.OK
	}
	if strings.TrimSpace(commentID) == "" {
		return e.fail(exitcode.InvalidArg("必须提供 --comment"))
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
	r, err := cli.CreateReply(context.Background(), commentID, protocol.CreateCommentRequest{Content: content})
	if err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(r)
	}
	_, _ = fmt.Fprintf(e.stdout, "已发表回复：%s\n", r.ID)
	return exitcode.OK
}
