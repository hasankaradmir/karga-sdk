package resource

import (
	"fmt"
)

// NetworkSpec is a container network.
type NetworkSpec struct {
	Driver   string `json:"driver,omitempty"`
	Internal bool   `json:"internal,omitempty"`
}

// Kind implements Spec.
func (*NetworkSpec) Kind() string { return KindNetwork }

func (s *NetworkSpec) setDefaults() {
	if s.Driver == "" {
		s.Driver = "bridge"
	}
}

// A package's networks are bridges: other drivers (macvlan, ipvlan, host) put containers on the
// host's network, past the gateway, which packages may not reach.
func (s *NetworkSpec) validate() error {
	if s.Driver != "bridge" {
		return fmt.Errorf("spec.driver: %q is not supported (bridge)", s.Driver)
	}
	return nil
}
