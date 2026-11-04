package issuance

import (
	"errors"
	"testing"

	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
)

type failingWriter struct {
	kv.Writer
	at, n int
}

var errInjected = errors.New("injected write failure")

func (w *failingWriter) Put(k, v []byte) error {
	w.n++
	if w.n == w.at {
		return errInjected
	}
	return w.Writer.Put(k, v)
}
func TestEveryCreditWriteRollsBack(t *testing.T) {
	writes := 0
	for at := 1; at <= 32; at++ {
		m := memory{}
		cfg := TestConfig()
		cfg.Enabled = true
		p := plan()
		e := atomic(m, func(w kv.Writer) error {
			f := &failingWriter{Writer: w, at: at}
			_, e := Credit(f, cfg, p, 1, mint)
			writes = f.n
			return e
		})
		if errors.Is(e, errInjected) {
			if len(m) != 0 {
				t.Fatalf("write %d partially committed", at)
			}
			continue
		}
		if e != nil {
			t.Fatalf("write %d: %v", at, e)
		}
		if at <= writes {
			t.Fatalf("failure point %d not exercised (%d)", at, writes)
		}
		if at == 1 {
			t.Fatal("no writes exercised")
		}
		return
	}
	t.Fatal("write sequence exceeded test fault budget")
}
func TestMintCallbackMustConsumeExactPlan(t *testing.T) {
	for _, kind := range []string{"absent", "wrong_amount", "duplicate"} {
		t.Run(kind, func(t *testing.T) {
			m := memory{}
			cfg := TestConfig()
			cfg.Enabled = true
			p := plan()
			e := atomic(m, func(w kv.Writer) error {
				_, e := Credit(w, cfg, p, 1, func(w kv.Writer, p Plan) error {
					switch kind {
					case "absent":
						return nil
					case "wrong_amount":
						p.AmountSat++
						return ConsumeMintAuthorization(w, p)
					default:
						if e := ConsumeMintAuthorization(w, p); e != nil {
							return e
						}
						return ConsumeMintAuthorization(w, p)
					}
				})
				return e
			})
			if !errors.Is(e, ErrPermission) || len(m) != 0 {
				t.Fatalf("%v %+v", e, m)
			}
		})
	}
}
func TestOrphanSourceRestoresWithoutIssuing(t *testing.T) {
	m := memory{}
	cfg := TestConfig()
	cfg.Enabled = true
	p := plan()
	if e := atomic(m, func(w kv.Writer) error { _, e := Credit(w, cfg, p, 1, mint); return e }); e != nil {
		t.Fatal(e)
	}
	if e := atomic(m, func(w kv.Writer) error { return InvalidateSource(w, p.Outpoint, "orphaned") }); e != nil {
		t.Fatal(e)
	}
	if e := atomic(m, func(w kv.Writer) error { return RestoreSource(w, p.Outpoint) }); e != nil {
		t.Fatal(e)
	}
	s, _ := Summary(m)
	if s.ReserveSat != 1000 || s.SupplySat != 1000 || s.DeficitSat != 0 {
		t.Fatal(s)
	}
	if e := atomic(m, func(w kv.Writer) error {
		c, e := Credit(w, cfg, p, 101, mint)
		if e == nil && !c.AlreadyCredited {
			t.Fatal("reminted")
		}
		return e
	}); e != nil {
		t.Fatal(e)
	}
}
