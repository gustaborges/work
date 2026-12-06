package cli

import (
	"github.com/gustaborges/work/internal/pluginid"
	"github.com/gustaborges/work/internal/registry"
	"testing"
)

func TestInstalledPluginSource(t *testing.T) {
	provider := pluginid.Provider{Plugin: "tools", Marketplace: "team"}
	for _, tc := range []struct{ kind, source, want string }{
		{pluginid.KindBuiltin, "builtin", "Included with Work"},
		{pluginid.KindLocal, "/plugins/team", "/plugins/team"},
		{pluginid.KindGit, "https://user:secret@example.test/plugins.git?token=secret#private", "https://example.test/plugins.git"},
		{pluginid.KindLocal, "/plugins/\x1b[31m", "/plugins/\\u001b[31m"},
	} {
		reg := registry.New()
		reg.Packages = append(reg.Packages, registry.Package{Provider: provider, Provenance: registry.Provenance{Kind: tc.kind, Source: tc.source}})
		if got := installedPluginSource(reg, provider); got != tc.want {
			t.Fatalf("source = %q, want %q", got, tc.want)
		}
	}
}
