package neutrinovalidation

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/btcsuite/btcd/chaincfg/v2"
	"github.com/btcsuite/btcd/chainhash/v2"
	"github.com/btcsuite/btcwallet/walletdb"
	_ "github.com/btcsuite/btcwallet/walletdb/bdb"
	"github.com/lightninglabs/neutrino"
)

func regtestGenesis() chainhash.Hash { return *chaincfg.RegressionNetParams.GenesisHash }

// openService is a validation fixture, not the production Source adapter.
// No tests may run in parallel: these settings are upstream package globals.
func openService(dir string, peers []string) (*neutrino.ChainService, func() error, error) {
	neutrino.DisableDNSSeed = true
	neutrino.MaxPeers = 2
	neutrino.TargetOutbound = 2
	path := filepath.Join(dir, "filters.db")
	var db walletdb.DB
	var err error
	if _, statErr := os.Stat(path); errors.Is(statErr, os.ErrNotExist) {
		db, err = walletdb.Create("bdb", path, true, time.Second, false)
	} else {
		db, err = walletdb.Open("bdb", path, true, time.Second, false)
	}
	if err != nil {
		return nil, nil, err
	}
	svc, err := neutrino.NewChainService(neutrino.Config{
		DataDir: dir, Database: db, ChainParams: chaincfg.RegressionNetParams,
		ConnectPeers: peers, BlockCacheSize: 16 << 20, FilterCacheSize: 8 << 20,
		Dialer: func(addr net.Addr) (net.Conn, error) {
			host, _, err := net.SplitHostPort(addr.String())
			if err != nil || !net.ParseIP(host).IsLoopback() {
				return nil, errors.New("non-loopback peer refused")
			}
			return net.DialTimeout(addr.Network(), addr.String(), time.Second)
		},
	})
	if err != nil {
		db.Close()
		return nil, nil, err
	}
	if err := svc.Start(context.Background()); err != nil {
		db.Close()
		return nil, nil, err
	}
	var once sync.Once
	var closeErr error
	return svc, func() error {
		once.Do(func() { closeErr = errors.Join(svc.Stop(), db.Close()) })
		return closeErr
	}, nil
}

// cancelOwned demonstrates bounded cancellation of only the child we started.
// The caller must not reopen storage or start another child before Wait returns.
func cancelOwned(ctx context.Context, cmd *exec.Cmd, wait <-chan error, grace time.Duration) (bool, error) {
	select {
	case <-ctx.Done():
	case err := <-wait:
		return false, err
	}
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		return false, err
	}
	select {
	case err := <-wait:
		return false, err
	case <-time.After(grace):
	}
	if err := cmd.Process.Kill(); err != nil {
		return true, err
	}
	select {
	case <-wait:
		return true, nil
	case <-time.After(5 * time.Second):
		return true, errors.New("owned child was not reaped")
	}
}
