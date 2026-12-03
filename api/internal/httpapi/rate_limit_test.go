package httpapi

import (
	"net"
	"testing"
)

func TestClientAddressKeyUsesForwardedAddressOnlyFromTrustedProxy(t *testing.T) {
	_, trustedProxy, err := net.ParseCIDR("172.31.240.2/32")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name        string
		remote      string
		forwarded   string
		trusted     []*net.IPNet
		wantAddress string
	}{
		{name: "untrusted peer cannot spoof header", remote: "198.51.100.8:54321", forwarded: "203.0.113.9", trusted: []*net.IPNet{trustedProxy}, wantAddress: "198.51.100.8"},
		{name: "trusted proxy provides client", remote: "172.31.240.2:8080", forwarded: "203.0.113.9", trusted: []*net.IPNet{trustedProxy}, wantAddress: "203.0.113.9"},
		{name: "malformed chain falls back safely", remote: "172.31.240.2:8080", forwarded: "spoofed", trusted: []*net.IPNet{trustedProxy}, wantAddress: "172.31.240.2"},
		{name: "missing trusted list ignores header", remote: "172.31.240.2:8080", forwarded: "203.0.113.9", wantAddress: "172.31.240.2"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := clientAddressKey(test.remote, test.forwarded, test.trusted); got != test.wantAddress {
				t.Fatalf("clientAddressKey() = %q, want %q", got, test.wantAddress)
			}
		})
	}
}
