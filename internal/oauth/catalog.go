package oauth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// modelCatalogURL is Claude Code's model selector for the CLI surface: the
// models an account is offered, and the program badge Claude Code shows on
// its start screen (DESIGN A136).
var modelCatalogURL = "https://api.anthropic.com/api/model_selector/cc"

// ModelCatalog is what the model selector answers for an access token.
type ModelCatalog struct {
	Models       []string // offered model ids, in the order listed, each once
	ProgramBadge string   // the first non-empty program_badge.message, e.g. "CVP: Defense Access"
	OrgUUID      string   // the organization the token resolved to
}

// ModelCatalog fetches the token's model catalog. Errors are Usage's: an
// *HTTPError for a non-2xx answer, a transport or timeout error, or a bad
// response (a redirect, which is never followed, or a body without the
// catalog). The client-platform header is what makes the badge come back.
func (c *HTTPClient) ModelCatalog(ctx context.Context, accessToken string) (*ModelCatalog, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	url := c.ModelCatalogURL
	if url == "" {
		url = modelCatalogURL
	}
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("anthropic-beta", OAuthBetaHeader)
	req.Header.Set("anthropic-client-platform", "claude_code_cli")
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
		return nil, &HTTPError{Code: resp.StatusCode, Body: body, RetryAfter: resp.Header.Get("Retry-After")}
	}
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("model catalog: %w: HTTP %d redirect, not followed", errBadResponse, resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxSuccessBody))
	if err != nil {
		return nil, err
	}
	return ParseModelCatalog(raw)
}

// ParseModelCatalog reads a model selector answer: the models of its `cc`
// configuration (of every one when none is named so), the first program
// badge among them and organization_uuid.
func ParseModelCatalog(raw []byte) (*ModelCatalog, error) {
	type model struct {
		ID    string `json:"id"`
		Badge *struct {
			Message string `json:"message"`
		} `json:"program_badge"`
	}
	var body struct {
		Config []struct {
			ID     string  `json:"id"`
			Models []model `json:"models"`
		} `json:"model_selector_config"`
		OrgUUID string `json:"organization_uuid"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, fmt.Errorf("model catalog decode: %w: %w", errBadResponse, err)
	}
	if body.Config == nil {
		return nil, fmt.Errorf("model catalog: %w: no model_selector_config", errBadResponse)
	}
	configs := body.Config[:0:0]
	for _, cfg := range body.Config {
		if cfg.ID == "cc" {
			configs = append(configs, cfg)
		}
	}
	if len(configs) == 0 {
		configs = body.Config
	}
	cat := &ModelCatalog{Models: []string{}, OrgUUID: body.OrgUUID}
	seen := map[string]bool{}
	for _, cfg := range configs {
		for _, m := range cfg.Models {
			if m.ID != "" && !seen[m.ID] {
				seen[m.ID] = true
				cat.Models = append(cat.Models, m.ID)
			}
			if m.Badge != nil && cat.ProgramBadge == "" {
				cat.ProgramBadge = strings.TrimSpace(m.Badge.Message)
			}
		}
	}
	return cat, nil
}
