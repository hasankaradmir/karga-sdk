package resource

import (
	"errors"
	"fmt"
)

// VolumeSpec is persistent storage.
type VolumeSpec struct {
	Driver       string   `json:"driver,omitempty"`
	MountOptions []string `json:"mountOptions,omitempty"`
	// Retention decides what uninstall does: retain (default) or delete.
	Retention string `json:"retention,omitempty"`
}

// Kind implements Spec.
func (*VolumeSpec) Kind() string { return KindVolume }

func (s *VolumeSpec) setDefaults() {
	if s.Driver == "" {
		s.Driver = "local"
	}
	if s.Retention == "" {
		s.Retention = "retain"
	}
}

func (s *VolumeSpec) validate() error {
	var errs []error
	// A volume plugin is the host's to choose: a package could mount host paths or remote storage.
	if s.Driver != "local" {
		errs = append(errs, fmt.Errorf("spec.driver: %q is not supported (local)", s.Driver))
	}
	if s.Retention != "retain" && s.Retention != "delete" {
		errs = append(errs, fmt.Errorf("spec.retention: %q must be retain or delete", s.Retention))
	}
	if len(s.MountOptions) > 0 {
		errs = append(errs, errors.New("spec.mountOptions is not supported yet"))
	}
	return errors.Join(errs...)
}
