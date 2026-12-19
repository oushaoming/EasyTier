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
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

//go:embed static/*
var assets embed.FS

type Node struct{ Name, Address string }
type Config struct {
	Listen, Cli         string
	TimeoutSeconds      int
	AllowServiceChanges bool
	Nodes               []Node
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
	Demo bool
}

func config(path string) (Config, error) {
	var c Config
	b, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err = dec.Decode(&c); err != nil {
		return c, err
	}
	if dec.Decode(new(any)) != io.EOF {
		return c, errors.New("配置末尾有多余内容")
	}
	addr, err := netip.ParseAddrPort(c.Listen)
	if err != nil || !addr.Addr().IsLoopback() {
		return c, errors.New("listen 必须是本机回环地址和端口")
	}
	if len(c.Nodes) == 0 || c.Cli == "" || c.TimeoutSeconds < 1 || c.TimeoutSeconds > 600 {
		return c, errors.New("请配置 nodes、cli 和 timeoutSeconds (1–600)")
	}
	for _, n := range c.Nodes {
		a, e := netip.ParseAddrPort(n.Address)
		if e != nil || a.Port() == 0 || strings.TrimSpace(n.Name) == "" {
			return c, fmt.Errorf("无效节点 %q，请填写名称和 IP:端口", n.Name)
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

func hasOption(options []string, v string) bool {
	for _, o := range options {
		if o == v {
			return true
		}
	}
	return false
}

func (app App) build(r Request) ([]string, error) {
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
	args := []string{"--rpc-portal", app.Nodes[r.Node].Address, "--output", r.Output}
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
	args, err := app.build(r)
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
func (app App) handler() http.Handler {
	mux := http.NewServeMux()
	sub, _ := fs.Sub(assets, "static")
	mux.Handle("/", http.FileServer(http.FS(sub)))
	// 手动检查 HTTP 方法，替代 Go 1.22+ 的 "GET /path" 路由模式，
	// 使 Go 1.20（支持 Windows 7 的最后版本）也能编译本程序。
	mux.HandleFunc("/api/catalog", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", 405)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"groups": groups, "nodes": app.Nodes, "demo": app.Demo, "service": app.AllowServiceChanges || app.Demo})
	})
	mux.HandleFunc("/api/run", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", 405)
			return
		}
		if r.Header.Get("Content-Type") != "application/json" || r.Header.Get("X-EasyTier") != "webui" || r.Header.Get("Origin") != "http://"+r.Host {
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
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(app.run(r.Context(), q))
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil || host != "localhost" && !net.ParseIP(host).IsLoopback() {
			http.Error(w, "仅允许本机访问", 403)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
}
func main() {
	path := flag.String("config", "", "配置文件（默认 config.json）")
	demo := flag.Bool("demo", false, "使用离线示例，禁止执行 CLI")
	flag.Parse()
	if *path == "" {
		*path = "config.json"
		if exe, err := os.Executable(); err == nil {
			next := filepath.Join(filepath.Dir(exe), "config.json")
			if _, err := os.Stat(next); err == nil {
				*path = next
			}
		}
	}
	c, e := config(*path)
	if e != nil {
		log.Fatal(e)
	}
	app := App{c, *demo}
	ln, e := net.Listen("tcp", c.Listen)
	if e != nil {
		log.Fatal(e)
	}
	log.Printf("EasyTier Web UI  http://%s  demo=%t", ln.Addr(), *demo)
	s := &http.Server{Handler: app.handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	log.Fatal(s.Serve(ln))
}
