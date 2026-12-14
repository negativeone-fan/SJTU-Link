package profile

import (
	"github.com/wsm25/swan"
	"log/slog"
	"net"
	"testing"
)

func TestPolicy(t *testing.T) {
	good, err := Student(net.ParseIP("192.0.2.1"))
	if err != nil {
		t.Fatal(err)
	}
	good.IDI = "example"
	good.EAP.Identity = "example"
	good.EAP.Password = "dummy"
	if err = good.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*swan.Config){
		"wildcard":    func(c *swan.Config) { c.RightID = "%any" },
		"empty":       func(c *swan.Config) { c.RightID = "" },
		"wrongRadius": func(c *swan.Config) { c.AAAIdentity = "@example.invalid" },
		"override":    func(c *swan.Config) { c.EAP.ServerName = "example.invalid" },
		"gatewaySkip": func(c *swan.Config) { c.InsecureSkipPeerCertVerify = true },
		"innerSkip":   func(c *swan.Config) { c.EAP.InsecureSkipVerify = true },
		"plainMSCHAP": func(c *swan.Config) { c.EAP.Method = "mschapv2" },
	} {
		t.Run(name, func(t *testing.T) {
			bad := good
			change(&bad)
			if bad.Validate() == nil {
				t.Fatal("accepted unsafe configuration")
			}
		})
	}
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	if _, err = swan.NewSession(a, &good, swan.WithLogger(slog.Default())); err == nil {
		t.Fatal("logger accepted")
	}
}
