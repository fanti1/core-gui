// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package ui

// Tab returns the control that gets the focus after Tab (dir 1) or Shift+Tab (dir -1).
// Like in every Windows dialog, a group of radio options is one stop: the selected one.
func (s *Scene) Tab(from ID, dir int) ID {
	var stops []ID
	at := -1
	group := false // the radio group already has its stop
	for _, c := range s.Controls {
		if c.Disabled {
			continue
		}
		if c.Role == Radio {
			if cur := s.Control(from); cur != nil && cur.Role == Radio && !group {
				at = len(stops)
			}
			if !group {
				stops, group = append(stops, s.radioStop()), true
			}
			continue
		}
		if c.ID == from {
			at = len(stops)
		}
		stops = append(stops, c.ID)
	}
	switch {
	case len(stops) == 0:
		return None
	case at < 0 && dir < 0:
		return stops[len(stops)-1]
	case at < 0:
		return stops[0]
	}
	return stops[(at+dir+len(stops))%len(stops)]
}

// radioStop is the selected radio option, or the first one that can be.
func (s *Scene) radioStop() ID {
	first := None
	for _, c := range s.Controls {
		if c.Role != Radio || c.Disabled {
			continue
		}
		if c.On {
			return c.ID
		}
		if first == None {
			first = c.ID
		}
	}
	return first
}

// Arrow returns the control that an arrow key moves to. Among radio options it also
// selects, so sel is true; elsewhere it moves like Tab.
func (s *Scene) Arrow(from ID, dir int) (to ID, sel bool) {
	cur := s.Control(from)
	if cur == nil || cur.Role != Radio {
		return s.Tab(from, dir), false
	}
	var group []ID
	at := 0
	for _, c := range s.Controls {
		if c.Role == Radio && !c.Disabled {
			if c.ID == from {
				at = len(group)
			}
			group = append(group, c.ID)
		}
	}
	if len(group) == 0 {
		return from, false
	}
	return group[(at+dir+len(group))%len(group)], true
}
