// SPDX-License-Identifier: MIT

package tunnel

import "testing"

// TestLocalRoutesWork reads this machine's real route table: it must parse
// and contain at least one route (a loopback or default route).
func TestLocalRoutesWork(t *testing.T) {
	r, err := LocalRoutes()
	if err == ErrUnsupported {
		t.Skip("route table not supported on this OS")
	}
	if err != nil || len(r) == 0 {
		t.Fatalf("%d routes, err %v", len(r), err)
	}
	t.Logf("%d IPv4 routes, for example %v", len(r), r[0])
}
