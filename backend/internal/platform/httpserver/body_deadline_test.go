package httpserver

import (
	"bufio"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRequestBodyDeadlineCoversEarlyRefusal(t *testing.T) {
	router, err := NewRouter(slog.New(slog.DiscardHandler), nil, "http://localhost")
	if err != nil {
		t.Fatal(err)
	}
	router.Post("/api/example", func(w http.ResponseWriter, r *http.Request) {
		WriteError(w, r, http.StatusUnauthorized, "unauthenticated")
	})
	srv := httptest.NewServer(router)
	defer srv.Close()

	dialer := net.Dialer{}
	conn, err := dialer.DialContext(t.Context(), "tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	if err := conn.SetDeadline(time.Now().Add(13 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(conn, "POST /api/example HTTP/1.1\r\nHost: localhost\r\nContent-Length: 2\r\n\r\n{"); err != nil {
		t.Fatal(err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatalf("early refusal was not delivered within the upload deadline: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("early refusal status = %d, want 401", resp.StatusCode)
	}
}
