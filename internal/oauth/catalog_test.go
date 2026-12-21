//go:build linux

package oauth

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"
)

// Trimmed model selector answers in the shape the endpoint gives: an
// account with a grant (a badge on the models it covers), one without, and
// an organization under a model policy.
const (
	catalogGranted = `{"model_selector_config":[{"id":"cc","models":[
  {"id":"claude-opus-5-5","name":"Opus 5.5","program_badge":{"message":"CVP: Defense Access","variant":"neutral"}},
  {"id":"claude-mythos-5-2","name":"Mythos 5.2","program_badge":{"message":"CVP: Defense Access","variant":"neutral"}},
  {"id":"claude-fable-5-2","name":"Fable 5.2"},
  {"id":"claude-sonnet-5-5","name":"Sonnet 5.5"}]}],
 "model_selector_state":[],"organization_uuid":"00000000-0000-4000-8000-000000000001","resolution":"token_org"}`
	catalogNone = `{"model_selector_config":[{"id":"cc","models":[
  {"id":"claude-opus-5-5","name":"Opus 5.5"},{"id":"claude-fable-5-2","name":"Fable 5.2"},{"id":"claude-haiku-5-0","name":"Haiku 5"}]}],
 "model_selector_state":[],"organization_uuid":"00000000-0000-4000-8000-000000000002","resolution":"token_org"}`
	catalogPolicy = `{"model_selector_config":[{"id":"other","models":[{"id":"claude-fable-5-2"}]},{"id":"cc","models":[
  {"id":"claude-opus-5-5","program_badge":{"message":"","variant":"neutral"}},
  {"id":"claude-opus-5-5"},{"id":"claude-sonnet-5-5","program_badge":{"message":"CVP: Research Access"}}]}],
 "organization_uuid":"00000000-0000-4000-8000-000000000003"}`
)

func TestParseModelCatalog(t *testing.T) {
	for _, tc := range []struct {
		name, body, badge, org string
		models                 []string
	}{
		{"a grant", catalogGranted, "CVP: Defense Access", "00000000-0000-4000-8000-000000000001",
			[]string{"claude-opus-5-5", "claude-mythos-5-2", "claude-fable-5-2", "claude-sonnet-5-5"}},
		{"no grant", catalogNone, "", "00000000-0000-4000-8000-000000000002",
			[]string{"claude-opus-5-5", "claude-fable-5-2", "claude-haiku-5-0"}},
		{"a policy organization: the cc list, each model once, the first message", catalogPolicy, "CVP: Research Access",
			"00000000-0000-4000-8000-000000000003", []string{"claude-opus-5-5", "claude-sonnet-5-5"}},
		{"a CVP badge after another badge", `{"model_selector_config":[{"id":"cc","models":[
  {"id":"claude-opus-5-5","program_badge":{"message":"New"}},{"id":"claude-mythos-5-2","program_badge":{"message":"CVP: Defense Access"}}]}]}`,
			"CVP: Defense Access", "", []string{"claude-opus-5-5", "claude-mythos-5-2"}},
		{"only another badge", `{"model_selector_config":[{"id":"cc","models":[{"id":"claude-opus-5-5","program_badge":{"message":"New"}}]}]}`,
			"New", "", []string{"claude-opus-5-5"}},
	} {
		cat, err := ParseModelCatalog([]byte(tc.body))
		if err != nil || cat.ProgramBadge != tc.badge || cat.OrgUUID != tc.org || !slices.Equal(cat.Models, tc.models) {
			t.Errorf("%s: %+v, %v", tc.name, cat, err)
		}
	}
	for _, bad := range []string{``, `[]`, `{"models":[]}`, `{"model_selector_config":"cc"}`, `not json`} {
		if cat, err := ParseModelCatalog([]byte(bad)); err == nil || !errors.Is(err, errBadResponse) {
			t.Errorf("%q: %+v, %v", bad, cat, err)
		}
	}
	// A list without models says nothing about the account.
	for _, empty := range []string{`{"model_selector_config":[{"id":"cc","models":[]}]}`, `{"model_selector_config":[]}`,
		`{"model_selector_config":[{"id":"cc","models":[{"id":""}]}]}`} {
		if cat, err := ParseModelCatalog([]byte(empty)); !errors.Is(err, ErrNoModels) || !errors.Is(err, errBadResponse) {
			t.Errorf("%q: %+v, %v; want no models", empty, cat, err)
		}
	}
}

// Only a transport failure or a timeout is no answer; an HTTP status and an
// unreadable body are answers.
func TestNoAnswer(t *testing.T) {
	refused := &url.Error{Op: "Get", URL: "https://example.invalid", Err: &net.OpError{Op: "dial", Err: errors.New("connection refused")}}
	for err, want := range map[error]bool{
		refused:                  true,
		context.DeadlineExceeded: true,
		context.Canceled:         true,
		&HTTPError{Code: 503}:    false,
		errBadResponse:           false,
		ErrNoModels:              false,
	} {
		if got := NoAnswer(err); got != want {
			t.Errorf("NoAnswer(%v) = %v, want %v", err, got, want)
		}
	}
	if NoAnswer(nil) {
		t.Error("NoAnswer(nil)")
	}
}

// The request carries the token, the OAuth beta and the client platform
// (without which no badge comes back); errors are Usage's.
func TestHTTPModelCatalog(t *testing.T) {
	var got http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		switch r.URL.Path {
		case "/denied":
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(http.StatusTooManyRequests)
		case "/moved":
			http.Redirect(w, r, "/cc", http.StatusFound)
		default:
			_, _ = w.Write([]byte(catalogGranted))
		}
	}))
	t.Cleanup(srv.Close)
	c := &HTTPClient{ModelCatalogURL: srv.URL + "/cc"}
	cat, err := c.ModelCatalog(context.Background(), "test-access-token")
	if err != nil || cat.ProgramBadge != "CVP: Defense Access" || len(cat.Models) != 4 {
		t.Fatalf("catalog %+v, %v", cat, err)
	}
	for key, want := range map[string]string{"Authorization": "Bearer test-access-token", "Anthropic-Beta": OAuthBetaHeader,
		"Anthropic-Client-Platform": "claude_code_cli", "User-Agent": userAgent} {
		if got.Get(key) != want {
			t.Errorf("%s = %q, want %q", key, got.Get(key), want)
		}
	}
	c.ModelCatalogURL = srv.URL + "/denied"
	var he *HTTPError
	if _, err := c.ModelCatalog(context.Background(), "t"); !errors.As(err, &he) || he.Code != 429 || he.RetryAfter != "7" {
		t.Errorf("429: %v", err)
	}
	c.ModelCatalogURL = srv.URL + "/moved"
	if _, err := c.ModelCatalog(context.Background(), "t"); !errors.Is(err, errBadResponse) {
		t.Errorf("redirect: %v", err)
	}
	if _, err := (&FakeClient{}).ModelCatalog(context.Background(), "t"); err == nil {
		t.Error("an unset fake answered")
	}
}
