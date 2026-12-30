package volume

import "testing"

func TestFingerprint(t *testing.T) {
	const id = "ddf08705-ac48-4b92-a318-b02306f60e67"
	if got := fingerprint("DDF08705-AC48-4B92-A318-B02306F60E67\n"); got != prefix+id {
		t.Fatalf("got %q", got)
	}
	for _, bad := range []string{"", "USB drive", "00000000-0000-0000-0000-000000000000", "abcd-1234", id + "\n" + id, "/dev/disk9"} {
		if fingerprint(bad) != "" {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestCheck(t *testing.T) {
	for _, a := range []struct {
		saved, actual string
		ok            bool
	}{
		{"", "volume:new", true}, {"old-format", "", true}, {"volume:a", "volume:a", true},
		{"volume:a", "", false}, {"volume:a", "volume:b", false},
	} {
		if (Check(a.saved, a.actual) == nil) != a.ok {
			t.Errorf("unexpected decision for %+v", a)
		}
	}
}
