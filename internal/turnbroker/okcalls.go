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
	// Коды ошибок calls.okcdn.ru, означающие завершённый/истёкший звонок (требуется пересоздание conversationId).
	callsErrConversationEnded   = 300
	callsErrConversationExpired = 951
)

type callsAPIError struct {
	Code int
	Msg  string
}

func (e *callsAPIError) Error() string {
	return fmt.Sprintf("calls API error %d: %s", e.Code, e.Msg)
}

type okCallsTURNParams struct {
	Label            string
	Endpoint         string
	Origin           string
	AppKey           string
	AuthToken        string
	DeviceID         string
	ConversationID   string
	StartPayload     string
	ExtraStartParams map[string]string
	IgnoreStartError bool
	SaveConv         func(convID string) error
}

// fetchConversationTURN выполняет единый цикл получения TURN-лиза через calls.okcdn.ru:
// auth.anonymLogin -> vchat.startConversation (при необходимости) -> vchat.getConversationParams
// с автоматическим пересозданием звонка при кодах 300 / 951.
func fetchConversationTURN(ctx context.Context, client *http.Client, p okCallsTURNParams) (TURNLease, error) {
	sessData, _ := json.Marshal(map[string]any{
		"auth_token":     p.AuthToken,
		"device_id":      p.DeviceID,
		"client_type":    "SDK_JS",
		"client_version": "1.1",
		"version":        3,
	})
	loginResp, err := postCallsMethod(ctx, client, p.Endpoint, p.Origin, p.AppKey, "auth.anonymLogin", url.Values{
		"session_data": {string(sessData)},
		"device_id":    {p.DeviceID},
	})
	if err != nil {
		return TURNLease{}, err
	}
	var sessionKey string
	if json.Unmarshal(loginResp["session_key"], &sessionKey) != nil || sessionKey == "" {
		return TURNLease{}, fmt.Errorf("%s: отсутствует session_key", p.Label)
	}

	startConv := func() (string, error) {
		id := accounts.NewUUIDv4()
		vals := url.Values{
			"session_key":     {sessionKey},
			"conversationId":  {id},
			"protocolVersion": {"5"},
			"payload":         {p.StartPayload},
		}
		for k, v := range p.ExtraStartParams {
			vals.Set(k, v)
		}
		callResp, cerr := postCallsMethod(ctx, client, p.Endpoint, p.Origin, p.AppKey, "vchat.startConversation", vals)
		if cerr != nil && !p.IgnoreStartError {
			return "", cerr
		}
		if cerr == nil {
			for _, field := range []string{"id", "conversationId"} {
				var returned string
				if json.Unmarshal(callResp[field], &returned) == nil && returned != "" {
					id = returned
					break
				}
			}
		}
		if p.SaveConv != nil {
			_ = p.SaveConv(id)
		}
		return id, nil
	}

	convID := p.ConversationID
	if convID == "" {
		convID, err = startConv()
		if err != nil {
			return TURNLease{}, err
		}
	}

	paramsResp, err := postCallsMethod(ctx, client, p.Endpoint, p.Origin, p.AppKey, "vchat.getConversationParams", url.Values{
		"session_key":    {sessionKey},
		"conversationId": {convID},
	})
	if err != nil {
		var callsErr *callsAPIError
		if errors.As(err, &callsErr) && (callsErr.Code == callsErrConversationEnded || callsErr.Code == callsErrConversationExpired) {
			convID, err = startConv()
			if err != nil {
				return TURNLease{}, err
			}
			paramsResp, err = postCallsMethod(ctx, client, p.Endpoint, p.Origin, p.AppKey, "vchat.getConversationParams", url.Values{
				"session_key":    {sessionKey},
				"conversationId": {convID},
			})
		}
		if err != nil {
			return TURNLease{}, err
		}
	}

	lease, err := parseTURNFromCallsResponse(paramsResp)
	if err != nil {
		return TURNLease{}, err
	}
	lease.ExpiresAt = time.Now().Add(2 * time.Minute)
	return lease, nil
}

func postCallsMethod(ctx context.Context, client *http.Client, endpoint, origin, appKey, method string, values url.Values) (map[string]json.RawMessage, error) {
	values.Set("application_key", appKey)
	values.Set("format", "JSON")
	values.Set("method", method)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(values.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", origin)

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("calls %s: %w", method, err)
	}
	defer resp.Body.Close()

	var out map[string]json.RawMessage
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return nil, fmt.Errorf("calls %s decode: %w", method, err)
	}
	if codeRaw, ok := out["error_code"]; ok {
		var code int
		var msg string
		_ = json.Unmarshal(codeRaw, &code)
		_ = json.Unmarshal(out["error_msg"], &msg)
		if code != 0 {
			return nil, &callsAPIError{Code: code, Msg: msg}
		}
	}
	return out, nil
}

func parseTURNFromCallsResponse(resp map[string]json.RawMessage) (TURNLease, error) {
	type turnObj struct {
		Username   string   `json:"username"`
		Password   string   `json:"password"`
		Credential string   `json:"credential"`
		URLs       []string `json:"urls"`
	}

	tryParse := func(raw json.RawMessage) (TURNLease, bool) {
		if len(raw) == 0 {
			return TURNLease{}, false
		}
		var one turnObj
		if json.Unmarshal(raw, &one) == nil && one.Username != "" && len(one.URLs) > 0 {
			pw := one.Password
			if pw == "" {
				pw = one.Credential
			}
			if pw != "" {
				return TURNLease{Username: one.Username, Password: pw, URLs: one.URLs}, true
			}
		}
		var list []turnObj
		if json.Unmarshal(raw, &list) == nil {
			for _, item := range list {
				pw := item.Password
				if pw == "" {
					pw = item.Credential
				}
				if item.Username != "" && pw != "" && len(item.URLs) > 0 {
					return TURNLease{Username: item.Username, Password: pw, URLs: item.URLs}, true
				}
			}
		}
		return TURNLease{}, false
	}

	for _, key := range []string{"turn_server", "turn_servers", "iceServers"} {
		if lease, ok := tryParse(resp[key]); ok {
			return lease, nil
		}
	}
	return TURNLease{}, ErrNoTurnCreds
}
