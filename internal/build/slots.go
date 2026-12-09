package build

import "strings"

// AllSlots is the canonical ordered list of all 16 Dofus Touch equipment slots.
var AllSlots = []string{
	"hat", "cape", "amulet", "ring1", "ring2",
	"belt", "boots", "weapon", "shield", "pet",
	"dofus1", "dofus2", "dofus3", "dofus4", "dofus5", "dofus6",
}

var slotLabels = map[string]string{
	"hat":    "Hat",
	"cape":   "Cape",
	"amulet": "Amulet",
	"ring1":  "Ring 1",
	"ring2":  "Ring 2",
	"belt":   "Belt",
	"boots":  "Boots",
	"weapon": "Weapon",
	"shield": "Shield",
	"pet":    "Pet / Mount",
	"dofus1": "Dofus / Trophy 1",
	"dofus2": "Dofus / Trophy 2",
	"dofus3": "Dofus / Trophy 3",
	"dofus4": "Dofus / Trophy 4",
	"dofus5": "Dofus / Trophy 5",
	"dofus6": "Dofus / Trophy 6",
}

var slotAliases = map[string]string{
	"hat": "hat", "headgear": "hat", "helmet": "hat", "coiffe": "hat", "chapeau": "hat",
	"cape": "cape", "cloak": "cape",
	"amulet": "amulet", "amulette": "amulet", "necklace": "amulet",
	"ring1": "ring1", "ring 1": "ring1", "anneau 1": "ring1", "anneau1": "ring1", "left ring": "ring1",
	"ring2": "ring2", "ring 2": "ring2", "anneau 2": "ring2", "anneau2": "ring2", "right ring": "ring2",
	"belt": "belt", "ceinture": "belt",
	"boots": "boots", "boot": "boots", "bottes": "boots",
	"weapon": "weapon", "arme": "weapon", "cac": "weapon",
	"shield": "shield", "bouclier": "shield",
	"pet": "pet", "mount": "pet", "petsmount": "pet", "familier": "pet", "monture": "pet", "dragoturkey": "pet", "dragodinde": "pet",
	"dofus1": "dofus1", "dofus 1": "dofus1", "trophy 1": "dofus1", "trophy1": "dofus1", "trophée 1": "dofus1", "trophee 1": "dofus1",
	"dofus2": "dofus2", "dofus 2": "dofus2", "trophy 2": "dofus2", "trophy2": "dofus2", "trophée 2": "dofus2", "trophee 2": "dofus2",
	"dofus3": "dofus3", "dofus 3": "dofus3", "trophy 3": "dofus3", "trophy3": "dofus3", "trophée 3": "dofus3", "trophee 3": "dofus3",
	"dofus4": "dofus4", "dofus 4": "dofus4", "trophy 4": "dofus4", "trophy4": "dofus4", "trophée 4": "dofus4", "trophee 4": "dofus4",
	"dofus5": "dofus5", "dofus 5": "dofus5", "trophy 5": "dofus5", "trophy5": "dofus5", "trophée 5": "dofus5", "trophee 5": "dofus5",
	"dofus6": "dofus6", "dofus 6": "dofus6", "trophy 6": "dofus6", "trophy6": "dofus6", "trophée 6": "dofus6", "trophee 6": "dofus6",
}

// SlotLabel returns a human-readable label for a canonical slot key.
func SlotLabel(slot string) string {
	if lbl, ok := slotLabels[slot]; ok {
		return lbl
	}
	return slot
}

// NormalizeSlot maps English and French slot aliases to one of the 16 canonical slot keys.
// Generic "ring" or "dofus"/"trophy" returns "ring" or "dofus" so callers can allocate the next free slot.
func NormalizeSlot(raw string) string {
	k := strings.ToLower(strings.TrimSpace(raw))
	k = strings.TrimSuffix(k, ":")
	if c, ok := slotAliases[k]; ok {
		return c
	}
	switch k {
	case "ring", "anneau":
		return "ring"
	case "dofus", "trophy", "trophée", "trophee":
		return "dofus"
	}
	return ""
}
