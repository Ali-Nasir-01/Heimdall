// Package routing resolves explicit workflow role selections without fallback.
package routing

import (
	"fmt"

	"github.com/Ali-Nasir-01/Heimdall/internal/workflow"
)

const (
	Mock         = "mock"
	ReadOnlyMock = "mock-readonly"
)

// Selection lets users reuse a default or override each role independently.
type Selection struct {
	Default     string `yaml:"default" json:"-"`
	Planner     string `yaml:"planner" json:"planner"`
	Implementer string `yaml:"implementer" json:"implementer"`
	Reviewer    string `yaml:"reviewer" json:"reviewer"`
}

type Backend struct {
	Planner     workflow.Planner
	Implementer workflow.Implementer
	Reviewer    workflow.Reviewer
}

func (s Selection) Resolve(registry map[string]Backend) (Selection, Backend, error) {
	if s.Default == "" {
		s.Default = Mock
	}
	if _, ok := registry[s.Default]; !ok {
		return Selection{}, Backend{}, fmt.Errorf("backends.default: unknown offline backend %q", s.Default)
	}
	for _, name := range []*string{&s.Planner, &s.Implementer, &s.Reviewer} {
		if *name == "" {
			*name = s.Default
		}
	}
	out := Backend{
		Planner:     registry[s.Planner].Planner,
		Implementer: registry[s.Implementer].Implementer,
		Reviewer:    registry[s.Reviewer].Reviewer,
	}
	for _, role := range []struct {
		role, name string
		supported  bool
	}{
		{"planner", s.Planner, out.Planner != nil},
		{"implementer", s.Implementer, out.Implementer != nil},
		{"reviewer", s.Reviewer, out.Reviewer != nil},
	} {
		if _, ok := registry[role.name]; !ok {
			return Selection{}, Backend{}, fmt.Errorf("backends.%s: unknown offline backend %q", role.role, role.name)
		}
		if !role.supported {
			return Selection{}, Backend{}, fmt.Errorf("backends.%s: backend %q does not support this role", role.role, role.name)
		}
	}
	return s, out, nil
}
