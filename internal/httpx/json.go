// Package httpx содержит общие HTTP-хелперы JSON и потокового чтения multipart для всех API-модулей.
package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

// WriteJSON кодирует v в JSON с отключённым экранированием HTML и отправляет ответ с кодом status.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

// WriteError отправляет стандартный JSON-ответ об ошибке {"error": msg, "code": code}.
func WriteError(w http.ResponseWriter, status int, msg, code string) {
	WriteJSON(w, status, map[string]any{
		"error": msg,
		"code":  code,
	})
}

// DecodeJSON декодирует JSON из тела запроса с ограничением maxBytes (по умолчанию 1 МиБ).
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) error {
	if maxBytes <= 0 {
		maxBytes = 1 << 20
	}
	if r.Body == nil {
		return io.EOF
	}
	return json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBytes)).Decode(dst)
}

// ErrMissingFilePart возвращается, если в multipart-запросе отсутствует ожидаемое поле файла.
var ErrMissingFilePart = errors.New("missing multipart file field")

// ReadMultipartFilePart потоково находит поле fieldName в multipart-запросе без буферизации всего файла в RAM.
// Вызывающий код обязан закрыть возвращённый io.ReadCloser.
func ReadMultipartFilePart(w http.ResponseWriter, r *http.Request, fieldName string, maxBytes int64) (io.ReadCloser, error) {
	if maxBytes > 0 {
		r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	}
	mr, err := r.MultipartReader()
	if err != nil {
		return nil, err
	}
	for {
		p, perr := mr.NextPart()
		if errors.Is(perr, io.EOF) {
			return nil, ErrMissingFilePart
		}
		if perr != nil {
			return nil, perr
		}
		if p.FormName() == fieldName {
			return p, nil
		}
		_ = p.Close()
	}
}
