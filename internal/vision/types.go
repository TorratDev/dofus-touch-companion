package vision

// HDVViewType identifies the Dofus Touch HDV screen layout detected by vision extraction.
type HDVViewType string

const (
	ViewList              HDVViewType = "list"
	ViewLotDetail         HDVViewType = "lot_detail"
	ViewEquipmentListings HDVViewType = "equipment_listings"
)

// HDVItem is a single extracted market row from a Dofus Touch HDV screenshot.
type HDVItem struct {
	Name       string  `json:"name"`
	Level      int     `json:"level,omitempty"`
	Price1     int64   `json:"price_1,omitempty"`
	Price10    int64   `json:"price_10,omitempty"`
	Price100   int64   `json:"price_100,omitempty"`
	UnitPrice  int64   `json:"unit_price,omitempty"`
	Confidence float64 `json:"confidence,omitempty"`
}

// HDVExtraction is the structured JSON output returned by the vision model.
type HDVExtraction struct {
	ViewType   HDVViewType `json:"view_type"`
	Items      []HDVItem   `json:"items"`
	RawJSON    string      `json:"raw_json,omitempty"`
	Model      string      `json:"model,omitempty"`
	Provider   string      `json:"provider,omitempty"`
	DurationMs int64       `json:"duration_ms,omitempty"`
}

// HealthStatus reports Ollama or OpenAI-compatible vision backend readiness.
type HealthStatus struct {
	OK              bool     `json:"ok"`
	Provider        string   `json:"provider"`
	Endpoint        string   `json:"endpoint"`
	VisionModel     string   `json:"vision_model"`
	ModelInstalled  bool     `json:"model_installed"`
	AvailableModels []string `json:"available_models,omitempty"`
	Message         string   `json:"message"`
	PullCommand     string   `json:"pull_command,omitempty"`
}

// HDVJSONSchema enforces strict structured JSON output from Ollama and OpenAI-compatible endpoints.
var HDVJSONSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"view_type": map[string]any{
			"type": "string",
			"enum": []string{"list", "lot_detail", "equipment_listings"},
		},
		"items": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name":       map[string]any{"type": "string"},
					"level":      map[string]any{"type": "integer"},
					"price_1":    map[string]any{"type": "integer"},
					"price_10":   map[string]any{"type": "integer"},
					"price_100":  map[string]any{"type": "integer"},
					"unit_price": map[string]any{"type": "integer"},
					"confidence": map[string]any{"type": "number"},
				},
				"required": []string{"name"},
			},
		},
	},
	"required": []string{"view_type", "items"},
}

// FightViewType identifies the Dofus Touch combat/map screen layout detected by vision extraction.
type FightViewType string

const (
	FightViewMobTooltip     FightViewType = "mob_tooltip"
	FightViewCombatTimeline FightViewType = "combat_timeline"
	FightViewUnknown        FightViewType = "unknown"
)

// FightDetectedMonster is a single monster entry extracted from a fight screenshot.
type FightDetectedMonster struct {
	Name       string  `json:"name"`
	Level      int     `json:"level,omitempty"`
	Count      int     `json:"count,omitempty"`
	Confidence float64 `json:"confidence,omitempty"`
}

// FightExtraction is the structured JSON output returned by the vision model for a fight screenshot.
type FightExtraction struct {
	ViewType   FightViewType          `json:"view_type"`
	Monsters   []FightDetectedMonster `json:"monsters"`
	RawJSON    string                 `json:"raw_json,omitempty"`
	Model      string                 `json:"model,omitempty"`
	Provider   string                 `json:"provider,omitempty"`
	DurationMs int64                  `json:"duration_ms,omitempty"`
	KeepAlive  string                 `json:"keep_alive,omitempty"`
}

// FightJSONSchema enforces strict structured JSON output for Dofus Touch fight extraction.
var FightJSONSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"view_type": map[string]any{
			"type": "string",
			"enum": []string{"mob_tooltip", "combat_timeline", "unknown"},
		},
		"monsters": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name":       map[string]any{"type": "string"},
					"level":      map[string]any{"type": "integer"},
					"count":      map[string]any{"type": "integer"},
					"confidence": map[string]any{"type": "number"},
				},
				"required": []string{"name"},
			},
		},
	},
	"required": []string{"view_type", "monsters"},
}

// EquipmentSlotEntry is a single equipped item extracted from a Dofus Touch character equipment screenshot.
type EquipmentSlotEntry struct {
	Slot       string  `json:"slot"`
	Name       string  `json:"name"`
	Confidence float64 `json:"confidence,omitempty"`
}

// EquipmentExtraction is the structured JSON output returned by the vision model for an equipment screenshot.
type EquipmentExtraction struct {
	Slots      []EquipmentSlotEntry `json:"slots"`
	RawJSON    string               `json:"raw_json,omitempty"`
	Model      string               `json:"model,omitempty"`
	Provider   string               `json:"provider,omitempty"`
	DurationMs int64                `json:"duration_ms,omitempty"`
}

// EquipmentJSONSchema enforces strict structured JSON output for Dofus Touch 16-slot equipment extraction.
var EquipmentJSONSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"slots": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"slot": map[string]any{
						"type": "string",
						"enum": []string{
							"hat", "cape", "amulet", "ring1", "ring2",
							"belt", "boots", "weapon", "shield", "pet",
							"dofus1", "dofus2", "dofus3", "dofus4", "dofus5", "dofus6",
						},
					},
					"name":       map[string]any{"type": "string"},
					"confidence": map[string]any{"type": "number"},
				},
				"required": []string{"slot", "name"},
			},
		},
	},
	"required": []string{"slots"},
}
