package cli

import (
	"context"
	"fmt"
	"strings"

	"eucli-link/internal/exitcode"
	"eucli-link/internal/guide"
	"eucli-link/internal/identity"
	"eucli-link/internal/ioinput"
)

func (e *envCtx) cmdVersion(args []string, helpFn func()) int {
	for i := 0; i < len(args); {
		if args[i] == "-h" || args[i] == "--help" {
			helpFn()
			return exitcode.OK
		}
		n, err := consumeCommonFlag(args, i, &e.opts)
		if err != nil {
			return e.fail(err)
		}
		if n == 0 {
			return e.fail(exitcode.InvalidArg("version 不接受参数：" + args[i]))
		}
		i += n
	}
	ver := exitcode.AppVersion()
	if e.opts.asJSON {
		return e.okJSON(map[string]any{
			"name":    e.binName,
			"version": ver,
			"mode":    identity.DefaultServerMode,
		})
	}
	_, _ = fmt.Fprintf(e.stdout, "%s %s\n", e.binName, ver)
	return exitcode.OK
}

func (e *envCtx) cmdGuide(args []string) int {
	pos, showHelp, err := e.scanFlags(args, true, nil)
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s guide [主题名 | all] [--json]\n", e.binName)
		return exitcode.OK
	}
	if len(pos) > 1 {
		return e.fail(exitcode.InvalidArg("guide 最多接受 1 个主题名参数"))
	}
	if len(pos) == 0 {
		topics := guide.List()
		if e.opts.asJSON {
			return e.okJSON(map[string]any{"topics": topics})
		}
		_, _ = fmt.Fprintf(e.stdout, "%s 离线体系指南（使用 `%s guide <主题名>` 阅读）：\n\n", e.binName, e.binName)
		for _, t := range topics {
			_, _ = fmt.Fprintf(e.stdout, "  %-10s  %s\n              %s\n", t.Name, t.Title, t.Summary)
		}
		return exitcode.OK
	}
	if strings.EqualFold(pos[0], "all") {
		all, rerr := guide.ReadAll()
		if rerr != nil {
			return e.fail(rerr)
		}
		if e.opts.asJSON {
			return e.okJSON(map[string]any{"topic": "all", "content": all})
		}
		_, _ = fmt.Fprint(e.stdout, all)
		return exitcode.OK
	}
	topic, body, rerr := guide.Read(pos[0])
	if rerr != nil {
		return e.fail(rerr)
	}
	if e.opts.asJSON {
		return e.okJSON(map[string]any{"topic": topic, "content": body})
	}
	_, _ = fmt.Fprint(e.stdout, body)
	return exitcode.OK
}

func (e *envCtx) cmdConfig(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		_, _ = fmt.Fprintf(e.stdout, "用法:\n  %s config show [--json]\n  %s config set --url <地址> (--key <密钥> | --key-file <路径|->) [--expected-version <N>] [--dry-run]\n  %s config clear [--expected-version <N>] [--dry-run]\n", e.binName, e.binName, e.binName)
		return exitcode.OK
	}
	switch args[0] {
	case "show":
		return e.cmdConfigShow(args[1:])
	case "set":
		return e.cmdConfigSet(args[1:])
	case "clear":
		return e.cmdConfigClear(args[1:])
	default:
		return e.fail(exitcode.InvalidArg("未知 config 子命令：" + args[0]))
	}
}

func (e *envCtx) cmdConfigShow(args []string) int {
	_, showHelp, err := e.scanFlags(args, false, nil)
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s config show [--json]\n", e.binName)
		return exitcode.OK
	}
	resolved, st, err := e.resolveStore()
	if err != nil {
		return e.fail(err)
	}
	cfg, err := st.Load()
	if err != nil {
		return e.fail(err)
	}
	single := cfg.MaskedSingle()
	accounts := cfg.MaskedAccounts()
	if e.opts.asJSON {
		return e.okJSON(map[string]any{
			"mode":          identity.DefaultServerMode,
			"dataDir":       resolved,
			"configPath":    st.Path(),
			"version":       cfg.Version,
			"server":        single,
			"accountCount":  len(accounts),
			"savedAccounts": accounts,
		})
	}
	_, _ = fmt.Fprintf(e.stdout, "模式: %s | 数据目录: %s (%s) | 版本: %d\n", identity.DefaultServerMode, resolved.Path, resolved.Source, cfg.Version)
	if single == nil {
		_, _ = fmt.Fprintf(e.stdout, "服务端: 未配置（请先执行 %s config set --url <地址> --key-file -）\n", e.binName)
	} else {
		_, _ = fmt.Fprintf(e.stdout, "服务端: %s (key=%s)\n", single.URL, single.KeyMasked)
	}
	_, _ = fmt.Fprintf(e.stdout, "已保存账号数: %d\n", len(accounts))
	return exitcode.OK
}

func (e *envCtx) cmdConfigSet(args []string) int {
	var ep endpointFlags
	var wf writeFlags
	_, showHelp, err := e.scanFlags(args, false, func(a []string, i int) (int, error) {
		if n, cerr := ep.consume(a, i); n > 0 || cerr != nil {
			return n, cerr
		}
		return wf.consume(a, i, "--expected-version")
	})
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s config set --url <地址> (--key <密钥> | --key-file <路径|->) [--expected-version <N>] [--dry-run]\n", e.binName)
		return exitcode.OK
	}
	sess := ioinput.NewSession(e.stdin)
	in, err := ep.toTargetInput(sess)
	if err != nil {
		return e.fail(err)
	}
	if !in.URLSet || !in.KeySet {
		return e.fail(exitcode.InvalidArg("config set 必须同时提供 --url 与 --key（或 --key-file）"))
	}
	_, st, err := e.resolveStore()
	if err != nil {
		return e.fail(err)
	}
	cfg, err := st.SetSingle(in.URL, in.Key, wf.expected, wf.dryRun)
	if err != nil {
		return e.fail(err)
	}
	masked := cfg.MaskedSingle()
	if e.opts.asJSON {
		return e.okJSON(map[string]any{
			"dryRun":  wf.dryRun,
			"version": cfg.Version,
			"server":  masked,
		})
	}
	prefix := "已保存服务端配置"
	if wf.dryRun {
		prefix = "[预演] 将保存服务端配置"
	}
	_, _ = fmt.Fprintf(e.stdout, "%s：%s (key=%s, version=%d)\n", prefix, masked.URL, masked.KeyMasked, cfg.Version)
	return exitcode.OK
}

func (e *envCtx) cmdConfigClear(args []string) int {
	var wf writeFlags
	_, showHelp, err := e.scanFlags(args, false, func(a []string, i int) (int, error) {
		return wf.consume(a, i, "--expected-version")
	})
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s config clear [--expected-version <N>] [--dry-run]\n", e.binName)
		return exitcode.OK
	}
	_, st, err := e.resolveStore()
	if err != nil {
		return e.fail(err)
	}
	cfg, err := st.ClearSingle(wf.expected, wf.dryRun)
	if err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(map[string]any{"dryRun": wf.dryRun, "version": cfg.Version})
	}
	_, _ = fmt.Fprintf(e.stdout, "已清空服务端连接配置（version=%d）\n", cfg.Version)
	return exitcode.OK
}

func (e *envCtx) cmdPing(args []string) int {
	var ep endpointFlags
	_, showHelp, err := e.scanFlags(args, false, ep.consume)
	if err != nil {
		return e.fail(err)
	}
	if showHelp {
		_, _ = fmt.Fprintf(e.stdout, "用法: %s ping [--url <地址> --key <密钥>] [--json]\n", e.binName)
		return exitcode.OK
	}
	sess := ioinput.NewSession(e.stdin)
	in, err := ep.toTargetInput(sess)
	if err != nil {
		return e.fail(err)
	}
	cli, target, _, err := e.resolveClient(in)
	if err != nil {
		return e.fail(err)
	}
	defer cli.Close()
	resp, err := cli.Ping(context.Background())
	if err != nil {
		return e.fail(err)
	}
	if e.opts.asJSON {
		return e.okJSON(map[string]any{
			"url":     target.URL,
			"service": resp.Service,
			"version": resp.Version,
			"ok":      resp.OK,
		})
	}
	_, _ = fmt.Fprintf(e.stdout, "连接正常：%s (%s %s)\n", target.URL, resp.Service, resp.Version)
	return exitcode.OK
}
