package gateway

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func loginForTopologyTest(t *testing.T, h http.Handler) *http.Cookie {
	t.Helper()
	rec := adminRequest(h, "POST", "/api/login", map[string]string{
		"username": "admin",
		"password": "TEST_ONLY_ADMIN_PASSWORD",
	}, nil, "")
	if rec.Code != 200 {
		t.Fatalf("login failed: %d %s", rec.Code, rec.Body.String())
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("missing session cookie")
	}
	return cookies[0]
}

func TestTopologyDefaultAndRoundTrip(t *testing.T) {
	a, h := testAdmin(t)
	cookie := loginForTopologyTest(t, h)

	// Default topology should be returned when topology.json does not exist.
	rec := adminRequest(h, "GET", "/api/topology", nil, cookie, "")
	if rec.Code != 200 {
		t.Fatalf("GET /api/topology status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var initial TopologyDocument
	if err := json.Unmarshal(rec.Body.Bytes(), &initial); err != nil {
		t.Fatalf("decode initial topology: %v", err)
	}
	if len(initial.Canvases) != 1 || initial.ActiveCanvasID != initial.Canvases[0].ID {
		t.Fatalf("unexpected default topology: %+v", initial)
	}

	// Save multi-canvas topology.
	doc := TopologyDocument{
		Version:        1,
		ActiveCanvasID: "client-plan",
		Canvases: []TopologyCanvas{
			{
				ID:          "home-network",
				Name:        "我家网络",
				Description: "弱电箱 + 书房机柜",
				Viewport:    TopologyViewport{X: 120, Y: 40, Zoom: 1.15},
				Zones: []TopologyZone{
					{ID: "z1", Title: "弱电箱", X: 20, Y: 20, Width: 420, Height: 220, Color: "brand"},
				},
				Nodes: []TopologyNode{
					{
						ID:       "n1",
						Type:     "router",
						Name:     "主路由",
						Subtitle: "OpenWrt N100",
						IP:       "192.168.1.1",
						Icon:     "/icons/builtin/network.svg",
						Color:    "cyan",
						Size:     "normal",
						URL:      "http://192.168.1.1",
						Notes:    "主拨号 + DHCP",
						X:        100.25,
						Y:        140.75,
					},
					{
						ID:    "n2",
						Type:  "nas",
						Name:  "群晖 NAS",
						IP:    "192.168.1.20",
						Color: "emerald",
						X:     420,
						Y:     140,
					},
				},
				Edges: []TopologyEdge{
					{
						ID:         "e1",
						Source:     "n1",
						SourcePort: "right",
						Target:     "n2",
						TargetPort: "left",
						Label:      "2.5G 网线",
						Style:      "orthogonal",
						Animated:   true,
						Color:      "cyan",
					},
				},
			},
			{
				ID:          "client-plan",
				Name:        "朋友家方案",
				Description: "三室一厅全屋 Mesh",
				Viewport:    TopologyViewport{X: 0, Y: 0, Zoom: 1},
				Zones:       []TopologyZone{},
				Nodes:       []TopologyNode{},
				Edges:       []TopologyEdge{},
			},
		},
	}

	saveRec := adminRequest(h, "PUT", "/api/topology", doc, cookie, "")
	if saveRec.Code != 200 {
		t.Fatalf("PUT /api/topology status = %d, body = %s", saveRec.Code, saveRec.Body.String())
	}

	readRec := adminRequest(h, "GET", "/api/topology", nil, cookie, "")
	if readRec.Code != 200 {
		t.Fatalf("GET after PUT status = %d", readRec.Code)
	}
	var loaded TopologyDocument
	if err := json.Unmarshal(readRec.Body.Bytes(), &loaded); err != nil {
		t.Fatalf("decode loaded topology: %v", err)
	}
	if len(loaded.Canvases) != 2 || loaded.ActiveCanvasID != "client-plan" {
		t.Fatalf("unexpected canvases after reload: %+v", loaded)
	}
	if len(loaded.Canvases[0].Nodes) != 2 || len(loaded.Canvases[0].Edges) != 1 || len(loaded.Canvases[0].Zones) != 1 {
		t.Fatalf("unexpected canvas 0 contents: %+v", loaded.Canvases[0])
	}
	if _, err := os.Stat(a.topologyPath()); err != nil {
		t.Fatalf("topology file missing on disk: %v", err)
	}
}

func TestTopologyValidation(t *testing.T) {
	_, h := testAdmin(t)
	cookie := loginForTopologyTest(t, h)

	cases := []struct {
		name string
		doc  TopologyDocument
	}{
		{
			name: "empty canvases",
			doc:  TopologyDocument{Version: 1, Canvases: []TopologyCanvas{}},
		},
		{
			name: "dangerous url scheme",
			doc: TopologyDocument{
				Version: 1,
				Canvases: []TopologyCanvas{{
					ID:   "c1",
					Name: "测试",
					Nodes: []TopologyNode{{
						ID:   "n1",
						Type: "router",
						Name: "路由器",
						URL:  "javascript:alert(1)",
					}},
				}},
			},
		},
		{
			name: "invalid icon traversal",
			doc: TopologyDocument{
				Version: 1,
				Canvases: []TopologyCanvas{{
					ID:   "c1",
					Name: "测试",
					Nodes: []TopologyNode{{
						ID:   "n1",
						Type: "router",
						Name: "路由器",
						Icon: "/icons/../secret.svg",
					}},
				}},
			},
		},
		{
			name: "dangling edge",
			doc: TopologyDocument{
				Version: 1,
				Canvases: []TopologyCanvas{{
					ID:   "c1",
					Name: "测试",
					Nodes: []TopologyNode{{
						ID:   "n1",
						Type: "router",
						Name: "路由器",
					}},
					Edges: []TopologyEdge{{
						ID:     "e1",
						Source: "n1",
						Target: "missing",
					}},
				}},
			},
		},
		{
			name: "missing interface port reference",
			doc: TopologyDocument{
				Version: 1,
				Canvases: []TopologyCanvas{{
					ID:   "c1",
					Name: "测试",
					Nodes: []TopologyNode{
						{
							ID:    "m1",
							Type:  "modem",
							Name:  "光猫",
							Ports: []TopologyPort{{ID: "p1", Name: "LAN1", Rate: "2.5G"}},
						},
						{
							ID:    "v1",
							Type:  "vm",
							Name:  "软路由 VM",
							Ports: []TopologyPort{{ID: "eth0", Name: "eth0", Rate: "2.5G"}},
						},
					},
					Edges: []TopologyEdge{{
						ID:                "e1",
						Source:            "m1",
						SourceInterfaceID: "nonexistent",
						Target:            "v1",
						TargetInterfaceID: "eth0",
					}},
				}},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := adminRequest(h, "PUT", "/api/topology", tc.doc, cookie, "")
			if rec.Code != 400 {
				t.Fatalf("case %s expected 400, got %d (%s)", tc.name, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestTopologyVMAndPortMappingRoundTrip(t *testing.T) {
	_, h := testAdmin(t)
	cookie := loginForTopologyTest(t, h)

	doc := TopologyDocument{
		Version:        1,
		ActiveCanvasID: "vm-map",
		Canvases: []TopologyCanvas{{
			ID:       "vm-map",
			Name:     "物理+虚拟机网口拓扑",
			Viewport: TopologyViewport{X: 0, Y: 0, Zoom: 1},
			Nodes: []TopologyNode{
				{
					ID:   "modem1",
					Type: "modem",
					Name: "光猫",
					Ports: []TopologyPort{
						{ID: "pon", Name: "PON", Role: "wan", Rate: "光纤"},
						{ID: "lan1", Name: "LAN1", Role: "lan", Rate: "2.5G"},
					},
					X: 100,
					Y: 60,
				},
				{
					ID:   "vm1",
					Type: "vm",
					Name: "OpenWrt 软路由",
					Ports: []TopologyPort{
						{ID: "eth0", Name: "eth0", Role: "WAN", Rate: "2.5G"},
						{ID: "eth1", Name: "eth1", Role: "LAN", Rate: "2.5G"},
					},
					X: 100,
					Y: 260,
				},
			},
			Edges: []TopologyEdge{{
				ID:                "e_port1",
				Source:            "modem1",
				SourcePort:        "bottom",
				SourceInterfaceID: "lan1",
				Target:            "vm1",
				TargetPort:        "top",
				TargetInterfaceID: "eth0",
				Label:             "LAN1→eth0 · 2.5G",
				Style:             "orthogonal",
				Animated:          true,
				Color:             "cyan",
			}},
		}},
	}

	saveRec := adminRequest(h, "PUT", "/api/topology", doc, cookie, "")
	if saveRec.Code != 200 {
		t.Fatalf("PUT VM topology status = %d body = %s", saveRec.Code, saveRec.Body.String())
	}
	readRec := adminRequest(h, "GET", "/api/topology", nil, cookie, "")
	if readRec.Code != 200 {
		t.Fatalf("GET VM topology status = %d", readRec.Code)
	}
	var loaded TopologyDocument
	if err := json.Unmarshal(readRec.Body.Bytes(), &loaded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(loaded.Canvases[0].Nodes) != 2 || loaded.Canvases[0].Nodes[1].Type != "vm" {
		t.Fatalf("expected vm node preserved: %+v", loaded.Canvases[0].Nodes)
	}
	if len(loaded.Canvases[0].Nodes[0].Ports) != 2 || loaded.Canvases[0].Edges[0].SourceInterfaceID != "lan1" || loaded.Canvases[0].Edges[0].TargetInterfaceID != "eth0" {
		t.Fatalf("expected port mapping preserved: %+v", loaded.Canvases[0])
	}
	if loaded.Canvases[0].Nodes[1].Ports[0].Role != "wan" || loaded.Canvases[0].Nodes[1].Ports[1].Role != "lan" {
		t.Fatalf("expected port roles normalized to wan/lan: %+v", loaded.Canvases[0].Nodes[1].Ports)
	}
}

func TestTopologyBackupAndRestore(t *testing.T) {
	a, _ := testAdmin(t)
	doc := defaultTopologyDocument()
	doc.Canvases[0].Name = "主拓扑备份测试"
	doc.Canvases[0].Nodes = []TopologyNode{{
		ID:   "n1",
		Type: "gateway",
		Name: "GateHome",
		IP:   "192.168.1.2",
		X:    100,
		Y:    100,
	}}
	if _, err := a.writeTopology(doc); err != nil {
		t.Fatalf("write topology: %v", err)
	}

	payload, err := snapshotBackupPaths(a.store.paths, a.store.Snapshot())
	if err != nil {
		t.Fatalf("snapshotBackupPaths: %v", err)
	}
	if len(payload.Files[topologyFileName]) == 0 {
		t.Fatal("topology.json missing from backup payload")
	}

	encoded, err := encodeBackup(payload, "StrongBackupPass#2026")
	if err != nil {
		t.Fatalf("encodeBackup: %v", err)
	}
	decoded, _, err := decodeBackup(encoded, "StrongBackupPass#2026")
	if err != nil {
		t.Fatalf("decodeBackup: %v", err)
	}

	targetDir := t.TempDir()
	if err := restorePayload(targetDir, decoded); err != nil {
		t.Fatalf("restorePayload: %v", err)
	}
	restoredBytes, err := os.ReadFile(legacyStorage(targetDir).file(topologyFileName))
	if err != nil {
		t.Fatalf("read restored topology: %v", err)
	}
	var restored TopologyDocument
	if err := json.Unmarshal(restoredBytes, &restored); err != nil {
		t.Fatalf("unmarshal restored topology: %v", err)
	}
	if len(restored.Canvases) != 1 || restored.Canvases[0].Name != "主拓扑备份测试" || len(restored.Canvases[0].Nodes) != 1 {
		t.Fatalf("unexpected restored topology: %+v", restored)
	}
}

func TestTopologyAIStreamingAndCanvasRepair(t *testing.T) {
	secretKey := "sk-topo-ai-secret-7788"
	var receivedSystemPrompt string

	llmServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []assistantMessage `json:"messages"`
			Stream   bool               `json:"stream"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Messages) < 2 {
			http.Error(w, "bad request", 400)
			return
		}
		receivedSystemPrompt = req.Messages[0].Content

		// Intentionally return non-ASCII node IDs, port name references instead of port IDs,
		// bare IP URL without scheme, and omit an existing base node in supplement mode
		// to verify repairAndValidateAICanvas normalizes everything into valid schema!
		aiPayload := `{
  "text": "已补充 PVE 虚拟机并连接网口（密钥 ` + secretKey + `）",
  "canvas": {
    "name": "AI 增强家庭拓扑",
    "zones": [
      { "id": "区域-中文ID", "title": "PVE 宿主机", "x": 80, "y": 240, "width": 80, "height": 50, "color": "violet" }
    ],
    "nodes": [
      {
        "id": "节点_软路由",
        "type": "vm",
        "name": "OpenWrt VM",
        "ip": "192.168.1.2",
        "url": "192.168.1.2:8080",
        "icon": "/icons/nonexistent-hallucinated.svg",
        "x": 120,
        "y": 300,
        "ports": [
          { "id": "网口_0", "name": "eth0", "rate": "虚拟桥接" }
        ]
      }
    ],
    "edges": [
      {
        "id": "连线_1",
        "source": "主路由",
        "source_interface_id": "LAN1",
        "target": "节点_软路由",
        "target_interface_id": "eth0",
        "label": "LAN1→eth0 · 2.5G"
      }
    ]
  }
}`
		if !req.Stream {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{
					{"message": map[string]string{"role": "assistant", "content": aiPayload}},
				},
			})
			return
		}

		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		flusher := w.(http.Flusher)
		mid := len(aiPayload) / 2
		for _, part := range []string{aiPayload[:mid], aiPayload[mid:]} {
			chunk, _ := json.Marshal(map[string]any{
				"choices": []map[string]any{
					{"delta": map[string]string{"content": part}},
				},
			})
			_, _ = fmt.Fprintf(w, "data: %s\n\n", chunk)
			flusher.Flush()
		}
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
		flusher.Flush()
	}))
	defer llmServer.Close()

	a, h := testAdmin(t)
	cookie := loginForTopologyTest(t, h)

	// Add a route and WOL device with sensitive fields to ensure gateway context strips secrets
	cfg := a.store.Snapshot().Config
	cfg.Routes = []Route{{
		ID:       "nas-route",
		GroupID:  cfg.Groups[0].ID,
		Name:     "群晖 NAS",
		Host:     "nas.example.test",
		Upstream: "http://192.168.1.50:5000",
		Enabled:  true,
	}}
	cfg.WOLDevices = []WOLDevice{{
		ID:         "wol-1",
		Name:       "书房主机",
		IP:         "192.168.1.88",
		MAC:        "AA:BB:CC:DD:EE:FF",
		AgentToken: "SUPER_SECRET_AGENT_TOKEN",
	}}
	if err := a.store.Update(cfg, nil, a.store.Snapshot().Revision); err != nil {
		t.Fatal(err)
	}

	state := a.store.Snapshot()
	settings := assistantSettings{
		assistantEndpoint: assistantEndpoint{
			Name:  "Topology LLM",
			Base:  llmServer.URL,
			Model: "topo-pro",
			Key:   secretKey,
		},
		Revision: state.Revision,
	}
	if w := adminRequest(h, "PUT", "/api/assistant/settings", settings, cookie, ""); w.Code != 200 {
		t.Fatalf("PUT assistant settings failed: %d %s", w.Code, w.Body.String())
	}
	endpoint, _ := assistantProvider(a.store.Snapshot(), "default")

	baseCanvas := TopologyCanvas{
		ID:   "canvas_main",
		Name: "我家现有拓扑",
		Nodes: []TopologyNode{{
			ID:   "router_1",
			Type: "router",
			Name: "主路由",
			IP:   "192.168.1.1",
			X:    120,
			Y:    80,
			Ports: []TopologyPort{
				{ID: "p_wan", Name: "WAN", Rate: "2.5G"},
				{ID: "p_lan1", Name: "LAN1", Rate: "2.5G"},
			},
		}},
	}

	reqBody := map[string]any{
		"mode":                    "supplement",
		"canvas":                  baseCanvas,
		"include_gateway_context": true,
		"provider":                endpoint.ID,
		"binding":                 endpoint.binding(),
		"model":                   endpoint.Model,
		"stream":                  true,
		"messages": []assistantMessage{
			{Role: "user", Content: "补充一台 OpenWrt VM 连接到主路由 LAN1"},
		},
	}

	rec := adminRequest(h, "POST", "/api/topology/ai", reqBody, cookie, "")
	if rec.Code != 200 || !strings.Contains(rec.Header().Get("Content-Type"), "text/event-stream") {
		t.Fatalf("POST /api/topology/ai expected 200 SSE, got %d %s", rec.Code, rec.Body.String())
	}

	// Verify secrets were never leaked to the LLM prompt
	if strings.Contains(receivedSystemPrompt, "SUPER_SECRET_AGENT_TOKEN") || strings.Contains(receivedSystemPrompt, "user:pass") || strings.Contains(receivedSystemPrompt, "token=abc") {
		t.Fatalf("gateway context leaked sensitive credentials: %s", receivedSystemPrompt)
	}
	if !strings.Contains(receivedSystemPrompt, "192.168.1.50:5000") || !strings.Contains(receivedSystemPrompt, "书房主机") {
		t.Fatalf("expected sanitized gateway context in prompt: %s", receivedSystemPrompt)
	}

	events := readSSEEvents(t, rec.Body)
	var streamedText strings.Builder
	var doneObj struct {
		Text    string                   `json:"text"`
		Canvas  *TopologyCanvas          `json:"canvas"`
		Summary *topologyAIChangeSummary `json:"summary"`
	}
	for _, ev := range events {
		switch ev[0] {
		case "delta":
			var d struct {
				Text string `json:"text"`
			}
			if err := json.Unmarshal([]byte(ev[1]), &d); err != nil {
				t.Fatal(err)
			}
			streamedText.WriteString(d.Text)
		case "done":
			if err := json.Unmarshal([]byte(ev[1]), &doneObj); err != nil {
				t.Fatal(err)
			}
		}
	}

	if strings.Contains(streamedText.String(), secretKey) || strings.Contains(doneObj.Text, secretKey) {
		t.Fatal("API key leaked in topology AI response")
	}
	if doneObj.Canvas == nil {
		t.Fatalf("expected repaired canvas in done event, got text=%q", doneObj.Text)
	}
	if doneObj.Canvas.ID != "canvas_main" {
		t.Fatalf("expected canvas ID preserved as canvas_main, got %q", doneObj.Canvas.ID)
	}
	// Supplement mode preserved router_1 AND added OpenWrt VM
	if len(doneObj.Canvas.Nodes) != 2 {
		t.Fatalf("expected 2 nodes after supplement, got %d: %+v", len(doneObj.Canvas.Nodes), doneObj.Canvas.Nodes)
	}
	if len(doneObj.Canvas.Edges) != 1 {
		t.Fatalf("expected 1 resolved edge, got %+v", doneObj.Canvas.Edges)
	}
	edge := doneObj.Canvas.Edges[0]
	if edge.Source != "router_1" || edge.SourceInterfaceID != "p_lan1" {
		t.Fatalf("expected edge source resolved by name '主路由' and port 'LAN1' -> router_1 / p_lan1, got %+v", edge)
	}
	if edge.TargetInterfaceID == "" {
		t.Fatalf("expected target VM port ID resolved, got %+v", edge)
	}
	// Verify repaired canvas passes PUT /api/topology directly without any 400 validation error
	putRec := adminRequest(h, "PUT", "/api/topology", TopologyDocument{
		Version:        1,
		ActiveCanvasID: doneObj.Canvas.ID,
		Canvases:       []TopologyCanvas{*doneObj.Canvas},
	}, cookie, "")
	if putRec.Code != 200 {
		t.Fatalf("repaired AI canvas failed PUT /api/topology: %d %s", putRec.Code, putRec.Body.String())
	}
}
