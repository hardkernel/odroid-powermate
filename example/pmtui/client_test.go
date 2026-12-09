// SPDX-FileCopyrightText: 2026 Hardkernel Co., Ltd.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// fakeDevice answers like the firmware: /login hands out a token, /api/version needs it.
func fakeDevice() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login":
			w.Write([]byte(`{"token":"t0k3n"}`))
		case "/api/version":
			if r.Header.Get("Authorization") != "Bearer t0k3n" {
				http.Error(w, "Authorization token required", http.StatusUnauthorized)
				return
			}
			w.Write([]byte(`{"version":"v-test"}`))
		default:
			http.NotFound(w, r)
		}
	})
}

func testContext(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// A pinned PowerMate that answers over plain HTTP (HTTPS turned off, settings reset, or
// another machine at its address) gets only the credential-free probe, with or without
// http:// in the address.
func TestPinRefusesPlainHTTP(t *testing.T) {
	var secrets atomic.Int32
	device := fakeDevice()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/version" || r.Header.Get("Authorization") != "" {
			secrets.Add(1)
		}
		device.ServeHTTP(w, r)
	}))
	defer srv.Close()

	for _, host := range []string{srv.URL, strings.TrimPrefix(srv.URL, "http://")} {
		c, err := newClient(host, "admin", "secret", strings.Repeat("ab", 32))
		if err != nil {
			t.Fatal(err)
		}
		var plainErr *PlainHTTPError
		if err := c.Login(testContext(t)); !errors.As(err, &plainErr) {
			t.Fatalf("%s: login got %v, want a PlainHTTPError", host, err)
		}
		if _, err := c.GetVersion(testContext(t)); !errors.As(err, &plainErr) {
			t.Fatalf("%s: got %v, want a PlainHTTPError", host, err)
		}
		if _, _, err := c.dialWebSocket(testContext(t), "/ws"); !errors.As(err, &plainErr) {
			t.Fatalf("%s: WebSocket got %v, want a PlainHTTPError", host, err)
		}
	}
	if n := secrets.Load(); n != 0 {
		t.Fatalf("%d requests with credentials or to other paths reached the plain HTTP server", n)
	}
}

// Without a pin, a PowerMate with HTTPS off is used over plain HTTP as before.
func TestPlainHTTPWithoutPin(t *testing.T) {
	srv := httptest.NewServer(fakeDevice())
	defer srv.Close()

	c, err := newClient(strings.TrimPrefix(srv.URL, "http://"), "admin", "secret", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Login(testContext(t)); err != nil {
		t.Fatal(err)
	}
	if v, err := c.GetVersion(testContext(t)); err != nil || v.Version != "v-test" {
		t.Fatalf("got %+v, %v", v, err)
	}
}

func TestForgetKnownPin(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	pin := strings.Repeat("ab", 32)
	if err := saveKnownPin("https://192.168.30.6", pin); err != nil {
		t.Fatal(err)
	}
	if err := saveKnownPin("192.168.30.7", pin); err != nil {
		t.Fatal(err)
	}
	if got := knownPin("192.168.30.6"); got != pin {
		t.Fatalf("saved pin %q, want %q", got, pin)
	}
	if err := forgetKnownPin("http://192.168.30.6:80"); err != nil {
		t.Fatal(err)
	}
	if got := knownPin("192.168.30.6"); got != "" {
		t.Fatalf("pin %q left after forget", got)
	}
	if got := knownPin("192.168.30.7"); got != pin {
		t.Fatalf("forget removed another PowerMate's pin: %q", got)
	}
	if err := forgetKnownPin("192.168.30.6"); err != nil {
		t.Fatalf("forgetting a missing pin: %v", err)
	}
}

// The login screen asks before it drops the pin of a PowerMate that now answers over
// plain HTTP, and drops it only after the login succeeded.
func TestLoginAsksToForgetPin(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	var logins atomic.Int32
	device := fakeDevice()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/login" {
			logins.Add(1)
		}
		device.ServeHTTP(w, r)
	}))
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")
	pin := strings.Repeat("ab", 32)
	if err := saveKnownPin(host, pin); err != nil {
		t.Fatal(err)
	}

	for _, answer := range []string{"n", "y"} {
		ui := newTUI(host, "admin", "", false)
		defer ui.cancel()
		ui.login.inputs[2].SetValue("secret")
		ui.updateLogin(ui.loginCmd(host, "admin", "secret")())
		if ui.login.plain == nil || logins.Load() != 0 {
			t.Fatalf("%s: no prompt (plain=%v) or the password was sent (%d logins)", answer, ui.login.plain, logins.Load())
		}
		_, cmd := ui.updateLogin(tea.KeyPressMsg{Code: rune(answer[0]), Text: answer})
		if answer == "n" {
			if ui.login.plain != nil || knownPin(host) != pin || logins.Load() != 0 {
				t.Fatalf("n: prompt %v, pin %q, %d logins", ui.login.plain, knownPin(host), logins.Load())
			}
			continue
		}
		if knownPin(host) != pin {
			t.Fatal("y: the pin was dropped before the login")
		}
		ui.updateLogin(cmd())
		if !ui.authenticated || logins.Load() != 1 || knownPin(host) != "" {
			t.Fatalf("y: authenticated %v, %d logins, pin %q", ui.authenticated, logins.Load(), knownPin(host))
		}
	}
}
