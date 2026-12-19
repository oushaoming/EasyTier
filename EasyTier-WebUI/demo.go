package main

import (
	"encoding/json"
	"strings"
)

// Demo requests always terminate here, even if a real CLI is installed.
func sample(q Request, r Result) Result {
	r.Output = "离线演示 · 已校验参数，未执行命令。"
	if q.Action == "list" {
		switch q.Group {
		case "connector":
			r.Output = `[{"url":"tcp://192.0.2.10:11010","status":"Connected"}]`
		case "mapped-listener":
			r.Output = `[{"url":"udp://192.0.2.20:11010"}]`
		case "port-forward":
			r.Output = `{"cfgs":[{"protocol":"tcp","bind_addr":"127.0.0.1:8080","dst_addr":"10.26.0.2:80"}]}`
		case "credential":
			r.Output = `{"credentials":[{"credential_id":"00000000-0000-4000-8000-000000000001","groups":["demo"],"allow_relay":false}]}`
		}
	}
	if q.Group == "peer" && q.Action == "list" {
		var peers []map[string]string
		for _, line := range []string{
			"desktop-main 10.26.0.1 Local - - - - - FullCone",
			"shanghai-nas 10.26.0.2 P2P 3.42 0.0% 1.28GB 428MB udp FullCone",
			"office-mac 10.26.0.3 P2P 12.68 0.0% 846MB 2.16GB tcp Restricted",
			"tokyo-edge 10.26.0.6 Relay(2) 56.21 0.3% 318MB 95MB udp Symmetric",
			"mini-server 10.26.0.8 P2P 8.15 0.0% 3.42GB 692MB udp FullCone",
			"home-router 10.26.0.9 P2P 18.73 0.1% 586MB 121MB tcp PortRestricted",
			"lab-linux 10.26.0.12 Relay(2) 38.44 0.0% 164MB 87MB udp Symmetric",
			"pixel-mobile 10.26.0.15 P2P 21.37 0.0% 72MB 16MB udp FullCone",
		} {
			p := map[string]string{"version": "2.6.4"}
			for i, x := range strings.Fields(line) {
				p[strings.Fields("hostname ipv4 cost lat_ms loss_rate rx_bytes tx_bytes tunnel_proto nat_type")[i]] = x
			}
			peers = append(peers, p)
		}
		b, _ := json.MarshalIndent(peers, "", "  ")
		r.Output = string(b)
		if q.Output == "table" {
			r.Output = "演示表格 · hostname / ipv4 / cost\n"
			for _, p := range peers {
				r.Output += p["hostname"] + "   " + p["ipv4"] + "   " + p["cost"] + "\n"
			}
		}
	}
	return r
}
