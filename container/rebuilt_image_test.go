package container

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestARebuiltImageIsSeenAtOnce: the same name is another image after a rebuild, and both readers say so.
func TestARebuiltImageIsSeenAtOnce(t *testing.T) {
	if _, err := exec.LookPath("podman"); err != nil {
		t.Skip("this host has no podman: ", err)
	}
	// An image store of the test's own.
	dir := t.TempDir()
	conf := filepath.Join(dir, "storage.conf")
	text := "[storage]\ndriver = \"vfs\"\ngraphroot = \"" + dir + "/graph\"\nrunroot = \"" + dir + "/run\"\n"
	if err := os.WriteFile(conf, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CONTAINERS_STORAGE_CONF", conf)
	const name = "localhost/rebuilt:tag"
	for _, version := range []string{"1", "2"} {
		build := exec.Command("podman", "build", "--quiet", "--tag", name, "--label", "version="+version, "--file", "-", dir)
		build.Stdin = strings.NewReader("FROM scratch\nENV version=" + version + "\n")
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		labels, err := InspectImageLabels("podman", name)
		if err != nil || labels["version"] != version {
			t.Errorf("InspectImageLabels after the build of version %s: %v, %v", version, labels, err)
		}
		images, err := ListLocalImages("podman")
		seen := ""
		for _, image := range images {
			if len(image.Names) == 1 && image.Names[0] == name {
				seen = image.Labels["version"]
			}
		}
		if err != nil || seen != version {
			t.Errorf("ListLocalImages after the build of version %s: %+v, %v", version, images, err)
		}
	}
}
