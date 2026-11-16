package tss

import "testing"

type options map[string]interface{}

func (o options) Get(k string) interface{} { return o[k] }
func TestConfigurationFailsClosed(t *testing.T) {
	if c, e := ConfigFromOptions(options{}, "naxa"); e != nil || c.Enabled {
		t.Fatal(c, e)
	}
	for _, o := range []options{
		{Enabled: true},
		{Enabled: true, StateDir: "relative", NodeID: "A", "api.enable": true, "api.address": "tcp://127.0.0.1:1317"},
		{Enabled: true, StateDir: "/tmp/tss", NodeID: "A", "api.enable": true, "api.address": "tcp://example.com:1317"},
	} {
		if _, e := ConfigFromOptions(o, "naxa"); e == nil {
			t.Fatal("invalid enabled config accepted")
		}
	}
	c, e := ConfigFromOptions(options{Enabled: true, StateDir: "/tmp/tss", NodeID: "A", "api.enable": true, "api.address": "tcp://127.0.0.1:1317"}, "naxa")
	if e != nil || !c.Enabled || c.API != "http://127.0.0.1:1317" {
		t.Fatal(c, e)
	}
}

func TestSigningConfigurationDoesNotBorrowUntrustedDefaults(t *testing.T) {
	if _, e := ConfigFromOptions(options{Enabled: false, SigningEnabled: true}, "chain"); e == nil {
		t.Fatal("signing without TSS")
	}
	if _, e := ConfigFromOptions(options{Enabled: true, SigningEnabled: true, StateDir: "/tmp/tss", NodeID: "A", "api.enable": true, "api.address": "tcp://127.0.0.1:1317", "home": "/missing-node-home"}, "chain"); e == nil {
		t.Fatal("unpinned genesis")
	}
}
