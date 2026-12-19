package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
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
	} {
		b, _ := json.Marshal(Config{Listen: tc.listen, Cli: "mock-cli", Nodes: []Node{{"test", tc.rpc}}, TimeoutSeconds: 3})
		if err := os.WriteFile(file, b, 0600); err != nil {
			t.Fatal(err)
		}
		c, e := config(file)
		if (e == nil) != tc.valid {
			t.Fatal(tc, c, e)
		}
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
						if _, e := app.build(Request{Group: g.ID, Action: a.ID, Output: "json", Preview: true}); e == nil {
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
					if _, e := app.build(q); e == nil {
						t.Fatal("unconfirmed write")
					}
					q.Confirm = true
					if g.ID == "service" {
						if _, e := app.build(q); e == nil {
							t.Fatal("service lock bypass")
						}
					}
				}
				q.Preview = true
				args, e := app.build(q)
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
		args, err := app.build(q)
		if err != nil || strings.Join(args[4:], " ") != tc.want {
			t.Fatal(args, err)
		}
	}
}
func TestHTTP(t *testing.T) {
	app := fake()
	app.Demo = true
	for _, origin := range []string{"http://localhost:8888", "http://untrusted.invalid"} {
		r := httptest.NewRequest("POST", "http://localhost:8888/api/run", strings.NewReader(`{"Group":"peer","Action":"list","Output":"json"}`))
		r.Header.Set("Origin", origin)
		r.Header.Set("X-EasyTier", "webui")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		app.handler().ServeHTTP(w, r)
		if origin == "http://localhost:8888" {
			if w.Code != 200 || !strings.Contains(w.Body.String(), "desktop-main") {
				t.Fatal(w)
			}
		} else if w.Code != 403 {
			t.Fatal(w)
		}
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
		if _, e := app.build(q); e == nil {
			t.Fatal(q)
		}
	}
}
