package gateway

import (
	"encoding/json"
	"net/http"
	"os"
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
						{ID: "pon", Name: "PON", Rate: "光纤"},
						{ID: "lan1", Name: "LAN1", Rate: "2.5G"},
					},
					X: 100,
					Y: 60,
				},
				{
					ID:   "vm1",
					Type: "vm",
					Name: "OpenWrt 软路由",
					Ports: []TopologyPort{
						{ID: "eth0", Name: "eth0", Rate: "2.5G WAN"},
						{ID: "eth1", Name: "eth1", Rate: "2.5G LAN"},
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
