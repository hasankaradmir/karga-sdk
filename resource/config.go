package resource

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// ConfigSpec holds configuration files mounted read-only.
type ConfigSpec struct {
	Files map[string]string `json:"files"`
}

// Kind implements Spec.
func (*ConfigSpec) Kind() string { return KindConfig }

func (s *ConfigSpec) setDefaults() {}

func (s *ConfigSpec) validate() error { return validateFileNames("spec.files", s.Files) }

// SecretSpec holds sensitive values mounted as read-only files.
type SecretSpec struct {
	Values map[string]string `json:"values"`
}

// Kind implements Spec.
func (*SecretSpec) Kind() string { return KindSecret }

func (s *SecretSpec) setDefaults() {}

func (s *SecretSpec) validate() error { return validateFileNames("spec.values", s.Values) }

// validateFileNames checks keys that become file names in a mount.
func validateFileNames(field string, m map[string]string) error {
	if len(m) == 0 {
		return fmt.Errorf("%s must not be empty", field)
	}
	var errs []error
	for k := range m {
		if k == "" || k == "." || k == ".." || len(k) > 255 || strings.ContainsAny(k, `/\`) || strings.ContainsFunc(k, unicode.IsControl) {
			errs = append(errs, fmt.Errorf("%s: %q is not a valid file name", field, k))
		}
	}
	return errors.Join(errs...)
}
