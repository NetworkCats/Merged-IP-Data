package reader

import "testing"

func TestOpenASNOverlayListsParsesASNsAndInlineComments(t *testing.T) {
	vpnPath := writeTempFile(t, "asn-vpn-*.txt", "AS9009 # M247\n20448\nnot-an-asn\n")
	hostingPath := writeTempFile(t, "asn-hosting-*.txt", "AS20448 # duplicate with hosting\nAS45090 # Tencent cloud\n")

	r, err := OpenASNOverlayLists(
		ASNOverlaySource{
			Path:   vpnPath,
			Record: OpenproxyDBRecord{IsVPN: true},
		},
		ASNOverlaySource{
			Path:   hostingPath,
			Record: OpenproxyDBRecord{IsHosting: true},
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if got := r.Count(); got != 3 {
		t.Fatalf("Count() = %d, want 3 unique ASNs", got)
	}

	record, ok := r.Lookup(9009)
	if !ok {
		t.Fatal("Lookup(9009) = false, want true")
	}
	if !record.IsVPN || record.IsHosting || !record.IsAnonymous {
		t.Fatalf("Lookup(9009) = %+v, want VPN and anonymous only", record)
	}

	record, ok = r.Lookup(20448)
	if !ok {
		t.Fatal("Lookup(20448) = false, want true")
	}
	if !record.IsVPN || !record.IsHosting || !record.IsAnonymous {
		t.Fatalf("Lookup(20448) = %+v, want VPN, hosting, and anonymous", record)
	}

	record, ok = r.Lookup(45090)
	if !ok {
		t.Fatal("Lookup(45090) = false, want true")
	}
	if record.IsVPN || !record.IsHosting || record.IsAnonymous {
		t.Fatalf("Lookup(45090) = %+v, want hosting only", record)
	}
}

func TestASNOverlayBGPToolsVPSHosting(t *testing.T) {
	hostingPath := writeTempFile(t, "vpsh-*.csv", `AS44684,Mythic Beasts Ltd
AS20473,"The Constant Company, LLC"
invalid,AS12345
`)
	vpnPath := writeTempFile(t, "vpn-*.txt", "AS20473 # also a VPN\n")
	r, err := OpenASNOverlayLists(
		ASNOverlaySource{Path: vpnPath, Record: OpenproxyDBRecord{IsVPN: true}},
		ASNOverlaySource{Path: hostingPath, Record: OpenproxyDBRecord{IsHosting: true}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Count(); got != 2 {
		t.Fatalf("Count() = %d, want 2 unique ASNs", got)
	}
	if got, ok := r.Lookup(44684); !ok || got != (OpenproxyDBRecord{IsHosting: true}) {
		t.Fatalf("Lookup(44684) = %+v, want hosting only", got)
	}
	if got, ok := r.Lookup(20473); !ok || got != (OpenproxyDBRecord{IsHosting: true, IsVPN: true, IsAnonymous: true}) {
		t.Fatalf("Lookup(20473) = %+v, want hosting, VPN and anonymous", got)
	}
}
