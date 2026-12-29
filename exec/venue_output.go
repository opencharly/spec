package exec

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"sort"

	"github.com/opencharly/spec/spec"
)

// VenueFromOutput materializes the sdk executor for a resolved check venue (#VenueOutput,
// DESIGN D-VENUE-5): the live DeployExecutor a verb's Exec runs through for its venue output.
// It follows `via` for a nested venue (parent first, then the arm's jump) and refuses an
// access the venue's `access` list lacks, naming the venue (D-VENUE-2). An arm that runs no
// command through this executor is refused by name rather than emulated, and so is a namespace
// or a secret that nothing here can use.
func VenueFromOutput(v spec.VenueOutput) (spec.DeployExecutor, error) {
	if len(v) == 0 {
		return nil, fmt.Errorf("venue output: no venue")
	}
	arm, raw, err := venueArm(v)
	if err != nil {
		return nil, err
	}
	access, err := venueAccesses(v, arm)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(access, "exec") {
		return nil, fmt.Errorf("venue %s does not serve exec (serves %v)", arm, access)
	}
	var parent spec.DeployExecutor
	if viaRaw, ok := v["via"]; ok {
		via, ok := viaRaw.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("venue %s: via is %T, not a venue output", arm, viaRaw)
		}
		parent, err = VenueFromOutput(spec.VenueOutput(via))
		if err != nil {
			return nil, err
		}
	}
	switch arm {
	case "shell":
		if parent != nil {
			return parent, nil
		}
		return ShellExecutor{MachineVenue: true}, nil
	case "ssh":
		return venueSSH(raw, parent)
	case "container":
		return venueContainer(raw, parent)
	case "kvm", "kube", "script":
		return nil, fmt.Errorf("venue %s: this arm defines no exec executor", arm)
	default:
		return nil, fmt.Errorf("venue %s: unknown arm", arm)
	}
}

// venueArms are the arms of #VenueAlt; exactly one is present in a resolved venue output.
var venueArms = []string{"container", "ssh", "shell", "kvm", "kube", "script"}

func venueArm(v spec.VenueOutput) (string, any, error) {
	var found []string
	for _, arm := range venueArms {
		if _, ok := v[arm]; ok {
			found = append(found, arm)
		}
	}
	if len(found) != 1 {
		return "", nil, fmt.Errorf("venue output: want exactly one venue arm, found %v", found)
	}
	return found[0], v[found[0]], nil
}

func venueAccesses(v spec.VenueOutput, arm string) ([]string, error) {
	raw, ok := v["access"]
	if !ok {
		return nil, fmt.Errorf("venue %s: no access list", arm)
	}
	switch list := raw.(type) {
	case []string:
		return list, nil
	case []any:
		out := make([]string, 0, len(list))
		for _, item := range list {
			s, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("venue %s: access entry %v is %T, not a word", arm, item, item)
			}
			out = append(out, s)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("venue %s: access is %T, not a list", arm, raw)
	}
}

func venueSSH(raw any, parent spec.DeployExecutor) (spec.DeployExecutor, error) {
	fields, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("venue ssh: arm is %T, not an object", raw)
	}
	host, _ := fields["host"].(string)
	if host == "" {
		return nil, fmt.Errorf("venue ssh: host is missing")
	}
	if secret, ok := fields["secret"]; ok {
		return nil, fmt.Errorf("venue ssh: secret %v: this connection takes its key from the ssh agent and the ssh configuration alone", secret)
	}
	port := 22
	if p, ok := fields["port"]; ok {
		n, err := venuePort(p)
		if err != nil {
			return nil, fmt.Errorf("venue ssh: port: %w", err)
		}
		port = n
	}
	user, _ := fields["user"].(string)
	args, err := sshOptionArgs(fields["option"])
	if err != nil {
		return nil, err
	}
	if parent != nil {
		target := host
		if user != "" {
			target = user + "@" + target
		}
		target = fmt.Sprintf("%s:%d", target, port)
		return &NestedExecutor{
			Parent: parent,
			Jump:   NestedJump{Kind: JumpSSH, Target: target, ExtraArgs: args},
		}, nil
	}
	return &SSHExecutor{User: user, Host: host, Port: port, Args: args}, nil
}

// sshOptionArgs renders a venue's `option` entries as ssh client options: one `-o
// <keyword>=<value>` pair each, in keyword order (D-VENUE-4).
func sshOptionArgs(raw any) ([]string, error) {
	if raw == nil {
		return nil, nil
	}
	opts := map[string]string{}
	switch m := raw.(type) {
	case map[string]any:
		for k, v := range m {
			s, ok := v.(string)
			if !ok {
				return nil, fmt.Errorf("venue ssh: option %q is %T, not text", k, v)
			}
			opts[k] = s
		}
	case map[string]string:
		maps.Copy(opts, m)
	default:
		return nil, fmt.Errorf("venue ssh: option is %T, not a map", raw)
	}
	if len(opts) == 0 {
		return nil, nil
	}
	keys := make([]string, 0, len(opts))
	for k := range opts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	args := make([]string, 0, len(keys)*2)
	for _, k := range keys {
		args = append(args, "-o", k+"="+opts[k])
	}
	return args, nil
}

func venueContainer(raw any, parent spec.DeployExecutor) (spec.DeployExecutor, error) {
	fields, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("venue container: arm is %T, not an object", raw)
	}
	driver, _ := fields["driver"].(string)
	name, _ := fields["name"].(string)
	if driver == "" {
		return nil, fmt.Errorf("venue container: driver is missing")
	}
	if name == "" {
		return nil, fmt.Errorf("venue container: name is missing")
	}
	jump := NestedJump{Kind: JumpContainerExec, Engine: driver, Target: name}
	namespace, _ := fields["namespace"].(string)
	switch namespace = cmp.Or(namespace, "default"); {
	case driver == "containerd":
		jump.Namespace = namespace
	case namespace != "default":
		return nil, fmt.Errorf("venue container: namespace %s: the engine %s has none", namespace, driver)
	}
	if parent == nil {
		parent = ShellExecutor{}
	}
	return newContainerVenue(parent, jump), nil
}

func venuePort(raw any) (int, error) {
	switch n := raw.(type) {
	case int:
		return n, nil
	case int64:
		return int(n), nil
	case int32:
		return int(n), nil
	case uint64:
		return int(n), nil
	case float64:
		if n != float64(int(n)) {
			return 0, fmt.Errorf("not an integer: %v", n)
		}
		return int(n), nil
	case json.Number:
		i, err := n.Int64()
		if err != nil {
			return 0, err
		}
		return int(i), nil
	default:
		return 0, fmt.Errorf("not a number: %T", raw)
	}
}
