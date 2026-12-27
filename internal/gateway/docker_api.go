package gateway

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	maxDockerJSONBytes    int64 = 128 << 10
	maxDockerComposeBytes int64 = 1 << 20
)

func decodeDockerJSON(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64, allowEOF bool, errMsg string) bool {
	if r.Body == nil {
		if allowEOF {
			return true
		}
		apiError(w, http.StatusBadRequest, errMsg)
		return false
	}
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBytes)).Decode(dst)
	if err == nil {
		return true
	}
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		apiError(w, http.StatusRequestEntityTooLarge, "请求体超过大小限制")
		return false
	}
	if allowEOF && errors.Is(err, io.EOF) {
		return true
	}
	apiError(w, http.StatusBadRequest, errMsg)
	return false
}

func extendDockerWriteDeadline(w http.ResponseWriter) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(10 * time.Minute))
}

func (a *Admin) dockerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/docker/status", a.requireAuth(a.handleDockerStatus))
	mux.HandleFunc("GET /api/docker/config", a.requireAuth(a.handleDockerGetConfig))
	mux.HandleFunc("PUT /api/docker/config", a.requireAuth(a.handleDockerPutConfig))
	mux.HandleFunc("POST /api/docker/test", a.requireAuth(a.handleDockerTest))
	mux.HandleFunc("POST /api/docker/proxy/test", a.requireAuth(a.handleDockerTestProxy))
	mux.HandleFunc("POST /api/docker/proxy/apply", a.requireAuth(a.handleDockerApplyProxy))

	mux.HandleFunc("GET /api/docker/containers", a.requireAuth(a.handleDockerListContainers))
	mux.HandleFunc("GET /api/docker/containers/stats", a.requireAuth(a.handleDockerContainersStats))
	mux.HandleFunc("POST /api/docker/containers", a.requireAuth(a.handleDockerCreateContainer))
	mux.HandleFunc("GET /api/docker/containers/{id}", a.requireAuth(a.handleDockerInspectContainer))
	mux.HandleFunc("POST /api/docker/containers/{id}/start", a.requireAuth(a.handleDockerContainerAction("start")))
	mux.HandleFunc("POST /api/docker/containers/{id}/stop", a.requireAuth(a.handleDockerContainerAction("stop")))
	mux.HandleFunc("POST /api/docker/containers/{id}/restart", a.requireAuth(a.handleDockerContainerAction("restart")))
	mux.HandleFunc("POST /api/docker/containers/{id}/recreate", a.requireAuth(a.handleDockerRecreateContainer))
	mux.HandleFunc("POST /api/docker/containers/{id}/upgrade", a.requireAuth(a.handleDockerUpgradeContainer))
	mux.HandleFunc("POST /api/docker/containers/{id}/exec/start", a.requireAuth(a.handleDockerExecStart))
	mux.HandleFunc("DELETE /api/docker/containers/{id}", a.requireAuth(a.handleDockerContainerAction("remove")))
	mux.HandleFunc("GET /api/docker/containers/{id}/logs", a.requireAuth(a.handleDockerContainerLogs))

	mux.HandleFunc("GET /api/docker/exec/{sid}/stream", a.requireAuth(a.handleDockerExecStream))
	mux.HandleFunc("POST /api/docker/exec/{sid}/input", a.requireAuth(a.handleDockerExecInput))
	mux.HandleFunc("POST /api/docker/exec/{sid}/resize", a.requireAuth(a.handleDockerExecResize))
	mux.HandleFunc("DELETE /api/docker/exec/{sid}", a.requireAuth(a.handleDockerExecClose))

	mux.HandleFunc("GET /api/docker/compose", a.requireAuth(a.handleDockerListCompose))
	mux.HandleFunc("POST /api/docker/compose", a.requireAuth(a.handleDockerSaveCompose))
	mux.HandleFunc("GET /api/docker/compose/file", a.requireAuth(a.handleDockerReadComposeFile))
	mux.HandleFunc("PUT /api/docker/compose/file", a.requireAuth(a.handleDockerSaveCompose))
	mux.HandleFunc("POST /api/docker/compose/validate", a.requireAuth(a.handleDockerValidateCompose))
	mux.HandleFunc("POST /api/docker/compose/action", a.requireAuth(a.handleDockerComposeAction))

	mux.HandleFunc("GET /api/docker/images", a.requireAuth(a.handleDockerListImages))
	mux.HandleFunc("GET /api/docker/images/inspect", a.requireAuth(a.handleDockerInspectImage))
	mux.HandleFunc("POST /api/docker/images/pull", a.requireAuth(a.handleDockerPullImage))
	mux.HandleFunc("POST /api/docker/images/prune", a.requireAuth(a.handleDockerPruneImages))
	mux.HandleFunc("DELETE /api/docker/images/{id}", a.requireAuth(a.handleDockerRemoveImage))

	mux.HandleFunc("GET /api/docker/networks", a.requireAuth(a.handleDockerListNetworks))
	mux.HandleFunc("POST /api/docker/networks", a.requireAuth(a.handleDockerCreateNetwork))
	mux.HandleFunc("DELETE /api/docker/networks/{id}", a.requireAuth(a.handleDockerRemoveNetwork))

	mux.HandleFunc("GET /api/docker/volumes", a.requireAuth(a.handleDockerListVolumes))
	mux.HandleFunc("DELETE /api/docker/volumes/{name}", a.requireAuth(a.handleDockerRemoveVolume))

	mux.HandleFunc("POST /api/docker/host/install", a.requireAuth(a.handleDockerHostInstall))
	mux.HandleFunc("GET /api/docker/host/install/status", a.requireAuth(a.handleDockerHostInstallStatus))
}

func (a *Admin) handleDockerStatus(w http.ResponseWriter, r *http.Request) {
	jsonResponse(w, 200, a.docker.Status(r.Context(), ""))
}

func (a *Admin) handleDockerGetConfig(w http.ResponseWriter, r *http.Request) {
	jsonResponse(w, 200, a.docker.GetConfig())
}

func (a *Admin) handleDockerPutConfig(w http.ResponseWriter, r *http.Request) {
	var cfg DockerConfig
	if !decodeDockerJSON(w, r, &cfg, maxDockerJSONBytes, false, "无效的 Docker 配置 JSON") {
		return
	}
	saved, err := a.docker.SaveConfig(cfg)
	if err != nil {
		apiError(w, 400, err.Error())
		return
	}
	jsonResponse(w, 200, saved)
}

func (a *Admin) handleDockerTest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Endpoint string `json:"endpoint"`
	}
	if !decodeDockerJSON(w, r, &body, maxDockerJSONBytes, true, "无效的 Docker 测试请求") {
		return
	}
	jsonResponse(w, 200, a.docker.Status(r.Context(), body.Endpoint))
}

func (a *Admin) handleDockerTestProxy(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ProxyURL string `json:"proxy_url"`
	}
	if !decodeDockerJSON(w, r, &body, maxDockerJSONBytes, false, "无效的代理测试请求") {
		return
	}
	jsonResponse(w, 200, a.docker.TestNetworkProxy(r.Context(), body.ProxyURL))
}

func (a *Admin) handleDockerApplyProxy(w http.ResponseWriter, r *http.Request) {
	extendDockerWriteDeadline(w)
	var req DockerProxyApplyReq
	if !decodeDockerJSON(w, r, &req, maxDockerJSONBytes, false, "无效的 Docker 代理配置请求") {
		return
	}
	res, err := a.docker.ApplyDaemonProxy(r.Context(), req)
	if err != nil {
		apiError(w, 400, err.Error())
		return
	}
	jsonResponse(w, 200, res)
}

func (a *Admin) handleDockerListContainers(w http.ResponseWriter, r *http.Request) {
	list, err := a.docker.ListContainers(r.Context())
	if err != nil {
		apiError(w, 502, err.Error())
		return
	}
	jsonResponse(w, 200, map[string]any{"items": list})
}

func (a *Admin) handleDockerContainersStats(w http.ResponseWriter, r *http.Request) {
	stats, err := a.docker.ContainersStats(r.Context())
	if err != nil {
		apiError(w, 502, err.Error())
		return
	}
	jsonResponse(w, 200, map[string]any{"stats": stats})
}

func (a *Admin) handleDockerInspectContainer(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	detail, err := a.docker.InspectContainer(r.Context(), id)
	if err != nil {
		apiError(w, 502, err.Error())
		return
	}
	jsonResponse(w, 200, detail)
}

func (a *Admin) handleDockerCreateContainer(w http.ResponseWriter, r *http.Request) {
	extendDockerWriteDeadline(w)
	var req DockerContainerCreateReq
	if !decodeDockerJSON(w, r, &req, maxDockerJSONBytes, false, "无效的容器创建参数") {
		return
	}
	id, err := a.docker.CreateContainer(r.Context(), req)
	if err != nil {
		apiError(w, 400, err.Error())
		return
	}
	jsonResponse(w, 200, map[string]any{"id": id, "ok": true})
}

func (a *Admin) handleDockerRecreateContainer(w http.ResponseWriter, r *http.Request) {
	extendDockerWriteDeadline(w)
	id := strings.TrimSpace(r.PathValue("id"))
	var req DockerContainerCreateReq
	if !decodeDockerJSON(w, r, &req, maxDockerJSONBytes, false, "无效的容器重建参数") {
		return
	}
	newID, err := a.docker.RecreateContainer(r.Context(), id, req)
	if err != nil {
		apiError(w, 400, err.Error())
		return
	}
	jsonResponse(w, 200, map[string]any{"id": newID, "ok": true})
}

func (a *Admin) handleDockerUpgradeContainer(w http.ResponseWriter, r *http.Request) {
	extendDockerWriteDeadline(w)
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		apiError(w, 400, "缺少容器 ID")
		return
	}
	if a.docker.GetConfig().ReadOnly {
		apiError(w, 400, "当前 Docker 管理处于只读模式，禁止更新容器")
		return
	}

	if strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("X-Accel-Buffering", "no")
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)
		if flusher != nil {
			flusher.Flush()
		}

		newID, err := a.docker.UpgradeContainerWithProgress(r.Context(), id, func(p DockerPullProgress) {
			writeDockerSSE(w, flusher, "progress", p)
		})
		if err != nil {
			if r.Context().Err() == nil {
				writeDockerSSE(w, flusher, "error", map[string]any{"error": err.Error()})
			}
			return
		}
		writeDockerSSE(w, flusher, "done", map[string]any{"ok": true, "id": newID, "percent": 100})
		return
	}

	newID, err := a.docker.UpgradeContainerWithProgress(r.Context(), id, nil)
	if err != nil {
		apiError(w, 400, err.Error())
		return
	}
	jsonResponse(w, 200, map[string]any{"id": newID, "ok": true})
}

func (a *Admin) handleDockerExecStart(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	var req DockerExecStartReq
	if !decodeDockerJSON(w, r, &req, maxDockerJSONBytes, true, "无效的终端启动参数") {
		return
	}
	res, err := a.docker.StartExecSession(r.Context(), id, req)
	if err != nil {
		apiError(w, 400, err.Error())
		return
	}
	jsonResponse(w, 200, res)
}

func (a *Admin) handleDockerExecStream(w http.ResponseWriter, r *http.Request) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
	sid := strings.TrimSpace(r.PathValue("sid"))
	if _, ok := a.docker.getExecSession(sid); !ok {
		apiError(w, 404, "终端会话不存在或已关闭")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	if flusher != nil {
		flusher.Flush()
	}

	err := a.docker.StreamExecOutput(r.Context(), sid, func(chunk string) {
		writeDockerSSE(w, flusher, "output", map[string]any{"data": chunk})
	})
	if err != nil && r.Context().Err() == nil {
		writeDockerSSE(w, flusher, "error", map[string]any{"error": err.Error()})
		return
	}
	writeDockerSSE(w, flusher, "done", map[string]any{"ok": true})
}

func (a *Admin) handleDockerExecInput(w http.ResponseWriter, r *http.Request) {
	sid := strings.TrimSpace(r.PathValue("sid"))
	var body struct {
		Data string `json:"data"`
	}
	if !decodeDockerJSON(w, r, &body, maxDockerJSONBytes, false, "无效的输入数据") {
		return
	}
	if err := a.docker.WriteExecInput(sid, body.Data); err != nil {
		apiError(w, 400, err.Error())
		return
	}
	jsonResponse(w, 200, map[string]any{"ok": true})
}

func (a *Admin) handleDockerExecResize(w http.ResponseWriter, r *http.Request) {
	sid := strings.TrimSpace(r.PathValue("sid"))
	var body struct {
		Cols int `json:"cols"`
		Rows int `json:"rows"`
	}
	if !decodeDockerJSON(w, r, &body, maxDockerJSONBytes, false, "无效的终端尺寸参数") {
		return
	}
	if err := a.docker.ResizeExecSession(r.Context(), sid, body.Cols, body.Rows); err != nil {
		apiError(w, 400, err.Error())
		return
	}
	jsonResponse(w, 200, map[string]any{"ok": true})
}

func (a *Admin) handleDockerExecClose(w http.ResponseWriter, r *http.Request) {
	sid := strings.TrimSpace(r.PathValue("sid"))
	a.docker.CloseExecSession(sid)
	jsonResponse(w, 200, map[string]any{"ok": true})
}

func (a *Admin) handleDockerContainerAction(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(r.PathValue("id"))
		if id == "" {
			apiError(w, 400, "缺少容器 ID")
			return
		}
		if err := a.docker.ContainerAction(r.Context(), id, action); err != nil {
			apiError(w, 400, err.Error())
			return
		}
		jsonResponse(w, 200, map[string]any{"ok": true})
	}
}

func (a *Admin) handleDockerContainerLogs(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	tail := 200
	if v := r.URL.Query().Get("tail"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			tail = n
		}
	}
	logs, err := a.docker.ContainerLogs(r.Context(), id, tail)
	if err != nil {
		apiError(w, 502, err.Error())
		return
	}
	jsonResponse(w, 200, map[string]any{"logs": logs})
}

func (a *Admin) handleDockerListCompose(w http.ResponseWriter, r *http.Request) {
	list, err := a.docker.ListComposeStacks(r.Context())
	if err != nil {
		apiError(w, 500, err.Error())
		return
	}
	jsonResponse(w, 200, map[string]any{"items": list})
}

func (a *Admin) handleDockerReadComposeFile(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	file, err := a.docker.ReadComposeFile(path)
	if err != nil {
		apiError(w, 400, err.Error())
		return
	}
	jsonResponse(w, 200, file)
}

func (a *Admin) handleDockerSaveCompose(w http.ResponseWriter, r *http.Request) {
	extendDockerWriteDeadline(w)
	var req DockerComposeSaveReq
	if !decodeDockerJSON(w, r, &req, maxDockerComposeBytes, false, "无效的 Compose 配置请求") {
		return
	}
	file, msg, err := a.docker.SaveComposeStack(r.Context(), req)
	if err != nil {
		apiError(w, 400, err.Error())
		return
	}
	jsonResponse(w, 200, map[string]any{"file": file, "message": msg, "ok": true})
}

func (a *Admin) handleDockerValidateCompose(w http.ResponseWriter, r *http.Request) {
	var body struct {
		YAML string `json:"yaml"`
	}
	if !decodeDockerJSON(w, r, &body, maxDockerComposeBytes, false, "无效的请求体") {
		return
	}
	doc, err := ValidateComposeYAML(body.YAML)
	if err != nil {
		apiError(w, 400, err.Error())
		return
	}
	services := make([]string, 0, len(doc.Services))
	for k := range doc.Services {
		services = append(services, k)
	}
	jsonResponse(w, 200, map[string]any{"ok": true, "services": services})
}

func (a *Admin) handleDockerComposeAction(w http.ResponseWriter, r *http.Request) {
	extendDockerWriteDeadline(w)
	var req DockerComposeActionReq
	if !decodeDockerJSON(w, r, &req, maxDockerJSONBytes, false, "无效的 Compose 操作参数") {
		return
	}
	res, err := a.docker.ComposeAction(r.Context(), req)
	if err != nil {
		apiError(w, 400, err.Error())
		return
	}
	jsonResponse(w, 200, res)
}

func (a *Admin) handleDockerListImages(w http.ResponseWriter, r *http.Request) {
	items, err := a.docker.ListImages(r.Context())
	if err != nil {
		apiError(w, 502, err.Error())
		return
	}
	jsonResponse(w, 200, map[string]any{"items": items})
}

func (a *Admin) handleDockerInspectImage(w http.ResponseWriter, r *http.Request) {
	image := strings.TrimSpace(r.URL.Query().Get("image"))
	info, err := a.docker.InspectImage(r.Context(), image)
	if err != nil {
		apiError(w, 400, err.Error())
		return
	}
	jsonResponse(w, 200, info)
}

func writeDockerSSE(w http.ResponseWriter, flusher http.Flusher, event string, payload any) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, raw)
	if flusher != nil {
		flusher.Flush()
	}
}

func (a *Admin) handleDockerPullImage(w http.ResponseWriter, r *http.Request) {
	extendDockerWriteDeadline(w)
	var body struct {
		Image string `json:"image"`
	}
	if !decodeDockerJSON(w, r, &body, maxDockerJSONBytes, false, "无效的镜像拉取请求") {
		return
	}
	if a.docker.GetConfig().ReadOnly {
		apiError(w, 400, "当前 Docker 管理处于只读模式，禁止拉取镜像")
		return
	}
	if strings.TrimSpace(body.Image) == "" {
		apiError(w, 400, "镜像名称不能为空")
		return
	}

	if strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("X-Accel-Buffering", "no")
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)
		if flusher != nil {
			flusher.Flush()
		}

		var lastProgress DockerPullProgress
		err := a.docker.PullImageWithProgress(r.Context(), body.Image, func(p DockerPullProgress) {
			lastProgress = p
			writeDockerSSE(w, flusher, "progress", p)
		})
		if err != nil {
			if r.Context().Err() == nil {
				writeDockerSSE(w, flusher, "error", map[string]any{"error": err.Error()})
			}
			return
		}
		writeDockerSSE(w, flusher, "done", map[string]any{
			"ok":         true,
			"image":      lastProgress.Image,
			"used_proxy": lastProgress.UsedProxy,
			"percent":    100,
		})
		return
	}

	if err := a.docker.PullImage(r.Context(), body.Image); err != nil {
		apiError(w, 400, err.Error())
		return
	}
	jsonResponse(w, 200, map[string]any{"ok": true})
}

func (a *Admin) handleDockerPruneImages(w http.ResponseWriter, r *http.Request) {
	reclaimed, deleted, err := a.docker.PruneImages(r.Context())
	if err != nil {
		apiError(w, 400, err.Error())
		return
	}
	jsonResponse(w, 200, map[string]any{"ok": true, "reclaimed": reclaimed, "deleted": deleted})
}

func (a *Admin) handleDockerRemoveImage(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if err := a.docker.RemoveImage(r.Context(), id); err != nil {
		apiError(w, 400, err.Error())
		return
	}
	jsonResponse(w, 200, map[string]any{"ok": true})
}

func (a *Admin) handleDockerListNetworks(w http.ResponseWriter, r *http.Request) {
	items, err := a.docker.ListNetworks(r.Context())
	if err != nil {
		apiError(w, 502, err.Error())
		return
	}
	jsonResponse(w, 200, map[string]any{"items": items})
}

func (a *Admin) handleDockerCreateNetwork(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name   string `json:"name"`
		Driver string `json:"driver"`
	}
	if !decodeDockerJSON(w, r, &body, maxDockerJSONBytes, false, "无效的网络参数") {
		return
	}
	if err := a.docker.CreateNetwork(r.Context(), body.Name, body.Driver); err != nil {
		apiError(w, 400, err.Error())
		return
	}
	jsonResponse(w, 200, map[string]any{"ok": true})
}

func (a *Admin) handleDockerRemoveNetwork(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if err := a.docker.RemoveNetwork(r.Context(), id); err != nil {
		apiError(w, 400, err.Error())
		return
	}
	jsonResponse(w, 200, map[string]any{"ok": true})
}

func (a *Admin) handleDockerListVolumes(w http.ResponseWriter, r *http.Request) {
	items, err := a.docker.ListVolumes(r.Context())
	if err != nil {
		apiError(w, 502, err.Error())
		return
	}
	jsonResponse(w, 200, map[string]any{"items": items})
}

func (a *Admin) handleDockerRemoveVolume(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.PathValue("name"))
	if err := a.docker.RemoveVolume(r.Context(), name); err != nil {
		apiError(w, 400, err.Error())
		return
	}
	jsonResponse(w, 200, map[string]any{"ok": true})
}

func (a *Admin) handleDockerHostInstall(w http.ResponseWriter, r *http.Request) {
	var req DockerInstallReq
	if !decodeDockerJSON(w, r, &req, maxDockerJSONBytes, false, "无效的安装参数") {
		return
	}
	if err := a.docker.StartHostInstall(req); err != nil {
		apiError(w, 400, err.Error())
		return
	}
	jsonResponse(w, 200, a.docker.GetInstallStatus())
}

func (a *Admin) handleDockerHostInstallStatus(w http.ResponseWriter, r *http.Request) {
	jsonResponse(w, 200, a.docker.GetInstallStatus())
}
