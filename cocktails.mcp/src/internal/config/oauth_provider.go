package config

import (
	"fmt"
	"strings"
)

// Supported OAuth identity providers. The provider is chosen by the OAUTH_PROVIDER setting, so moving between them is
// a configuration change only.
const (
	ProviderAuth0   = "auth0"
	ProviderZitadel = "zitadel"
)

// DefaultZitadelScopes are the scopes requested from Zitadel when OAUTH_SCOPES is empty. Zitadel has no custom API
// scopes, so the API is reached through the audience scope that is added to these.
const DefaultZitadelScopes = "openid offline_access profile email"

// ParseProvider returns the normalized provider name. An empty value means Auth0.
func ParseProvider(value string) (string, error) {
	switch provider := strings.ToLower(strings.TrimSpace(value)); provider {
	case "", ProviderAuth0:
		return ProviderAuth0, nil
	case ProviderZitadel:
		return ProviderZitadel, nil
	default:
		return "", fmt.Errorf("unsupported OAUTH_PROVIDER %q: supported providers are %s and %s", value, ProviderAuth0, ProviderZitadel)
	}
}

// Provider returns the configured identity provider.
func (a *AppSettings) Provider() (string, error) {
	return ParseProvider(a.OAuthProvider)
}

// OAuthBaseURL returns the identity provider's base URL. A bare host (login.cezzis.com) is https; a value that already
// has a scheme (http://localhost:8080) is used as is, which allows a plain http identity provider for local use.
func (a *AppSettings) OAuthBaseURL() string {
	domain := strings.TrimRight(strings.TrimSpace(a.OAuthDomain), "/")
	if domain == "" {
		return ""
	}

	if strings.HasPrefix(domain, "http://") || strings.HasPrefix(domain, "https://") {
		return domain
	}

	return "https://" + domain
}

// DeviceAuthorizationURL returns the provider's device authorization endpoint.
func (a *AppSettings) DeviceAuthorizationURL() (string, error) {
	provider, err := a.Provider()
	if err != nil {
		return "", err
	}

	if provider == ProviderZitadel {
		return a.OAuthBaseURL() + "/oauth/v2/device_authorization", nil
	}

	return a.OAuthBaseURL() + "/oauth/device/code", nil
}

// TokenURL returns the provider's token endpoint.
func (a *AppSettings) TokenURL() (string, error) {
	provider, err := a.Provider()
	if err != nil {
		return "", err
	}

	if provider == ProviderZitadel {
		return a.OAuthBaseURL() + "/oauth/v2/token", nil
	}

	return a.OAuthBaseURL() + "/oauth/token", nil
}

// JWKSURI returns the URL of the provider's JSON Web Key Set, or "" when no domain is configured.
func (a *AppSettings) JWKSURI() string {
	base := a.OAuthBaseURL()
	if base == "" {
		return ""
	}

	if provider, err := a.Provider(); err == nil && provider == ProviderZitadel {
		return base + "/oauth/v2/keys"
	}

	return base + "/.well-known/jwks.json"
}

// ZitadelAudienceScope returns the scope that adds a Zitadel project to a token's audience.
func ZitadelAudienceScope(projectID string) string {
	return "urn:zitadel:iam:org:project:id:" + projectID + ":aud"
}

// RequestedScopes returns the scope string to request. For Auth0 it is OAUTH_SCOPES as configured (the audience is sent
// as a separate parameter). For Zitadel it is OAUTH_SCOPES (or the defaults when empty) with offline_access, so the
// token can be refreshed, and the accounts API project added as the audience.
func (a *AppSettings) RequestedScopes() (string, error) {
	provider, err := a.Provider()
	if err != nil {
		return "", err
	}

	if provider != ProviderZitadel {
		return a.OAuthScopes, nil
	}

	configured := strings.Fields(a.OAuthScopes)
	if len(configured) == 0 {
		configured = strings.Fields(DefaultZitadelScopes)
	}

	scopes := append([]string{"openid", "offline_access"}, configured...)
	if audience := strings.TrimSpace(a.OAuthAccountsAPIAudience); audience != "" {
		scopes = append(scopes, ZitadelAudienceScope(audience))
	}

	return strings.Join(dedupe(scopes), " "), nil
}

func dedupe(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))

	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}

		seen[value] = struct{}{}
		result = append(result, value)
	}

	return result
}
