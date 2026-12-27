package gateway

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type dockerExecSession struct {
	id          string
	execID      string
	containerID string
	shell       string
	conn        net.Conn
	reader      *bufio.Reader
	writeMu     sync.Mutex
	closed      bool
	lastActive  time.Time
}

type DockerExecStartReq struct {
	Shell string `json:"shell"`
	Cols  int    `json:"cols"`
	Rows  int    `json:"rows"`
}

type DockerExecStartRes struct {
	SessionID string `json:"session_id"`
	ExecID    string `json:"exec_id"`
	Shell     string `json:"shell"`
}

func randomExecSessionID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (m *dockerManager) dialDockerRaw(ctx context.Context) (net.Conn, string, string, error) {
	ep := m.GetConfig().Endpoint
	if strings.HasPrefix(ep, "unix://") {
		sockPath := strings.TrimPrefix(ep, "unix://")
		if sockPath == "" {
			sockPath = "/var/run/docker.sock"
		}
		var d net.Dialer
		conn, err := d.DialContext(ctx, "unix", sockPath)
		if err != nil {
			return nil, "", "", err
		}
		return conn, "docker", "", nil
	}
	if strings.HasPrefix(ep, "http://") || strings.HasPrefix(ep, "https://") {
		u, err := url.Parse(ep)
		if err != nil || u.Host == "" {
			return nil, "", "", fmt.Errorf("无效的 Docker 地址: %s", ep)
		}
		host := u.Host
		if !strings.Contains(host, ":") {
			if u.Scheme == "https" {
				host += ":443"
			} else {
				host += ":80"
			}
		}
		var conn net.Conn
		if u.Scheme == "https" {
			var d tls.Dialer
			conn, err = d.DialContext(ctx, "tcp", host)
		} else {
			var d net.Dialer
			conn, err = d.DialContext(ctx, "tcp", host)
		}
		if err != nil {
			return nil, "", "", err
		}
		basePath := strings.TrimRight(u.Path, "/")
		return conn, u.Host, basePath, nil
	}
	return nil, "", "", fmt.Errorf("不支持的 Docker 接入地址: %s", ep)
}

func (m *dockerManager) StartExecSession(ctx context.Context, containerID string, req DockerExecStartReq) (DockerExecStartRes, error) {
	if m.GetConfig().ReadOnly {
		return DockerExecStartRes{}, errors.New("当前 Docker 管理处于只读模式，禁止打开容器终端")
	}
	containerID = strings.TrimSpace(containerID)
	if containerID == "" {
		return DockerExecStartRes{}, errors.New("缺少容器 ID")
	}
	shell := strings.TrimSpace(req.Shell)
	switch shell {
	case "", "/bin/sh", "sh":
		shell = "/bin/sh"
	case "/bin/bash", "bash":
		shell = "/bin/bash"
	case "/bin/ash", "ash":
		shell = "/bin/ash"
	default:
		return DockerExecStartRes{}, errors.New("仅支持 /bin/sh、/bin/bash 或 /bin/ash")
	}

	m.cleanupStaleExecSessions()

	createBody := map[string]any{
		"AttachStdin":  true,
		"AttachStdout": true,
		"AttachStderr": true,
		"Tty":          true,
		"Cmd":          []string{shell},
		"Env":          []string{"TERM=xterm"},
	}
	var created struct {
		ID string `json:"Id"`
	}
	if err := m.doJSON(ctx, "POST", "/containers/"+url.PathEscape(containerID)+"/exec", createBody, &created); err != nil {
		return DockerExecStartRes{}, fmt.Errorf("创建容器终端会话失败: %w", err)
	}
	if created.ID == "" {
		return DockerExecStartRes{}, errors.New("Docker 引擎未返回 Exec ID")
	}

	conn, hostHeader, basePath, err := m.dialDockerRaw(ctx)
	if err != nil {
		return DockerExecStartRes{}, fmt.Errorf("连接 Docker Socket 失败: %w", err)
	}

	startPayload := []byte(`{"Detach":false,"Tty":true}`)
	reqPath := fmt.Sprintf("%s/%s/exec/%s/start", basePath, dockerAPIVersion, url.PathEscape(created.ID))
	rawReq := fmt.Sprintf(
		"POST %s HTTP/1.1\r\nHost: %s\r\nContent-Type: application/json\r\nConnection: Upgrade\r\nUpgrade: tcp\r\nContent-Length: %d\r\n\r\n",
		reqPath, hostHeader, len(startPayload),
	)
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := conn.Write(append([]byte(rawReq), startPayload...)); err != nil {
		_ = conn.Close()
		return DockerExecStartRes{}, fmt.Errorf("启动容器终端失败: %w", err)
	}

	br := bufio.NewReaderSize(conn, 32*1024)
	resp, err := http.ReadResponse(br, &http.Request{Method: "POST"})
	if err != nil {
		_ = conn.Close()
		return DockerExecStartRes{}, fmt.Errorf("读取终端升级响应失败: %w", err)
	}
	if resp.StatusCode != http.StatusSwitchingProtocols && resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		_ = resp.Body.Close()
		_ = conn.Close()
		return DockerExecStartRes{}, fmt.Errorf("容器终端启动失败 (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	_ = conn.SetDeadline(time.Time{})

	if req.Cols > 0 && req.Rows > 0 {
		_ = m.doJSON(ctx, "POST", fmt.Sprintf("/exec/%s/resize?h=%d&w=%d", url.PathEscape(created.ID), req.Rows, req.Cols), nil, nil)
	}

	sid := randomExecSessionID()
	sess := &dockerExecSession{
		id:          sid,
		execID:      created.ID,
		containerID: containerID,
		shell:       shell,
		conn:        conn,
		reader:      br,
		lastActive:  time.Now(),
	}
	m.execMu.Lock()
	if m.execSessions == nil {
		m.execSessions = make(map[string]*dockerExecSession)
	}
	m.execSessions[sid] = sess
	m.execMu.Unlock()

	return DockerExecStartRes{
		SessionID: sid,
		ExecID:    created.ID,
		Shell:     shell,
	}, nil
}

func (m *dockerManager) getExecSession(sid string) (*dockerExecSession, bool) {
	m.execMu.Lock()
	defer m.execMu.Unlock()
	sess, ok := m.execSessions[sid]
	if ok {
		sess.lastActive = time.Now()
	}
	return sess, ok
}

func (m *dockerManager) touchExecSession(sess *dockerExecSession) {
	if sess == nil {
		return
	}
	m.execMu.Lock()
	sess.lastActive = time.Now()
	m.execMu.Unlock()
}

func (m *dockerManager) WriteExecInput(sid, data string) error {
	sess, ok := m.getExecSession(sid)
	if !ok {
		return errors.New("终端会话不存在或已关闭")
	}
	sess.writeMu.Lock()
	defer sess.writeMu.Unlock()
	if sess.closed {
		return errors.New("终端会话已关闭")
	}
	_, err := sess.conn.Write([]byte(data))
	return err
}

func (m *dockerManager) ResizeExecSession(ctx context.Context, sid string, cols, rows int) error {
	sess, ok := m.getExecSession(sid)
	if !ok {
		return errors.New("终端会话不存在或已关闭")
	}
	if cols <= 0 || rows <= 0 {
		return nil
	}
	return m.doJSON(ctx, "POST", fmt.Sprintf("/exec/%s/resize?h=%d&w=%d", url.PathEscape(sess.execID), rows, cols), nil, nil)
}

func (m *dockerManager) CloseExecSession(sid string) {
	m.execMu.Lock()
	sess, ok := m.execSessions[sid]
	if ok {
		delete(m.execSessions, sid)
	}
	m.execMu.Unlock()
	if ok && sess != nil {
		sess.writeMu.Lock()
		if !sess.closed {
			sess.closed = true
			_ = sess.conn.Close()
		}
		sess.writeMu.Unlock()
	}
}

func (m *dockerManager) cleanupStaleExecSessions() {
	cutoff := time.Now().Add(-20 * time.Minute)
	var stale []*dockerExecSession
	m.execMu.Lock()
	for id, sess := range m.execSessions {
		if sess.lastActive.Before(cutoff) {
			stale = append(stale, sess)
			delete(m.execSessions, id)
		}
	}
	m.execMu.Unlock()
	for _, s := range stale {
		s.writeMu.Lock()
		if !s.closed {
			s.closed = true
			_ = s.conn.Close()
		}
		s.writeMu.Unlock()
	}
}

func (m *dockerManager) StreamExecOutput(ctx context.Context, sid string, onChunk func(string)) error {
	sess, ok := m.getExecSession(sid)
	if !ok {
		return errors.New("终端会话不存在或已关闭")
	}
	defer m.CloseExecSession(sid)

	doneCh := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			m.CloseExecSession(sid)
		case <-doneCh:
		}
	}()
	defer close(doneCh)

	buf := make([]byte, 8192)
	for {
		n, err := sess.reader.Read(buf)
		if n > 0 {
			m.touchExecSession(sess)
			// Replace invalid UTF-8 bytes cleanly so JSON marshaling never fails.
			chunk := string(bytes.ToValidUTF8(buf[:n], []byte("?")))
			onChunk(chunk)
		}
		if err != nil {
			if errors.Is(err, io.EOF) || ctx.Err() != nil {
				return nil
			}
			return err
		}
	}
}
