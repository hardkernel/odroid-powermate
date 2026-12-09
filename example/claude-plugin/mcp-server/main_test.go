// SPDX-FileCopyrightText: 2026 Hardkernel Co., Ltd.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hardkernel/odroid-powermate/example/claude-plugin/mcp-server/internal/powermate"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestForgetPin(t *testing.T) {
	m := &manager{root: context.Background(), stateDir: t.TempDir()}
	pin := strings.Repeat("ab", 32)
	m.savePin("https://192.168.30.6", pin)
	if got := m.savedPin("192.168.30.6"); got != pin {
		t.Fatalf("saved pin %q, want %q", got, pin)
	}
	if err := m.forgetPin("http://192.168.30.6"); err != nil {
		t.Fatal(err)
	}
	if got := m.savedPin("192.168.30.6"); got != "" {
		t.Fatalf("pin %q left after forget", got)
	}
	if err := m.forgetPin("192.168.30.6"); err != nil {
		t.Fatalf("forgetting a missing pin: %v", err)
	}

	m.envHost, m.envPin = "192.168.30.7", pin
	if err := m.forgetPin("192.168.30.7"); err == nil || !strings.Contains(err.Error(), "POWERMATE_TLS_FINGERPRINT") {
		t.Fatalf("forgetting the environment pin: %v", err)
	}
	if _, err := m.connect(context.Background(), "192.168.30.6", pin, false, true); err == nil {
		t.Fatal("a pin and forget together were accepted")
	}
}

// powermate_connect(forget_tls_fingerprint=true) drops the pin only once the PowerMate
// answered: a failed attempt keeps it for the next HTTPS connection.
func TestConnectForgetsPinOnSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login":
			w.Write([]byte(`{"token":"t0k3n"}`))
		case "/api/version":
			w.Write([]byte(`{"version":"v-test"}`))
		}
	}))
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := &manager{root: ctx, stateDir: t.TempDir(), idle: time.Minute}
	pin := strings.Repeat("ab", 32)
	m.savePin(host, pin)

	var plainErr *powermate.PlainHTTPError
	if _, err := m.connect(ctx, host, "", false, false); !errors.As(err, &plainErr) {
		t.Fatalf("pinned plain HTTP: got %v, want a PlainHTTPError", err)
	}
	down := httptest.NewServer(http.NotFoundHandler())
	downHost := strings.TrimPrefix(down.URL, "http://")
	down.Close()
	m.savePin(downHost, pin)
	if _, err := m.connect(ctx, downHost, "", false, true); err == nil {
		t.Fatal("connect to a closed port succeeded")
	}
	if got := m.savedPin(downHost); got != pin {
		t.Fatalf("a failed connect dropped the pin: %q", got)
	}

	if v, err := m.connect(ctx, host, "", false, true); err != nil || v != "v-test" {
		t.Fatalf("forget: got %q, %v", v, err)
	}
	if got := m.savedPin(host); got != "" {
		t.Fatalf("pin %q left after a successful forget", got)
	}
}

func TestUseDeviceWithoutAddress(t *testing.T) {
	m := &manager{root: context.Background(), stateDir: t.TempDir()}
	reached := ""
	next := func(_ context.Context, method string, req mcp.Request) (mcp.Result, error) {
		reached = req.(*mcp.CallToolRequest).Params.Name
		return &mcp.CallToolResult{}, nil
	}
	h := useDevice(m)(next)
	call := func(name string) *mcp.CallToolResult {
		res, err := h(context.Background(), "tools/call", &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Name: name}})
		if err != nil {
			t.Fatal(err)
		}
		return res.(*mcp.CallToolResult)
	}

	reached = ""
	if res := call("sbc_status"); !res.IsError || reached != "" ||
		!strings.Contains(res.Content[0].(*mcp.TextContent).Text, "powermate_discover") {
		t.Fatalf("sbc_status without an address: %+v, reached %q", res, reached)
	}
	if res := call("powermate_connect"); res.IsError || reached != "powermate_connect" {
		t.Fatalf("powermate_connect blocked without an address")
	}
	if res := call("powermate_discover"); res.IsError || reached != "powermate_discover" {
		t.Fatalf("powermate_discover blocked without an address")
	}
	if _, err := m.connect(context.Background(), "", "", true, false); err == nil {
		t.Fatal("empty host accepted")
	}
}

func TestDeviceClosesStreamsWhenIdle(t *testing.T) {
	client, err := powermate.NewClient("127.0.0.1:1", "admin", "password", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d := newDevice(ctx, client, 200*time.Millisecond)
	open := func() bool {
		d.mu.Lock()
		defer d.mu.Unlock()
		return d.streamCancel != nil
	}

	if open() {
		t.Fatal("streams opened before any tool call")
	}
	short, stop := context.WithTimeout(ctx, 10*time.Millisecond)
	d.acquire(short)
	stop()
	time.Sleep(400 * time.Millisecond)
	if !open() {
		t.Fatal("streams closed while a tool call was running")
	}
	d.release()
	time.Sleep(400 * time.Millisecond)
	if open() {
		t.Fatal("streams still open after the idle timeout")
	}

	short, stop = context.WithTimeout(ctx, 10*time.Millisecond)
	d.acquire(short)
	stop()
	d.release()
	if !open() || len(d.eventsSince(time.Time{})) != 1 {
		t.Fatalf("reopen: open=%v events=%v", open(), d.eventsSince(time.Time{}))
	}
}

func TestHostKey(t *testing.T) {
	for in, want := range map[string]string{
		"192.168.30.4":                 "192.168.30.4",
		"http://192.168.30.4":          "192.168.30.4",
		"https://192.168.30.4/":        "192.168.30.4",
		"https://odroid-pm-b0f4.local": "odroid-pm-b0f4.local",
		"http://10.0.0.5:8080":         "10.0.0.5",
		"10.0.0.5:443":                 "10.0.0.5",
	} {
		if got := hostKey(in); got != want {
			t.Errorf("hostKey(%q) = %q, want %q", in, got, want)
		}
	}
}
