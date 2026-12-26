// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package main

import "testing"

// docs/TECHNICAL.md promises exactly these two bits on the handle that changes CS2.
func TestAffinityRights(t *testing.T) {
	if affinityRights != 0x1200 {
		t.Errorf("affinityRights = %#x, want 0x1200", affinityRights)
	}
}
