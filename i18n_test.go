// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package main

import (
	"strings"
	"testing"
)

// Every language must define exactly the keys of the English table, with the same
// number of %s in each text.
func TestTranslationsComplete(t *testing.T) {
	en := languages[0].text
	for _, l := range languages {
		for k, want := range en {
			got, ok := l.text[k]
			if !ok || strings.TrimSpace(got) == "" {
				t.Errorf("language %s is missing %q", l.code, k)
			}
			if strings.Count(got, "%s") != strings.Count(want, "%s") || strings.Count(got, "%") != strings.Count(want, "%") {
				t.Errorf("language %s: placeholders of %q differ: %q", l.code, k, got)
			}
		}
		for k := range l.text {
			if _, ok := en[k]; !ok {
				t.Errorf("language %s has the unknown key %q", l.code, k)
			}
		}
	}
}
