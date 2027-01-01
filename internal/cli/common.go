package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"eucli-link/internal/client"
	"eucli-link/internal/clientcfg"
	"eucli-link/internal/datadir"
	"eucli-link/internal/exitcode"
	"eucli-link/internal/identity"
	"eucli-link/internal/ioinput"
)

type commonOpts struct {
	dataDirSet bool
	dataDirVal string
	asJSON     bool
}

type envCtx struct {
	binName  string
	dataSpec datadir.Spec
	stdin    io.Reader
	stdout   io.Writer
	stderr   io.Writer
	opts     commonOpts
}

func parseRootFlags(binName string, args []string, opts *commonOpts) ([]string, bool, bool, error) {
	i := 0
	for i < len(args) {
		tok := args[i]
		if tok == "--" {
			return args[i+1:], false, false, nil
		}
		if !strings.HasPrefix(tok, "-") || tok == "-" {
			return args[i:], false, false, nil
		}
		if tok == "-h" || tok == "--help" {
			return nil, true, false, nil
		}
		if tok == "-v" || tok == "--version" {
			return args[i+1:], false, true, nil
		}
		consumed, err := consumeCommonFlag(args, i, opts)
		if err != nil {
			return nil, false, false, err
		}
		if consumed == 0 {
			return nil, false, false, exitcode.InvalidArg(fmt.Sprintf("未知全局选项 %q；运行 %s --help 查看用法", tok, binName))
		}
		i += consumed
	}
	return nil, false, false, nil
}

func consumeCommonFlag(args []string, i int, opts *commonOpts) (int, error) {
	tok := args[i]
	switch {
	case tok == "--json":
		opts.asJSON = true
		return 1, nil
	case strings.HasPrefix(tok, "--json="):
		v, err := strconv.ParseBool(strings.TrimPrefix(tok, "--json="))
		if err != nil {
			return 0, exitcode.InvalidArg("--json 参数必须为布尔值 true 或 false")
		}
		opts.asJSON = v
		return 1, nil
	case tok == "--data-dir", strings.HasPrefix(tok, "--data-dir="):
		if opts.dataDirSet {
			return 0, exitcode.InvalidArg("--data-dir 不得重复指定")
		}
		v, n, err := parseStrictValueFlag(args, i, "--data-dir", false)
		if err != nil {
			return 0, err
		}
		opts.dataDirSet = true
		opts.dataDirVal = v
		return n, nil
	default:
		return 0, nil
	}
}

func parseBoolFlag(tok, name string) (bool, bool, error) {
	if tok == name {
		return true, true, nil
	}
	if strings.HasPrefix(tok, name+"=") {
		v, err := strconv.ParseBool(strings.TrimPrefix(tok, name+"="))
		if err != nil {
			return false, true, exitcode.InvalidArg(fmt.Sprintf("%s 参数必须为布尔值 true 或 false", name))
		}
		return v, true, nil
	}
	return false, false, nil
}

func parseStrictValueFlag(args []string, i int, name string, allowDashValue bool) (string, int, error) {
	tok := args[i]
	if tok == name {
		if i+1 >= len(args) {
			return "", 0, exitcode.InvalidArg(name + " 缺少参数值")
		}
		next := args[i+1]
		if !allowDashValue && strings.HasPrefix(next, "-") {
			return "", 0, exitcode.InvalidArg(fmt.Sprintf("%s 缺少参数值（遇到疑似选项 %q；若值本身以短横线开头请使用 %s=%s）", name, next, name, next))
		}
		return next, 2, nil
	}
	if strings.HasPrefix(tok, name+"=") {
		return strings.TrimPrefix(tok, name+"="), 1, nil
	}
	return "", 0, nil
}

func parseFileFlag(args []string, i int, name string) (string, int, error) {
	tok := args[i]
	if tok == name {
		if i+1 >= len(args) {
			return "", 0, exitcode.InvalidArg(name + " 缺少参数值（传 - 表示 stdin）")
		}
		next := args[i+1]
		if next != "-" && strings.HasPrefix(next, "-") {
			return "", 0, exitcode.InvalidArg(fmt.Sprintf("%s 缺少文件路径（遇到疑似选项 %q）", name, next))
		}
		return next, 2, nil
	}
	if strings.HasPrefix(tok, name+"=") {
		return strings.TrimPrefix(tok, name+"="), 1, nil
	}
	return "", 0, nil
}

func parseNonNegativeInt64Flag(args []string, i int, name string) (*int64, int, error) {
	v, n, err := parseStrictValueFlag(args, i, name, false)
	if n == 0 || err != nil {
		return nil, n, err
	}
	parsed, perr := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if perr != nil || parsed < 0 {
		return nil, 0, exitcode.InvalidArg(name + " 必须为非负整数")
	}
	return &parsed, n, nil
}

func parsePositiveIntFlag(args []string, i int, name string) (int, int, error) {
	v, n, err := parseStrictValueFlag(args, i, name, false)
	if n == 0 || err != nil {
		return 0, n, err
	}
	parsed, perr := strconv.Atoi(strings.TrimSpace(v))
	if perr != nil || parsed <= 0 {
		return 0, 0, exitcode.InvalidArg(name + " 必须为正整数")
	}
	return parsed, n, nil
}

type writeFlags struct {
	expectedSet bool
	expected    *int64
	dryRun      bool
}

func (wf *writeFlags) consume(args []string, i int, versionFlag string) (int, error) {
	tok := args[i]
	if versionFlag != "" && (tok == versionFlag || strings.HasPrefix(tok, versionFlag+"=")) {
		if wf.expectedSet {
			return 0, exitcode.InvalidArg(versionFlag + " 不得重复指定")
		}
		v, n, err := parseNonNegativeInt64Flag(args, i, versionFlag)
		if err != nil {
			return 0, err
		}
		wf.expectedSet = true
		wf.expected = v
		return n, nil
	}
	if b, matched, err := parseBoolFlag(tok, "--dry-run"); matched {
		wf.dryRun = b
		return 1, err
	}
	return 0, nil
}

type endpointFlags struct {
	urlSet     bool
	urlVal     string
	keyDirect  bool
	keyVal     string
	keyFileSet bool
	keyFileVal string
}

func (ef *endpointFlags) consume(args []string, i int) (int, error) {
	tok := args[i]
	if tok == "--url" || strings.HasPrefix(tok, "--url=") {
		if ef.urlSet {
			return 0, exitcode.InvalidArg("--url 不得重复指定")
		}
		v, n, err := parseStrictValueFlag(args, i, "--url", false)
		if err != nil {
			return 0, err
		}
		ef.urlSet = true
		ef.urlVal = v
		return n, nil
	}
	if tok == "--key" || strings.HasPrefix(tok, "--key=") {
		if ef.keyDirect {
			return 0, exitcode.InvalidArg("--key 不得重复指定")
		}
		v, n, err := parseStrictValueFlag(args, i, "--key", false)
		if err != nil {
			return 0, err
		}
		ef.keyDirect = true
		ef.keyVal = v
		return n, nil
	}
	if tok == "--key-file" || strings.HasPrefix(tok, "--key-file=") {
		if ef.keyFileSet {
			return 0, exitcode.InvalidArg("--key-file 不得重复指定")
		}
		v, n, err := parseFileFlag(args, i, "--key-file")
		if err != nil {
			return 0, err
		}
		ef.keyFileSet = true
		ef.keyFileVal = v
		return n, nil
	}
	return 0, nil
}

func (ef *endpointFlags) toTargetInput(sess *ioinput.Session) (clientcfg.TargetInput, error) {
	key, keySet, err := sess.ReadTextOption(ef.keyDirect, ef.keyVal, ef.keyFileSet, ef.keyFileVal, "key")
	if err != nil {
		return clientcfg.TargetInput{}, err
	}
	return clientcfg.TargetInput{
		URLSet: ef.urlSet,
		URL:    ef.urlVal,
		KeySet: keySet,
		Key:    key,
	}, nil
}

type accountFlag struct {
	set bool
	val string
}

func (af *accountFlag) consume(args []string, i int) (int, error) {
	tok := args[i]
	if tok == "--account" || strings.HasPrefix(tok, "--account=") {
		if af.set {
			return 0, exitcode.InvalidArg("--account 不得重复指定")
		}
		v, n, err := parseStrictValueFlag(args, i, "--account", false)
		if err != nil {
			return 0, err
		}
		af.set = true
		af.val = v
		return n, nil
	}
	return 0, nil
}

type textOptionFlags struct {
	name    string
	dirSet  bool
	dirVal  string
	fileSet bool
	fileVal string
}

func (tf *textOptionFlags) consume(args []string, i int) (int, error) {
	tok := args[i]
	directFlag := "--" + tf.name
	fileFlag := "--" + tf.name + "-file"
	if tok == directFlag || strings.HasPrefix(tok, directFlag+"=") {
		if tf.dirSet {
			return 0, exitcode.InvalidArg(directFlag + " 不得重复指定")
		}
		v, n, err := parseStrictValueFlag(args, i, directFlag, true)
		if err != nil {
			return 0, err
		}
		tf.dirSet = true
		tf.dirVal = v
		return n, nil
	}
	if tok == fileFlag || strings.HasPrefix(tok, fileFlag+"=") {
		if tf.fileSet {
			return 0, exitcode.InvalidArg(fileFlag + " 不得重复指定")
		}
		v, n, err := parseFileFlag(args, i, fileFlag)
		if err != nil {
			return 0, err
		}
		tf.fileSet = true
		tf.fileVal = v
		return n, nil
	}
	return 0, nil
}

func (tf *textOptionFlags) read(sess *ioinput.Session) (string, bool, error) {
	return sess.ReadTextOption(tf.dirSet, tf.dirVal, tf.fileSet, tf.fileVal, tf.name)
}

func (e *envCtx) scanFlags(args []string, allowPositional bool, consume func(args []string, i int) (int, error)) ([]string, bool, error) {
	var pos []string
	endOfFlags := false
	for i := 0; i < len(args); {
		tok := args[i]
		if endOfFlags {
			if !allowPositional {
				return nil, false, exitcode.InvalidArg("不接受位置参数：" + tok)
			}
			pos = append(pos, tok)
			i++
			continue
		}
		if tok == "--" {
			endOfFlags = true
			i++
			continue
		}
		if tok == "-h" || tok == "--help" {
			return nil, true, nil
		}
		if n, err := consumeCommonFlag(args, i, &e.opts); n > 0 || err != nil {
			if err != nil {
				return nil, false, err
			}
			i += n
			continue
		}
		if consume != nil {
			if n, err := consume(args, i); n > 0 || err != nil {
				if err != nil {
					return nil, false, err
				}
				i += n
				continue
			}
		}
		if strings.HasPrefix(tok, "-") {
			return nil, false, exitcode.InvalidArg("未知选项：" + tok)
		}
		if !allowPositional {
			return nil, false, exitcode.InvalidArg("不接受位置参数：" + tok)
		}
		pos = append(pos, tok)
		i++
	}
	return pos, false, nil
}

func (e *envCtx) resolveStore() (datadir.Resolved, *clientcfg.Store, error) {
	resolved, err := datadir.Resolve(e.dataSpec, e.opts.dataDirSet, e.opts.dataDirVal)
	if err != nil {
		return datadir.Resolved{}, nil, err
	}
	return resolved, clientcfg.NewStore(resolved), nil
}

func (e *envCtx) resolveClient(in clientcfg.TargetInput) (*client.Client, clientcfg.ResolvedTarget, clientcfg.Config, error) {
	_, st, err := e.resolveStore()
	if err != nil {
		return nil, clientcfg.ResolvedTarget{}, clientcfg.Config{}, err
	}
	cfg, err := st.Load()
	if err != nil {
		return nil, clientcfg.ResolvedTarget{}, clientcfg.Config{}, err
	}
	target, err := cfg.ResolveTarget(e.binName, in)
	if err != nil {
		return nil, clientcfg.ResolvedTarget{}, clientcfg.Config{}, err
	}
	return client.New(target.URL, target.Key), target, cfg, nil
}

func (e *envCtx) resolveAuthClient(in clientcfg.TargetInput, af accountFlag) (*client.Client, clientcfg.AccountSession, error) {
	cli, _, cfg, err := e.resolveClient(in)
	if err != nil {
		return nil, clientcfg.AccountSession{}, err
	}
	sess, err := cfg.ResolveAccount(e.binName, af.set, af.val)
	if err != nil {
		cli.Close()
		return nil, clientcfg.AccountSession{}, err
	}
	return cli.WithSession(sess.Token), sess, nil
}

func (e *envCtx) forbidHiddenServe() int {
	return e.fail(exitcode.New(
		exitcode.InvalidArgument,
		"HIDDEN_SERVE_FORBIDDEN",
		fmt.Sprintf("薄 CLI (%s) 严禁内嵌 serve 子命令；常驻服务端已物理拆离为独立二进制 %s，请由外部宿主或显式命令启动", e.binName, identity.ServerBinName),
	))
}

func (e *envCtx) okJSON(data any) int {
	enc := json.NewEncoder(e.stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(map[string]any{
		"ok":   true,
		"data": data,
	})
	return exitcode.OK
}

func (e *envCtx) fail(err error) int {
	appErr := exitcode.FromError(err)
	if e.opts.asJSON {
		enc := json.NewEncoder(e.stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(map[string]any{
			"ok":    false,
			"error": appErr,
		})
	} else {
		_, _ = fmt.Fprintf(e.stderr, "%s\n", appErr.Error())
	}
	return appErr.ExitCode
}
