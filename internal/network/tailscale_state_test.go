package network

import "testing"

func TestTailscaleStateFromStatus(t *testing.T) {
	cases := []struct {
		backend string
		domains []string
		dnsName string
		want    TailscaleState
	}{
		{"Stopped", nil, "", TailscaleStopped},
		{"NoState", nil, "", TailscaleStopped},
		{"NeedsLogin", nil, "", TailscaleNeedsLogin},
		{"NeedsMachineAuth", nil, "mac.tail1.ts.net.", TailscaleNeedsLogin},
		{"Running", nil, "mac.tail1.ts.net.", TailscaleNoHTTPS},
		{"Running", []string{"other.tail1.ts.net"}, "mac.tail1.ts.net.", TailscaleNoHTTPS},
		{"Running", []string{"mac.tail1.ts.net"}, "mac.tail1.ts.net.", TailscaleReady},
	}
	for _, each := range cases {
		if got := stateFromStatus(each.backend, each.domains, each.dnsName); got != each.want {
			t.Errorf("%s %v: got %s, want %s", each.backend, each.domains, got, each.want)
		}
	}
}
