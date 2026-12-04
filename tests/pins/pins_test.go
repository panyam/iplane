// Package pins checks that every version pinned in pinned-versions.env is the
// version the stack actually runs.
//
// docker-compose.yaml reads each pin as ${VAR:-fallback}. With
// --env-file pinned-versions.env the pin wins; without it the fallback does.
// The fallback is easy to forget on a bump, and then a plain
// `docker compose up` quietly runs an older image than the one pinned.
package pins

import (
	"bufio"
	"os"
	"regexp"
	"strings"
	"testing"
)

const (
	pinsFile    = "../../pinned-versions.env"
	composeFile = "../../deploy/docker-compose.yaml"
)

// branchSpecific pins differ between main and the release branches by design
// (see RELEASE.md), so a fallback cannot match both.
var branchSpecific = map[string]bool{"CP_VERSION": true, "CP_BRANCH": true}

func readPins(t *testing.T) map[string]string {
	t.Helper()
	f, err := os.Open(pinsFile)
	if err != nil {
		t.Fatalf("open %s: %v", pinsFile, err)
	}
	defer f.Close()
	pins := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		pins[k] = strings.Trim(v, `"`)
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return pins
}

var fallbackRE = regexp.MustCompile(`\$\{([A-Z0-9_]+):-([^}]*)\}`)

func TestComposeFallbacksMatchThePins(t *testing.T) {
	pins := readPins(t)
	raw, err := os.ReadFile(composeFile)
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, m := range fallbackRE.FindAllStringSubmatch(string(raw), -1) {
		name, fallback := m[1], m[2]
		pin, pinned := pins[name]
		if !pinned || branchSpecific[name] {
			continue
		}
		checked++
		if fallback != pin {
			t.Errorf("docker-compose.yaml falls back to %s=%q, but pinned-versions.env pins %q", name, fallback, pin)
		}
	}
	if checked == 0 {
		t.Fatal("no pinned variable found in docker-compose.yaml; the file layout changed and this check is no longer checking anything")
	}
}
