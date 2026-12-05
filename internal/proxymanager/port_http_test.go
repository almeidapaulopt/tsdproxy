// SPDX-FileCopyrightText: 2026 Paulo Almeida <almeidapaulopt@gmail.com>
// SPDX-License-Identifier: MIT

package proxymanager

import (
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"testing"

	"github.com/almeidapaulopt/tsdproxy/internal/consts"
	"github.com/almeidapaulopt/tsdproxy/internal/model"
)

// TestProxyRewrite_StripsClientForwardedHeaders verifies that client-supplied
// forwarding headers (including RFC 7239 `Forwarded`, which is not in
// Tailscale's stripped set) never reach the upstream, where they could
// spoof the client address.
//
// Regression test for the side note in
// https://github.com/almeidapaulopt/tsdproxy/issues/571.
func TestProxyRewrite_StripsClientForwardedHeaders(t *testing.T) {
	t.Parallel()

	in := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
	in.Header.Set("Forwarded", "for=198.51.100.6;by=example.com")
	in.Header.Set(consts.HeaderXForwardedFor, "198.51.100.6")
	in.Header.Set(consts.HeaderRealIP, "198.51.100.6")

	r := &httputil.ProxyRequest{
		In:  in,
		Out: in.Clone(in.Context()),
	}

	proxyRewrite(model.PortConfig{}, false, "8080", "token")(r)

	if got := r.Out.Header.Get("Forwarded"); got != "" {
		t.Errorf("client-supplied Forwarded leaked upstream: %q", got)
	}

	// X-Forwarded-For/X-Real-IP are stripped then re-set authoritatively from
	// the connection RemoteAddr (192.0.2.1 is httptest's default peer) — the
	// client-supplied 198.51.100.6 must not survive.
	for name, want := range map[string]string{
		consts.HeaderXForwardedFor: "192.0.2.1",
		consts.HeaderRealIP:        "192.0.2.1",
	} {
		if got := r.Out.Header.Get(name); got != want {
			t.Errorf("%s = %q, want authoritative %q", name, got, want)
		}
	}
}
