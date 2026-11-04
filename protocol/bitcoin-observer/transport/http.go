// Package transport supplies bounded standard-library HTTP transport. Protocol
// codecs live in btcjson and the existing D11 gateway, not in this package.
package transport

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Client struct {
	HTTP  *http.Client
	gate  chan struct{}
	Limit int64
}

func New() *Client {
	// Own the pool so an embedded component can release its connections without
	// closing another subsystem's shared http.DefaultTransport connections.
	tr := &http.Transport{MaxConnsPerHost: 2, MaxIdleConns: 2, MaxIdleConnsPerHost: 2,
		IdleConnTimeout: 30 * time.Second, DialContext: (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext}
	return &Client{HTTP: &http.Client{Transport: tr, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("redirect refused") }}, gate: make(chan struct{}, 2), Limit: 8 << 20}
}

// Close releases only this client's idle connections. Call after joining reads.
func (c *Client) Close() {
	if c != nil && c.HTTP != nil {
		c.HTTP.CloseIdleConnections()
	}
}
func Endpoint(raw string) error {
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost" && u.Hostname() != "::1") || strings.Trim(u.Path, "/") != "" {
		return errors.New("only explicit loopback HTTP endpoints are allowed")
	}
	return nil
}
func (c *Client) Do(req *http.Request) ([]byte, error) {
	if c == nil || c.HTTP == nil || c.gate == nil || c.Limit <= 0 || c.Limit > 8<<20 {
		return nil, errors.New("invalid HTTP limits")
	}
	select {
	case c.gate <- struct{}{}:
		defer func() { <-c.gate }()
	case <-req.Context().Done():
		return nil, req.Context().Err()
	}
	ctx, cancel := context.WithTimeout(req.Context(), 10*time.Second)
	defer cancel()
	r, e := c.HTTP.Do(req.WithContext(ctx))
	if e != nil {
		return nil, errors.New("HTTP request failed")
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return nil, errors.New("non-success HTTP status")
	}
	b, e := io.ReadAll(io.LimitReader(r.Body, c.Limit+1))
	if e != nil {
		return nil, e
	}
	if int64(len(b)) > c.Limit {
		return nil, errors.New("HTTP response limit exceeded")
	}
	return b, nil
}
