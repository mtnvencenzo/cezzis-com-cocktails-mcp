package auth

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"cezzis.com/cezzis-mcp-server/internal/config"
)

func managerFor(settings *config.AppSettings) *OAuthFlowManager {
	return &OAuthFlowManager{appSettings: settings, httpClient: &http.Client{Timeout: 5 * time.Second}}
}

func auth0Settings(domain string) *config.AppSettings {
	return &config.AppSettings{
		OAuthProvider:            "auth0",
		OAuthDomain:              domain,
		OAuthNativeClientID:      "native-client",
		OAuthAccountsAPIAudience: "https://cezzis-accounts-api",
		OAuthScopes:              config.DefaultAuth0Scopes,
	}
}

func zitadelSettings(domain string) *config.AppSettings {
	return &config.AppSettings{
		OAuthProvider:            "zitadel",
		OAuthDomain:              domain,
		OAuthNativeClientID:      "native-client",
		OAuthAccountsAPIAudience: "555",
	}
}

func Test_auth0_requests_keep_the_audience_parameter(t *testing.T) {
	manager := managerFor(auth0Settings("login.cezzis.com"))

	device, err := manager.deviceAuthorizationForm()
	if err != nil {
		t.Fatal(err)
	}
	if device.Get("audience") != "https://cezzis-accounts-api" || device.Get("scope") != config.DefaultAuth0Scopes || device.Get("client_id") != "native-client" {
		t.Errorf("unexpected auth0 device form: %v", device)
	}

	poll := manager.deviceTokenForm("dc-1")
	if poll.Get("audience") != "https://cezzis-accounts-api" || poll.Get("device_code") != "dc-1" {
		t.Errorf("unexpected auth0 poll form: %v", poll)
	}

	refresh := manager.refreshForm(&TokenResponse{RefreshToken: "rt", Scope: "openid read:owned-account"})
	if refresh.Get("scope") != "openid read:owned-account" || refresh.Get("audience") != "https://cezzis-accounts-api" || refresh.Get("refresh_token") != "rt" {
		t.Errorf("unexpected auth0 refresh form: %v", refresh)
	}
}

func Test_zitadel_requests_use_the_audience_scope_and_no_audience_parameter(t *testing.T) {
	manager := managerFor(zitadelSettings("auth.cezzis.com"))

	device, err := manager.deviceAuthorizationForm()
	if err != nil {
		t.Fatal(err)
	}
	if device.Has("audience") || !strings.Contains(device.Get("scope"), "urn:zitadel:iam:org:project:id:555:aud") || !strings.Contains(device.Get("scope"), "offline_access") {
		t.Errorf("unexpected zitadel device form: %v", device)
	}

	if manager.deviceTokenForm("dc-1").Has("audience") {
		t.Error("zitadel token requests carry no audience parameter")
	}

	refresh := manager.refreshForm(&TokenResponse{RefreshToken: "rt", Scope: "openid something"})
	if refresh.Has("scope") || refresh.Has("audience") || refresh.Get("refresh_token") != "rt" {
		t.Errorf("zitadel refresh keeps the original grant, so it sends no scope or audience: %v", refresh)
	}
}

func Test_start_device_flow_uses_the_provider_endpoint(t *testing.T) {
	for _, c := range []struct {
		provider, path string
		settings       func(string) *config.AppSettings
	}{
		{"auth0", "/oauth/device/code", auth0Settings},
		{"zitadel", "/oauth/v2/device_authorization", zitadelSettings},
	} {
		var gotPath string
		var gotForm url.Values
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotPath = r.URL.Path
			body, _ := io.ReadAll(r.Body)
			gotForm, _ = url.ParseQuery(string(body))
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"device_code":"dc","user_code":"ABCD-EFGH","verification_uri":"https://idp/device","expires_in":600,"interval":5}`))
		}))

		response, err := managerFor(c.settings(server.URL)).StartDeviceFlow(context.Background())
		server.Close()
		if err != nil {
			t.Fatalf("%s: %v", c.provider, err)
		}

		if gotPath != c.path || response.UserCode != "ABCD-EFGH" || gotForm.Get("client_id") != "native-client" {
			t.Errorf("%s: path=%s user_code=%s form=%v", c.provider, gotPath, response.UserCode, gotForm)
		}
	}
}

func Test_polling_returns_the_tokens_and_fails_on_a_provider_error(t *testing.T) {
	respond := func(status int, body string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/oauth/v2/token" {
				t.Errorf("unexpected token path %s", r.URL.Path)
			}
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}))
	}

	ok := respond(200, `{"access_token":"at","refresh_token":"rt","expires_in":3600,"token_type":"Bearer","scope":"openid"}`)
	defer ok.Close()
	tokens, err := managerFor(zitadelSettings(ok.URL)).PollForTokens(context.Background(), &DeviceCodeResponse{DeviceCode: "dc", ExpiresIn: 600, Interval: 5}, "session")
	if err != nil || tokens.AccessToken != "at" || tokens.ExpiresAt.IsZero() {
		t.Fatalf("expected tokens, got %v, %v", tokens, err)
	}

	denied := respond(400, `{"error":"access_denied"}`)
	defer denied.Close()
	if _, err := managerFor(zitadelSettings(denied.URL)).PollForTokens(context.Background(), &DeviceCodeResponse{DeviceCode: "dc", ExpiresIn: 600, Interval: 5}, "session"); err == nil || !strings.Contains(err.Error(), "access_denied") {
		t.Errorf("expected an access_denied error, got %v", err)
	}
}

func Test_refresh_keeps_the_refresh_token_when_the_provider_does_not_rotate_it(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(body))
		if form.Get("grant_type") != "refresh_token" || form.Get("refresh_token") != "rt-old" {
			t.Errorf("unexpected refresh request: %v", form)
		}
		_, _ = w.Write([]byte(`{"access_token":"at-new","expires_in":3600,"token_type":"Bearer"}`))
	}))
	defer server.Close()

	refreshed, err := managerFor(zitadelSettings(server.URL)).refreshWithToken(context.Background(), &TokenResponse{RefreshToken: "rt-old", Scope: "openid"})
	if err != nil {
		t.Fatal(err)
	}
	if refreshed.AccessToken != "at-new" || refreshed.RefreshToken != "rt-old" || refreshed.Scope != "openid" {
		t.Errorf("unexpected refreshed token: %+v", refreshed)
	}
}

func Test_unconfigured_or_unsupported_providers_fail_clearly(t *testing.T) {
	if _, err := managerFor(&config.AppSettings{}).StartDeviceFlow(context.Background()); err == nil || !strings.Contains(err.Error(), "OAUTH_DOMAIN") {
		t.Errorf("expected a configuration error, got %v", err)
	}

	settings := auth0Settings("login.cezzis.com")
	settings.OAuthProvider = "okta"
	if _, err := managerFor(settings).StartDeviceFlow(context.Background()); err == nil || !strings.Contains(err.Error(), "unsupported OAUTH_PROVIDER") {
		t.Errorf("expected an unsupported provider error, got %v", err)
	}
}
