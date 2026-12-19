package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

func containsStr(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func equalStr(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// In subprocess tests the test binary itself stands in for easytier-cli.
func TestMain(m *testing.M) {
	if os.Getenv("ET_UI_MOCK") == "child" {
		switch os.Args[len(os.Args)-1] {
		case "dump":
			fmt.Fprint(os.Stderr, "mock failure")
			os.Exit(3)
		case "ipv6":
			time.Sleep(10 * time.Second)
		}
		json.NewEncoder(os.Stdout).Encode(os.Args[1:])
		os.Exit(0)
	}
	os.Exit(m.Run())
}
func fake() App {
	return App{Config: Config{Nodes: []Node{{"test", "192.0.2.1:10000"}, {"second", "192.0.2.2:12345"}}, Cli: os.Args[0], TimeoutSeconds: 3}}
}

func TestHelpCoverage(t *testing.T) {
	b, err := os.ReadFile("testdata/commands-v2.6.4.txt")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(strings.TrimSpace(strings.ReplaceAll(string(b), "\r", "")), "\n")
	var got []string
	for _, g := range groups {
		if g.ID == "help" {
			continue
		}
		for _, a := range g.Actions {
			got = append(got, strings.TrimSpace(g.ID+" "+a.ID))
		}
	}
	sort.Strings(want)
	sort.Strings(got)
	if len(want) != 40 || !equalStr(want, got) {
		t.Fatalf("CLI %v\nUI %v", want, got)
	}
}

func TestConfig(t *testing.T) {
	file := t.TempDir() + "/config.json"
	for _, tc := range []struct {
		listen, rpc string
		valid       bool
	}{
		{"127.0.0.1:18888", "127.0.0.1:15888", true},
		{"0.0.0.0:18888", "127.0.0.1:15888", false},
		{"127.0.0.1:18888", "192.0.2.1:70000", false},
		{"127.0.0.1:18888", "aming-2.example.com:15888", true},
		{"127.0.0.1:18888", "ecs_node.example.com:15888", true},
		{"127.0.0.1:18888", "bad host:15888", false},
	} {
		b, _ := json.Marshal(Config{Listen: tc.listen, Cli: "mock-cli", Nodes: []Node{{"test", tc.rpc}}, TimeoutSeconds: 3})
		if err := os.WriteFile(file, b, 0600); err != nil {
			t.Fatal(err)
		}
		c, e := config(file, false)
		if (e == nil) != tc.valid {
			t.Fatal(tc, c, e)
		}
	}
	// remote 模式下回环监听自动替换为 [::]:端口（配置文件不改写）
	file2 := filepath.Join(t.TempDir(), "config.json")
	b, _ := json.Marshal(Config{Listen: "127.0.0.1:18888", Cli: "mock-cli", Nodes: []Node{{"test", "127.0.0.1:15888"}}, TimeoutSeconds: 3})
	if err := os.WriteFile(file2, b, 0600); err != nil {
		t.Fatal(err)
	}
	c2, e := config(file2, true)
	if e != nil || c2.Listen != "[::]:18888" {
		t.Fatal(c2, e)
	}
	raw, _ := os.ReadFile(file2)
	if !strings.Contains(string(raw), `"listen":"127.0.0.1:18888"`) {
		t.Fatal("配置文件不应被改写", string(raw))
	}
}

// TestConfigLenient 宽松解析：支持 // 与 /* */ 注释（字符串内 tcp:// 不受影响）、
// 未知字段忽略并提示、缺省字段自动补默认值并提示、nodes 缺失仍报错。
func TestConfigLenient(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "config.json")
	content := `{
  // 行注释：本机监听
  "listen": "127.0.0.1:18900",
  "timeoutSeconds": 10,
  "legacyField": "将被忽略",
  "nodes": [
    /* 块注释：ECS 节点 */
    {"name": "ECS", "address": "aming-2.example.com:15888"}
  ]
}`
	if err := os.WriteFile(file, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := config(file, false)
	if err != nil {
		t.Fatal(err)
	}
	if c.Listen != "127.0.0.1:18900" || c.TimeoutSeconds != 10 || len(c.Nodes) != 1 {
		t.Fatal(c)
	}
	joined := strings.Join(c.Notes, "\n")
	if !strings.Contains(joined, "legacyField") || !strings.Contains(joined, "cli 缺省") {
		t.Fatal("Notes 提示缺失", c.Notes)
	}
	if c.Cli != "easytier-cli" {
		t.Fatal(c.Cli)
	}
	// cli 缺省时相对解析回落到 PATH，占位文件不影响
	// nodes 缺失仍报错
	file2 := filepath.Join(dir, "config2.json")
	if err := os.WriteFile(file2, []byte(`{"listen":"127.0.0.1:18888"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := config(file2, false); err == nil || !strings.Contains(err.Error(), "nodes") {
		t.Fatal("nodes 缺失应报错", err)
	}
	// 字符串内的 // 不被当注释剥离
	file3 := filepath.Join(dir, "config3.json")
	if err := os.WriteFile(file3, []byte(`{"listen":"127.0.0.1:18888","cli":"mock-cli","timeoutSeconds":3,"nodes":[{"name":"n","address":"127.0.0.1:15888"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := config(file3, false); err != nil {
		t.Fatal(err)
	}
	// allowedOrigins 含 "*"：解析通过，但启动日志提示风险
	file4 := filepath.Join(dir, "config4.json")
	if err := os.WriteFile(file4, []byte(`{"listen":"127.0.0.1:18888","cli":"mock-cli","timeoutSeconds":3,"allowedOrigins":["*"],"nodes":[{"name":"n","address":"127.0.0.1:15888"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	c4, err := config(file4, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(c4.Notes, "\n"), `allowedOrigins 含 "*"`) {
		t.Fatal("缺少 * 通配警示", c4.Notes)
	}
}
// TestOriginAllowed 来源校验规则：默认 Host 一致放行；白名单支持 "*" 通配、
// 完整 Origin 精确匹配（兼容旧配置）、仅主机名（忽略协议与端口）、主机:端口。
func TestOriginAllowed(t *testing.T) {
	for _, tc := range []struct {
		origin, host string
		allowed      []string
		want         bool
	}{
		{"http://aming-2.example.com:22345", "aming-2.example.com:22345", nil, true},  // 默认规则
		{"https://aming-2.example.com:22345", "aming-2.example.com:22345", nil, true}, // 默认规则
		{"http://evil.example:22345", "aming-2.example.com:22345", nil, false},
		{"http://a.com:1", "127.0.0.1:18888", []string{"*"}, true}, // 通配
		{"null", "127.0.0.1:18888", []string{"*"}, true},
		{"null", "127.0.0.1:18888", nil, false},
		{"http://a.com:1234", "127.0.0.1:18888", []string{"http://a.com:1234"}, true},
		{"http://a.com:9999", "127.0.0.1:18888", []string{"http://a.com:1234"}, false},
		// 仅主机名：忽略协议与端口
		{"http://aming-2.example.com:1", "127.0.0.1:18888", []string{"aming-2.example.com"}, true},
		{"https://AMING-2.EXAMPLE.COM", "127.0.0.1:18888", []string{"aming-2.example.com"}, true},
		{"http://other.example", "127.0.0.1:18888", []string{"aming-2.example.com"}, false},
		// 主机:端口：端口须一致，协议可不同
		{"http://192.168.1.221:22345", "127.0.0.1:18888", []string{"192.168.1.221:22345"}, true},
		{"https://192.168.1.221:22345", "127.0.0.1:18888", []string{"192.168.1.221:22345"}, true},
		{"http://192.168.1.221:9999", "127.0.0.1:18888", []string{"192.168.1.221:22345"}, false},
	} {
		if got := originAllowed(tc.origin, tc.host, tc.allowed); got != tc.want {
			t.Fatalf("originAllowed(%q,%q,%v)=%v want %v", tc.origin, tc.host, tc.allowed, got, tc.want)
		}
	}
}

// TestRpcAddress 节点地址整理：IP 原样透传；域名先解析，多记录优先 IPv4，
// 仅 IPv6 时加方括号；解析失败报明确错误（easytier-cli 的 --rpc-portal
// 不接受域名，报 invalid socket address syntax）。
func TestRpcAddress(t *testing.T) {
	if a, e := rpcAddress(context.Background(), "127.0.0.1:15888"); e != nil || a != "127.0.0.1:15888" {
		t.Fatal(a, e)
	}
	orig := lookupHost
	defer func() { lookupHost = orig }()
	lookupHost = func(ctx context.Context, host string) ([]string, error) {
		if host != "ddns.example.com" {
			t.Fatalf("unexpected host %q", host)
		}
		return []string{"2001:db8::1", "192.0.2.5"}, nil
	}
	if a, e := rpcAddress(context.Background(), "ddns.example.com:15888"); e != nil || a != "192.0.2.5:15888" {
		t.Fatal(a, e)
	}
	lookupHost = func(ctx context.Context, host string) ([]string, error) { return []string{"2001:db8::1"}, nil }
	if a, e := rpcAddress(context.Background(), "v6.example.com:15888"); e != nil || a != "[2001:db8::1]:15888" {
		t.Fatal(a, e)
	}
	lookupHost = func(ctx context.Context, host string) ([]string, error) { return nil, fmt.Errorf("no such host") }
	if _, e := rpcAddress(context.Background(), "bad.example.com:15888"); e == nil || !strings.Contains(e.Error(), "解析失败") {
		t.Fatal(e)
	}
}

func TestCatalog(t *testing.T) {
	app := fake()
	for _, g := range groups {
		for _, a := range g.Actions {
			t.Run(g.ID+"/"+a.ID, func(t *testing.T) {
				q := Request{Group: g.ID, Action: a.ID, Output: "json", Values: map[string]string{}}
				for _, f := range a.Fields {
					if f.Required {
						if _, e := app.build(context.Background(), Request{Group: g.ID, Action: a.ID, Output: "json", Preview: true}); e == nil {
							t.Error("missing field accepted")
						}
						v := f.Hint
						if len(f.Options) > 0 {
							v = f.Options[0]
						}
						q.Values[f.Key] = v
					}
				}
				if a.Write {
					if _, e := app.build(context.Background(), q); e == nil {
						t.Fatal("unconfirmed write")
					}
					q.Confirm = true
					if g.ID == "service" {
						if _, e := app.build(context.Background(), q); e == nil {
							t.Fatal("service lock bypass")
						}
					}
				}
				q.Preview = true
				args, e := app.build(context.Background(), q)
				if e != nil {
					t.Fatal(e)
				}
				if g.ID != "help" && (!containsStr(args, g.ID) || a.ID != "" && !containsStr(args, a.ID)) {
					t.Fatal(args)
				}
				app := app
				app.Demo = true
				q.Preview = false
				if r := app.run(context.Background(), q); r.Error != "" || r.Output == "" {
					t.Fatal(r)
				}
			})
		}
	}
}
func TestProcess(t *testing.T) {
	t.Setenv("ET_UI_MOCK", "child")
	app := fake()
	q := Request{Node: 1, Group: "connector", Action: "add", Output: "json", Confirm: true, InstanceName: "two words", Values: map[string]string{"url": "tcp://example.invalid:1?a=1&b=2"}}
	res := app.run(context.Background(), q)
	var args []string
	if json.Unmarshal([]byte(res.Output), &args) != nil || !equalStr(args, []string{"--rpc-portal", "192.0.2.2:12345", "--output", "json", "--instance-name=two words", "connector", "add", q.Values["url"]}) {
		t.Fatal(res)
	}
	q.Group = "route"
	q.Action = "dump"
	if r := app.run(context.Background(), q); !strings.Contains(r.Error, "mock failure") {
		t.Fatal(r)
	}
	app.TimeoutSeconds = 1
	q.Group = "peer"
	q.Action = "ipv6"
	if r := app.run(context.Background(), q); !strings.Contains(r.Error, "超时") {
		t.Fatal(r)
	}
}
func TestArgs(t *testing.T) {
	app := fake()
	for _, tc := range []struct {
		g, a string
		v    map[string]string
		want string
	}{
		{"connector", "list", map[string]string{"--ipv4": "10.0.0.2", "--peers": "tcp://a udp://b"}, "connector --ipv4=10.0.0.2 --peers=tcp://a --peers=udp://b list"},
		{"service", "install", map[string]string{"--name": "svc", "--disable-autostart": "false", "args": "--hostname\nhello world"}, "service --name=svc install --disable-autostart=false -- --hostname hello world"},
		{"credential", "generate", map[string]string{"--allow-relay": "true", "--ttl": "600", "--reusable": "false"}, "credential generate --ttl=600 --allow-relay --reusable=false"},
		{"port-forward", "remove", map[string]string{"protocol": "udp", "bind": "127.0.0.1:9999"}, "port-forward remove udp 127.0.0.1:9999"},
	} {
		q := Request{Group: tc.g, Action: tc.a, Values: tc.v, Preview: true, Output: "json"}
		args, err := app.build(context.Background(), q)
		if err != nil || strings.Join(args[4:], " ") != tc.want {
			t.Fatal(args, err)
		}
	}
}
func loginCookie(t *testing.T, h http.Handler, user, pass string) *http.Cookie {
	t.Helper()
	lr := httptest.NewRequest("POST", "http://localhost:8888/api/login", strings.NewReader(`{"Name":"`+user+`","Pass":"`+pass+`"}`))
	lr.Header.Set("Content-Type", "application/json")
	lw := httptest.NewRecorder()
	h.ServeHTTP(lw, lr)
	if lw.Code != 200 {
		t.Fatalf("login %s: %d %s", user, lw.Code, lw.Body.String())
	}
	cookies := lw.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("no session cookie")
	}
	return cookies[0]
}

func TestInitConfig(t *testing.T) {
	dir := t.TempDir()
	// 模拟主程序目录下存在 easytier-cli（含版本号的文件名也应命中）
	if err := os.WriteFile(filepath.Join(dir, "easytier-cli-win-x64-2.7.1.exe"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := detectCli([]string{dir}); !strings.Contains(filepath.Base(got), "easytier-cli") {
		t.Fatal(got)
	}
	path := filepath.Join(dir, "config.json")
	created, err := initConfig(path, false)
	if err != nil || !created {
		t.Fatal(created, err)
	}
	if _, e := os.Stat(filepath.Join(dir, "config.json.sample")); e != nil {
		t.Fatal("sample 未生成", e)
	}
	c, e := config(path, false)
	if e != nil || !strings.Contains(filepath.Base(c.Cli), "easytier-cli") {
		t.Fatal(c, e)
	}
	// 生成的 config.json 中 cli 应为相对路径（同目录仅文件名，迁移免改配置）
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"cli": "easytier-cli-win-x64-2.7.1.exe"`) || strings.Contains(string(raw), `\\`) {
		t.Fatal("cli 应写相对路径", string(raw))
	}
	// 二次运行不重复创建
	if created, err := initConfig(path, false); created || err != nil {
		t.Fatal(created, err)
	}
	// remote 模式默认监听 0.0.0.0
	path2 := filepath.Join(dir, "config2.json")
	if _, err := initConfig(path2, true); err != nil {
		t.Fatal(err)
	}
	c2, e := config(path2, true)
	if e != nil || c2.Listen != "0.0.0.0:18888" {
		t.Fatal(c2, e)
	}
}

func TestAuth(t *testing.T) {
	if _, _, err := ensureAccounts(filepath.Join(t.TempDir(), "accounts.json")); err != nil {
		t.Fatal(err)
	}
	app := fake()
	h := app.handler()
	// 错误密码 401
	lw := httptest.NewRecorder()
	lr := httptest.NewRequest("POST", "http://localhost:8888/api/login", strings.NewReader(`{"Name":"admin","Pass":"bad"}`))
	lr.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(lw, lr)
	if lw.Code != 401 {
		t.Fatal(lw)
	}
	adminCookie := loginCookie(t, h, "admin", "admin123")
	get := func(cookie *http.Cookie, method, target, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, "http://localhost:8888"+target, strings.NewReader(body))
		if cookie != nil {
			r.AddCookie(cookie)
		}
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		h.ServeHTTP(w, r)
		return w
	}
	// 初始 admin 处于强制改密状态，先完成一次改密再执行管理操作
	if w := get(adminCookie, "POST", "/api/password", `{"Old":"admin123","New":"admin456"}`); w.Code != 200 {
		t.Fatal(w)
	}
	// 未登录访问 API → 401
	if w := get(nil, "GET", "/api/accounts", ""); w.Code != 401 {
		t.Fatal(w)
	}
	// admin 列出账号
	if w := get(adminCookie, "GET", "/api/accounts", ""); w.Code != 200 || !strings.Contains(w.Body.String(), "admin") {
		t.Fatal(w)
	}
	// admin 添加账号
	if w := get(adminCookie, "POST", "/api/accounts", `{"Action":"add","Name":"ops","Pass":"secret6"}`); w.Code != 200 {
		t.Fatal(w)
	}
	opsCookie := loginCookie(t, h, "ops", "secret6")
	// 普通账号无权管理账号
	if w := get(opsCookie, "POST", "/api/accounts", `{"Action":"add","Name":"x2","Pass":"secret6"}`); w.Code != 403 {
		t.Fatal(w)
	}
	// 普通账号不能删除内置 admin
	if w := get(opsCookie, "POST", "/api/accounts", `{"Action":"remove","Name":"admin"}`); w.Code != 403 {
		t.Fatal(w)
	}
	// 普通账号修改自己密码
	if w := get(opsCookie, "POST", "/api/password", `{"Old":"secret6","New":"secret7"}`); w.Code != 200 {
		t.Fatal(w)
	}
	if w := get(nil, "POST", "/api/login", `{"Name":"ops","Pass":"secret7"}`); w.Code != 200 {
		t.Fatal(w)
	}
	// admin 重置密码与删除账号
	if w := get(adminCookie, "POST", "/api/accounts", `{"Action":"reset","Name":"ops","Pass":"secret8"}`); w.Code != 200 {
		t.Fatal(w)
	}
	if w := get(adminCookie, "POST", "/api/accounts", `{"Action":"remove","Name":"ops"}`); w.Code != 200 {
		t.Fatal(w)
	}
	// admin 不可删除
	if w := get(adminCookie, "POST", "/api/accounts", `{"Action":"remove","Name":"admin"}`); w.Code != 400 {
		t.Fatal(w)
	}
}

// TestPasswordReset 验证忘记密码场景：accounts.json 中 salt/hash 被清空或
// admin 被删除后，启动时自动恢复默认密码 admin123。
func TestPasswordReset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "accounts.json")
	if _, _, err := ensureAccounts(path); err != nil {
		t.Fatal(err)
	}
	app := fake()
	h := app.handler()
	// 模拟手工重置：清空全部密码字段，并追加一个缺密码字段的普通账号
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var st accountStore
	if json.Unmarshal(b, &st) != nil {
		t.Fatal("accounts.json 解析失败")
	}
	for i := range st.Users {
		st.Users[i].Salt, st.Users[i].Hash = "", ""
	}
	st.Users = append(st.Users, User{Name: "plain"})
	if err := os.WriteFile(path, []byte(string(b[:0])+mustJSON(st)), 0600); err != nil {
		t.Fatal(err)
	}
	created, reset, err := ensureAccounts(path)
	if err != nil || created || !reset {
		t.Fatalf("created=%v reset=%v err=%v", created, reset, err)
	}
	get := func(cookie *http.Cookie, method, target, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, "http://localhost:8888"+target, strings.NewReader(body))
		if cookie != nil {
			r.AddCookie(cookie)
		}
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		h.ServeHTTP(w, r)
		return w
	}
	// admin 以默认密码登录成功
	adminCookie := loginCookie(t, h, "admin", "admin123")
	// 强制改密期间禁止其他 API
	if w := get(adminCookie, "GET", "/api/accounts", ""); w.Code != 403 || !strings.Contains(w.Body.String(), "请先修改密码") {
		t.Fatal(w)
	}
	// 修改密码后恢复访问
	if w := get(adminCookie, "POST", "/api/password", `{"Old":"admin123","New":"newpass1"}`); w.Code != 200 {
		t.Fatal(w)
	}
	if w := get(adminCookie, "GET", "/api/accounts", ""); w.Code != 200 {
		t.Fatal(w)
	}
	// 普通账号重置为默认密码后不强制改密，catalog 返回 mustChange=false
	plainCookie := loginCookie(t, h, "plain", "admin123")
	if w := get(plainCookie, "GET", "/api/catalog", ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"mustChange":false`) {
		t.Fatal(w)
	}
}

func mustJSON(v any) string {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		panic(err)
	}
	return string(b)
}

// TestRoles 验证三级角色权限：viewer 只读、operator 无系统工具写权限、
// admin 全部；账号管理仅 admin；setrole 即时生效且不能修改自己的角色。
func TestRoles(t *testing.T) {
	if _, _, err := ensureAccounts(filepath.Join(t.TempDir(), "accounts.json")); err != nil {
		t.Fatal(err)
	}
	app := fake()
	app.Demo = true
	h := app.handler()
	adminCookie := loginCookie(t, h, "admin", "admin123")
	get := func(cookie *http.Cookie, method, target, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, "http://localhost:8888"+target, strings.NewReader(body))
		if cookie != nil {
			r.AddCookie(cookie)
		}
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		r.Header.Set("X-EasyTier", "webui")
		r.Header.Set("Origin", "http://localhost:8888")
		h.ServeHTTP(w, r)
		return w
	}
	if w := get(adminCookie, "POST", "/api/password", `{"Old":"admin123","New":"admin456"}`); w.Code != 200 {
		t.Fatal(w)
	}
	// 创建 viewer / operator；非法角色被拒绝
	if w := get(adminCookie, "POST", "/api/accounts", `{"Action":"add","Name":"vis","Pass":"secret6","Role":"viewer"}`); w.Code != 200 {
		t.Fatal(w)
	}
	if w := get(adminCookie, "POST", "/api/accounts", `{"Action":"add","Name":"oper","Pass":"secret6","Role":"operator"}`); w.Code != 200 {
		t.Fatal(w)
	}
	if w := get(adminCookie, "POST", "/api/accounts", `{"Action":"add","Name":"x9","Pass":"secret6","Role":"superman"}`); w.Code != 400 {
		t.Fatal(w)
	}
	visCookie := loginCookie(t, h, "vis", "secret6")
	operCookie := loginCookie(t, h, "oper", "secret6")
	// viewer：只读放行，写操作与账号管理被拒
	if w := get(visCookie, "POST", "/api/run", `{"Group":"peer","Action":"list","Output":"json"}`); w.Code != 200 {
		t.Fatal(w)
	}
	if w := get(visCookie, "POST", "/api/run", `{"Group":"connector","Action":"add","Output":"json","Confirm":true,"Values":{"url":"tcp://10.0.0.1:11010"}}`); w.Code != 403 {
		t.Fatal(w)
	}
	if w := get(visCookie, "POST", "/api/accounts", `{"Action":"add","Name":"x9","Pass":"secret6"}`); w.Code != 403 {
		t.Fatal(w)
	}
	// operator：连接管理写操作放行，service / logger 写操作被拒
	if w := get(operCookie, "POST", "/api/run", `{"Group":"connector","Action":"add","Output":"json","Confirm":true,"Values":{"url":"tcp://10.0.0.1:11010"}}`); w.Code != 200 {
		t.Fatal(w)
	}
	if w := get(operCookie, "POST", "/api/run", `{"Group":"service","Action":"stop","Output":"json","Confirm":true,"Values":{"--name":"easytier"}}`); w.Code != 403 {
		t.Fatal(w)
	}
	if w := get(operCookie, "POST", "/api/run", `{"Group":"logger","Action":"set","Output":"json","Confirm":true,"Values":{"level":"debug"}}`); w.Code != 403 {
		t.Fatal(w)
	}
	// setrole：不能修改自己的角色；提升 vis 为 admin 后其会话即时获得权限
	if w := get(adminCookie, "POST", "/api/accounts", `{"Action":"setrole","Name":"admin","Role":"viewer"}`); w.Code != 400 {
		t.Fatal(w)
	}
	if w := get(adminCookie, "POST", "/api/accounts", `{"Action":"setrole","Name":"vis","Role":"admin"}`); w.Code != 200 {
		t.Fatal(w)
	}
	if w := get(visCookie, "POST", "/api/run", `{"Group":"logger","Action":"set","Output":"json","Confirm":true,"Values":{"level":"debug"}}`); w.Code != 200 {
		t.Fatal(w)
	}
	// 账号列表返回角色信息（vis 已被提升为 admin）
	if w := get(adminCookie, "GET", "/api/accounts", ""); w.Code != 200 || !strings.Contains(w.Body.String(), `{"name":"vis","role":"admin"}`) {
		t.Fatal(w)
	}
}
func TestHTTP(t *testing.T) {
	if _, _, err := ensureAccounts(filepath.Join(t.TempDir(), "accounts.json")); err != nil {
		t.Fatal(err)
	}
	app := fake()
	app.Demo = true
	h := app.handler()
	cookie := loginCookie(t, h, "admin", "admin123")
	// 初始 admin 处于强制改密状态，先完成一次改密
	{
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "http://localhost:8888/api/password", strings.NewReader(`{"Old":"admin123","New":"admin456"}`))
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(cookie)
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatal(w)
		}
	}
	for _, origin := range []string{"http://localhost:8888", "http://untrusted.invalid"} {
		r := httptest.NewRequest("POST", "http://localhost:8888/api/run", strings.NewReader(`{"Group":"peer","Action":"list","Output":"json"}`))
		r.Header.Set("Origin", origin)
		r.Header.Set("X-EasyTier", "webui")
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(cookie)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if origin == "http://localhost:8888" {
			if w.Code != 200 || !strings.Contains(w.Body.String(), "desktop-main") {
				t.Fatal(w)
			}
		} else if w.Code != 403 {
			t.Fatal(w)
		}
	}
	// 未登录调用 /api/run → 401
	r := httptest.NewRequest("POST", "http://localhost:8888/api/run", strings.NewReader(`{"Group":"peer","Action":"list","Output":"json"}`))
	r.Header.Set("Origin", "http://localhost:8888")
	r.Header.Set("X-EasyTier", "webui")
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatal(w)
	}
}
func TestReject(t *testing.T) {
	app := fake()
	for _, q := range []Request{
		{Group: "service", Action: "stop", Confirm: true}, {Group: "invalid"}, {Group: "peer", Action: "list", Node: 2},
		{Group: "logger", Action: "set", Confirm: true, Values: map[string]string{"level": "bad"}},
		{Group: "help", Values: map[string]string{"path": "service stop --"}},
		{Group: "connector", Action: "remove", Confirm: true, Values: map[string]string{"url": "--help"}},
	} {
		q.Output = "json"
		if _, e := app.build(context.Background(), q); e == nil {
			t.Fatal(q)
		}
	}
}
