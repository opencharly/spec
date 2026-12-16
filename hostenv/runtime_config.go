package hostenv

// runtime_config.go — the user-level runtime configuration subsystem (RELOCATED from sdk/kit,
// #55 host-env fabric extraction). Resolving which container engine / run-mode / storage paths to
// use from env > config-file > defaults is a HOST-ENVIRONMENT primitive a plugin cannot hold, so
// it homes in spec/hostenv (the existing host-probe slice), carrying go.yaml.in/yaml/v4 + os/exec in
// this slice. sdk/kit re-exports the types + funcs so the ~23 kit.ResolveRuntime / kit.RuntimeConfig
// / … call sites are untouched. The two test-injection SEAM vars (RuntimeConfigPath /
// SystemdUserRuntimeDir) live HERE ONLY — a live var that callers reassign cannot be value-copied
// across the module boundary, so every reader/writer references hostenv.RuntimeConfigPath directly
// (kit does NOT re-export them).

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/opencharly/spec/container"
	"github.com/opencharly/spec/storeroot"
	"go.yaml.in/yaml/v4"
)

var configPermWarningOnce sync.Once

// RuntimeConfig represents the user-level runtime configuration ($XDG_CONFIG_HOME/charly/config.yml)
type RuntimeConfig struct {
	Engine                 EngineConfig      `yaml:"engine" json:"engine"`
	RunMode                string            `yaml:"run_mode,omitempty" json:"run_mode,omitempty"`
	AutoEnable             *bool             `yaml:"auto_enable,omitempty" json:"auto_enable,omitempty"`
	BindAddress            string            `yaml:"bind_address,omitempty" json:"bind_address,omitempty"`
	EncryptedStoragePath   string            `yaml:"encrypted_storage_path,omitempty" json:"encrypted_storage_path,omitempty"`
	VolumesPath            string            `yaml:"volumes_path,omitempty" json:"volumes_path,omitempty"`
	SecretBackend          string            `yaml:"secret_backend,omitempty" json:"secret_backend,omitempty"`       // "auto", "keyring", "config"
	ForwardGpgAgent        *bool             `yaml:"forward_gpg_agent,omitempty" json:"forward_gpg_agent,omitempty"` // Forward host GPG agent socket into containers (default: true)
	ForwardSSHAgent        *bool             `yaml:"forward_ssh_agent,omitempty" json:"forward_ssh_agent,omitempty"` // Forward host SSH agent socket into containers (default: true)
	Vm                     RuntimeVmConfig   `yaml:"vm,omitempty" json:"vm,omitempty"`
	Containerd             ContainerdConfig  `yaml:"containerd,omitempty" json:"containerd,omitempty"`
	VncPasswords           map[string]string `yaml:"vnc_passwords,omitempty" json:"vnc_passwords,omitempty"`                       // VNC passwords keyed by image[-instance]
	KeyringKeys            []string          `yaml:"keyring_keys,omitempty" json:"keyring_keys,omitempty"`                         // Shadow index: names of keys stored in keyring (no values)
	KeyringCollectionLabel string            `yaml:"keyring_collection_label,omitempty" json:"keyring_collection_label,omitempty"` // Preferred Secret Service collection label; empty means use default alias then iterate.
	// HostAliases maps short names (e.g. "o") to SSH targets (e.g.
	// "user@o.example.org"). Consulted by charly's --host flag when
	// re-execing commands on remote machines. Set via
	// `charly settings set hosts.<alias> <ssh-target>`.
	HostAliases map[string]string `yaml:"host_aliases,omitempty" json:"host_aliases,omitempty"`
}

// RuntimeVmConfig holds user-level VM defaults
type RuntimeVmConfig struct {
	Backend   string `yaml:"backend,omitempty" json:"backend,omitempty"`     // "auto", "libvirt", "qemu"
	DiskSize  string `yaml:"disk_size,omitempty" json:"disk_size,omitempty"` // default disk size
	RootSize  string `yaml:"root_size,omitempty" json:"root_size,omitempty"` // root partition size
	Ram       string `yaml:"ram,omitempty" json:"ram,omitempty"`             // default RAM
	Cpus      int    `yaml:"cpus,omitempty" json:"cpus,omitempty"`           // default CPU count
	Rootfs    string `yaml:"rootfs,omitempty" json:"rootfs,omitempty"`       // root filesystem type
	Transport string `yaml:"transport,omitempty" json:"transport,omitempty"` // image transport (registry, containers-storage)
	// ImageDir is the root directory for built VM disk images (the per-VM
	// base disks `charly vm build` writes and every deployed overlay backs
	// onto). A relative value is resolved against the working project; an
	// absolute value pins it globally. Default "image".
	ImageDir string `yaml:"image_dir,omitempty" json:"image_dir,omitempty"`
}

// ContainerdConfig holds the containerd-engine settings that are not per-engine
// capability facts: the namespace a deploy's images and containers live in.
// The default resolution is deploy > this setting > the engine capability's
// `namespace` fact (containerd: "default"); there is no env mirror.
type ContainerdConfig struct {
	Namespace string `yaml:"namespace,omitempty" json:"namespace,omitempty"`
}

// EngineConfig specifies which container engine to use AS A RUNTIME.
//
// There is no `build:` here. The image BUILDER is not an engine and is not selectable:
// BuildKit is the one builder, so a `build:` key would be a selector with a single legal
// value. The retired key is inert on load — RuntimeConfig is parsed with a plain
// yaml.Unmarshal (no closed gate), so an existing `engine.build:` in
// $XDG_CONFIG_HOME/charly/config.yml is silently ignored rather than a load failure. See
// opencharly/opencharly AGENTS.md "Hard Cutover by Default" and the BuildKit adoption
// record for why no migration entry is owed for it (the migration table reshapes
// charly.yml and the per-host overlay, never this runtime settings file).
type EngineConfig struct {
	Run     string `yaml:"run,omitempty" json:"run,omitempty"`
	Rootful string `yaml:"rootful,omitempty" json:"rootful,omitempty"` // "auto", "machine", "sudo", "native"
}

// ResolvedRuntime holds the fully resolved runtime configuration
type ResolvedRuntime struct {
	RunEngine            string // a member of spec.EngineNames (podman/docker/containerd)
	Rootful              string // "auto", "machine", "sudo", "native"
	RunMode              string // a member of spec.EngineRunModes (quadlet/systemd-unit/direct)
	AutoEnable           bool   // auto-enable quadlet on first start
	BindAddress          string // "127.0.0.1" or "0.0.0.0"
	EncryptedStoragePath string // path for gocryptfs encrypted storage
	VolumesPath          string // base path for bind mount volume data
	ForwardGpgAgent      bool   // forward host GPG agent socket into containers
	ForwardSSHAgent      bool   // forward host SSH agent socket into containers
	VmBackend            string // "auto", "libvirt", or "qemu"
	Namespace            string // containerd namespace: settings value, else the engine capability's namespace fact
}

// RuntimeConfigPath returns the path to the user's runtime config file. A test-injection SEAM var
// (tests redirect it to a t.TempDir()); it lives here ONLY and every reader/writer references it
// directly — kit does NOT re-export it (a value-copy alias would break write-through).
var RuntimeConfigPath = defaultRuntimeConfigPath

func defaultRuntimeConfigPath() (string, error) {
	configDir, err := storeroot.Dir(storeroot.RootConfig)
	if err != nil {
		return "", fmt.Errorf("determining config directory: %w", err)
	}
	return filepath.Join(configDir, "config.yml"), nil
}

// LoadRuntimeConfig reads the runtime config file. Returns zero-value config if missing.
func LoadRuntimeConfig() (*RuntimeConfig, error) {
	path, err := RuntimeConfigPath()
	if err != nil {
		return &RuntimeConfig{}, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &RuntimeConfig{}, nil
		}
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}

	// Warn once per session if config file has overly permissive permissions
	if info, statErr := os.Stat(path); statErr == nil {
		perm := info.Mode().Perm()
		if perm&0077 != 0 {
			configPermWarningOnce.Do(func() {
				fmt.Fprintf(os.Stderr, "WARNING: %s has permissions %04o (accessible by other users).\n", path, perm)
				fmt.Fprintf(os.Stderr, "This file may contain plaintext credentials.\n")
				fmt.Fprintf(os.Stderr, "Run: chmod 600 %s\n", path)
			})
		}
	}

	var cfg RuntimeConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", path, err)
	}

	return &cfg, nil
}

// SaveRuntimeConfig writes the runtime config file, creating directories as needed.
func SaveRuntimeConfig(cfg *RuntimeConfig) error {
	path, err := RuntimeConfigPath()
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("creating config directory: %w", err)
	}

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("marshaling config: %w", err)
	}

	return os.WriteFile(path, data, 0600)
}

// ResolveRuntime resolves the runtime configuration: env vars > config file > defaults.
func ResolveRuntime() (*ResolvedRuntime, error) {
	cfg, err := LoadRuntimeConfig()
	if err != nil {
		return nil, err
	}

	rt := &ResolvedRuntime{
		RunEngine:            ResolveValue(os.Getenv("CHARLY_RUN_ENGINE"), cfg.Engine.Run, "auto"),
		Rootful:              ResolveValue(os.Getenv("CHARLY_ENGINE_ROOTFUL"), cfg.Engine.Rootful, "auto"),
		RunMode:              ResolveValue(os.Getenv("CHARLY_RUN_MODE"), cfg.RunMode, "auto"),
		AutoEnable:           ResolveAutoEnable(os.Getenv("CHARLY_AUTO_ENABLE"), cfg.AutoEnable),
		BindAddress:          ResolveValue(os.Getenv("CHARLY_BIND_ADDRESS"), cfg.BindAddress, "127.0.0.1"),
		EncryptedStoragePath: ResolveEncryptedStoragePath(os.Getenv("CHARLY_ENCRYPTED_STORAGE_PATH"), cfg.EncryptedStoragePath),
		VolumesPath:          ResolveVolumesPath(os.Getenv("CHARLY_VOLUMES_PATH"), cfg.VolumesPath),
		ForwardGpgAgent:      ResolveAutoEnable(os.Getenv("CHARLY_FORWARD_GPG_AGENT"), cfg.ForwardGpgAgent),
		ForwardSSHAgent:      ResolveAutoEnable(os.Getenv("CHARLY_FORWARD_SSH_AGENT"), cfg.ForwardSSHAgent),
		VmBackend:            ResolveValue(os.Getenv("CHARLY_VM_BACKEND"), cfg.Vm.Backend, "auto"),
	}

	// Auto-detect the RUN engine. The build engine is NOT resolved here: the builder is
	// BuildKit and is not an engine word, so there is nothing to select or detect.
	var detectErr error
	if rt.RunEngine == "auto" {
		rt.RunEngine, detectErr = container.DetectEngine()
		if detectErr != nil {
			return nil, fmt.Errorf("engine.run: %w", detectErr)
		}
	}

	// Namespace: the settings value, else the resolved engine's capability
	// namespace fact. containerd's row carries "default"; an engine with no
	// namespace concept leaves it empty (the field is unused for that engine).
	// There is no env mirror — the plan's precedence is deploy > config > default.
	rt.Namespace = cfg.Containerd.Namespace
	if rt.Namespace == "" {
		if capability, ok := container.EngineCapabilityFor(rt.RunEngine); ok {
			rt.Namespace = capability.Namespace
		}
	}

	// Auto-detect run mode: default to quadlet when podman + systemd are present
	if rt.RunMode == "auto" {
		rt.RunMode = DetectRunMode(rt.RunEngine)
	}

	if err := ValidateEngine(rt.RunEngine, "engine.run"); err != nil {
		return nil, err
	}
	if err := ValidateRunMode(rt.RunMode); err != nil {
		return nil, err
	}
	if err := ValidateBindAddress(rt.BindAddress); err != nil {
		return nil, err
	}

	// Warn when an EXPLICIT run_mode names a unit mode the resolved engine does
	// not offer. One capability-driven check — no literal engine or mode words.
	if msg := runModeMismatchWarning(rt.RunEngine, rt.RunMode); msg != "" {
		fmt.Fprint(os.Stderr, msg)
	}

	return rt, nil
}

// runModeMismatchWarning returns the warn-or-empty message for a resolved
// engine/run-mode pair, or "" when they agree (or when the mode is not a unit
// mode at all). It is the ONE place the "does this engine offer this unit mode"
// question is answered, and it is a pure function so the branch is testable
// without spawning a process or stubbing stderr.
//
// `direct` is the host-degraded fallback: an engine that offers a unit mode but
// resolved to `direct` (no systemd-user session) is NOT a mismatch, because
// DetectRunMode deliberately degrades there. Only an EXPLICIT unit mode the
// engine cannot produce is a warning.
func runModeMismatchWarning(runEngine, runMode string) string {
	if !container.IsUnitRunMode(runMode) {
		return ""
	}
	cap, ok := container.EngineCapabilityFor(runEngine)
	if ok && string(cap.RunMode) == runMode {
		return ""
	}
	offered := "no unit mode"
	if ok {
		offered = string(cap.RunMode)
	}
	return fmt.Sprintf("Warning: run_mode=%s is not offered by engine.run=%s (it offers %s)\n",
		runMode, runEngine, offered)
}

// ResolveValue returns the first non-empty value from the chain.
func ResolveValue(envVal, cfgVal, defaultVal string) string {
	if envVal != "" {
		return envVal
	}
	if cfgVal != "" {
		return cfgVal
	}
	return defaultVal
}

func ValidateEngine(value, field string) error {
	// The engine vocabulary is CUE-owned (spec.EngineNames via container); a
	// literal list here would be a second source that drifts.
	if !container.IsEngineName(value) {
		return container.EngineValidationError(field, value)
	}
	return nil
}

func ValidateRunMode(value string) error {
	// "auto" is the pre-resolution SELECTOR (ResolveRuntime replaces it with a
	// concrete mode via DetectRunMode before this validation runs); it is not a
	// member of the run-mode vocabulary. The concrete modes are CUE-owned
	// (spec.EngineRunModes via container) — a literal list here would drift.
	if value == "auto" {
		return nil
	}
	if !container.IsRunMode(value) {
		return fmt.Errorf("run_mode must be \"auto\" or one of %s, got %q", strings.Join(container.RunModes(), ", "), value)
	}
	return nil
}

// DetectRunMode returns the persistence/supervision mode for a run engine:
//
//   - podman  → "quadlet" when a functional systemd-user session is reachable,
//     otherwise "direct".
//   - containerd → "systemd-unit" when a functional systemd-user session is
//     reachable (containerd has no quadlet generator; charly emits a .service that
//     wraps the nerdctl CLI), otherwise "direct".
//   - anything else (docker) → "direct".
//
// The functional-systemd-user check (added 2026-04-27) catches nested
// environments — harness sandbox pods, supervisord-only containers, sysvinit hosts —
// that have the systemctl binary present but no running `systemd --user`
// session. Without this check, `charly deploy add <name> <ref>` would silently
// pick a unit mode, write the unit file, and fail at
// `systemctl --user daemon-reload` time. With the check, run_mode=direct
// is auto-selected on those hosts and `runConfigDirect()` (in
// config_image.go) emits a `podman run -d` invocation instead.
//
// The engine→mode mapping is DATA owned by spec/container (EngineRunModeFor);
// this function only decides whether the unit-capable mode is reachable on the
// host. A new engine therefore lands in one place.
func DetectRunMode(runEngine string) string {
	// The engine→mode mapping is DATA owned by spec/container (EngineRunModeFor,
	// from the CUE-owned capability table); this function only decides whether
	// the unit-capable mode is reachable on the host. Unit-capability itself is
	// a CUE-owned fact (container.IsUnitRunMode), and the non-unit fallback name
	// is derived (container.DirectRunMode), so this file holds no mode literal at
	// all — no {"quadlet","systemd-unit"} pair, no "direct".
	mode := container.EngineRunModeFor(runEngine)
	if !container.IsUnitRunMode(mode) {
		return container.DirectRunMode()
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		return container.DirectRunMode()
	}
	if !SystemdUserAvailable() {
		return container.DirectRunMode()
	}
	return mode
}

// SystemdUserRuntimeDir returns the path the directory check probes —
// `/run/user/<uid>/systemd`. Exposed as a package-level SEAM var so tests
// can redirect to a t.TempDir(). Lives here ONLY (kit does not re-export it).
var SystemdUserRuntimeDir = func() string {
	return filepath.Join("/run/user", strconv.Itoa(os.Geteuid()), "systemd")
}

// SystemdUserAvailable reports whether a functional `systemd --user`
// session is reachable for the current process. Both signals must hold:
//
//   - $XDG_RUNTIME_DIR is set (the bus address resolves against it)
//   - /run/user/<uid>/systemd exists as a directory (systemd-user has
//     populated its runtime dir, i.e. the user-instance has actually
//     started)
//
// Either alone is insufficient: $XDG_RUNTIME_DIR can be set in stale
// environments where systemd-user never came up, and the runtime dir
// can exist on systems where the env var got dropped (sudo without -E,
// container entrypoints).
func SystemdUserAvailable() bool {
	if os.Getenv("XDG_RUNTIME_DIR") == "" {
		return false
	}
	info, err := os.Stat(SystemdUserRuntimeDir())
	return err == nil && info.IsDir()
}

func ValidateBindAddress(value string) error {
	if value != "127.0.0.1" && value != "0.0.0.0" {
		return fmt.Errorf("bind_address must be \"127.0.0.1\" or \"0.0.0.0\", got %q", value)
	}
	return nil
}

func ResolveEncryptedStoragePath(envVal, cfgVal string) string {
	if envVal != "" {
		return ExpandHostHome(envVal)
	}
	if cfgVal != "" {
		return ExpandHostHome(cfgVal)
	}
	return dataSubdir("encrypted")
}

func ResolveVolumesPath(envVal, cfgVal string) string {
	if envVal != "" {
		return ExpandHostHome(envVal)
	}
	if cfgVal != "" {
		return ExpandHostHome(cfgVal)
	}
	return dataSubdir("volumes")
}

// dataSubdir is the default of a store under the data root (D-STORE-1): a subdirectory of
// storeroot.Dir(storeroot.RootData), so CHARLY_DATA_HOME moves it with charly's own tree. When
// the data root does not resolve to an absolute path it keeps the relative default under the
// home directory.
func dataSubdir(name string) string {
	root, err := storeroot.Dir(storeroot.RootData)
	if err != nil || !filepath.IsAbs(root) {
		return filepath.Join(".local", "share", "charly", name)
	}
	return filepath.Join(root, name)
}

// ExpandHostHome expands a host path a document writes (DESIGN D-STORE-13): `~`, `$HOME`/`${HOME}`,
// charly's own root tokens — `$CHARLY_CONFIG_HOME`, `$CHARLY_DATA_HOME`, `$CHARLY_STATE_HOME`,
// `$CHARLY_CACHE_HOME`, `$CHARLY_RUNTIME_DIR`, each the COMPLETE charly root `storeroot.Dir` resolves, so a
// `CHARLY_*_HOME` or `XDG_*` relocation moves the path with charly's own tree — and every XDG base
// directory variable (`$XDG_DATA_HOME`, `$XDG_CONFIG_HOME`, `$XDG_CACHE_HOME`, `$XDG_STATE_HOME`,
// `$XDG_RUNTIME_DIR`), for another application's directory. Both come from `spec/storeroot`, the ONE
// resolver in the module (D-STORE-1).
//
// A token matches only as a whole name — `${NAME}` anywhere, or `$NAME` followed by `/` or the end — so
// `$CHARLY_DATA_HOMEX` is left literal. A token whose root does not resolve to an absolute path is left
// literal too, so the caller rejects a relative path instead of writing one into a bind.
func ExpandHostHome(path string) string {
	home, err := os.UserHomeDir()
	if err == nil {
		if path == "~" {
			path = home
		} else if strings.HasPrefix(path, "~/") {
			path = home + path[1:]
		}
		path = expandToken(path, "HOME", home)
	}
	for _, t := range hostPathTokens() {
		if filepath.IsAbs(t.value) {
			path = expandToken(path, t.name, t.value)
		}
	}
	return path
}

// hostPathToken is one variable a host path may name, and the absolute directory it stands for.
type hostPathToken struct{ name, value string }

// hostPathTokens is the ONE table of root tokens D-STORE-13 admits. A root that fails to resolve
// yields an empty value, which ExpandHostHome leaves literal.
func hostPathTokens() []hostPathToken {
	bases, _ := storeroot.XDG()
	charly := func(r storeroot.Root) string {
		d, err := storeroot.Dir(r)
		if err != nil {
			return ""
		}
		return d
	}
	return []hostPathToken{
		{"CHARLY_CONFIG_HOME", charly(storeroot.RootConfig)},
		{"CHARLY_DATA_HOME", charly(storeroot.RootData)},
		{"CHARLY_STATE_HOME", charly(storeroot.RootState)},
		{"CHARLY_CACHE_HOME", charly(storeroot.RootCache)},
		{"CHARLY_RUNTIME_DIR", charly(storeroot.RootRuntime)},
		{"XDG_DATA_HOME", bases.Data},
		{"XDG_CONFIG_HOME", bases.Config},
		{"XDG_CACHE_HOME", bases.Cache},
		{"XDG_STATE_HOME", bases.State},
		{"XDG_RUNTIME_DIR", bases.Runtime},
	}
}

// expandToken replaces `${name}` anywhere, and `$name` where it ends the path or a `/` follows it.
func expandToken(path, name, value string) string {
	path = strings.ReplaceAll(path, "${"+name+"}", value)
	bare := "$" + name
	var b strings.Builder
	for {
		i := strings.Index(path, bare)
		if i < 0 {
			b.WriteString(path)
			return b.String()
		}
		end := i + len(bare)
		if end == len(path) || path[end] == '/' {
			b.WriteString(path[:i])
			b.WriteString(value)
		} else {
			b.WriteString(path[:end])
		}
		path = path[end:]
	}
}

func ResolveAutoEnable(envVal string, cfgVal *bool) bool {
	if envVal != "" {
		return envVal == "true" || envVal == "1"
	}
	if cfgVal != nil {
		return *cfgVal
	}
	return true
}
