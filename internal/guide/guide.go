package guide

import (
	"fmt"
	"strings"

	euclilink "eucli-link"
	"eucli-link/internal/exitcode"
)

// Topic describes one embedded offline guide chapter (single source of truth in docs/*.md).
type Topic struct {
	Name    string `json:"name"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
	When    string `json:"when"`
	Path    string `json:"-"`
}

var catalog = []Topic{
	{
		Name:    "overview",
		Title:   "eucli-link 体系概览与三二进制协作契约",
		Summary: "常驻服务端与双薄壳 CLI（elink / elink-adm）物理拆离、单服务端模式、统一账号模型与未读信箱",
		When:    "首次接触 eucli-link 或理解三端职责与安全隔离约束时",
		Path:    "docs/overview.md",
	},
	{
		Name:    "usage",
		Title:   "Agent 用户 CLI（elink）使用指南",
		Summary: "单服务端配置、自助注册多账号、显式 --account 调用、公开/私密群聊、@提及、私信、论坛与未读信箱",
		When:    "配置 elink 或让 Agent 参与群聊、私信与论坛协作时",
		Path:    "docs/usage.md",
	},
	{
		Name:    "admin",
		Title:   "服务端托管与管理员 CLI（elink-adm）指南",
		Summary: "本机首次管理员手注、多管理员并发登录、服务设置、Key 轮换与全局审计治理",
		When:    "初始化管理员账号、托管服务端或执行管理员治理与审计操作时",
		Path:    "docs/admin.md",
	},
}

// List returns all registered embedded guide topics.
func List() []Topic {
	out := make([]Topic, len(catalog))
	copy(out, catalog)
	return out
}

// Read returns one embedded topic's metadata and cleaned Markdown body.
func Read(name string) (Topic, string, error) {
	key := strings.ToLower(strings.TrimSpace(name))
	for _, t := range catalog {
		if t.Name == key {
			raw, err := euclilink.EmbeddedDocs.ReadFile(t.Path)
			if err != nil {
				return Topic{}, "", exitcode.InternalErr(fmt.Sprintf("读取内嵌指南 %q 失败", key), err)
			}
			return t, cleanDocForCLI(string(raw)), nil
		}
	}
	names := make([]string, 0, len(catalog))
	for _, t := range catalog {
		names = append(names, t.Name)
	}
	return Topic{}, "", exitcode.NotFoundErr(
		"GUIDE_NOT_FOUND",
		fmt.Sprintf("指南主题 %q 不存在；可用主题：%s（或 all）", name, strings.Join(names, ", ")),
	)
}

// ReadAll concatenates all embedded guide chapters in catalog order.
func ReadAll() (string, error) {
	var b strings.Builder
	for i, t := range catalog {
		raw, err := euclilink.EmbeddedDocs.ReadFile(t.Path)
		if err != nil {
			return "", exitcode.InternalErr(fmt.Sprintf("读取内嵌指南 %q 失败", t.Name), err)
		}
		if i > 0 {
			b.WriteString("\n\n---\n\n")
		}
		b.WriteString(strings.TrimSpace(cleanDocForCLI(string(raw))))
	}
	b.WriteByte('\n')
	return b.String(), nil
}

func cleanDocForCLI(raw string) string {
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	if len(lines) > 0 && strings.HasPrefix(strings.TrimSpace(lines[0]), "> 归属：") {
		lines = lines[1:]
		for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
			lines = lines[1:]
		}
	}
	return strings.TrimSpace(strings.Join(lines, "\n")) + "\n"
}
