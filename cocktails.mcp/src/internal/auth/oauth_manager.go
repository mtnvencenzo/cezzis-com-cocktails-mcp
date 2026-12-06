// Package auth provides authentication related structures and functions for OAuth flows.
package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"cezzis.com/cezzis-mcp-server/internal/config"
	"cezzis.com/cezzis-mcp-server/internal/telemetry"
)

// TokenResponse represents the OAuth token response
type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	TokenType    string `json:"token_type"`
	Scope        string `json:"scope"`
	// Computed locally (not returned by the provider)
	ExpiresAt time.Time `json:"-"`
}

// DeviceCodeResponse represents the device code response
type DeviceCodeResponse struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
	Message         string `json:"message"`
}

// OAuthFlowManager handles OAuth authentication flows
type OAuthFlowManager struct {
	appSettings *config.AppSettings
	httpClient  *http.Client
	storage     *TokenStorage
}

// NewOAuthFlowManager creates a new OAuth flow manager
func NewOAuthFlowManager(pool *pgxpool.Pool) *OAuthFlowManager {
	storage := NewTokenStorage(pool)

	manager := &OAuthFlowManager{
		appSettings: config.GetAppSettings(),
		httpClient:  &http.Client{Timeout: 30 * time.Second},
		storage:     storage,
	}

	return manager
}

// configured checks that the settings needed to sign in are present and name a supported provider.
func (auth *OAuthFlowManager) configured() error {
	if strings.TrimSpace(auth.appSettings.OAuthDomain) == "" || strings.TrimSpace(auth.appSettings.OAuthNativeClientID) == "" {
		return fmt.Errorf("OAuth not configured: set OAUTH_DOMAIN and OAUTH_NATIVE_CLIENT_ID")
	}

	_, err := auth.appSettings.Provider()
	return err
}

func (auth *OAuthFlowManager) isZitadel() bool {
	provider, err := auth.appSettings.Provider()
	return err == nil && provider == config.ProviderZitadel
}

// deviceAuthorizationForm builds the device authorization request. Auth0 takes the API as an audience parameter;
// Zitadel takes it as an audience scope, which RequestedScopes adds.
func (auth *OAuthFlowManager) deviceAuthorizationForm() (url.Values, error) {
	scope, err := auth.appSettings.RequestedScopes()
	if err != nil {
		return nil, err
	}

	data := url.Values{
		"client_id": {auth.appSettings.OAuthNativeClientID},
		"scope":     {scope},
	}

	if audience := strings.TrimSpace(auth.appSettings.OAuthAccountsAPIAudience); audience != "" && !auth.isZitadel() {
		data.Set("audience", audience)
	}

	return data, nil
}

// deviceTokenForm builds the token request that exchanges a device code.
func (auth *OAuthFlowManager) deviceTokenForm(deviceCode string) url.Values {
	data := url.Values{
		"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
		"client_id":   {auth.appSettings.OAuthNativeClientID},
		"device_code": {deviceCode},
	}

	if audience := strings.TrimSpace(auth.appSettings.OAuthAccountsAPIAudience); audience != "" && !auth.isZitadel() {
		data.Set("audience", audience)
	}

	return data
}

// refreshForm builds the refresh token request. Zitadel keeps the scopes (and so the audience) of the original grant,
// so it is sent no scope or audience.
func (auth *OAuthFlowManager) refreshForm(token *TokenResponse) url.Values {
	data := url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {auth.appSettings.OAuthNativeClientID},
		"refresh_token": {token.RefreshToken},
	}

	if auth.isZitadel() {
		return data
	}

	data.Set("scope", token.Scope)
	if audience := strings.TrimSpace(auth.appSettings.OAuthAccountsAPIAudience); audience != "" {
		data.Set("audience", audience)
	}

	return data
}

// StartDeviceFlow initiates the device code authentication flow
func (auth *OAuthFlowManager) StartDeviceFlow(ctx context.Context) (*DeviceCodeResponse, error) {
	if err := auth.configured(); err != nil {
		return nil, err
	}

	deviceEndpoint, err := auth.appSettings.DeviceAuthorizationURL()
	if err != nil {
		return nil, err
	}

	data, err := auth.deviceAuthorizationForm()
	if err != nil {
		return nil, err
	}

	telemetry.Logger.Info().Ctx(ctx).
		Str("provider", auth.appSettings.OAuthProvider).
		Str("scopes_requested", data.Get("scope")).
		Str("audience", auth.appSettings.OAuthAccountsAPIAudience).
		Bool("audience_included", data.Get("audience") != "").
		Msg("Starting device flow authentication")

	req, err := http.NewRequestWithContext(ctx, "POST", deviceEndpoint, strings.NewReader(data.Encode()))
	if err != nil {
		return nil, fmt.Errorf("failed to create device code request: %w", err)
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := auth.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to request device code: %w", err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			telemetry.Logger.Warn().Ctx(ctx).Err(err).Msg("Failed to close response body")
		}
	}()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read device code response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		telemetry.Logger.Error().Ctx(ctx).
			Int("status_code", resp.StatusCode).
			Str("response_body", string(body)).
			Str("device_endpoint", deviceEndpoint).
			Msg("Device code request failed")

		return nil, fmt.Errorf("device code request failed (status %d): %s", resp.StatusCode, string(body))
	}

	var deviceResp DeviceCodeResponse
	if err := json.Unmarshal(body, &deviceResp); err != nil {
		return nil, fmt.Errorf("failed to parse device code response: %w", err)
	}

	telemetry.Logger.Info().Ctx(ctx).
		Str("user_code", deviceResp.UserCode).
		Str("verification_uri", deviceResp.VerificationURI).
		Msg("Device code flow started")

	return &deviceResp, nil
}

// PollForTokens polls for tokens after user completes device authentication
//
//nolint:gocyclo
func (auth *OAuthFlowManager) PollForTokens(ctx context.Context, deviceCode *DeviceCodeResponse, sessionID string) (*TokenResponse, error) {
	tokenEndpoint, err := auth.appSettings.TokenURL()
	if err != nil {
		return nil, err
	}

	pollInterval := time.Duration(deviceCode.Interval) * time.Second
	if pollInterval < 5*time.Second {
		pollInterval = 5 * time.Second // Minimum polling interval
	}

	expiresAt := time.Now().Add(time.Duration(deviceCode.ExpiresIn) * time.Second)

	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		if time.Now().After(expiresAt) {
			return nil, fmt.Errorf("device code expired")
		}

		data := auth.deviceTokenForm(deviceCode.DeviceCode)

		telemetry.Logger.Debug().Ctx(ctx).
			Str("audience", data.Get("audience")).
			Bool("audience_included", data.Get("audience") != "").
			Msg("Polling for tokens")

		req, err := http.NewRequestWithContext(ctx, "POST", tokenEndpoint, strings.NewReader(data.Encode()))
		if err != nil {
			return nil, fmt.Errorf("failed to create token request: %w", err)
		}

		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		resp, err := auth.httpClient.Do(req)
		if err != nil {
			telemetry.Logger.Warn().Ctx(ctx).Err(err).Msg("Token polling request failed")
			time.Sleep(pollInterval)
			continue
		}

		body, err := io.ReadAll(resp.Body)
		if closeErr := resp.Body.Close(); closeErr != nil {
			telemetry.Logger.Warn().Ctx(ctx).Err(closeErr).Msg("Failed to close response body")
		}
		if err != nil {
			telemetry.Logger.Warn().Ctx(ctx).Err(err).Msg("Failed to read token response")
			time.Sleep(pollInterval)
			continue
		}

		if resp.StatusCode == http.StatusOK {
			var tokenResp TokenResponse
			if err := json.Unmarshal(body, &tokenResp); err != nil {
				return nil, fmt.Errorf("failed to parse token response: %w", err)
			}

			// Compute local expiry with a safety margin
			if tokenResp.ExpiresIn > 0 {
				tokenResp.ExpiresAt = time.Now().Add(time.Duration(tokenResp.ExpiresIn-60) * time.Second)
			}

			// Save tokens to storage
			if auth.storage != nil {
				if err := auth.storage.SaveToken(ctx, sessionID, &tokenResp); err != nil {
					telemetry.Logger.Warn().Ctx(ctx).Err(err).Msg("Failed to save tokens to storage")
				}
			}

			telemetry.Logger.Info().Ctx(ctx).
				Str("scopes_granted", tokenResp.Scope).
				Msg("Successfully obtained access tokens")

			return &tokenResp, nil
		}

		// Check for authorization_pending (user hasn't completed auth yet)
		var errorResp map[string]interface{}
		if json.Unmarshal(body, &errorResp) == nil {
			if errorCode, ok := errorResp["error"].(string); ok {
				if errorCode == "authorization_pending" {
					telemetry.Logger.Debug().Ctx(ctx).Msg("Authorization still pending, continuing to poll...")
					time.Sleep(pollInterval)
					continue
				}
				if errorCode == "slow_down" {
					// The provider asks for a longer interval between polls (RFC 8628)
					pollInterval += 5 * time.Second
					telemetry.Logger.Debug().Ctx(ctx).Dur("poll_interval", pollInterval).Msg("Polling too fast, slowing down")
					time.Sleep(pollInterval)
					continue
				}
				return nil, fmt.Errorf("authentication failed: %s", errorCode)
			}
		}

		telemetry.Logger.Warn().Ctx(ctx).Str("response", string(body)).Msg("Unexpected token response")
		time.Sleep(pollInterval)
	}
}

// GetAccessToken returns the current access token, refreshing if necessary
func (auth *OAuthFlowManager) GetAccessToken(ctx context.Context, sessionID string) (string, error) {
	token, err := auth.storage.GetToken(ctx, sessionID)
	if err != nil {
		return "", fmt.Errorf("failed to load tokens from storage: %w", err)
	}

	if token == nil || token.AccessToken == "" {
		return "", fmt.Errorf("no tokens available, authentication required")
	}

	if !token.ExpiresAt.IsZero() && time.Until(token.ExpiresAt) < 2*time.Minute {
		newToken, err := auth.refreshAccessToken(ctx, sessionID)
		if err != nil {
			telemetry.Logger.Warn().Ctx(ctx).Err(err).Msg("Access token refresh failed; user may need to re-authenticate")

			if err := auth.storage.ClearTokens(ctx, sessionID); err != nil {
				telemetry.Logger.Warn().Ctx(ctx).Err(err).Msg("Failed to clear tokens from storage")
			}

			return "", fmt.Errorf("failed to refresh access token: %w", err)
		}

		return newToken.AccessToken, nil
	}

	return token.AccessToken, nil
}

// refreshAccessToken refreshes tokens using the current refresh_token.
func (auth *OAuthFlowManager) refreshAccessToken(ctx context.Context, sessionID string) (*TokenResponse, error) {
	token, err := auth.storage.GetToken(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to load tokens from storage: %w", err)
	}

	if token == nil || token.RefreshToken == "" {
		return nil, fmt.Errorf("no refresh token available")
	}

	newToken, err := auth.refreshWithToken(ctx, token)
	if err != nil {
		return nil, err
	}

	if auth.storage != nil {
		if err := auth.storage.SaveToken(ctx, sessionID, newToken); err != nil {
			telemetry.Logger.Error().Ctx(ctx).Err(err).Msg("Failed to save refreshed tokens to storage")
		}
	}

	telemetry.Logger.Info().
		Str("scopes_granted", newToken.Scope).
		Msg("Successfully refreshed access tokens")

	return newToken, nil
}

// refreshWithToken exchanges a refresh token for new tokens at the provider.
func (auth *OAuthFlowManager) refreshWithToken(ctx context.Context, token *TokenResponse) (*TokenResponse, error) {
	if err := auth.configured(); err != nil {
		return nil, err
	}

	tokenURL, err := auth.appSettings.TokenURL()
	if err != nil {
		return nil, err
	}

	data := auth.refreshForm(token)

	req, err := http.NewRequestWithContext(ctx, "POST", tokenURL, strings.NewReader(data.Encode()))
	if err != nil {
		return nil, fmt.Errorf("failed to create refresh request: %w", err)
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := auth.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to refresh token: %w", err)
	}

	defer func() {
		if err := resp.Body.Close(); err != nil {
			telemetry.Logger.Warn().Ctx(ctx).Err(err).Msg("Failed to close response body")
		}
	}()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read refresh response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("refresh failed (%d): %s", resp.StatusCode, string(body))
	}

	var newToken TokenResponse
	if err := json.Unmarshal(body, &newToken); err != nil {
		return nil, fmt.Errorf("failed to parse refreshed tokens: %w", err)
	}
	if newToken.ExpiresIn > 0 {
		newToken.ExpiresAt = time.Now().Add(time.Duration(newToken.ExpiresIn-60) * time.Second)
	}

	// The provider may not rotate the refresh token; keep the one in use
	if newToken.RefreshToken == "" {
		newToken.RefreshToken = token.RefreshToken
	}
	if newToken.Scope == "" {
		newToken.Scope = token.Scope
	}

	return &newToken, nil
}

// IsAuthenticated returns true if the user is currently authenticated
func (auth *OAuthFlowManager) IsAuthenticated(ctx context.Context, sessionID string) bool {
	token, err := auth.storage.GetToken(ctx, sessionID)
	if err != nil || token == nil {
		return false
	}

	// Check if token is expired
	if !token.ExpiresAt.IsZero() && time.Now().After(token.ExpiresAt) {
		telemetry.Logger.Warn().Ctx(ctx).Msg("Stored tokens are expired")
		return false
	}

	return true
}

// Logout clears current authentication
func (auth *OAuthFlowManager) Logout(ctx context.Context, sessionID string) error {

	if err := auth.storage.ClearTokens(ctx, sessionID); err != nil {
		return fmt.Errorf("failed to clear stored tokens: %w", err)
	}

	telemetry.Logger.Info().Ctx(ctx).Msg("Successfully logged out")
	return nil
}

// BeginDeviceAuth starts the device code flow and begins polling in the background.
// It returns the verification details for the user to complete in their browser.
func (auth *OAuthFlowManager) BeginDeviceAuth(ctx context.Context, sessionID string) (*DeviceCodeResponse, error) {
	deviceCode, err := auth.StartDeviceFlow(ctx)
	if err != nil {
		return nil, err
	}
	// Start polling in the background; tokens will be saved to storage on success
	go func() {
		// Use a generous timeout independent of the tool request context
		bgCtx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()

		if _, err := auth.PollForTokens(bgCtx, deviceCode, sessionID); err != nil {
			telemetry.Logger.Warn().Ctx(bgCtx).Err(err).Msg("Device code polling ended without tokens")
		}
	}()

	return deviceCode, nil
}
