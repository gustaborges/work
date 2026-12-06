package cli

import (
	"github.com/gustaborges/work/internal/pluginadmin"
	"github.com/gustaborges/work/internal/pluginid"
	"github.com/gustaborges/work/internal/registry"
)

// installedPluginSource shows installed provenance, never a current catalog offer.
func installedPluginSource(reg *registry.Registry, provider pluginid.Provider) string {
	pkg, ok := reg.PackageByProvider(provider)
	if !ok {
		return "Unknown"
	}
	if pkg.Provenance.Kind == pluginid.KindBuiltin {
		return "Included with Work"
	}
	if pkg.Provenance.Source == "" {
		return "Unknown"
	}
	return pluginadmin.SafeSource(pkg.Provenance.Source)
}
