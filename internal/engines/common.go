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

// SyncPasswordsDB обновляет поля Keenloom после остановки сервера.
// Остальные поля принадлежат ядру. UseNumber сохраняет точность int64.
func SyncPasswordsDB(passwordsPath string, users []ServerUser, opts PasswordsDBOptions) error {
	data, err := os.ReadFile(passwordsPath)
	fresh := os.IsNotExist(err)
	if err != nil && !fresh {
		return err
	}
	var db map[string]any
	if fresh {
		db = map[string]any{"devices": map[string]any{}, "passwords": map[string]any{}}
	} else {
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.UseNumber()
		if !json.Valid(data) || dec.Decode(&db) != nil || db == nil {
			return fmt.Errorf("повреждён passwords.json, исходный файл сохранён")
		}
	}
	for _, key := range []string{"passwords", "devices"} {
		section, ok := db[key].(map[string]any)
		if !ok {
			return fmt.Errorf("passwords.json: некорректный раздел %s", key)
		}
		for _, v := range section {
			if _, ok := v.(map[string]any); !ok {
				return fmt.Errorf("passwords.json: повреждена запись в %s", key)
			}
		}
	}
	prev := db["passwords"].(map[string]any)
	next := make(map[string]any, len(users))
	changed := fresh
	for _, u := range users {
		entry, exists := prev[u.Password].(map[string]any)
		if !exists {
			entry = map[string]any{}
			changed = true
		}
		// Ядра могут опускать пустые строки и false при сериализации.
		set := func(key string, value, zero any) {
			old, present := entry[key]
			if (!present && value == zero) || old == value {
				return
			}
			entry[key] = value
			changed = true
		}
		set("label", u.Name, "")
		set("max_devices", json.Number(fmt.Sprint(opts.MaxDevices)), nil)
		set("is_deactivated", !u.Enabled, false)
		if opts.IncludeVKHash {
			set("vk_hash", u.VKHash, "")
		}
		next[u.Password] = entry
	}
	if !changed && len(next) == len(prev) {
		return nil
	}
	db["passwords"] = next
	raw, err := json.MarshalIndent(db, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteFileAtomic(passwordsPath, append(raw, '\n'), 0600)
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
