# Dofus Touch Data Sources & Pipeline

**Scope:** Dofus Touch (`game: "dofus-touch"`) only.

## Why DofusDB is Excluded
**DofusDB (`dofusdb.fr`)** targets **Dofus PC / Unity**. Item stats, crafting recipes, set bonuses, dungeon mechanics, and classes (such as Eliotrope, Huppermage, Ouginak, and Forgelance) diverge significantly from Dofus Touch. Using PC data causes invalid craft calculations, wrong gear recommendations, and broken build advice.

- The importer (`internal/importer`) explicitly rejects any `Source` or URL referencing `dofusdb`.
- The Touch-invariant validator (`internal/importer/validator.go`) rejects PC-only classes and Unity/Temporis markers.

## Reference & License Verification (`Trameur/DofusFashionistaVanced`)
- Repository: `https://github.com/Trameur/DofusFashionistaVanced`
- License: **GPL-3.0 / LGPL-3.0**
- **Compliance:** No GPL/LGPL source code from `DofusFashionistaVanced` is copied or linked into this repository. Instead, `dofus-touch-companion` defines its own MIT/project-native Go data schema (`data/touch.json`) and pluggable `importer.Source` interface (`internal/importer/source.go`). Users may import their own local Touch JSON dumps (`-source file`) or use the built-in curated offline Touch seed (`-source seed`).

## Canonical `data/touch.json` Schema
```json
{
  "game": "dofus-touch",
  "game_version": "3.14.3",
  "source": "touch-seed-offline",
  "imported_at": "2026-12-06T00:00:00Z",
  "locale": "en",
  "schema_version": 1,
  "items": [...],
  "recipes": [...],
  "sets": [...],
  "professions": [...],
  "monsters": [...],
  "zones": [...],
  "milestones": [...]
}
```

## Offline & On-Demand Enrichment
1. **Offline Update (`dofus data update`):**
   - Builds and validates `data/touch.json` completely offline using `TouchSeedSource` (`-source seed`) or a user-supplied local Touch JSON file (`-source file -input <path>`).
   - Never hits Ankama's live game backend at runtime.
2. **On-Demand Enrichment (`dofus data enrich --from=encyclopedia --only=<field>`):**
   - Caches every fetched item response on disk under `.cache/encyclopedia/<locale>_<item_id>.json` so repeat runs make zero network requests.
   - Enforces polite rate limiting (`>= 1200ms` between requests) and uses a standard HTTP `User-Agent`.
   - **Hard Rule compliance:** Never bypasses anti-bot protections, CAPTCHAs, or rate limits. Stops immediately if HTTP `403`, `429`, or a challenge page is returned.
