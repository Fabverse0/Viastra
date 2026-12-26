// Package outbound calls the services that a user connected. A client reaches one
// host over https and nothing else, and its errors never hold an address or an answer.
package outbound

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Fabverse0/viastra/backend/internal/platform/secret"
)

const (
	requestTimeout  = 10 * time.Second
	maxAnswerHeader = 64 << 10
)

var (
	// ErrTemporary means that the same request may work later.
	ErrTemporary = errors.New("the service did not answer properly")
	// ErrUnreadable means that the answer is too large or not what was asked for.
	ErrUnreadable = errors.New("the answer of the service cannot be read")
	// ErrOtherHost means that the address leads somewhere else.
	ErrOtherHost = errors.New("the address belongs to another host")
)

type Client struct {
	host string
	// Not a http.Client: that would follow redirects, and it quotes the whole address
	// in its errors, which can name a private repository.
	transport http.RoundTripper
	maxAnswer int64
}

// New returns a client for one host. A nil transport means the network.
func New(host string, maxAnswer int64, transport http.RoundTripper) *Client {
	if transport == nil {
		network := http.DefaultTransport.(*http.Transport).Clone()
		network.MaxResponseHeaderBytes = maxAnswerHeader
		transport = network
	}
	return &Client{host: host, transport: transport, maxAnswer: maxAnswer}
}

// An Answer has any status, redirects included. Nobody follows those.
type Answer struct {
	Status int
	Header http.Header
	body   []byte
	host   string
}

// Get sends one request with the token. The address may come from an earlier answer,
// so its host is checked.
func (c *Client) Get(ctx context.Context, address string, token secret.Text, header http.Header) (Answer, error) {
	return c.Send(ctx, http.MethodGet, address, token, header, nil)
}

// Send is Get with another method and a JSON body, which may be nil.
func (c *Client) Send(
	ctx context.Context, method, address string, token secret.Text, header http.Header, body []byte,
) (Answer, error) {
	target, err := url.Parse(address)
	if err != nil || target.Scheme != "https" || target.Host != c.host || target.User != nil {
		return Answer{}, fmt.Errorf("call %s: %w", c.host, ErrOtherHost)
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	var send io.Reader
	if body != nil {
		send = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, "https://"+c.host, send)
	if err != nil {
		return Answer{}, fmt.Errorf("call %s: %w", c.host, ErrUnreadable)
	}
	req.URL = target
	if header != nil {
		req.Header = header.Clone()
	}
	req.Header.Set("Authorization", "Bearer "+token.Reveal())
	req.Header.Set("User-Agent", "Viastra")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.transport.RoundTrip(req)
	if err != nil {
		return Answer{}, c.failed(ctx, err)
	}
	defer func() { _ = res.Body.Close() }()
	received, err := io.ReadAll(io.LimitReader(res.Body, c.maxAnswer+1))
	if err != nil {
		return Answer{}, c.failed(ctx, err)
	}
	if int64(len(received)) > c.maxAnswer {
		return Answer{}, fmt.Errorf("%s sent too much: %w", c.host, ErrUnreadable)
	}
	return Answer{Status: res.StatusCode, Header: res.Header, body: received, host: c.host}, nil
}

// failed keeps the kind of a network error. Its text can quote what the other side sent.
func (c *Client) failed(ctx context.Context, err error) error {
	kind := "connection failed"
	netErr, isNet := errors.AsType[net.Error](err)
	_, badCertificate := errors.AsType[*tls.CertificateVerificationError](err)
	switch {
	case ctx.Err() != nil || isNet && netErr.Timeout():
		kind = "no answer in time"
	case badCertificate:
		kind = "invalid certificate"
	}
	return fmt.Errorf("call %s: %s: %w", c.host, kind, ErrTemporary)
}

// Decode reads the answer as JSON.
func (a Answer) Decode(into any) error {
	if json.Unmarshal(a.body, into) != nil {
		return fmt.Errorf("%s sent something unexpected: %w", a.host, ErrUnreadable)
	}
	return nil
}

// Mentions reports whether the answer holds a text, ignoring case.
func (a Answer) Mentions(text string) bool {
	return strings.Contains(strings.ToLower(string(a.body)), text)
}

// Error describes an answer that nobody expected. ErrTemporary is part of it for a
// fault of the service itself.
func (a Answer) Error() error {
	if a.Status >= 500 {
		return fmt.Errorf("%s answered with status %d: %w", a.host, a.Status, ErrTemporary)
	}
	return fmt.Errorf("%s answered with status %d", a.host, a.Status)
}

// RetryAt returns when a limited client may ask again: after Retry-After, at the reset
// time that GitHub sends once nothing remains, or in a minute.
func (a Answer) RetryAt(now time.Time) time.Time {
	at := now.Add(time.Minute)
	if seconds, err := strconv.Atoi(a.Header.Get("Retry-After")); err == nil && seconds > 0 {
		at = now.Add(time.Duration(min(seconds, 24*60*60)) * time.Second)
	} else if a.Header.Get("X-RateLimit-Remaining") == "0" {
		if reset, err := strconv.ParseInt(a.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil {
			at = time.Unix(reset, 0)
		}
	}
	// A wrong clock must neither cause a storm of requests nor stop them for good.
	if earliest := now.Add(time.Minute); at.Before(earliest) {
		return earliest
	}
	if latest := now.Add(24 * time.Hour); at.After(latest) {
		return latest
	}
	return at
}

// Next returns the address of the next page from the Link header, or nothing.
func (a Answer) Next() string {
	for link := range strings.SplitSeq(a.Header.Get("Link"), ",") {
		address, params, _ := strings.Cut(link, ";")
		if strings.Contains(params, `rel="next"`) {
			return strings.Trim(strings.TrimSpace(address), "<>")
		}
	}
	return ""
}
