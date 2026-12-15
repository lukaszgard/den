package den

import (
	"os"
	"regexp"
	"testing"

	"gopkg.in/yaml.v3"
)

// singleEnv is the only shape GoReleaser accepts for a repository token
// (envOnlyRe in its internal/tmpl, applied by ApplySingleEnvOnly): one
// {{ .Env.NAME }} and nothing else. It reads the token only when it publishes,
// so a snapshot never notices: v1.14.0's '{{ envOrDefault … }}' built cleanly
// and then failed the Homebrew cask, the Scoop manifest and winget at release time.
var singleEnv = regexp.MustCompile(`^{{\s*\.Env\.[^.\s}]+\s*}}$`)

// TestGoreleaserTokensAreSingleEnv holds every token in .goreleaser.yaml to
// that shape.
func TestGoreleaserTokensAreSingleEnv(t *testing.T) {
	data, err := os.ReadFile(".goreleaser.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	found := 0
	var walk func(n *yaml.Node)
	walk = func(n *yaml.Node) {
		if n.Kind == yaml.MappingNode {
			for i := 0; i+1 < len(n.Content); i += 2 {
				key, value := n.Content[i], n.Content[i+1]
				if key.Value == "token" && value.Kind == yaml.ScalarNode {
					found++
					if !singleEnv.MatchString(value.Value) {
						t.Errorf(".goreleaser.yaml:%d: token %q is not a single {{ .Env.NAME }}: GoReleaser refuses it when it publishes",
							value.Line, value.Value)
					}
				}
			}
		}
		for _, c := range n.Content {
			walk(c)
		}
	}
	walk(&doc)
	// The cask, the Scoop manifest and winget each carry one; fewer found means
	// the walk no longer reaches them.
	if found < 3 {
		t.Fatalf("found %d tokens in .goreleaser.yaml, want the 3 of homebrew_casks, scoops and winget", found)
	}
}
