package skills

import (
	"bytes"
	"encoding/json"
	"slices"
	"testing"

	"github.com/gustaborges/work/internal/marketplace"
)

// TestContractRepresentsValidatorFacts checks that concrete validator and
// protocol facts reach ContractBytes, and that changing any one of them changes
// the bytes behind ContractPin. It does not perturb the validators themselves.
func TestContractRepresentsValidatorFacts(t *testing.T) {
	original := ContractBytes()
	decode := func() map[string]any {
		var d map[string]any
		if err := json.Unmarshal(original, &d); err != nil {
			t.Fatal(err)
		}
		return d
	}
	strs := func(v any) []string {
		var out []string
		for _, x := range v.([]any) {
			out = append(out, x.(string))
		}
		return out
	}
	d := decode()

	keys := strs(d["Catalog"].(map[string]any)["CatalogKeys"])
	if want := []string{"description", "display_name", "name", "plugins", "schema"}; !slices.Equal(keys, want) || !slices.Equal(keys, marketplace.Contract().CatalogKeys) {
		t.Fatalf("catalog keys %v", keys)
	}
	found := false
	for _, f := range d["IPC"].(map[string]any)["Types"].(map[string]any)["ImporterInput"].([]any) {
		if f.(map[string]any)["Name"] == "output_dir" {
			found = true
		}
	}
	if !found {
		t.Fatal("ImporterInput.output_dir not represented")
	}
	if len(strs(d["Plugin"].(map[string]any)["Rules"].(map[string]any)["starter"].(map[string]any)["Required"])) == 0 {
		t.Fatal("starter role rule not represented")
	}

	perturb := map[string]func(map[string]any){
		"Catalog": func(d map[string]any) { d["Catalog"].(map[string]any)["CatalogKeys"] = []string{"unexpected"} },
		"IPC": func(d map[string]any) {
			d["IPC"].(map[string]any)["Types"].(map[string]any)["ImporterInput"] = []any{}
		},
		"Plugin": func(d map[string]any) {
			d["Plugin"].(map[string]any)["Rules"].(map[string]any)["starter"].(map[string]any)["Required"] = []string{}
		},
	}
	for name, change := range perturb {
		t.Run(name, func(t *testing.T) {
			d := decode()
			change(d)
			changed, err := json.Marshal(d)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Equal(original, changed) {
				t.Fatal("perturbation does not change the pinned bytes")
			}
		})
	}
}
