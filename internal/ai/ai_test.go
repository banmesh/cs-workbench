package ai

import "testing"

func TestRedact(t *testing.T) {
	in := `10.1.2.3 - bob@corp.at [26/Dec/2026:09:40:00 +0100] "GET /?password=hunter2 HTTP/1.1" from 10.1.2.3:443 and fe80::1.`
	want := `192.0.2.1 - user@example.com [26/Dec/2026:09:40:00 +0100] "GET /?password=REDACTED HTTP/1.1" from 192.0.2.1:443 and 2001:db8::1.`
	if got := Redact(in); got != want {
		t.Fatal(got)
	}
}
