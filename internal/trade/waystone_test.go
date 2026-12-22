package trade

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ward-sentry/GoOrb/internal/item"
)

func TestGrantedSkillLevels(t *testing.T) {
	for _, line := range []string{"Grants Skill: Level 19 Lightning Bolt", "Дарует умение: Удар грома 19 уровня"} {
		it, err := item.Parse("Item Class: Amulets\nRarity: Unique\nChoir of the Storm\nJade Amulet\n--------\n{ Implicit Modifier — Attribute }\n+10(10-15) to Dexterity\n--------\n" + line + "\n--------\n{ Unique Modifier }\nTrigger Lightning Bolt Skill on Critical Hit")
		if err != nil {
			t.Fatal(err)
		}
		s := New(it)
		var raw offerItem
		if err := json.Unmarshal([]byte(`{"grantedSkills":[{"name":"Grants Skill","values":[["Level 20 Lightning Bolt",25]],"hash":"stat.skill.unique_breach_lightning_bolt"}]}`), &raw); err != nil {
			t.Fatal(err)
		}
		var lot Listing
		lot.setItem(raw)
		for i := range s.Rows {
			r := &s.Rows[i]
			r.Enabled = r.Kind == "skill"
			if v, ok := lot.Roll(*r); r.Enabled && (!ok || v != 20) {
				t.Fatal(v, ok)
			}
			if r.Enabled && (r.Secondary() || r.Min != "19" || !r.Numeric()) {
				t.Fatal(r)
			}
		}
		b, err := s.Payload()
		if err != nil || !strings.Contains(string(b), "skill.lightning_bolt") || !strings.Contains(string(b), "skill.unique_breach_lightning_bolt") || !strings.Contains(string(b), `"min":19`) || strings.Contains(string(b), "704919631") {
			t.Fatal(string(b), err, it.Mods)
		}
	}
}

func TestWaystoneProperties(t *testing.T) {
	it, err := item.Parse(`Item Class: Waystones
Rarity: Rare
Blood Progression
Waystone (Tier 15)
--------
Monster Level: 79
Revives Available: 0 (augmented)
Item Rarity: +27% (augmented)
Pack Size: +6% (augmented)
Monster Rarity: +42% (augmented)
Monster Effectiveness: +44% (augmented)
Waystone Drop Chance: +120% (augmented)
--------
Item Level: 82
--------
{ Prefix Modifier "Tough" (Tier: 1) }
23(20-25)% more Monster Life
--------
Corrupted`)
	if err != nil || len(it.Waystone) != 7 || !it.Corrupted || len(it.Mods) != 1 {
		t.Fatal(err, it)
	}
	s := New(it)
	for i := range s.Rows {
		r := &s.Rows[i]
		if r.group == "map_filters" {
			if r.Enabled != (r.key == "map_tier") {
				t.Fatal(r)
			}
			r.Enabled = true
		}
	}
	b, err := s.Payload()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "map_revives") || len(s.Rows) != 8 {
		t.Fatal(s.Rows, string(b))
	}
	for _, key := range []string{`"map_packsize":{"min":6}`, `"map_iir":{"min":27}`, `"map_rare_monsters":{"min":42}`, `"map_magic_monsters":{"min":44}`, `"map_bonus":{"min":120}`} {
		if !strings.Contains(string(b), key) {
			t.Fatal(key, string(b))
		}
	}
}
