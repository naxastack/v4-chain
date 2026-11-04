package bitcoinregtest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

var (
	ErrCoreRPC        = errors.New("isolated Core RPC failed")
	ErrRegtestConfig  = errors.New("invalid isolated regtest configuration")
	ErrRegtest        = errors.New("regtest validation failed")
	ErrRegtestMath    = errors.New("regtest cryptographic validation failed")
	ErrRegtestCleanup = errors.New("owned Core cleanup failed")
)

// CLIClient never includes authentication or raw subprocess errors in errors.
// It is used only after validating a dedicated, owned regtest environment.
type CLIClient struct {
	Binary, StateDir, Wallet string
	Port                     int
	Trace                    func(CallRecord)
}
type limitedCapture struct {
	data     bytes.Buffer
	limit    int
	exceeded bool
	cancel   context.CancelFunc
}

func (w *limitedCapture) Write(p []byte) (int, error) {
	if len(p) > w.limit-w.data.Len() {
		w.exceeded = true
		if w.cancel != nil {
			w.cancel()
		}
		return 0, ErrResourceBudget
	}
	return w.data.Write(p)
}
func (c CLIClient) Call(parent context.Context, method string, args []string, out any) error {
	if !strings.HasPrefix(c.Binary, "/") || !strings.HasPrefix(c.StateDir, "/") || c.Port < 1024 || c.Port > 65535 || method == "" || strings.HasPrefix(method, "-") {
		return ErrRegtestConfig
	}
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	argv := []string{"-regtest", "-datadir=" + c.StateDir, "-rpcconnect=127.0.0.1", "-rpcport=" + strconv.Itoa(c.Port)}
	if c.Wallet != "" {
		argv = append(argv, "-rpcwallet="+c.Wallet)
	}
	argv = append(argv, method)
	argv = append(argv, args...)
	cmd := exec.CommandContext(ctx, c.Binary, argv...)
	cmd.WaitDelay = time.Second
	stdout := &limitedCapture{limit: 1 << 20, cancel: cancel}
	stderr := &limitedCapture{limit: 1 << 20, cancel: cancel}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	e := cmd.Run()
	if c.Trace != nil {
		code := 0
		if e != nil {
			code = -1
			var exit *exec.ExitError
			if errors.As(e, &exit) {
				code = exit.ExitCode()
			}
		}
		c.Trace(CallRecord{Method: method, Arguments: publicArguments(method, args), ExitCode: code})
	}
	if stdout.exceeded || stderr.exceeded {
		return ErrResourceBudget
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if e != nil {
		return ErrCoreRPC
	}
	if out == nil {
		return nil
	}
	if target, ok := out.(*json.RawMessage); ok && method == "gettxout" && len(bytes.TrimSpace(stdout.data.Bytes())) == 0 {
		*target = json.RawMessage("null")
		return nil
	}
	// bitcoin-cli prints RPC strings without JSON quotes, unlike objects/arrays.
	if target, ok := out.(*string); ok {
		text := strings.TrimSpace(stdout.data.String())
		if text == "" || strings.ContainsAny(text, "\r\n") {
			return ErrCoreRPC
		}
		*target = text
		return nil
	}
	if json.Unmarshal(stdout.data.Bytes(), out) != nil {
		return ErrCoreRPC
	}
	return nil
}

func publicArguments(method string, args []string) []string {
	switch method {
	case "getblockchaininfo", "getnetworkinfo", "getblockcount", "getnewaddress", "generatetoaddress", "sendtoaddress", "getrawtransaction", "gettxout", "testmempoolaccept", "sendrawtransaction", "getrawmempool", "stop":
		return append([]string(nil), args...)
	case "createwallet":
		if len(args) == 1 {
			return append([]string(nil), args...)
		}
	}
	// Unknown/credential-bearing RPCs must not silently become public logs.
	return nil
}

// parseSatoshi accepts only an ordinary, nonnegative JSON decimal, never float64.
func parseSatoshi(raw json.RawMessage) (int64, error) {
	s := string(raw)
	if s == "" || !json.Valid(raw) {
		return 0, ErrCoreRPC
	}
	parts := strings.Split(s, ".")
	if len(parts) > 2 || len(parts[0]) == 0 || len(parts[0]) > 8 {
		return 0, ErrCoreRPC
	}
	for _, ch := range parts[0] {
		if ch < '0' || ch > '9' {
			return 0, ErrCoreRPC
		}
	}
	frac := ""
	if len(parts) == 2 {
		frac = parts[1]
		if len(frac) == 0 || len(frac) > 8 {
			return 0, ErrCoreRPC
		}
		for _, ch := range frac {
			if ch < '0' || ch > '9' {
				return 0, ErrCoreRPC
			}
		}
	}
	whole, e := strconv.ParseInt(parts[0], 10, 64)
	if e != nil || whole > 21000000 {
		return 0, ErrCoreRPC
	}
	frac += strings.Repeat("0", 8-len(frac))
	tail, e := strconv.ParseInt(frac, 10, 64)
	if e != nil {
		return 0, ErrCoreRPC
	}
	v := whole*100000000 + tail
	if v > maxMoney {
		return 0, ErrCoreRPC
	}
	return v, nil
}
