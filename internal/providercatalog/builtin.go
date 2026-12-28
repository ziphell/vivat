package providercatalog

import (
	"log"
	"sync"
)

var (
	builtinOnce    sync.Once
	builtinCatalog *Catalog
)

// Builtin returns the embedded provider catalog parsed once. It is the
// default pricing source for catalog-listed providers when no user-installed
// price pack matches.
func Builtin() *Catalog {
	builtinOnce.Do(func() {
		catalog, warnings, err := Parse(embeddedCatalog, DefaultLogoBase)
		for _, warning := range warnings {
			log.Printf("provider catalog: %s", warning)
		}
		if err != nil {
			log.Printf("provider catalog: %v", err)
			return
		}
		builtinCatalog = catalog
	})
	return builtinCatalog
}
