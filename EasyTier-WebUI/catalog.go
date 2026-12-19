package main

import "strings"

type Field struct {
	Key, Label, Hint, Kind string
	Required               bool
	Options                []string
}
type Action struct {
	ID, Label string
	Write     bool
	Fields    []Field
}
type Group struct {
	ID, Name, Section string
	Actions           []Action
}

func field(key, label, hint string, required bool) Field {
	return Field{Key: key, Label: label, Hint: hint, Required: required}
}
func choice(key, label, options string, required bool) Field {
	f := field(key, label, "", required)
	f.Options = strings.Fields(options)
	f.Kind = "select"
	return f
}
func toggle(key, label string) Field             { return Field{Key: key, Label: label, Kind: "checkbox"} }
func read(id, label string, f ...Field) Action   { return Action{id, label, false, f} }
func change(id, label string, f ...Field) Action { return Action{id, label, true, f} }
func catalog() []Group {
	url := field("url", "连接地址", "tcp://192.168.1.10:11010", true)
	proto := choice("protocol", "协议", "tcp udp", true)
	bind := field("bind", "监听地址", "0.0.0.0:8080", true)
	dst := field("dst", "目标地址", "10.1.1.1:80", true)
	optionalDst := dst
	optionalDst.Required = false
	ports := field("ports", "端口或端口范围", "80,443,8000-9000", true)
	svc := field("--name", "本机服务名", "easytier", false)
	core := field("args", "Core 启动参数", "每行一个参数，参数值单独一行", false)
	core.Kind = "textarea"
	groups := []Group{
		{"peer", "对等节点", "网络概览", []Action{read("list", "节点列表"), read("ipv6", "IPv6 地址"), read("list-foreign", "外部网络", toggle("--trusted-keys", "包含受信任密钥")), read("list-global-foreign", "全局外部网络")}},
		{"node", "本机信息", "", []Action{read("info", "节点信息"), read("config", "运行配置")}},
		{"route", "路由表", "", []Action{read("list", "路由列表"), read("dump", "路由详情")}},
		{"peer-center", "节点中心", "", []Action{read("", "全局节点")}},
		{"stats", "流量统计", "", []Action{read("show", "统计信息"), read("prometheus", "Prometheus")}},
		{"connector", "连接器", "连接管理", []Action{read("list", "连接列表", field("--ipv4", "虚拟 IPv4", "10.1.1.2", false), field("--peers", "节点 URL", "tcp://192.168.1.10:11010", false)), change("add", "添加连接", url), change("remove", "移除连接", url)}},
		{"mapped-listener", "映射监听", "", []Action{read("list", "监听列表"), change("add", "添加监听", url), change("remove", "移除监听", url)}},
		{"port-forward", "端口转发", "", []Action{read("list", "转发规则"), change("add", "添加规则", proto, bind, dst), change("remove", "移除规则", proto, bind, optionalDst)}},
		{"vpn-portal", "VPN 门户", "", []Action{read("", "WireGuard 信息")}},
		{"proxy", "代理状态", "", []Action{read("", "TCP / KCP 代理")}},
		{"stun", "STUN 检测", "", []Action{read("", "NAT 类型检测")}},
		{"whitelist", "端口白名单", "访问控制", []Action{read("show", "查看白名单"), change("set-tcp", "设置 TCP", ports), change("set-udp", "设置 UDP", ports), change("clear-tcp", "清空 TCP"), change("clear-udp", "清空 UDP")}},
		{"acl", "ACL 统计", "", []Action{read("stats", "规则统计")}},
		{"credential", "临时凭证", "", []Action{read("list", "凭证列表"), change("generate", "生成凭证", field("--ttl", "有效期（秒）", "3600", true), field("--credential-id", "自定义凭证 ID", "UUID", false), field("--groups", "ACL 分组", "dev,ops", false), toggle("--allow-relay", "允许中继"), field("--allowed-proxy-cidrs", "允许代理的网段", "10.0.0.0/8,192.168.0.0/16", false), choice("--reusable", "允许并发复用", "true false", false)), change("revoke", "撤销凭证", field("id", "凭证 ID", "UUID", true))}},
		{"logger", "日志级别", "系统工具", []Action{read("get", "当前级别"), change("set", "设置级别", choice("level", "日志级别", "disabled error warning info debug trace", true))}},
		{"service", "系统服务", "", []Action{read("status", "服务状态", svc), change("start", "启动", svc), change("stop", "停止", svc), change("install", "安装", svc, field("--description", "服务描述", "", false), field("--display-name", "显示名称", "", false), choice("--disable-autostart", "禁用开机启动", "true false", false), choice("--disable-restart-on-failure", "禁用失败重启", "true false", false), field("--core-path", "Core 可执行文件路径", "", false), field("--service-work-dir", "工作目录", "", false), core), change("uninstall", "卸载", svc)}},
		{"gen-autocomplete", "Shell 补全", "", []Action{read("", "生成脚本", choice("shell", "Shell", "bash elvish fish powershell zsh nu", true))}},
		{"help", "CLI 帮助", "", []Action{read("", "命令帮助"), read("version", "版本信息")}},
	}
	var paths []string
	for _, g := range groups[:len(groups)-1] {
		paths = append(paths, g.ID)
		for _, a := range g.Actions {
			if a.ID != "" {
				paths = append(paths, g.ID+" "+a.ID)
			}
		}
	}
	groups[len(groups)-1].Actions[0].Fields = []Field{{Key: "path", Label: "命令", Kind: "select", Options: paths}}
	return groups
}

var groups = catalog()
