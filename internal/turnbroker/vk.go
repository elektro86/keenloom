package turnbroker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/nikpsov/keenloom/internal/accounts"
)

const (
	defaultVKAPIURL   = "https://api.vk.ru/method"
	defaultVKLoginURL = "https://login.vk.ru"
	defaultCallsURL   = "https://calls.okcdn.ru/fb.do"
	vkAppID           = "6287487"
	vkCallsAppKey     = "CGMMEJLGDIHBABABA"
)

type VKClient struct {
	HTTPClient    *http.Client
	APIURL        string
	LoginURL      string
	CallsURL      string
	SkipHostCheck bool // только для unit-тестов с httptest.NewServer
}

func NewVKClient(httpClient *http.Client) *VKClient {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	return &VKClient{
		HTTPClient: httpClient,
		APIURL:     defaultVKAPIURL,
		LoginURL:   defaultVKLoginURL,
		CallsURL:   defaultCallsURL,
	}
}

// parseRemixSID извлекает значение cookie remixsid как из сырой строки ("abc"),
// так и из заголовка Cookie ("remixlang=0; remixsid=abc; ...").
func parseRemixSID(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "=") {
		return raw
	}
	for _, part := range strings.Split(raw, ";") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) == 2 && strings.TrimSpace(kv[0]) == "remixsid" {
			return strings.TrimSpace(kv[1])
		}
	}
	return ""
}

// ExchangeRemixSID обменивает cookie remixsid на VK access_token (app_id=6287487).
func (c *VKClient) ExchangeRemixSID(ctx context.Context, remixsid string) (string, error) {
	sidVal := parseRemixSID(remixsid)
	if sidVal == "" {
		return "", errors.New("пустая cookie remixsid")
	}
	form := url.Values{
		"version":      {"1"},
		"app_id":       {vkAppID},
		"access_token": {""},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.LoginURL, "/")+"/?act=web_token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "https://vk.ru")
	req.Header.Set("Referer", "https://vk.ru/")
	if strings.Contains(remixsid, ";") {
		req.Header.Set("Cookie", strings.TrimSpace(remixsid))
	} else {
		req.AddCookie(&http.Cookie{Name: "remixsid", Value: sidVal})
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("vk web_token request: %w", err)
	}
	defer resp.Body.Close()

	var parsed struct {
		Type string `json:"type"`
		Data struct {
			AccessToken string `json:"access_token"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256<<10)).Decode(&parsed); err != nil {
		return "", fmt.Errorf("vk web_token decode: %w", err)
	}
	if parsed.Data.AccessToken == "" {
		return "", fmt.Errorf("%w: remixsid недействителен", ErrAccountExpired)
	}
	return parsed.Data.AccessToken, nil
}

// CreateCallHash создаёт звонок VK (calls.start) и возвращает join-хэш (для qWDTT VK Creator).
func (c *VKClient) CreateCallHash(ctx context.Context, accessToken string) (string, error) {
	reply, err := c.postVKMethod(ctx, "calls.start", "5.199", url.Values{"access_token": {accessToken}})
	if err != nil {
		return "", err
	}
	var payload struct {
		JoinLink string `json:"join_link"`
	}
	if err := json.Unmarshal(reply, &payload); err != nil || payload.JoinLink == "" {
		return "", errors.New("VK calls.start: отсутствует join_link")
	}
	parts := strings.Split(strings.TrimRight(payload.JoinLink, "/"), "/")
	return parts[len(parts)-1], nil
}

// FetchTURN получает свежие TURN-креды на чистом Go (messages.getCallToken -> calls.okcdn.ru).
// При протухании access_token (VK error 5) и наличии cookie remixsid автоматически обновляет токен.
func (c *VKClient) FetchTURN(
	ctx context.Context,
	secret accounts.AccountSecret,
	saveToken func(newTok string) error,
	saveConv func(convID string) error,
) (TURNLease, error) {
	callToken := func(tok string) (json.RawMessage, error) {
		return c.postVKMethod(ctx, "messages.getCallToken", "5.285", url.Values{
			"env":          {"production"},
			"access_token": {tok},
		})
	}

	reply, err := callToken(secret.Token)
	if err != nil && errors.Is(err, ErrAccountExpired) && parseRemixSID(secret.Cookies) != "" {
		newTok, rerr := c.ExchangeRemixSID(ctx, secret.Cookies)
		if rerr != nil {
			return TURNLease{}, rerr
		}
		secret.Token = newTok
		if saveToken != nil {
			_ = saveToken(newTok)
		}
		reply, err = callToken(secret.Token)
	}
	if err != nil {
		return TURNLease{}, err
	}

	var authResp struct {
		Token string `json:"token"`
		API   string `json:"api_base_url"`
	}
	if err := json.Unmarshal(reply, &authResp); err != nil || authResp.Token == "" || authResp.Token == secret.Token {
		return TURNLease{}, errors.New("VK: messages.getCallToken не вернул токен звонков")
	}

	endpoint := c.CallsURL
	if authResp.API != "" && !c.SkipHostCheck {
		verified, verr := verifyVKCallsEndpoint(authResp.API)
		if verr != nil {
			return TURNLease{}, verr
		}
		endpoint = verified
	} else if authResp.API != "" && c.SkipHostCheck {
		endpoint = authResp.API
	}

	return fetchConversationTURN(ctx, c.HTTPClient, okCallsTURNParams{
		Label:          "VK Calls",
		Endpoint:       endpoint,
		Origin:         "https://vk.ru",
		AppKey:         vkCallsAppKey,
		AuthToken:      authResp.Token,
		DeviceID:       secret.DeviceID,
		ConversationID: secret.ConversationID,
		StartPayload:   `{"is_video":false,"with_join_link":false,"join_by_link":false,"community_user_id":0,"caller_app_id":6287487}`,
		ExtraStartParams: map[string]string{
			"isVideo":        "false",
			"createJoinLink": "false",
		},
		SaveConv: saveConv,
	})
}

func (c *VKClient) postVKMethod(ctx context.Context, method, apiVer string, values url.Values) (json.RawMessage, error) {
	u := fmt.Sprintf("%s/%s?v=%s&client_id=%s", strings.TrimRight(c.APIURL, "/"), method, apiVer, vkAppID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(values.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "https://vk.ru")

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("vk %s: %w", method, err)
	}
	defer resp.Body.Close()

	var env struct {
		Response json.RawMessage `json:"response"`
		Error    *struct {
			Code int    `json:"error_code"`
			Msg  string `json:"error_msg"`
		} `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 512<<10)).Decode(&env); err != nil {
		return nil, fmt.Errorf("vk %s decode: %w", method, err)
	}
	if env.Error != nil {
		if env.Error.Code == 5 || env.Error.Code == 1117 {
			return nil, fmt.Errorf("%w: VK error %d (%s)", ErrAccountExpired, env.Error.Code, env.Error.Msg)
		}
		return nil, fmt.Errorf("VK error %d: %s", env.Error.Code, env.Error.Msg)
	}
	return env.Response, nil
}

func verifyVKCallsEndpoint(address string) (string, error) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.User != nil ||
		(u.Port() != "" && u.Port() != "443") || u.Fragment != "" || u.RawQuery != "" ||
		(u.Path != "" && u.Path != "/" && u.Path != "/fb.do") {
		return "", errors.New("VK: недопустимый endpoint звонков")
	}
	host := u.Hostname()
	if host != "ok.ru" && host != "okcdn.ru" && !strings.HasSuffix(host, ".ok.ru") && !strings.HasSuffix(host, ".okcdn.ru") {
		return "", errors.New("VK: недопустимый хост звонков")
	}
	return "https://" + host + "/fb.do", nil
}
