// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package i18n

import (
	"strings"
	"testing"
)

// Every language must define exactly the keys of the English table, with the same
// number of %s in each text.
func TestTranslationsComplete(t *testing.T) {
	en := All[0].text
	for _, l := range All {
		for k, want := range en {
			got, ok := l.text[k]
			if !ok || strings.TrimSpace(got) == "" {
				t.Errorf("language %s is missing %q", l.Code, k)
			}
			if strings.Count(got, "%s") != strings.Count(want, "%s") || strings.Count(got, "%") != strings.Count(want, "%") {
				t.Errorf("language %s: placeholders of %q differ: %q", l.Code, k, got)
			}
		}
		for k := range l.text {
			if _, ok := en[k]; !ok {
				t.Errorf("language %s has the unknown key %q", l.Code, k)
			}
		}
	}
}

func TestResolve(t *testing.T) {
	for _, c := range []struct {
		setting string
		system  []string
		want    string
	}{
		{"de", []string{"pt-BR"}, "de"},
		{Auto, []string{"pt-BR", "en-US"}, "pt"},
		{Auto, []string{"pt_BR.UTF-8"}, "pt"},
		{Auto, []string{"ja-JP", "zh-Hans-CN"}, "zh"},
		{Auto, []string{"ja"}, "en"},
		{Auto, nil, "en"},
		{"garbage", []string{"fr"}, "fr"},
	} {
		if got := Resolve(c.setting, c.system).Code; got != c.want {
			t.Errorf("Resolve(%q, %q) = %s, want %s", c.setting, c.system, got, c.want)
		}
	}
}

func TestFallback(t *testing.T) {
	l := &Language{Code: "xx", text: map[string]string{}}
	if l.T("exit") != "Exit" || l.Tf("error", "x") != "Error: x" {
		t.Error("missing keys must fall back to English")
	}
}
