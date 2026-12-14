package hub

import (
	"bytes"
	"context"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"time"
)

type checkinHandlerFn func(ctx context.Context, token string, req CheckinRequest) (*CheckinResponse, int, error)
type goodbyeHandlerFn func(ctx context.Context, token string) (int, error)

type controlServer struct {
	srv *http.Server
	ln  net.Listener
}

func startControlServer(port int, certPath, keyPath string, onCheckin checkinHandlerFn, onGoodbye goodbyeHandlerFn) (*controlServer, error) {
	if port <= 0 {
		port = DefaultControlPort
	}
	cert, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		return nil, fmt.Errorf("load hub tls cert: %w", err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /hub/checkin", func(w http.ResponseWriter, r *http.Request) {
		authHdr := strings.TrimSpace(r.Header.Get("Authorization"))
		token := strings.TrimSpace(strings.TrimPrefix(authHdr, "Bearer "))
		if token == "" || !strings.HasPrefix(authHdr, "Bearer ") {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var req CheckinRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		resp, status, err := onCheckin(r.Context(), token, req)
		if err != nil {
			if status == 0 {
				status = http.StatusInternalServerError
			}
			http.Error(w, err.Error(), status)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(resp)
	})
	mux.HandleFunc("POST /hub/goodbye", func(w http.ResponseWriter, r *http.Request) {
		authHdr := strings.TrimSpace(r.Header.Get("Authorization"))
		token := strings.TrimSpace(strings.TrimPrefix(authHdr, "Bearer "))
		if token == "" || !strings.HasPrefix(authHdr, "Bearer ") {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if onGoodbye != nil {
			if status, err := onGoodbye(r.Context(), token); err != nil {
				if status == 0 {
					status = http.StatusInternalServerError
				}
				http.Error(w, err.Error(), status)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})

	ln, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", port))
	if err != nil {
		return nil, fmt.Errorf("listen hub control :%d: %w", port, err)
	}
	tlsLn := tls.NewListener(ln, &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
	})
	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		if err := srv.Serve(tlsLn); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("[hub] control server stopped: %v", err)
		}
	}()
	return &controlServer{srv: srv, ln: tlsLn}, nil
}

func (c *controlServer) Close() {
	if c == nil || c.srv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = c.srv.Shutdown(ctx)
}

func constantTimeEqual(a, b string) bool {
	if len(a) == 0 || len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func newPinnedControlClient(expectedPin string, timeout time.Duration) *http.Client {
	pin := strings.TrimSpace(expectedPin)
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			DisableKeepAlives: true, // одноразовый запрос: не оставляем idle-горутины и сокеты
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: true, // проверяем вручную через VerifyPeerCertificate (SPKI pin)
				MinVersion:         tls.VersionTLS12,
				VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
					if pin == "" {
						return nil
					}
					if len(rawCerts) == 0 {
						return errors.New("сервер Хаба не прислал TLS-сертификат")
					}
					cert, err := x509.ParseCertificate(rawCerts[0])
					if err != nil {
						return err
					}
					gotPin := spkiPinFromCert(cert)
					if !constantTimeEqual(gotPin, pin) {
						return fmt.Errorf("SPKI pin Хаба не совпадает (ожидался %s)", pin)
					}
					return nil
				},
			},
		},
	}
}

// SendCheckin отправляет check-in запрос от узла к Control API Хаба с проверкой SPKI pin.
func SendCheckin(ctx context.Context, hubTunIP string, ctrlPort int, ctrlPin, nodeToken string, req CheckinRequest) (*CheckinResponse, error) {
	if ctrlPort <= 0 {
		ctrlPort = DefaultControlPort
	}
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	endpoint := fmt.Sprintf("https://%s:%d/hub/checkin", strings.TrimSpace(hubTunIP), ctrlPort)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+strings.TrimSpace(nodeToken))

	client := newPinnedControlClient(ctrlPin, 8*time.Second)
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		rawErr, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("hub checkin HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(rawErr)))
	}
	var out CheckinResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&out); err != nil {
		return nil, err
	}
	return &out, nil
}

// SendGoodbye уведомляет Хаб о штатном отключении/паузе узла, чтобы статус мгновенно стал «Оффлайн».
func SendGoodbye(ctx context.Context, hubTunIP string, ctrlPort int, ctrlPin, nodeToken string) error {
	if ctrlPort <= 0 {
		ctrlPort = DefaultControlPort
	}
	endpoint := fmt.Sprintf("https://%s:%d/hub/goodbye", strings.TrimSpace(hubTunIP), ctrlPort)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader([]byte(`{}`)))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+strings.TrimSpace(nodeToken))

	client := newPinnedControlClient(ctrlPin, 2*time.Second)
	resp, err := client.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return nil
}
