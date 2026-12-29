package hub

import (
	"errors"
	"slices"

	"hub.local/internal/plugin"
)

// Features are parts of the program that not everybody needs. All are on until
// the user switches one off.
const (
	FeatureCatalogue = "catalogue" // the whole MCP Registry in the market
	FeatureHand      = "hand"      // leaving ordinary calls to the reviewer at the other end
	FeatureRecord    = "record"    // the record of calls
)

var features = []string{FeatureCatalogue, FeatureHand, FeatureRecord}

// IsOff says whether the user switched a feature off.
func (s *Store) IsOff(feature string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Contains(s.cfg.Off, feature)
}

func (s *Store) off() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string{}, s.cfg.Off...)
}

// SetFeature switches a feature on or off. Without FeatureHand every call asks
// the user again, also after it is switched on: whoever wants to leave calls to
// another reviewer says so once more for each AI.
func (h *Hub) SetFeature(name string, on bool) error {
	if !slices.Contains(features, name) {
		return errors.New("no such feature")
	}
	s := h.store
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.Off = slices.DeleteFunc(slices.Clone(s.cfg.Off), func(f string) bool { return f == name })
	if !on {
		s.cfg.Off = append(s.cfg.Off, name)
		if name == FeatureHand {
			for _, p := range s.cfg.Plugins {
				p.Connections = slices.Clone(p.Connections)
				for i := range p.Connections {
					p.Connections[i].Handed = false
				}
				p.Handed = nil
			}
		}
	}
	return s.save()
}

var errHandOff = plugin.NewProblem("「交给对方 AI 审」已经在「内置」里关掉了。", "Leaving calls to the reviewer at the other end is switched off under Built in.")
