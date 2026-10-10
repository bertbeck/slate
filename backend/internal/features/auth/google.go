package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"slate/internal/common"
)

const googleTokenInfoURL = "https://oauth2.googleapis.com/tokeninfo"

// GoogleClaims is the subset of Google's tokeninfo response we use.
type GoogleClaims struct {
	Aud           string `json:"aud"`
	Sub           string `json:"sub"`
	Email         string `json:"email"`
	EmailVerified string `json:"email_verified"`
	Name          string `json:"name"`
	Picture       string `json:"picture"`
	Error         string `json:"error"`
	ErrorDesc     string `json:"error_description"`
}

// GoogleVerifier verifies Google ID tokens against the public tokeninfo
// endpoint. If GOOGLE_CLIENT_ID is empty the audience check is SKIPPED —
// fine in development, never in production.
type GoogleVerifier struct {
	clientID string
	client   *http.Client
}

// NewGoogleVerifier builds a verifier for the configured client id.
func NewGoogleVerifier(clientID string) *GoogleVerifier {
	return &GoogleVerifier{clientID: clientID, client: &http.Client{Timeout: 15 * time.Second}}
}

// Verify checks an id_token and returns its claims.
func (g *GoogleVerifier) Verify(idToken string) (*GoogleClaims, error) {
	idToken = strings.TrimSpace(idToken)
	if idToken == "" {
		return nil, common.ErrBadRequest("id_token is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		googleTokenInfoURL+"?id_token="+url.QueryEscape(idToken), nil)
	if err != nil {
		return nil, common.ErrInternal("could not build Google verification request")
	}
	resp, err := g.client.Do(req)
	if err != nil {
		slog.Warn("google tokeninfo request failed", "err", err)
		return nil, common.ErrUnauthorized("could not verify Google token")
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<18))
	if err != nil {
		return nil, common.ErrUnauthorized("could not read Google response")
	}
	var claims GoogleClaims
	if err := json.Unmarshal(raw, &claims); err != nil {
		return nil, common.ErrUnauthorized("Google returned an unreadable response")
	}
	if resp.StatusCode >= 300 || claims.Error != "" {
		msg := claims.ErrorDesc
		if msg == "" {
			msg = fmt.Sprintf("tokeninfo returned %d", resp.StatusCode)
		}
		return nil, common.ErrUnauthorized("invalid Google id_token: %s", msg)
	}
	if claims.Email == "" {
		return nil, common.ErrUnauthorized("Google token has no email claim")
	}
	if claims.EmailVerified == "false" {
		return nil, common.ErrUnauthorized("Google email address is not verified")
	}
	if g.clientID != "" && claims.Aud != g.clientID {
		return nil, common.ErrUnauthorized("Google token was issued for a different application")
	}
	return &claims, nil
}
