// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

// Package i18n has the built-in translations. "auto" follows the OS language and
// falls back to English.
package i18n

import (
	"fmt"
	"strings"
)

// Language is one built-in translation. It never changes.
type Language struct {
	Code, Name string
	text       map[string]string
}

// Auto is the setting that follows the OS language.
const Auto = "auto"

// Find returns the language with the given code, or nil.
func Find(code string) *Language {
	for i := range All {
		if All[i].Code == code {
			return &All[i]
		}
	}
	return nil
}

// Resolve returns the language for a setting ("auto" or a code). "auto" and unknown
// codes match the OS languages ("pt-BR", "pt_BR.UTF-8"...) and fall back to English.
func Resolve(setting string, system []string) *Language {
	if l := Find(setting); l != nil {
		return l
	}
	for _, tag := range system {
		base, _, _ := strings.Cut(strings.ToLower(tag), "-")
		base, _, _ = strings.Cut(base, "_")
		if l := Find(base); l != nil {
			return l
		}
	}
	return &All[0]
}

// T returns the text for key, falling back to English.
func (l *Language) T(key string) string {
	if s, ok := l.text[key]; ok {
		return s
	}
	return All[0].text[key]
}

// Tf formats the text for key.
func (l *Language) Tf(key string, args ...any) string { return fmt.Sprintf(l.T(key), args...) }
