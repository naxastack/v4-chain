package tss

import (
	"context"
	"encoding/base64"
	"errors"
	"github.com/cosmos/gogoproto/jsonpb"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type StateClient struct {
	endpoint  string
	client    *http.Client
	transport *http.Transport
}

func NewStateClient(endpoint string) (*StateClient, error) {
	u, e := url.Parse(endpoint)
	if e != nil || u.Scheme != "http" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("invalid TSS local state endpoint")
	}
	ip := net.ParseIP(u.Hostname())
	port, e := strconv.Atoi(u.Port())
	if ip == nil || !ip.IsLoopback() || e != nil || port < 1 || port > 65535 {
		return nil, errors.New("TSS endpoint must be numeric loopback")
	}
	transport := &http.Transport{Proxy: nil, DialContext: (&net.Dialer{Timeout: time.Second * 5}).DialContext, MaxConnsPerHost: 2, MaxIdleConnsPerHost: 2, IdleConnTimeout: 30 * time.Second, ResponseHeaderTimeout: 5 * time.Second}
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("TSS state redirect forbidden") }}
	return &StateClient{u.String(), client, transport}, nil
}
func (c *StateClient) Close() { c.transport.CloseIdleConnections() }
func (c *StateClient) State(ctx context.Context, after uint64, task []byte, height int64) (*types.QueryTSSStateResponse, error) {
	if height < 0 || (len(task) != 0 && len(task) != 32) {
		return nil, errors.New("invalid TSS state query")
	}
	q := url.Values{}
	q.Set("after_sequence", strconv.FormatUint(after, 10))
	if len(task) != 0 {
		q.Set("task_id", base64.StdEncoding.EncodeToString(task))
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoint+"/naxa/btcbridge/v1/tss-state?"+q.Encode(), nil)
	if e != nil {
		return nil, e
	}
	if height > 0 {
		req.Header.Set("x-cosmos-block-height", strconv.FormatInt(height, 10))
	}
	response, e := c.client.Do(req)
	if e != nil {
		return nil, errors.New("TSS local state unavailable")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, errors.New("TSS local state query rejected")
	}
	raw, e := io.ReadAll(io.LimitReader(response.Body, (8<<20)+1))
	if e != nil || len(raw) > 8<<20 {
		return nil, errors.New("TSS state response exceeds budget")
	}
	var out types.QueryTSSStateResponse
	if e = (&jsonpb.Unmarshaler{AllowUnknownFields: false}).Unmarshal(strings.NewReader(string(raw)), &out); e != nil {
		return nil, errors.New("invalid TSS state response")
	}
	if out.Height <= 0 || (height > 0 && out.Height != height) || len(out.Tasks) > 32 || out.NextSequence > out.LastSequence || out.LastSequence > 4096 {
		return nil, errors.New("inconsistent TSS committed state")
	}
	return &out, nil
}
