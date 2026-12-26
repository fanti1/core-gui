// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package ui

import "coregui/internal/canvas"

// Theme has every color of the window. TestContrast checks the pairs that are used
// together: 4.5:1 for text and 3:1 for controls and marks.
type Theme struct {
	Bg, Card, Inset canvas.Color // window, cards, and what is sunk into a card
	Separator       canvas.Color // decoration only
	Outline         canvas.Color // outline of controls
	Hover           canvas.Color // background under the mouse
	Focus           canvas.Color // keyboard focus ring

	Text, Muted, Disabled canvas.Color
	Accent, OnAccent      canvas.Color // selected option, switch turned on, and what is on it
	Link                  canvas.Color

	Good, Warn, Bad, Neutral canvas.Color // state dot; Bad is also a text and outline color
	Used, UsedText           canvas.Color // CPU used by CS2, verified
	Planned                  canvas.Color // CPU that CS2 will use
	Other                    canvas.Color // CPU nothing is known about
	TrackOff, KnobOff        canvas.Color // switch turned off
}

// Dark is the normal look.
var Dark = Theme{
	Bg: canvas.Hex(0x121417), Card: canvas.Hex(0x1a1e25), Inset: canvas.Hex(0x14171c),
	Separator: canvas.Hex(0x272c35), Outline: canvas.Hex(0x6e7785), Hover: canvas.Hex(0x232933),
	Focus: canvas.Hex(0xf1f3f5),
	Text:  canvas.Hex(0xe8eaed), Muted: canvas.Hex(0x9aa1ac), Disabled: canvas.Hex(0x6b7280),
	Accent: canvas.Hex(0x2ed573), OnAccent: canvas.Hex(0x0b0d10), Link: canvas.Hex(0x2ed573),
	Good: canvas.Hex(0x2ed573), Warn: canvas.Hex(0xf5b83d), Bad: canvas.Hex(0xff6b6b), Neutral: canvas.Hex(0x7d8593),
	Used: canvas.Hex(0x1f5a3b), UsedText: canvas.Hex(0xd6ffe5), Planned: canvas.Hex(0x1d3a2b), Other: canvas.Hex(0x2a303a),
	TrackOff: canvas.Hex(0x737c8a), KnobOff: canvas.Hex(0x0b0d10),
}

// HighContrast builds a theme from the system's own colors, for users who chose a
// Windows contrast theme. Every distinction that Dark makes with a color is also made
// with a shape or a text, so few colors are enough.
func HighContrast(window, text, highlight, highlightText, gray, link canvas.Color) Theme {
	return Theme{
		Bg: window, Card: window, Inset: window, Separator: text, Outline: text, Hover: window, Focus: highlight,
		Text: text, Muted: text, Disabled: gray, Accent: highlight, OnAccent: highlightText, Link: link,
		Good: text, Warn: text, Bad: text, Neutral: text,
		Used: highlight, UsedText: highlightText, Planned: highlight, Other: window,
		TrackOff: text, KnobOff: window,
	}
}
