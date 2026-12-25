package gateway

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var errTopologyWrite = errors.New("网络拓扑数据保存失败")

const (
	topologyFileName         = "topology.json"
	topologySchemaVersion    = 1
	maxTopologyBytes         = 1 << 20
	maxTopologyCanvases      = 32
	maxTopologyNodesPerMap   = 200
	maxTopologyEdgesPerMap   = 400
	maxTopologyZonesPerMap   = 40
	maxTopologyPortsPerNode  = 24
	minTopologyZoom          = 0.2
	maxTopologyZoom          = 3.0
	maxTopologyCoordinateAbs = 50000
)

type TopologyDocument struct {
	Version        int              `json:"version"`
	ActiveCanvasID string           `json:"active_canvas_id"`
	UpdatedAt      string           `json:"updated_at,omitempty"`
	Canvases       []TopologyCanvas `json:"canvases"`
}

type TopologyCanvas struct {
	ID          string           `json:"id"`
	Name        string           `json:"name"`
	Description string           `json:"description,omitempty"`
	UpdatedAt   string           `json:"updated_at,omitempty"`
	Viewport    TopologyViewport `json:"viewport"`
	Zones       []TopologyZone   `json:"zones"`
	Nodes       []TopologyNode   `json:"nodes"`
	Edges       []TopologyEdge   `json:"edges"`
}

type TopologyViewport struct {
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Zoom float64 `json:"zoom"`
}

type TopologyZone struct {
	ID     string  `json:"id"`
	Title  string  `json:"title"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Color  string  `json:"color,omitempty"`
}

type TopologyPort struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role,omitempty"`
	Rate string `json:"rate,omitempty"`
}

type TopologyNode struct {
	ID       string         `json:"id"`
	Type     string         `json:"type"`
	Name     string         `json:"name"`
	Subtitle string         `json:"subtitle,omitempty"`
	IP       string         `json:"ip,omitempty"`
	Icon     string         `json:"icon,omitempty"`
	Color    string         `json:"color,omitempty"`
	Size     string         `json:"size,omitempty"`
	URL      string         `json:"url,omitempty"`
	Notes    string         `json:"notes,omitempty"`
	X        float64        `json:"x"`
	Y        float64        `json:"y"`
	Ports    []TopologyPort `json:"ports,omitempty"`
}

type TopologyEdge struct {
	ID                string `json:"id"`
	Source            string `json:"source"`
	SourcePort        string `json:"source_port"`
	SourceInterfaceID string `json:"source_interface_id,omitempty"`
	Target            string `json:"target"`
	TargetPort        string `json:"target_port"`
	TargetInterfaceID string `json:"target_interface_id,omitempty"`
	Label             string `json:"label,omitempty"`
	Style             string `json:"style,omitempty"`
	Dashed            bool   `json:"dashed,omitempty"`
	Animated          bool   `json:"animated,omitempty"`
	Color             string `json:"color,omitempty"`
}

var (
	validTopologyColors = map[string]bool{
		"":        true,
		"brand":   true,
		"cyan":    true,
		"emerald": true,
		"amber":   true,
		"rose":    true,
		"violet":  true,
		"slate":   true,
	}
	validTopologyNodeTypes = map[string]bool{
		"internet": true,
		"modem":    true,
		"router":   true,
		"bypass":   true,
		"switch":   true,
		"ap":       true,
		"gateway":  true,
		"nas":      true,
		"server":   true,
		"host":     true,
		"vm":       true,
		"pc":       true,
		"docker":   true,
		"vps":      true,
		"iot":      true,
		"custom":   true,
	}
	validTopologyPorts = map[string]bool{
		"top":    true,
		"right":  true,
		"bottom": true,
		"left":   true,
	}
	validTopologyEdgeStyles = map[string]bool{
		"":           true,
		"orthogonal": true,
		"bezier":     true,
		"straight":   true,
	}
	validTopologyNodeSizes = map[string]bool{
		"":        true,
		"normal":  true,
		"compact": true,
	}
	validTopologyPortRoles = map[string]bool{
		"":    true,
		"wan": true,
		"lan": true,
	}
)

func defaultTopologyDocument() TopologyDocument {
	now := time.Now().UTC().Format(time.RFC3339)
	return TopologyDocument{
		Version:        topologySchemaVersion,
		ActiveCanvasID: "home-network",
		UpdatedAt:      now,
		Canvases: []TopologyCanvas{
			{
				ID:          "home-network",
				Name:        "家庭网络拓扑",
				Description: "记录家庭网络结构与设备连接关系",
				UpdatedAt:   now,
				Viewport:    TopologyViewport{X: 0, Y: 0, Zoom: 1},
				Zones:       []TopologyZone{},
				Nodes:       []TopologyNode{},
				Edges:       []TopologyEdge{},
			},
		},
	}
}

func validTopologyID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, ch := range id {
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '-' || ch == '_' {
			continue
		}
		return false
	}
	return true
}

func validTopologyCoord(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && math.Abs(v) <= maxTopologyCoordinateAbs
}

func sanitizeTopologyIcon(raw string) (string, error) {
	icon := strings.TrimSpace(raw)
	if icon == "" {
		return "", nil
	}
	if len(icon) > 256 || strings.ContainsAny(icon, "\r\n") {
		return "", errors.New("节点图标路径无效")
	}
	rel, ok := strings.CutPrefix(icon, "/icons/")
	if !ok || !safeIconPath(rel) {
		return "", errors.New("节点图标必须来自图标库路径 /icons/...")
	}
	return "/icons/" + rel, nil
}

func sanitizeTopologyURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if len(trimmed) > 512 || strings.ContainsAny(trimmed, "\r\n") {
		return "", errors.New("节点链接过长或包含非法字符")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", errors.New("节点链接格式无效")
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", errors.New("节点链接仅支持 http:// 或 https://")
	}
	if parsed.Host == "" {
		return "", errors.New("节点链接缺少主机地址")
	}
	return trimmed, nil
}

func normalizeTopologyDocument(doc TopologyDocument) (TopologyDocument, error) {
	if len(doc.Canvases) == 0 {
		return TopologyDocument{}, errors.New("至少需要保留一张拓扑画布")
	}
	if len(doc.Canvases) > maxTopologyCanvases {
		return TopologyDocument{}, errors.New("拓扑画布数量超过上限（最多 32 张）")
	}

	now := time.Now().UTC().Format(time.RFC3339)
	out := TopologyDocument{
		Version:        topologySchemaVersion,
		ActiveCanvasID: strings.TrimSpace(doc.ActiveCanvasID),
		UpdatedAt:      now,
		Canvases:       make([]TopologyCanvas, 0, len(doc.Canvases)),
	}

	seenCanvases := make(map[string]bool, len(doc.Canvases))
	for _, canvas := range doc.Canvases {
		cid := strings.TrimSpace(canvas.ID)
		if !validTopologyID(cid) || seenCanvases[cid] {
			return TopologyDocument{}, errors.New("拓扑画布 ID 无效或重复")
		}
		seenCanvases[cid] = true

		name := strings.TrimSpace(canvas.Name)
		if name == "" || len([]rune(name)) > 64 {
			return TopologyDocument{}, errors.New("拓扑画布名称不能为空且不超过 64 个字符")
		}
		desc := strings.TrimSpace(canvas.Description)
		if len([]rune(desc)) > 200 {
			return TopologyDocument{}, errors.New("拓扑画布说明不超过 200 个字符")
		}

		vp := canvas.Viewport
		if !validTopologyCoord(vp.X) || !validTopologyCoord(vp.Y) || math.IsNaN(vp.Zoom) || math.IsInf(vp.Zoom, 0) {
			return TopologyDocument{}, errors.New("画布视口参数无效")
		}
		if vp.Zoom == 0 {
			vp.Zoom = 1
		}
		if vp.Zoom < minTopologyZoom {
			vp.Zoom = minTopologyZoom
		}
		if vp.Zoom > maxTopologyZoom {
			vp.Zoom = maxTopologyZoom
		}

		if len(canvas.Zones) > maxTopologyZonesPerMap {
			return TopologyDocument{}, errors.New("单张画布的区域分组数量超过上限（最多 40 个）")
		}
		if len(canvas.Nodes) > maxTopologyNodesPerMap {
			return TopologyDocument{}, errors.New("单张画布的节点数量超过上限（最多 200 个）")
		}
		if len(canvas.Edges) > maxTopologyEdgesPerMap {
			return TopologyDocument{}, errors.New("单张画布的连线数量超过上限（最多 400 条）")
		}

		zones := make([]TopologyZone, 0, len(canvas.Zones))
		seenZones := make(map[string]bool, len(canvas.Zones))
		for _, z := range canvas.Zones {
			zid := strings.TrimSpace(z.ID)
			if !validTopologyID(zid) || seenZones[zid] {
				return TopologyDocument{}, errors.New("区域分组 ID 无效或重复")
			}
			seenZones[zid] = true
			title := strings.TrimSpace(z.Title)
			if len([]rune(title)) > 64 {
				return TopologyDocument{}, errors.New("区域分组名称不超过 64 个字符")
			}
			if title == "" {
				title = "未命名区域"
			}
			if !validTopologyCoord(z.X) || !validTopologyCoord(z.Y) || !validTopologyCoord(z.Width) || !validTopologyCoord(z.Height) || z.Width < 120 || z.Height < 80 || z.Width > 8000 || z.Height > 8000 {
				return TopologyDocument{}, errors.New("区域分组尺寸或坐标无效")
			}
			color := strings.TrimSpace(z.Color)
			if !validTopologyColors[color] {
				color = "brand"
			}
			zones = append(zones, TopologyZone{
				ID:     zid,
				Title:  title,
				X:      math.Round(z.X*10) / 10,
				Y:      math.Round(z.Y*10) / 10,
				Width:  math.Round(z.Width*10) / 10,
				Height: math.Round(z.Height*10) / 10,
				Color:  color,
			})
		}

		nodes := make([]TopologyNode, 0, len(canvas.Nodes))
		seenNodes := make(map[string]bool, len(canvas.Nodes))
		nodePortSets := make(map[string]map[string]bool, len(canvas.Nodes))
		for _, n := range canvas.Nodes {
			nid := strings.TrimSpace(n.ID)
			if !validTopologyID(nid) || seenNodes[nid] {
				return TopologyDocument{}, errors.New("拓扑节点 ID 无效或重复")
			}
			seenNodes[nid] = true

			ntype := strings.TrimSpace(n.Type)
			if !validTopologyNodeTypes[ntype] {
				ntype = "custom"
			}
			nname := strings.TrimSpace(n.Name)
			if nname == "" || len([]rune(nname)) > 64 {
				return TopologyDocument{}, errors.New("节点名称不能为空且不超过 64 个字符")
			}
			subtitle := strings.TrimSpace(n.Subtitle)
			if len([]rune(subtitle)) > 80 {
				return TopologyDocument{}, errors.New("节点型号/副标题不超过 80 个字符")
			}
			ip := strings.TrimSpace(n.IP)
			if len([]rune(ip)) > 80 {
				return TopologyDocument{}, errors.New("节点 IP/地址标签不超过 80 个字符")
			}
			notes := strings.TrimSpace(n.Notes)
			if len([]rune(notes)) > 500 {
				return TopologyDocument{}, errors.New("节点备注不超过 500 个字符")
			}
			icon, err := sanitizeTopologyIcon(n.Icon)
			if err != nil {
				return TopologyDocument{}, err
			}
			link, err := sanitizeTopologyURL(n.URL)
			if err != nil {
				return TopologyDocument{}, err
			}
			color := strings.TrimSpace(n.Color)
			if !validTopologyColors[color] {
				color = "brand"
			}
			size := strings.TrimSpace(n.Size)
			if !validTopologyNodeSizes[size] {
				size = "normal"
			}
			if size == "" {
				size = "normal"
			}
			if !validTopologyCoord(n.X) || !validTopologyCoord(n.Y) {
				return TopologyDocument{}, errors.New("节点坐标无效")
			}
			if len(n.Ports) > maxTopologyPortsPerNode {
				return TopologyDocument{}, errors.New("单个设备的网口数量超过上限（最多 24 个）")
			}
			var ports []TopologyPort
			portSet := make(map[string]bool, len(n.Ports))
			if len(n.Ports) > 0 {
				ports = make([]TopologyPort, 0, len(n.Ports))
				for _, p := range n.Ports {
					pid := strings.TrimSpace(p.ID)
					if !validTopologyID(pid) || portSet[pid] {
						return TopologyDocument{}, errors.New("设备网口 ID 无效或重复")
					}
					portSet[pid] = true
					pname := strings.TrimSpace(p.Name)
					if pname == "" || len([]rune(pname)) > 24 {
						return TopologyDocument{}, errors.New("网口名称不能为空且不超过 24 个字符")
					}
					prole := strings.ToLower(strings.TrimSpace(p.Role))
					if !validTopologyPortRoles[prole] {
						prole = ""
					}
					prate := strings.TrimSpace(p.Rate)
					if len([]rune(prate)) > 24 {
						return TopologyDocument{}, errors.New("网口速率标签不超过 24 个字符")
					}
					ports = append(ports, TopologyPort{
						ID:   pid,
						Name: pname,
						Role: prole,
						Rate: prate,
					})
				}
			}
			nodePortSets[nid] = portSet
			nodes = append(nodes, TopologyNode{
				ID:       nid,
				Type:     ntype,
				Name:     nname,
				Subtitle: subtitle,
				IP:       ip,
				Icon:     icon,
				Color:    color,
				Size:     size,
				URL:      link,
				Notes:    notes,
				X:        math.Round(n.X*10) / 10,
				Y:        math.Round(n.Y*10) / 10,
				Ports:    ports,
			})
		}

		edges := make([]TopologyEdge, 0, len(canvas.Edges))
		seenEdges := make(map[string]bool, len(canvas.Edges))
		for _, e := range canvas.Edges {
			eid := strings.TrimSpace(e.ID)
			if !validTopologyID(eid) || seenEdges[eid] {
				return TopologyDocument{}, errors.New("连线 ID 无效或重复")
			}
			seenEdges[eid] = true
			src := strings.TrimSpace(e.Source)
			dst := strings.TrimSpace(e.Target)
			if src == "" || dst == "" || src == dst || !seenNodes[src] || !seenNodes[dst] {
				return TopologyDocument{}, errors.New("连线引用的源节点或目标节点不存在")
			}
			srcPort := strings.TrimSpace(e.SourcePort)
			if !validTopologyPorts[srcPort] {
				srcPort = "right"
			}
			dstPort := strings.TrimSpace(e.TargetPort)
			if !validTopologyPorts[dstPort] {
				dstPort = "left"
			}
			srcIface := strings.TrimSpace(e.SourceInterfaceID)
			if srcIface != "" && !nodePortSets[src][srcIface] {
				return TopologyDocument{}, errors.New("连线引用的源设备网口不存在")
			}
			dstIface := strings.TrimSpace(e.TargetInterfaceID)
			if dstIface != "" && !nodePortSets[dst][dstIface] {
				return TopologyDocument{}, errors.New("连线引用的目标设备网口不存在")
			}
			label := strings.TrimSpace(e.Label)
			if len([]rune(label)) > 48 {
				return TopologyDocument{}, errors.New("连线标签不超过 48 个字符")
			}
			style := strings.TrimSpace(e.Style)
			if !validTopologyEdgeStyles[style] {
				style = "orthogonal"
			}
			if style == "" {
				style = "orthogonal"
			}
			color := strings.TrimSpace(e.Color)
			if !validTopologyColors[color] {
				color = "brand"
			}
			edges = append(edges, TopologyEdge{
				ID:                eid,
				Source:            src,
				SourcePort:        srcPort,
				SourceInterfaceID: srcIface,
				Target:            dst,
				TargetPort:        dstPort,
				TargetInterfaceID: dstIface,
				Label:             label,
				Style:             style,
				Dashed:            e.Dashed,
				Animated:          e.Animated,
				Color:             color,
			})
		}

		updatedAt := strings.TrimSpace(canvas.UpdatedAt)
		if updatedAt == "" {
			updatedAt = now
		}

		out.Canvases = append(out.Canvases, TopologyCanvas{
			ID:          cid,
			Name:        name,
			Description: desc,
			UpdatedAt:   updatedAt,
			Viewport:    vp,
			Zones:       zones,
			Nodes:       nodes,
			Edges:       edges,
		})
	}

	if !seenCanvases[out.ActiveCanvasID] {
		out.ActiveCanvasID = out.Canvases[0].ID
	}
	return out, nil
}

func validateTopologyBackupData(data []byte) error {
	if len(data) == 0 || len(data) > maxTopologyBytes {
		return errors.New("备份中的网络拓扑数据超过大小限制")
	}
	var doc TopologyDocument
	if json.Unmarshal(data, &doc) != nil {
		return errors.New("备份中的网络拓扑数据格式无效")
	}
	if _, err := normalizeTopologyDocument(doc); err != nil {
		return errors.New("备份中的网络拓扑数据无效")
	}
	return nil
}

func (a *Admin) topologyPath() string {
	return a.store.paths.file(topologyFileName)
}

func (a *Admin) readTopology() (TopologyDocument, error) {
	a.topologyMu.RLock()
	defer a.topologyMu.RUnlock()
	data, err := os.ReadFile(a.topologyPath())
	if errors.Is(err, os.ErrNotExist) {
		return defaultTopologyDocument(), nil
	}
	if err != nil {
		return TopologyDocument{}, errors.New("网络拓扑数据读取失败")
	}
	var doc TopologyDocument
	if json.Unmarshal(data, &doc) != nil {
		return TopologyDocument{}, errors.New("网络拓扑数据损坏")
	}
	normalized, err := normalizeTopologyDocument(doc)
	if err != nil {
		return defaultTopologyDocument(), nil
	}
	if doc.UpdatedAt != "" {
		normalized.UpdatedAt = doc.UpdatedAt
	}
	return normalized, nil
}

func (a *Admin) writeTopology(doc TopologyDocument) (TopologyDocument, error) {
	normalized, err := normalizeTopologyDocument(doc)
	if err != nil {
		return TopologyDocument{}, err
	}
	a.topologyMu.Lock()
	defer a.topologyMu.Unlock()
	targetPath := a.topologyPath()
	if err := os.MkdirAll(filepath.Dir(targetPath), 0700); err != nil {
		return TopologyDocument{}, errTopologyWrite
	}
	if err := writeJSON(targetPath, normalized); err != nil {
		return TopologyDocument{}, errTopologyWrite
	}
	return normalized, nil
}

func (a *Admin) topologyRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/topology", a.requireAuth(a.getTopology))
	mux.HandleFunc("PUT /api/topology", a.requireAuth(a.putTopology))
	mux.HandleFunc("POST /api/topology/ai", a.requireAuth(a.topologyAIChat))
}

func (a *Admin) getTopology(w http.ResponseWriter, r *http.Request) {
	doc, err := a.readTopology()
	if err != nil {
		apiError(w, 500, err.Error())
		return
	}
	jsonResponse(w, 200, doc)
}

func (a *Admin) putTopology(w http.ResponseWriter, r *http.Request) {
	var incoming TopologyDocument
	if !decodeBody(w, r, &incoming) {
		return
	}
	saved, err := a.writeTopology(incoming)
	if err != nil {
		code := 400
		if errors.Is(err, errTopologyWrite) {
			code = 500
		}
		apiError(w, code, err.Error())
		return
	}
	jsonResponse(w, 200, saved)
}
