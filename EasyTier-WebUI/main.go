package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed static/*
var assets embed.FS

type Node struct {
	Name    string `json:"name"`
	Address string `json:"address"`
}
type Config struct {
	Listen              string   `json:"listen"`
	Cli                 string   `json:"cli"`
	TimeoutSeconds      int      `json:"timeoutSeconds"`
	AllowServiceChanges bool     `json:"allowServiceChanges"`
	AllowedOrigins      []string `json:"allowedOrigins"`
	Nodes               []Node   `json:"nodes"`
	// Notes 收集解析过程中的提示（未知字段被忽略、缺省字段已补默认值等），
	// 不参与 JSON 序列化，由 main 在启动日志中打印。
	Notes []string `json:"-"`
}
type Request struct {
	Node                                            int
	Group, Action, Output, InstanceID, InstanceName string
	Verbose, NoTrunc, Preview, Confirm              bool
	Values                                          map[string]string
}
type Result struct {
	Args          []string
	Output, Error string
}
type App struct {
	Config
	Demo   bool
	Remote bool
}

// stripJSONComments 在字符串感知状态下剥离 JSON 中的 // 行注释与
// /* */ 块注释（字符串值内部的 "//" 如 tcp:// 不受影响）。
func stripJSONComments(b []byte) []byte {
	out := make([]byte, 0, len(b))
	inStr, esc := false, false
	for i := 0; i < len(b); i++ {
		ch := b[i]
		if inStr {
			out = append(out, ch)
			if esc {
				esc = false
			} else if ch == '\\' {
				esc = true
			} else if ch == '"' {
				inStr = false
			}
			continue
		}
		if ch == '"' {
			inStr = true
			out = append(out, ch)
			continue
		}
		if ch == '/' && i+1 < len(b) && b[i+1] == '/' {
			for i < len(b) && b[i] != '\n' {
				i++
			}
			out = append(out, '\n') // 保留换行，维持错误信息的行号
			continue
		}
		if ch == '/' && i+1 < len(b) && b[i+1] == '*' {
			i += 2
			for i+1 < len(b) && !(b[i] == '*' && b[i+1] == '/') {
				i++
			}
			i++
			continue
		}
		out = append(out, ch)
	}
	return out
}

// knownConfigKeys 是 config.json 的已知顶层字段；其余字段被忽略并提示。
var knownConfigKeys = map[string]bool{
	"listen": true, "cli": true, "timeoutSeconds": true,
	"allowServiceChanges": true, "allowedOrigins": true, "nodes": true,
}

func config(path string, remote bool) (Config, error) {
	var c Config
	b, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	b = stripJSONComments(b)
	dec := json.NewDecoder(bytes.NewReader(b))
	if err = dec.Decode(&c); err != nil {
		return c, err
	}
	if dec.Decode(new(any)) != io.EOF {
		return c, errors.New("配置末尾有多余内容")
	}
	// 多余字段自动忽略（记录提示），拼写错误会在日志中可见
	var keys map[string]json.RawMessage
	if err = json.Unmarshal(b, &keys); err == nil {
		var unknown []string
		for k := range keys {
			if !knownConfigKeys[k] {
				unknown = append(unknown, k)
			}
		}
		if len(unknown) > 0 {
			sort.Strings(unknown)
			c.Notes = append(c.Notes, "已忽略未知字段: "+strings.Join(unknown, ", "))
		}
	}
	// 非关键字段缺省时自动补默认值（与初始化生成的默认配置一致）
	if c.Listen == "" {
		c.Listen = "127.0.0.1:18888"
		c.Notes = append(c.Notes, "listen 缺省，使用默认值 127.0.0.1:18888")
	}
	if c.Cli == "" {
		c.Cli = "easytier-cli"
		c.Notes = append(c.Notes, "cli 缺省，使用默认值 easytier-cli（PATH 解析）")
	}
	if c.TimeoutSeconds == 0 {
		c.TimeoutSeconds = 30
		c.Notes = append(c.Notes, "timeoutSeconds 缺省，使用默认值 30")
	}
	if c.AllowedOrigins == nil {
		c.AllowedOrigins = []string{}
	}
	addr, err := netip.ParseAddrPort(c.Listen)
	if err != nil {
		return c, errors.New("listen 必须是 IP:端口")
	}
	// local 模式只允许回环监听；remote 模式（配合端口映射/反向代理）放开。
	// remote 下若沿用默认/旧的回环监听，远程将无法访问——自动替换为 [::]
	// （Go 双栈监听，同时覆盖 IPv4 与 IPv6），端口保持不变，配置文件不改写。
	if remote && addr.Addr().IsLoopback() {
		c.Listen = "[::]:" + strconv.Itoa(int(addr.Port()))
	} else if !remote && !addr.Addr().IsLoopback() {
		return c, errors.New("listen 必须是本机回环地址和端口（远程访问请用 -mode remote）")
	}
	if len(c.Nodes) == 0 {
		return c, errors.New("nodes 不能为空，请至少配置一个节点（RPC 目标）")
	}
	if c.TimeoutSeconds < 1 || c.TimeoutSeconds > 600 {
		return c, errors.New("timeoutSeconds 需在 1–600 之间")
	}
	for _, n := range c.Nodes {
		if _, e := parseHostPort(n.Address); e != nil || strings.TrimSpace(n.Name) == "" {
			return c, fmt.Errorf("无效节点 %q，请填写名称和 主机:端口（支持 IP 或域名）", n.Name)
		}
	}
	for i, o := range c.AllowedOrigins {
		o = strings.TrimRight(strings.TrimSpace(o), "/")
		if o == "" {
			return c, fmt.Errorf("allowedOrigins[%d] 为空", i)
		}
		c.AllowedOrigins[i] = o
	}
	for _, o := range c.AllowedOrigins {
		if o == "*" {
			c.Notes = append(c.Notes, "allowedOrigins 含 \"*\"：允许任意来源跨域调用 API，削弱 CSRF 防护，仅建议临时调试使用")
			break
		}
	}
	if !filepath.IsAbs(c.Cli) {
		dir, _ := filepath.Abs(filepath.Dir(path))
		local := filepath.Join(dir, c.Cli)
		if p, e := exec.LookPath(local); e == nil {
			c.Cli = p
		} else if filepath.Base(c.Cli) != c.Cli {
			c.Cli = local
		}
	}
	return c, nil
}

// canPerform 判定角色能否执行 catalog 中的某个操作：
//   - viewer：仅只读操作
//   - operator：除系统工具写操作（service / logger 组）外的全部
//   - admin：全部
func canPerform(role, groupID, actionID string) bool {
	var grp *Group
	var act *Action
	for i := range groups {
		if groups[i].ID == groupID {
			grp = &groups[i]
			for j := range grp.Actions {
				if grp.Actions[j].ID == actionID {
					act = &grp.Actions[j]
					break
				}
			}
			break
		}
	}
	if grp == nil || act == nil {
		return true // 未知操作交由 build 校验报错
	}
	if !act.Write {
		return true
	}
	switch role {
	case "admin":
		return true
	case "operator":
		return grp.ID != "service" && grp.ID != "logger"
	default: // viewer 及未知角色
		return false
	}
}

// parseHostPort 校验 "主机:端口" 形式的节点地址。主机可以是 IPv4/IPv6
// 或域名（执行前由 rpcAddress 解析为 IP，easytier-cli 的 --rpc-portal
// 仅接受 IP:端口），返回端口号。
func parseHostPort(s string) (int, error) {
	host, portStr, err := net.SplitHostPort(s)
	if err != nil {
		return 0, err
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return 0, errors.New("端口无效")
	}
	if net.ParseIP(host) != nil {
		return port, nil
	}
	// 域名：字母、数字、点、短横线、下划线（SRV/内网主机名常见），总长 1-253
	if len(host) < 1 || len(host) > 253 {
		return 0, errors.New("主机名长度无效")
	}
	for _, r := range host {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-' || r == '_') {
			return 0, errors.New("主机名含非法字符")
		}
	}
	return port, nil
}

func hasOption(options []string, v string) bool {
	for _, o := range options {
		if o == v {
			return true
		}
	}
	return false
}

// lookupHost DNS 解析入口，测试中可替换。
var lookupHost = net.DefaultResolver.LookupHost

// rpcAddress 把节点地址整理为可交给 easytier-cli 的形式：--rpc-portal
// 仅接受 IP:端口（域名会报 invalid socket address syntax），域名在此
// 先行 DNS 解析，多记录时优先 IPv4。预览与实际执行都走此函数，
// DDNS 域名每次执行都重新解析。
func rpcAddress(ctx context.Context, addr string) (string, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr, nil // 格式已由配置校验保证，异常形式交给 CLI 报错兜底
	}
	if net.ParseIP(host) != nil {
		return addr, nil
	}
	ips, err := lookupHost(ctx, host)
	if err != nil || len(ips) == 0 {
		return "", fmt.Errorf("节点域名 %q 解析失败（请检查 DNS 或改用 IP 地址）: %v", host, err)
	}
	ip := ""
	for _, a := range ips {
		if p := net.ParseIP(a); p != nil && p.To4() != nil {
			ip = a
			break
		}
	}
	if ip == "" {
		ip = ips[0]
	}
	return net.JoinHostPort(ip, port), nil
}

func (app App) build(ctx context.Context, r Request) ([]string, error) {
	if r.Node < 0 || r.Node >= len(app.Nodes) || r.Output != "json" && r.Output != "table" || r.InstanceID != "" && r.InstanceName != "" {
		return nil, errors.New("节点、实例或输出格式无效")
	}
	var act *Action
	for _, g := range groups {
		if g.ID == r.Group {
			for _, a := range g.Actions {
				if a.ID == r.Action {
					// 显式拷贝：不能取循环变量的地址。Go 1.22 起循环变量按迭代
					// 独立，&a 恰好可用；Go 1.20（Win7 工具链）下 &a 指向共享的
					// 循环变量本体，会错误地选中组内最后一个 action。
					found := a
					act = &found
				}
			}
		}
	}
	if act == nil {
		return nil, errors.New("未知操作")
	}
	if act.Write && !r.Preview {
		if !r.Confirm {
			return nil, errors.New("修改操作需要确认")
		}
		if r.Group == "service" && !app.AllowServiceChanges && !app.Demo {
			return nil, errors.New("本机服务修改已关闭，请在配置中开启 allowServiceChanges")
		}
	}
	rpc, err := rpcAddress(ctx, app.Nodes[r.Node].Address)
	if err != nil {
		return nil, err
	}
	args := []string{"--rpc-portal", rpc, "--output", r.Output}
	if r.Verbose {
		args = append(args, "--verbose")
	}
	if r.NoTrunc {
		args = append(args, "--no-trunc")
	}
	if r.InstanceID != "" {
		args = append(args, "--instance-id="+r.InstanceID)
	}
	if r.InstanceName != "" {
		args = append(args, "--instance-name="+r.InstanceName)
	}
	if r.Group == "help" {
		if r.Action == "version" {
			return []string{"--version"}, nil
		}
		args = nil
	} else {
		args = append(args, r.Group)
	}
	var tail []string
	for _, f := range act.Fields {
		v := strings.TrimSpace(r.Values[f.Key])
		if v == "" {
			if f.Required {
				return nil, fmt.Errorf("请填写%s", f.Label)
			}
			continue
		}
		if strings.ContainsRune(v, 0) || len(f.Options) > 0 && !hasOption(f.Options, v) {
			return nil, fmt.Errorf("%s无效", f.Label)
		}
		switch f.Key {
		case "path":
			args = append(args, strings.Fields(v)...)
		case "args":
			tail = append(tail, "--")
			for _, line := range strings.Split(v, "\n") {
				if line = strings.TrimSpace(line); line != "" {
					tail = append(tail, line)
				}
			}
		case "--name", "--ipv4":
			args = append(args, f.Key+"="+v)
		case "--peers":
			for _, peer := range strings.Fields(v) {
				args = append(args, "--peers="+peer)
			}
		default:
			if f.Key == "--ttl" {
				if n, e := strconv.ParseInt(v, 10, 64); e != nil || n <= 0 {
					return nil, errors.New("有效期必须为正整数")
				}
			}
			if f.Kind == "checkbox" {
				if v == "true" {
					tail = append(tail, f.Key)
				}
			} else if strings.HasPrefix(f.Key, "--") {
				tail = append(tail, f.Key+"="+v)
			} else {
				if strings.HasPrefix(v, "-") {
					return nil, fmt.Errorf("%s不能以 - 开头", f.Label)
				}
				tail = append(tail, v)
			}
		}
	}
	if r.Group == "help" {
		return append(args, "--help"), nil
	}
	if act.ID != "" {
		args = append(args, act.ID)
	}
	return append(args, tail...), nil
}

type limited struct {
	buf      bytes.Buffer
	overflow bool
}

func (b *limited) Write(p []byte) (int, error) {
	n := len(p)
	if left := 8<<20 - b.buf.Len(); n > left {
		b.overflow = true
		p = p[:left]
	}
	b.buf.Write(p)
	return n, nil
}
func (app App) run(ctx context.Context, r Request) Result {
	args, err := app.build(ctx, r)
	if err != nil {
		return Result{Error: err.Error()}
	}
	res := Result{Args: args}
	if r.Preview {
		return res
	}
	if app.Demo {
		return sample(r, res)
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(app.TimeoutSeconds)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, app.Cli, args...)
	prepareCommand(cmd)
	var stdout, stderr limited
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.WaitDelay = 2 * time.Second
	err = cmd.Run()
	res.Output = stdout.buf.String()
	switch {
	case ctx.Err() != nil:
		res.Error = "请求已取消或超时，请核对节点地址及 RPC 状态。修改操作请先查询结果再重试。"
	case errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist):
		res.Error = "找不到 easytier-cli。请将它放在配置文件旁，或设置 cli 的完整路径。"
	case err != nil:
		res.Error = strings.TrimSpace(stderr.buf.String() + "\n" + err.Error())
	case stdout.overflow || stderr.overflow:
		res.Error = "输出超过 8 MiB，结果已截断"
	case res.Output == "":
		res.Output = stderr.buf.String()
	}
	return res
}
// originAllowed 判断浏览器 Origin 是否允许跨域调用 API（写操作前置校验）。
// 匹配规则（按序）：
//  1. Origin 与当前 Host 一致（scheme://host:port 相同）——默认放行
//  2. 白名单条目 "*" —— 放行所有来源（宽松模式，启动日志会提示风险）
//  3. 条目含 "://" —— 与 Origin 精确匹配（完整 协议://主机:端口，兼容旧配置）
//  4. 条目仅主机名（或 主机:端口）—— 匹配 Origin 的主机部分（主机名比较大小写
//     不敏感）；仅主机名时忽略协议与端口，适配动态端口映射（端口变化无需改配置）
func originAllowed(origin, host string, allowed []string) bool {
	o := strings.TrimRight(origin, "/")
	if o == "" {
		return false
	}
	if o == "http://"+host || o == "https://"+host {
		return true
	}
	// 通配条目：允许所有来源（含无法解析的 Origin）
	for _, a := range allowed {
		if strings.TrimSpace(a) == "*" {
			return true
		}
	}
	u, err := url.Parse(o)
	if err != nil || u.Host == "" {
		// 无法解析的 Origin（如 "null"）：仅支持与条目逐字精确匹配
		for _, a := range allowed {
			if o == strings.TrimRight(strings.TrimSpace(a), "/") {
				return true
			}
		}
		return false
	}
	for _, a := range allowed {
		a = strings.TrimSpace(a)
		switch {
		case strings.Contains(a, "://"):
			if o == strings.TrimRight(a, "/") {
				return true
			}
		default:
			// 主机名 或 主机:端口
			if h, p, e := net.SplitHostPort(a); e == nil {
				if strings.EqualFold(u.Hostname(), h) && u.Port() == p {
					return true
				}
				continue
			}
			if strings.EqualFold(u.Hostname(), a) {
				return true
			}
		}
	}
	return false
}

func (app App) handler() http.Handler {
	mux := http.NewServeMux()
	sub, _ := fs.Sub(assets, "static")
	mux.Handle("/", http.FileServer(http.FS(sub)))
	// 手动检查 HTTP 方法，替代 Go 1.22+ 的 "GET /path" 路由模式，
	// 使 Go 1.20（支持 Windows 7 的最后版本）也能编译本程序。
	sameOrigin := func(r *http.Request) bool {
		return originAllowed(r.Header.Get("Origin"), r.Host, app.AllowedOrigins)
	}
	auth := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			user := sessionUser(r)
			if user == "" {
				http.Error(w, "未登录", 401)
				return
			}
			if r.URL.Path != "/api/catalog" && userMustChange(user) {
				http.Error(w, "请先修改密码", 403)
				return
			}
			next(w, r)
		}
	}
	mux.HandleFunc("/api/catalog", auth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", 405)
			return
		}
		user := sessionUser(r)
		admin, mustChange := false, false
		if st, e := loadAccounts(); e == nil {
			if u := findUser(st, user); u != nil {
				admin, mustChange = u.Admin, u.MustChange
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"groups": groups, "nodes": app.Nodes, "demo": app.Demo,
			"service": app.AllowServiceChanges || app.Demo,
			"user":    user, "admin": admin, "remote": app.Remote,
			"role":       sessionRole(r),
			"mustChange": mustChange,
			"version":    buildVersion,
		})
	}))
	mux.HandleFunc("/api/run", auth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", 405)
			return
		}
		if r.Header.Get("Content-Type") != "application/json" || r.Header.Get("X-EasyTier") != "webui" || !sameOrigin(r) {
			http.Error(w, "来源无效", 403)
			return
		}
		var q Request
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536))
		d.DisallowUnknownFields()
		if d.Decode(&q) != nil || d.Decode(new(any)) != io.EOF {
			http.Error(w, "参数无效", 400)
			return
		}
		if !canPerform(sessionRole(r), q.Group, q.Action) {
			http.Error(w, "当前角色无权执行该操作", 403)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(app.run(r.Context(), q))
	}))
	mux.HandleFunc("/api/login", app.handleLogin)
	mux.HandleFunc("/api/logout", requireAuth(handleLogout))
	mux.HandleFunc("/api/accounts", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			requireAuth(app.handleAccounts)(w, r)
			return
		}
		// 增删账号与重置密码是管理操作，仅管理员可执行
		requireAdmin(app.handleAccounts)(w, r)
	})
	mux.HandleFunc("/api/password", requireAuth(handlePassword))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// local 模式保持回环守卫；remote 模式改为依赖登录认证 + 来源校验
		if !app.Remote {
			host, _, err := net.SplitHostPort(r.Host)
			if err != nil || host != "localhost" && !net.ParseIP(host).IsLoopback() {
				http.Error(w, "仅允许本机访问", 403)
				return
			}
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
}
const sampleConfig = `{
  "listen": "127.0.0.1:18888",
  "cli": "easytier-cli",
  "timeoutSeconds": 30,
  "allowServiceChanges": false,
  "allowedOrigins": [],
  "nodes": [
    {"name": "本机节点", "address": "127.0.0.1:15888"},
    {"name": "示例远程节点", "address": "192.0.2.20:15888"}
  ]
}
`

// detectCli 在给定目录中查找文件名含 "easytier-cli" 的可执行文件，
// 命中多个时优先选择 .exe 后缀（Windows）。
func detectCli(dirs []string) string {
	for _, d := range dirs {
		matches, _ := filepath.Glob(filepath.Join(d, "easytier-cli*"))
		if len(matches) == 0 {
			continue
		}
		for _, m := range matches {
			if strings.EqualFold(filepath.Ext(m), ".exe") {
				return m
			}
		}
		return matches[0]
	}
	return ""
}

// initConfig 首次运行时初始化：config.json 不存在则写入默认配置
// （cli 字段自动探测主程序所在目录与当前目录），并生成 config.json.sample
// 模板供参考。返回本次是否新建了配置。
func initConfig(path string, remote bool) (bool, error) {
	if _, err := os.Stat(path); err == nil {
		return false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	dirs := []string{}
	if exe, e := os.Executable(); e == nil {
		dirs = append(dirs, filepath.Dir(exe))
	}
	// 配置所在目录也参与探测（config 通常与主程序、cli 放在一起）
	dirs = append(dirs, filepath.Dir(path), ".")
	cli := detectCli(dirs)
	if cli == "" {
		cli = "easytier-cli" // 交给 PATH / 相对路径解析
	} else {
		// 探测命中时尽量写相对路径：同目录（或子目录）写相对形式，上一级
		// 仅允许一层 ../xxx，超过一层改用绝对路径。这样配置随目录整体迁移
		// 无需修改；运行时 config() 会把相对路径解析为绝对路径执行，
		// config.json 中始终保持用户可读的相对形式。
		if abs, e := filepath.Abs(cli); e == nil {
			cli = filepath.ToSlash(abs)
			anchors := []string{}
			if exe, e2 := os.Executable(); e2 == nil {
				anchors = append(anchors, filepath.Dir(exe))
			}
			anchors = append(anchors, filepath.Dir(path))
			for _, a := range anchors {
				rel, e3 := filepath.Rel(a, abs)
				if e3 != nil {
					continue
				}
				rel = filepath.ToSlash(rel)
				if !strings.HasPrefix(rel, "../") && rel != ".." {
					cli = rel // 同目录或子目录
					break
				}
				// 仅允许一层 ../：形如 ../xxx，剩余部分不再含 ..
				rest := strings.TrimPrefix(rel, "../")
				if rest != "" && !strings.HasPrefix(rest, "../") && rest != ".." {
					cli = rel
					break
				}
			}
		}
	}
	listen := "127.0.0.1:18888"
	if remote {
		// remote 模式常见部署是端口映射直连，默认监听所有接口
		listen = "0.0.0.0:18888"
	}
	cfg := Config{
		Listen: listen, Cli: cli, TimeoutSeconds: 30,
		AllowedOrigins: []string{},
		Nodes:          []Node{{Name: "本机节点", Address: "127.0.0.1:15888"}},
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return false, err
	}
	if err = os.WriteFile(path, append(b, '\n'), 0600); err != nil {
		return false, err
	}
	sample := filepath.Join(filepath.Dir(path), "config.json.sample")
	if _, e := os.Stat(sample); errors.Is(e, os.ErrNotExist) {
		os.WriteFile(sample, []byte(sampleConfig), 0644) // 模板尽力而为
	}
	return true, nil
}

// buildVersion 由编译时 ldflags 注入（-X main.buildVersion=<构建时间>），
// 源码直接 go build 时为 dev。
var buildVersion = "dev"

func main() {
	path := flag.String("config", "", "配置文件（默认 config.json）")
	demo := flag.Bool("demo", false, "使用离线示例，禁止执行 CLI")
	mode := flag.String("mode", "local", "运行模式：local=仅本机回环访问（默认），remote=允许远程访问（配合端口映射或反向代理）")
	showVersion := flag.Bool("version", false, "显示编译版本号并退出")
	flag.Parse()
	if *showVersion {
		fmt.Printf("EasyTier Web UI build %s\n", buildVersion)
		return
	}
	remote := *mode == "remote"
	if !remote && *mode != "local" {
		log.Fatal("-mode 仅支持 local 或 remote")
	}
	if *path == "" {
		*path = "config.json"
		if exe, err := os.Executable(); err == nil {
			next := filepath.Join(filepath.Dir(exe), "config.json")
			if _, err := os.Stat(next); err == nil {
				*path = next
			}
		}
	}
	if created, err := initConfig(*path, remote); err != nil {
		log.Fatal("初始化配置失败：", err)
	} else if created {
		log.Printf("已生成默认配置 %s（cli 已自动探测），如需调整请修改后重启", *path)
	}
	c, e := config(*path, remote)
	if e != nil {
		log.Fatal(e)
	}
	for _, n := range c.Notes {
		log.Printf("配置提示: %s", n)
	}
	// 账号文件优先放主程序所在目录，写不进去时退回当前目录
	var accountsErr error
	created, reset := false, false
	if exe, err := os.Executable(); err == nil {
		created, reset, accountsErr = ensureAccounts(filepath.Join(filepath.Dir(exe), "accounts.json"))
	}
	if accountsErr != nil {
		created, reset, accountsErr = ensureAccounts("accounts.json")
	}
	if accountsErr != nil {
		log.Fatal("初始化账号文件失败：", accountsErr)
	}
	if created {
		log.Printf("已创建内置管理员账号 admin（初始密码 %s），请立即登录并修改密码！", defaultAdminPass)
	}
	if reset {
		log.Printf("检测到账号密码字段缺失/为空，已重置为默认密码 %s（admin 登录后须强制改密）", defaultAdminPass)
	}
	app := App{c, *demo, remote}
	ln, e := net.Listen("tcp", c.Listen)
	if e != nil {
		log.Fatal(e)
	}
	log.Printf("EasyTier Web UI  build %s  http://%s  demo=%t mode=%s", buildVersion, ln.Addr(), *demo, *mode)
	s := &http.Server{Handler: app.handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	log.Fatal(s.Serve(ln))
}
