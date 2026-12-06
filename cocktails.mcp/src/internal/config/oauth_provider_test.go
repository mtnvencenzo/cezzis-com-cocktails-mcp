package config_test

import (
	"testing"

	"cezzis.com/cezzis-mcp-server/internal/config"
)

func Test_provider_defaults_to_auth0_and_rejects_unknown_values(t *testing.T) {
	cases := map[string]string{"": config.ProviderAuth0, "auth0": config.ProviderAuth0, " Auth0 ": config.ProviderAuth0, "ZITADEL": config.ProviderZitadel}
	for value, expected := range cases {
		provider, err := config.ParseProvider(value)
		if err != nil || provider != expected {
			t.Errorf("ParseProvider(%q) = %q, %v; want %q", value, provider, err, expected)
		}
	}

	if _, err := config.ParseProvider("okta"); err == nil {
		t.Error("expected an error for an unsupported provider")
	}
}

func Test_endpoints_follow_the_provider(t *testing.T) {
	cases := []struct {
		name, provider, domain, device, token, jwks string
	}{
		{"auth0 host", "auth0", "login.cezzis.com", "https://login.cezzis.com/oauth/device/code", "https://login.cezzis.com/oauth/token", "https://login.cezzis.com/.well-known/jwks.json"},
		{"default is auth0", "", "login.cezzis.com/", "https://login.cezzis.com/oauth/device/code", "https://login.cezzis.com/oauth/token", "https://login.cezzis.com/.well-known/jwks.json"},
		{"zitadel host", "zitadel", "auth.cezzis.com", "https://auth.cezzis.com/oauth/v2/device_authorization", "https://auth.cezzis.com/oauth/v2/token", "https://auth.cezzis.com/oauth/v2/keys"},
		{"zitadel with a scheme", "zitadel", "http://localhost:18080", "http://localhost:18080/oauth/v2/device_authorization", "http://localhost:18080/oauth/v2/token", "http://localhost:18080/oauth/v2/keys"},
	}

	for _, c := range cases {
		settings := &config.AppSettings{OAuthProvider: c.provider, OAuthDomain: c.domain}

		device, _ := settings.DeviceAuthorizationURL()
		token, _ := settings.TokenURL()
		if device != c.device || token != c.token || settings.JWKSURI() != c.jwks {
			t.Errorf("%s: got device=%s token=%s jwks=%s", c.name, device, token, settings.JWKSURI())
		}
	}

	if _, err := (&config.AppSettings{OAuthProvider: "okta", OAuthDomain: "x"}).TokenURL(); err == nil {
		t.Error("expected an error for an unsupported provider")
	}

	if (&config.AppSettings{}).JWKSURI() != "" {
		t.Error("expected no JWKS URL without a domain")
	}
}

func Test_requested_scopes(t *testing.T) {
	auth0 := &config.AppSettings{OAuthProvider: "auth0", OAuthScopes: config.DefaultAuth0Scopes, OAuthAccountsAPIAudience: "https://cezzis-accounts-api"}
	if scopes, _ := auth0.RequestedScopes(); scopes != config.DefaultAuth0Scopes {
		t.Errorf("auth0 scopes should be used as configured, got %q", scopes)
	}

	zitadel := &config.AppSettings{OAuthProvider: "zitadel", OAuthAccountsAPIAudience: "123"}
	scopes, _ := zitadel.RequestedScopes()
	if scopes != "openid offline_access profile email urn:zitadel:iam:org:project:id:123:aud" {
		t.Errorf("zitadel should default to the standard scopes plus the audience scope, got %q", scopes)
	}

	zitadel.OAuthScopes = "openid profile"
	scopes, _ = zitadel.RequestedScopes()
	if scopes != "openid offline_access profile urn:zitadel:iam:org:project:id:123:aud" {
		t.Errorf("zitadel should always request offline_access without repeating scopes, got %q", scopes)
	}
}
