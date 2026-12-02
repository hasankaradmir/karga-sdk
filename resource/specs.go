package resource

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// WorkloadSpec runs one container. Replicas are intentionally unsupported.
type WorkloadSpec struct {
	Image         string `json:"image"`
	RestartPolicy string `json:"restartPolicy,omitempty"`
	// PullPolicy is always, if-not-present (default) or never.
	PullPolicy  string            `json:"pullPolicy,omitempty"`
	Command     []string          `json:"command,omitempty"`
	Args        []string          `json:"args,omitempty"`
	Environment map[string]string `json:"environment,omitempty"`
	// EnvironmentFrom sets variables to values of the release's Secrets. karga stores only the
	// reference; changing the Secret recreates the container.
	EnvironmentFrom []EnvFrom `json:"environmentFrom,omitempty"`
	Ports           []Port    `json:"ports,omitempty"`
	// Networks lists Network resources the workload joins.
	Networks    []string     `json:"networks,omitempty"`
	Mounts      []Mount      `json:"mounts,omitempty"`
	HealthCheck *HealthCheck `json:"healthCheck,omitempty"`
	Resources   *Resources   `json:"resources,omitempty"`
	// Logging rotates the container's log so it cannot fill the disk.
	Logging *Logging `json:"logging,omitempty"`
	// Security hardens the container; no-new-privileges is on unless turned off.
	Security *Security `json:"security,omitempty"`
	// UpdateStrategy controls how an upgrade replaces the container. It changes deploy behaviour
	// only, so it is not part of the workload's digest.
	UpdateStrategy *UpdateStrategy `json:"updateStrategy,omitempty"`
	// DependsOn names Services of the release this workload needs: it is started only once their
	// workloads are ready and the release proxy routes to them.
	DependsOn []string `json:"dependsOn,omitempty"`
	// StopTimeout is how long the container gets to shut down after SIGTERM before it is killed
	// (default DefaultStopTimeout). Not written as a default, so adding it to karga recreated nothing.
	StopTimeout string `json:"stopTimeout,omitempty"`
}

// EnvFrom sets variable Name to the value of Key in Secret.
type EnvFrom struct {
	Name   string `json:"name"`
	Secret string `json:"secret"`
	Key    string `json:"key"`
}

// Strategy is how an upgrade replaces a workload's container.
type Strategy string

// Update strategies.
const (
	StrategyRecreate Strategy = "recreate"
	StrategyReplace  Strategy = "replace"
)

// ValidateStrategy checks a strategy that overrides every workload's updateStrategy: recreate,
// replace, or empty (each workload's own).
func ValidateStrategy(s Strategy) error {
	if s != "" && s != StrategyRecreate && s != StrategyReplace {
		return fmt.Errorf("strategy: %q must be %s or %s", s, StrategyRecreate, StrategyReplace)
	}
	return nil
}

// DefaultStopTimeout is how long a container gets to shut down when no stopTimeout is set.
const DefaultStopTimeout = 10 * time.Second

// MaxStopTimeout bounds stopTimeout.
const MaxStopTimeout = time.Hour

// StopGrace returns the stop timeout, with the default applied.
func (s *WorkloadSpec) StopGrace() time.Duration {
	if d, err := time.ParseDuration(s.StopTimeout); err == nil && d > 0 {
		return d
	}
	return DefaultStopTimeout
}

// DefaultDrainTimeout is how long the old container gets to stop gracefully after a replace.
const DefaultDrainTimeout = 10 * time.Second

// UpdateStrategy selects recreate (stop, then start) or replace (start, then stop).
type UpdateStrategy struct {
	Type Strategy `json:"type,omitempty"`
	// DrainTimeout is how long a replace waits for the old container's connections to finish
	// (behind karga's proxies) and then its graceful stop timeout.
	DrainTimeout string `json:"drainTimeout,omitempty"`
}

// Strategy returns the requested update strategy and drain timeout, with defaults applied.
func (s *WorkloadSpec) Strategy() (Strategy, time.Duration) {
	typ, drain := StrategyRecreate, DefaultDrainTimeout
	if u := s.UpdateStrategy; u != nil {
		if u.Type != "" {
			typ = u.Type
		}
		if d, err := time.ParseDuration(u.DrainTimeout); err == nil && d > 0 {
			drain = d
		}
	}
	return typ, drain
}

// Port declares a port the container listens on. It is reachable only through a Service; nothing
// is published on the host.
type Port struct {
	// Name is how a Service's targetPort refers to the port.
	Name          string `json:"name"`
	ContainerPort int    `json:"containerPort"`
	Protocol      string `json:"protocol,omitempty"`
}

// TargetPort returns the port a Service's targetPort refers to: the port called ref, or the port
// whose containerPort is the number in ref. (ServiceSpec.PortNamed finds a Service's port by name only.)
func (s *WorkloadSpec) TargetPort(ref string) (Port, bool) {
	for _, p := range s.Ports {
		if p.Name == ref || strconv.Itoa(p.ContainerPort) == ref {
			return p, true
		}
	}
	return Port{}, false
}

// Mount attaches exactly one of a Volume, Config or Secret at MountPath. Config and Secret are read-only.
type Mount struct {
	Volume    string `json:"volume,omitempty"`
	Config    string `json:"config,omitempty"`
	Secret    string `json:"secret,omitempty"`
	MountPath string `json:"mountPath"`
	// ReadOnly mounts a volume read-only. Config and Secret mounts are always read-only.
	ReadOnly bool `json:"readOnly,omitempty"`
}

// Target returns the kind and name of the mounted resource.
func (m Mount) Target() (kind Kind, name string) {
	switch {
	case m.Volume != "":
		return KindVolume, m.Volume
	case m.Config != "":
		return KindConfig, m.Config
	default:
		return KindSecret, m.Secret
	}
}

// HealthCheck probes the workload.
type HealthCheck struct {
	// Type is exec (Command runs inside the container), tcp (a connection to Port opens) or http
	// (GET Path on Port answers 2xx/3xx). tcp and http need no tool in the image: karga checks them.
	Type    string   `json:"type"`
	Command []string `json:"command,omitempty"`
	// Port defaults to the first tcp containerPort; Path to "/".
	Port     int    `json:"port,omitempty"`
	Path     string `json:"path,omitempty"`
	Interval string `json:"interval,omitempty"`
	Timeout  string `json:"timeout,omitempty"`
	Retries  int    `json:"retries,omitempty"`
	// StartPeriod is a grace period after start during which failed checks do not count.
	StartPeriod string `json:"startPeriod,omitempty"`
}

// Health check types.
const (
	HealthExec = "exec"
	HealthTCP  = "tcp"
	HealthHTTP = "http"
)

// Resources limits the workload.
type Resources struct {
	Memory Quantity `json:"memory,omitempty"`
	CPU    Quantity `json:"cpu,omitempty"`
	// Pids caps the number of processes (default DefaultPids; 0 removes the limit).
	Pids *int64 `json:"pids,omitempty"`
}

// imageRef matches [registry[:port]/]repository[:tag][@sha256:digest], lowercase repository paths
// as registries require.
var imageRef = regexp.MustCompile(`^(?:[a-zA-Z0-9.-]+(?::[0-9]+)?/)?[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*(?:/[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*)*(?::[A-Za-z0-9_][A-Za-z0-9_.-]{0,127})?(?:@sha256:[a-f0-9]{64})?$`)

// minMemory is the smallest memory limit Docker accepts.
const minMemory = 6 << 20

// DefaultCaps are the Linux capabilities a container has by default (Docker's set). capAdd may name
// them, typically after capDrop: [ALL]; karga-agent refuses other capabilities unless the host
// administrator allows them.
func DefaultCaps() []string {
	return []string{"AUDIT_WRITE", "CHOWN", "DAC_OVERRIDE", "FOWNER", "FSETID", "KILL", "MKNOD",
		"NET_BIND_SERVICE", "NET_RAW", "SETFCAP", "SETGID", "SETPCAP", "SETUID", "SYS_CHROOT"}
}

// Security restricts what the container's processes may do.
type Security struct {
	// NoNewPrivileges blocks gaining privileges through setuid binaries (default true).
	NoNewPrivileges *bool `json:"noNewPrivileges,omitempty"`
	// ReadOnlyRootFilesystem mounts the image read-only; /tmp stays writable (tmpfs).
	ReadOnlyRootFilesystem bool `json:"readOnlyRootFilesystem,omitempty"`
	// CapDrop and CapAdd change Linux capabilities, e.g. [ALL] and [NET_BIND_SERVICE]. capAdd beyond
	// DefaultCaps needs the host administrator's permission.
	CapDrop []string `json:"capDrop,omitempty"`
	CapAdd  []string `json:"capAdd,omitempty"`
	// User runs the process as "uid[:gid]" or a user of the image instead of its default.
	User string `json:"user,omitempty"`
}

var (
	capability = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
	userSpec   = regexp.MustCompile(`^[A-Za-z0-9_.-]+(:[A-Za-z0-9_.-]+)?$`)
)

// Logging is the container log rotation: at most MaxFiles files of MaxSize (e.g. 10m).
type Logging struct {
	MaxSize  string `json:"maxSize,omitempty"`
	MaxFiles int    `json:"maxFiles,omitempty"`
}

// Default log rotation: at most 30MB per container.
const (
	DefaultLogMaxSize  = "10m"
	DefaultLogMaxFiles = 3
)

var logSize = regexp.MustCompile(`^[1-9][0-9]*[kmg]$`)

// DefaultPids keeps a fork bomb in one container from exhausting the host.
const DefaultPids int64 = 1024

// Quantity accepts both YAML numbers (cpu: 1) and strings (memory: 512Mi).
type Quantity string

// UnmarshalJSON implements json.Unmarshaler.
func (q *Quantity) UnmarshalJSON(b []byte) error {
	var n json.Number
	if err := json.Unmarshal(b, &n); err == nil {
		*q = Quantity(n.String())
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return fmt.Errorf("quantity must be a number or string, got %s", b)
	}
	*q = Quantity(s)
	return nil
}

// RestartPolicies returns a Workload's restart policies, Protocols its ports' protocols. karga-agent
// checks the runtime requests it makes against the same sets. Each call returns a new slice.
func RestartPolicies() []string { return []string{"always", "on-failure", "unless-stopped", "never"} }

// Protocols returns the protocols a port may use (see RestartPolicies).
func Protocols() []string { return []string{"tcp", "udp"} }

var pullPolicies = []string{"always", "if-not-present", "never"}

// ValidPort reports whether n is a TCP or UDP port number (1-65535).
func ValidPort(n int) bool { return n >= 1 && n <= 65535 }

var routeHost = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*$`)

// Kind implements Spec.
func (*WorkloadSpec) Kind() Kind { return KindWorkload }

func (s *WorkloadSpec) setDefaults() {
	if s.RestartPolicy == "" {
		s.RestartPolicy = "always"
	}
	if s.PullPolicy == "" {
		s.PullPolicy = "if-not-present"
	}
	if s.Resources == nil {
		s.Resources = &Resources{}
	}
	s.Resources.setDefaults()
	if hc := s.HealthCheck; hc != nil {
		hc.setDefaults(s.Ports)
	}
	if s.Security == nil {
		s.Security = &Security{}
	}
	s.Security.setDefaults()
	if s.Logging == nil {
		s.Logging = &Logging{}
	}
	s.Logging.setDefaults()
	for i := range s.Ports {
		if s.Ports[i].Protocol == "" {
			s.Ports[i].Protocol = "tcp"
		}
	}
}

// setDefaults limits processes to DefaultPids unless set.
func (r *Resources) setDefaults() {
	if r.Pids == nil {
		p := DefaultPids
		r.Pids = &p
	}
}

// setDefaults gives a tcp or http check the first tcp port of ports unless it names one, and an
// http check the path "/". It runs before the ports' protocol default, so "" counts as tcp.
func (hc *HealthCheck) setDefaults(ports []Port) {
	if hc.Type != HealthTCP && hc.Type != HealthHTTP {
		return
	}
	if hc.Port == 0 {
		hc.Port = firstTCPPort(ports)
	}
	if hc.Type == HealthHTTP && hc.Path == "" {
		hc.Path = "/"
	}
}

// firstTCPPort is the container port of the first tcp port of ports, 0 if none.
func firstTCPPort(ports []Port) int {
	for _, p := range ports {
		if p.Protocol == "tcp" || p.Protocol == "" {
			return p.ContainerPort
		}
	}
	return 0
}

// setDefaults turns no-new-privileges on unless set, and writes capabilities as Docker names them:
// upper case, without CAP_.
func (sec *Security) setDefaults() {
	if sec.NoNewPrivileges == nil {
		on := true
		sec.NoNewPrivileges = &on
	}
	for _, caps := range [][]string{sec.CapDrop, sec.CapAdd} {
		for i, c := range caps {
			caps[i] = strings.TrimPrefix(strings.ToUpper(c), "CAP_")
		}
	}
}

// setDefaults rotates logs at DefaultLogMaxSize, keeping DefaultLogMaxFiles, unless set.
func (l *Logging) setDefaults() {
	if l.MaxSize == "" {
		l.MaxSize = DefaultLogMaxSize
	}
	if l.MaxFiles == 0 {
		l.MaxFiles = DefaultLogMaxFiles
	}
}

func (s *WorkloadSpec) validate() error {
	return errors.Join(s.validateImage(), s.validateEnvironment(), s.validatePorts(), s.validateMounts(), s.validateDependsOn(),
		s.validateStopTimeout(), s.UpdateStrategy.validate(), s.HealthCheck.validate(s.Ports), s.Resources.validate(),
		s.Security.validate(), s.Logging.validate())
}

func (s *WorkloadSpec) validateImage() error {
	var errs []error
	switch {
	case s.Image == "":
		errs = append(errs, errors.New("spec.image is required"))
	case !imageRef.MatchString(s.Image):
		errs = append(errs, fmt.Errorf("spec.image: %q is not an image reference ([registry/]repository[:tag][@sha256:digest])", s.Image))
	}
	if !slices.Contains(RestartPolicies(), s.RestartPolicy) {
		errs = append(errs, fmt.Errorf("spec.restartPolicy: %q must be one of always, on-failure, unless-stopped, never", s.RestartPolicy))
	}
	if !slices.Contains(pullPolicies, s.PullPolicy) {
		errs = append(errs, fmt.Errorf("spec.pullPolicy: %q must be one of always, if-not-present, never", s.PullPolicy))
	}
	return errors.Join(errs...)
}

func (s *WorkloadSpec) validateEnvironment() error {
	var errs []error
	for k := range s.Environment {
		if !validEnvName(k) {
			errs = append(errs, fmt.Errorf("spec.environment: invalid variable name %q", k))
		}
	}
	fromNames := map[string]bool{}
	for i, e := range s.EnvironmentFrom {
		at := fmt.Sprintf("spec.environmentFrom[%d]", i)
		switch _, inEnv := s.Environment[e.Name]; {
		case !validEnvName(e.Name):
			errs = append(errs, fmt.Errorf("%s.name: invalid variable name %q", at, e.Name))
		case inEnv || fromNames[e.Name]:
			errs = append(errs, fmt.Errorf("%s.name: %q is set twice", at, e.Name))
		}
		fromNames[e.Name] = true
		if e.Secret == "" || e.Key == "" {
			errs = append(errs, fmt.Errorf("%s: secret and key are required", at))
		}
	}
	return errors.Join(errs...)
}

func (s *WorkloadSpec) validatePorts() error {
	var errs []error
	names := map[string]bool{}
	for i, p := range s.Ports {
		if !IsDNSLabel(p.Name) {
			errs = append(errs, fmt.Errorf("spec.ports[%d].name: %q must be a DNS label (a Service refers to the port by it)", i, p.Name))
		}
		if names[p.Name] {
			errs = append(errs, fmt.Errorf("spec.ports[%d].name: %q is used twice", i, p.Name))
		}
		names[p.Name] = true
		if !ValidPort(p.ContainerPort) {
			errs = append(errs, fmt.Errorf("spec.ports[%d].containerPort: %d out of range 1-65535", i, p.ContainerPort))
		}
		if !slices.Contains(Protocols(), p.Protocol) {
			errs = append(errs, fmt.Errorf("spec.ports[%d].protocol: %q must be tcp or udp", i, p.Protocol))
		}
	}
	return errors.Join(errs...)
}

func (s *WorkloadSpec) validateMounts() error {
	var errs []error
	for i, m := range s.Mounts {
		if !oneTarget(m) {
			errs = append(errs, fmt.Errorf("spec.mounts[%d]: exactly one of volume, config or secret is required", i))
		}
		if !path.IsAbs(m.MountPath) {
			errs = append(errs, fmt.Errorf("spec.mounts[%d].mountPath: %q must be an absolute path", i, m.MountPath))
		}
		errs = append(errs, mountOverlaps(i, m, s.Mounts[:i])...)
	}
	return errors.Join(errs...)
}

// oneTarget reports whether m mounts exactly one of a volume, a config or a secret.
func oneTarget(m Mount) bool {
	set := 0
	for _, v := range []string{m.Volume, m.Config, m.Secret} {
		if v != "" {
			set++
		}
	}
	return set == 1
}

// mountOverlaps refuses mount i (m) where it overlaps one of the mounts before it.
func mountOverlaps(i int, m Mount, before []Mount) []error {
	var errs []error
	for j, o := range before {
		a, b := path.Clean(o.MountPath), path.Clean(m.MountPath)
		if a == b || strings.HasPrefix(b, a+"/") || strings.HasPrefix(a, b+"/") || a == "/" || b == "/" {
			errs = append(errs, fmt.Errorf("spec.mounts[%d].mountPath: %q overlaps spec.mounts[%d] (%q)", i, m.MountPath, j, o.MountPath))
		}
	}
	return errs
}

func (s *WorkloadSpec) validateDependsOn() error {
	var errs []error
	for i, d := range s.DependsOn {
		if !IsDNSLabel(d) {
			errs = append(errs, fmt.Errorf("spec.dependsOn[%d]: %q must name a Service", i, d))
		}
		if slices.Contains(s.DependsOn[:i], d) {
			errs = append(errs, fmt.Errorf("spec.dependsOn[%d]: %q is listed twice", i, d))
		}
	}
	return errors.Join(errs...)
}

func (s *WorkloadSpec) validateStopTimeout() error {
	if s.StopTimeout == "" {
		return nil
	}
	if d, err := time.ParseDuration(s.StopTimeout); err != nil || d < time.Second || d > MaxStopTimeout {
		return fmt.Errorf("spec.stopTimeout: %q must be a duration from 1s to %s", s.StopTimeout, MaxStopTimeout)
	}
	return nil
}

func (u *UpdateStrategy) validate() error {
	if u == nil {
		return nil
	}
	var errs []error
	if u.Type != "" && u.Type != StrategyRecreate && u.Type != StrategyReplace {
		errs = append(errs, fmt.Errorf("spec.updateStrategy.type: %q must be recreate or replace", u.Type))
	}
	if u.DrainTimeout != "" {
		if d, err := time.ParseDuration(u.DrainTimeout); err != nil || d <= 0 {
			errs = append(errs, fmt.Errorf("spec.updateStrategy.drainTimeout: %q is not a positive duration", u.DrainTimeout))
		}
	}
	return errors.Join(errs...)
}

// validate checks the health check of a workload with ports.
func (hc *HealthCheck) validate(ports []Port) error {
	if hc == nil {
		return nil
	}
	errs := hc.typeErrs(ports)
	errs = append(errs, hc.durationErrs()...)
	if hc.Retries < 0 {
		errs = append(errs, errors.New("spec.healthCheck.retries must not be negative"))
	}
	return errors.Join(errs...)
}

// typeErrs checks what hc's type needs: a command for exec; a tcp port of the workload (ports), and
// for http a path, for tcp and http.
func (hc *HealthCheck) typeErrs(ports []Port) []error {
	var errs []error
	switch hc.Type {
	case HealthExec:
		if len(hc.Command) == 0 {
			errs = append(errs, errors.New("spec.healthCheck.command is required"))
		}
	case HealthTCP, HealthHTTP:
		if len(hc.Command) > 0 {
			errs = append(errs, fmt.Errorf("spec.healthCheck.command: not used by type %s", hc.Type))
		}
		if !slices.ContainsFunc(ports, func(p Port) bool { return p.ContainerPort == hc.Port && p.Protocol == "tcp" }) {
			errs = append(errs, fmt.Errorf("spec.healthCheck.port: %d is not a tcp containerPort of the workload", hc.Port))
		}
		if hc.Type == HealthHTTP && !strings.HasPrefix(hc.Path, "/") {
			errs = append(errs, fmt.Errorf("spec.healthCheck.path: %q must start with /", hc.Path))
		}
	default:
		errs = append(errs, fmt.Errorf("spec.healthCheck.type: %q is not supported (want exec, tcp or http)", hc.Type))
	}
	return errs
}

// durationErrs refuses durations of hc that are set but not positive.
func (hc *HealthCheck) durationErrs() []error {
	var errs []error
	for name, d := range map[string]string{"interval": hc.Interval, "timeout": hc.Timeout, "startPeriod": hc.StartPeriod} {
		if d == "" {
			continue
		}
		if v, err := time.ParseDuration(d); err != nil || v <= 0 {
			errs = append(errs, fmt.Errorf("spec.healthCheck.%s: %q is not a positive duration", name, d))
		}
	}
	return errs
}

func (r *Resources) validate() error {
	if r == nil {
		return nil
	}
	var errs []error
	if r.Memory != "" {
		if n, err := ParseMemory(string(r.Memory)); err != nil {
			errs = append(errs, fmt.Errorf("spec.resources.memory: %w", err))
		} else if n < minMemory {
			errs = append(errs, fmt.Errorf("spec.resources.memory: %q is below Docker's minimum of 6Mi", r.Memory))
		}
	}
	if r.CPU != "" {
		if _, err := ParseCPU(string(r.CPU)); err != nil {
			errs = append(errs, fmt.Errorf("spec.resources.cpu: %w", err))
		}
	}
	if r.Pids != nil && *r.Pids < 0 {
		errs = append(errs, fmt.Errorf("spec.resources.pids: %d must be 0 (no limit) or positive", *r.Pids))
	}
	return errors.Join(errs...)
}

func (sec *Security) validate() error {
	if sec == nil {
		return nil
	}
	var errs []error
	for field, caps := range map[string][]string{"capDrop": sec.CapDrop, "capAdd": sec.CapAdd} {
		for _, c := range caps {
			if !capability.MatchString(c) {
				errs = append(errs, fmt.Errorf("spec.security.%s: %q is not a capability name", field, c))
			}
		}
	}
	if sec.User != "" && !userSpec.MatchString(sec.User) {
		errs = append(errs, fmt.Errorf("spec.security.user: %q must be uid[:gid] or a user name", sec.User))
	}
	return errors.Join(errs...)
}

func (l *Logging) validate() error {
	if l == nil {
		return nil
	}
	var errs []error
	if !logSize.MatchString(l.MaxSize) {
		errs = append(errs, fmt.Errorf("spec.logging.maxSize: %q must be a size like 10m (k, m or g)", l.MaxSize))
	}
	if l.MaxFiles < 1 {
		errs = append(errs, fmt.Errorf("spec.logging.maxFiles: %d must be at least 1", l.MaxFiles))
	}
	return errors.Join(errs...)
}

// validEnvName reports whether name can be a variable of a container's environment: not empty,
// without "=", NUL or other control characters, at most 1024 bytes.
func validEnvName(name string) bool {
	return name != "" && len(name) <= 1024 && !strings.ContainsFunc(name, func(r rune) bool { return r == '=' || unicode.IsControl(r) })
}
