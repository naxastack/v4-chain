package bitcoin

import (
	"testing"

	"github.com/spf13/cobra"
)

type options map[string]interface{}

func (o options) Get(k string) interface{} { return o[k] }
func TestFlagsDefaultDisabledAndStrictConfiguration(t *testing.T) {
	cmd := &cobra.Command{}
	AddFlags(cmd)
	b, _ := cmd.Flags().GetBool(Enabled)
	if b {
		t.Fatal("enabled by default")
	}
	if c, e := ConfigFromOptions(options{}, ""); e != nil || c.Enabled {
		t.Fatal(c, e)
	}
	if _, e := ConfigFromOptions(options{Enabled: "garbage"}, "naxa"); e == nil {
		t.Fatal("invalid bool")
	}
	o := options{Enabled: true, "api.enable": true, "api.address": "tcp://127.0.0.1:1317", StateDir: "/quota/source", QuotaRoot: "/quota", Peers: []string{"127.0.0.1:18444"}, Height: int64(1)}
	if c, e := ConfigFromOptions(o, "naxa"); e != nil || c.API != "http://127.0.0.1:1317" {
		t.Fatal(c, e)
	}
	delete(o, Height)
	if _, e := ConfigFromOptions(o, "naxa"); e == nil {
		t.Fatal("missing explicit height")
	}
	o[Account] = "observer"
	if c, e := ConfigFromOptions(o, "naxa"); e != nil || c.Height != -1 || c.Account != "observer" {
		t.Fatal("continuous config", c, e)
	}
	o[Height] = 1
	o["api.enable"] = false
	if _, e := ConfigFromOptions(o, "naxa"); e == nil {
		t.Fatal("API disabled")
	}
}
