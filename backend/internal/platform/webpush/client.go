package webpush

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const (
	requestTimeout = 10 * time.Second
	// Requests that run at once, for the whole server.
	maxParallel = 10
	// Answers of push services are short, and nothing in them is used.
	maxAnswer       = 4 << 10
	maxAnswerHeader = 64 << 10
)

var (
	// ErrGone means that the subscription no longer exists. It never comes back.
	ErrGone = errors.New("push subscription is gone")
	// ErrUnconfirmed means that the message was on its way but no answer came, so it
	// may have arrived.
	ErrUnconfirmed = errors.New("push service did not answer")
)

// A RejectedError means that the same request would fail again.
type RejectedError struct {
	Host   string
	Status int
}

func (e *RejectedError) Error() string {
	return fmt.Sprintf("%s refused the push message with status %d", e.Host, e.Status)
}

// Urgency tells the push service whether a message may wake a sleeping phone.
type Urgency string

const (
	UrgencyNormal Urgency = "normal"
	UrgencyHigh   Urgency = "high"
)

type Message struct {
	Payload []byte
	// TTL is how long the push service keeps the message for a device that is off.
	TTL     time.Duration
	Urgency Urgency
	// Topic makes a message replace an undelivered one with the same topic. It is at
	// most 32 letters, digits, dashes or underscores, and the push service can read it.
	Topic string
}

type Client struct {
	signer *signer
	// Not a http.Client: that would follow redirects, although only the endpoint itself
	// was checked, and it quotes what it cannot read of an answer in its errors.
	transport http.RoundTripper
	slots     chan struct{}
}

// NewClient returns nil without a key, and a nil Client is not Available. subject
// is where a push service can reach whoever runs this server. A nil transport
// means the network.
func NewClient(key *Key, subject string, transport http.RoundTripper) *Client {
	if key == nil {
		return nil
	}
	if transport == nil {
		network := http.DefaultTransport.(*http.Transport).Clone()
		network.MaxResponseHeaderBytes = maxAnswerHeader
		transport = network
	}
	return &Client{
		signer:    &signer{key: key, subject: subject, now: time.Now, headers: map[string]signedHeader{}},
		transport: transport,
		slots:     make(chan struct{}, maxParallel),
	}
}

func (c *Client) Available() bool { return c != nil }

// PublicKey is empty when the client is not available.
func (c *Client) PublicKey() string {
	if c == nil {
		return ""
	}
	return c.signer.key.Public()
}

// Send returns nil once the push service took the message. It returns ErrGone or a
// *RejectedError when trying again is of no use, and ErrUnconfirmed when the message
// may have arrived. After any other error it certainly did not. No error holds the
// endpoint.
func (c *Client) Send(ctx context.Context, to Subscription, message Message) error {
	endpoint, err := parseEndpoint(to.Endpoint.Reveal())
	if err != nil {
		return err
	}
	body, err := encrypt([]byte(to.P256dh.Reveal()), []byte(to.Auth.Reveal()), message.Payload)
	if err != nil {
		return err
	}
	authorization, err := c.signer.authorization(endpoint.Scheme + "://" + endpoint.Host)
	if err != nil {
		return fmt.Errorf("sign push message: %w", err)
	}

	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	case <-ctx.Done():
		return fmt.Errorf("wait to call %s: %w", endpoint.Host, ctx.Err())
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	// The content follows the headers. Waiting for WroteRequest would be too late, because
	// the request can be given up after its last byte left and before that call.
	var leaving atomic.Bool
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		WroteHeaders: func() { leaving.Store(true) },
		WroteRequest: func(info httptrace.WroteRequestInfo) { leaving.Store(info.Err == nil) },
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+endpoint.Host, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("call %s: %w", endpoint.Host, err)
	}
	req.URL = endpoint
	req.Header.Set("Authorization", authorization)
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", strconv.FormatInt(int64(message.TTL/time.Second), 10))
	req.Header.Set("Urgency", string(message.Urgency))
	req.Header.Set("Topic", message.Topic)
	res, err := c.transport.RoundTrip(req)
	if err != nil {
		// A malformed answer is quoted, and it can repeat the address.
		if strings.Contains(err.Error(), endpoint.EscapedPath()) {
			err = errors.New("unreadable answer")
		}
		if leaving.Load() {
			return fmt.Errorf("call %s: %w: %w", endpoint.Host, ErrUnconfirmed, err)
		}
		return fmt.Errorf("call %s: %w", endpoint.Host, err)
	}
	defer func() { _ = res.Body.Close() }()
	// Reading to the end lets the next request use the same connection.
	_, _ = io.CopyN(io.Discard, res.Body, maxAnswer)

	switch status := res.StatusCode; {
	case status >= 200 && status < 300:
		return nil
	case status == http.StatusNotFound, status == http.StatusGone:
		return ErrGone
	case status == http.StatusTooManyRequests, status >= 500:
		return fmt.Errorf("%s answered with status %d", endpoint.Host, status)
	default:
		return &RejectedError{Host: endpoint.Host, Status: status}
	}
}
