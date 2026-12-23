package timeline

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/pathx"
)

// projectFontAsset is one project font file to serve into a render page.
type projectFontAsset struct {
	// Family is the project font id (file stem).
	Family string
	// URLName is the file name under /fonts/.
	URLName string
	// Names are the CSS family names registered for this file: the id, the
	// catalog family name and its aliases, so TLML written with any of them
	// resolves to the same file.
	Names []string
}

// collectProjectFonts finds <parent of baseDir>/fonts and <baseDir>/fonts and
// returns the font files to serve plus a map of URL name → absolute path.
func collectProjectFonts(baseDir string) ([]projectFontAsset, map[string]string) {
	fonts := make([]projectFontAsset, 0)
	files := map[string]string{}
	if strings.TrimSpace(baseDir) == "" {
		return fonts, files
	}
	dirs := []string{ProjectFontDir(baseDir), filepath.Join(baseDir, "fonts")}
	seen := map[string]bool{}
	catalog := map[string]SafeFont{}
	for _, f := range SafeFonts() {
		catalog[f.ID] = f
	}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			if !entry.IsDir() {
				names = append(names, entry.Name())
			}
		}
		sort.Strings(names)
		for _, name := range names {
			ext := strings.ToLower(filepath.Ext(name))
			if ext != ".ttf" && ext != ".otf" {
				continue
			}
			family := strings.TrimSuffix(name, filepath.Ext(name))
			if family == "" || seen[family] {
				continue
			}
			abs, aerr := pathx.Abs(filepath.Join(dir, name))
			if aerr != nil {
				continue
			}
			seen[family] = true
			cssNames := []string{family}
			addName := func(n string) {
				n = strings.TrimSpace(n)
				if n == "" {
					return
				}
				for _, existing := range cssNames {
					if existing == n {
						return
					}
				}
				cssNames = append(cssNames, n)
			}
			if safe, ok := catalog[family]; ok {
				addName(safe.Family)
				for _, alias := range safe.Aliases {
					addName(alias)
				}
			}
			urlName := family + ext
			fonts = append(fonts, projectFontAsset{Family: family, URLName: urlName, Names: cssNames})
			files[urlName] = abs
		}
	}
	return fonts, files
}

func cssQuote(value string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	return `"` + r.Replace(value) + `"`
}

// fontFaceStyle returns the <style> tag registering @font-face rules for the
// fonts, or "" when there are none.
func fontFaceStyle(fonts []projectFontAsset) string {
	if len(fonts) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("<style>\n")
	for _, font := range fonts {
		for _, name := range font.Names {
			fmt.Fprintf(&b, "@font-face{font-family:%s;src:url(\"/fonts/%s\");font-display:block;}\n", cssQuote(name), font.URLName)
		}
	}
	b.WriteString("</style>")
	return b.String()
}

// fontLoadBootstrap returns the script tag that loads scriptSrc after the
// project fonts are ready (or immediately when there are none).
func fontLoadBootstrap(scriptSrc string, fonts []projectFontAsset) string {
	if len(fonts) == 0 {
		return `<script src="` + scriptSrc + `"></script>`
	}
	names := make([]string, 0)
	seen := map[string]bool{}
	for _, font := range fonts {
		for _, name := range font.Names {
			if !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
	}
	encoded, _ := json.Marshal(names)
	return `<script>
window.__vivatFontErrors = [];
(async () => {
  try {
    const names = ` + string(encoded) + `;
    await Promise.all(names.map((name) => document.fonts.load('48px ' + JSON.stringify(name), 'Hello 你好 世界')));
    await document.fonts.ready;
  } catch (error) {
    try { window.__vivatFontErrors.push(String((error && error.message) || error)); } catch (_) {}
  }
  const script = document.createElement('script');
  script.src = '` + scriptSrc + `';
  document.head.appendChild(script);
})();
</script>`
}
