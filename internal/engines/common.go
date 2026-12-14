package engines

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nikpsov/keenloom/internal/config"
)

// ClientCredsPath возвращает путь к файлу TURN-кредов клиента в tmpfs.
func ClientCredsPath(runDir, instanceID string) string {
	return filepath.Join(runDir, "creds-"+instanceID+".json")
}

// TeamsCachePath возвращает путь к кэшу гостевого VK Teams в tmpfs.
func TeamsCachePath(runDir, instanceID string) string {
	return filepath.Join(runDir, "teams-creds-"+instanceID+".json")
}

// DefaultDeviceID формирует стабильный идентификатор устройства клиента, если он не задан пользователем.
func DefaultDeviceID(instanceID string) string {
	host, _ := os.Hostname()
	if host == "" {
		host = "keenloom"
	}
	return "kl-" + host + "-" + instanceID
}

// WriteTurnCredsFile записывает временный файл TURN-кредов в tmpfs для запуска клиента в режиме local_account.
func WriteTurnCredsFile(runDir, instanceID, hashKey, u, p string, urls []string) (string, error) {
	credsPath := ClientCredsPath(runDir, instanceID)
	credsObj := map[string]any{
		"hashes": map[string]any{
			hashKey: map[string]any{"u": u, "p": p, "urls": urls},
		},
	}
	rawCreds, err := json.Marshal(credsObj)
	if err != nil {
		return "", err
	}
	if err := config.WriteFileAtomic(credsPath, rawCreds, 0o600); err != nil {
		return "", err
	}
	return credsPath, nil
}

// PasswordsDBOptions задаёт параметры синхронизации passwords.json для конкретного движка.
type PasswordsDBOptions struct {
	MaxDevices    int
	IncludeVKHash bool
}

// SyncPasswordsDB синхронизирует passwords.json из списка пользователей сервера,
// сохраняя рантайм-поля (device_id, device_ids, down_bytes, up_bytes) и пропуская запись на flash,
// если содержимое файла не изменилось.
func SyncPasswordsDB(passwordsPath string, users []ServerUser, opts PasswordsDBOptions) error {
	var db struct {
		Passwords map[string]map[string]any `json:"passwords"`
		Devices   map[string]any            `json:"devices"`
	}
	if existing, err := os.ReadFile(passwordsPath); err == nil && len(existing) > 0 {
		_ = json.Unmarshal(existing, &db)
	}
	if db.Devices == nil {
		db.Devices = map[string]any{}
	}
	prev := db.Passwords
	next := make(map[string]map[string]any, len(users))
	for _, u := range users {
		entry := map[string]any{
			"label":          u.Name,
			"max_devices":    opts.MaxDevices,
			"is_deactivated": !u.Enabled,
		}
		if opts.IncludeVKHash {
			entry["vk_hash"] = u.VKHash
		}
		if old, ok := prev[u.Password]; ok {
			for _, k := range []string{"device_id", "device_ids", "down_bytes", "up_bytes"} {
				if v, exists := old[k]; exists {
					entry[k] = v
				}
			}
		}
		next[u.Password] = entry
	}
	db.Passwords = next
	raw, err := json.MarshalIndent(db, "", "  ")
	if err != nil {
		return err
	}
	payload := append(raw, '\n')
	if existing, err := os.ReadFile(passwordsPath); err == nil && bytes.Equal(existing, payload) {
		return nil
	}
	return config.WriteFileAtomic(passwordsPath, payload, 0o600)
}

// HandleCommonControlLine обрабатывает общие для MRTT и qWDTT управляющие строки stdout/stderr:
// блок RAWCONF и запрос свежих TURN-кредов (VK_AUTH_REQUIRED|).
func HandleCommonControlLine(
	ctx context.Context,
	rawConf *RawConfTracker,
	defaultMTU int,
	inst *Instance,
	line string,
	stdin io.Writer,
	fetchTurn TurnFetcher,
	onRawConf func(ip, dns string, mtu int),
	allowTurnRefresh func(inst *Instance) bool,
) error {
	if ip, dns, mtu, ok := rawConf.Feed(inst.ID, line, defaultMTU); ok {
		if onRawConf != nil {
			onRawConf(ip, dns, mtu)
		}
		return nil
	}
	if strings.HasPrefix(line, "VK_AUTH_REQUIRED|") && allowTurnRefresh(inst) && len(inst.AccountIDs) > 0 && fetchTurn != nil {
		hash := strings.TrimPrefix(line, "VK_AUTH_REQUIRED|")
		u, p, urls, err := fetchTurn(ctx, inst.AccountIDs[0], true)
		if err != nil {
			return err
		}
		payload, _ := json.Marshal(map[string]any{"u": u, "p": p, "urls": urls})
		_, err = fmt.Fprintf(stdin, "TURN_CREDS|%s|%s\n", hash, base64.StdEncoding.EncodeToString(payload))
		return err
	}
	return nil
}

// CommonFatalLogSignatures возвращает общие фатальные подстроки логов MRTT/qWDTT,
// при появлении которых супервизор инициирует перезапуск процесса.
func CommonFatalLogSignatures(extra ...string) []string {
	base := []string{
		"error 401: Unauthorized",
		"TURN Allocate: Allocate error",
		"failed to allocate TURN",
		"all streams down",
	}
	return append(base, extra...)
}
