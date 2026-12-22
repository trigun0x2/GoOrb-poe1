package item

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

type Item struct {
	Class, Rarity, Name, Base                          string
	Language                                           Language
	DisplayName, DisplayBase, DisplayClass             string
	Level, Quality, Sockets, GemLevel, MapTier         int
	Armour, Evasion, Shield                            int
	Corrupted, Fractured                               bool
	TwiceCorrupted, Unidentified, Mirrored, Sanctified bool
	PhysicalDPS, ElementalDPS, DPS                     float64
	AttacksPerSecond, CritChance, ReloadTime           float64
	Block, Ward, Spirit                                int
	Prefixes, Suffixes                                 int
	Mods                                               []Mod
	Waystone                                           []WaystoneProperty
}

type WaystoneProperty struct {
	Name  string
	Value int
}
type Roll struct {
	Value float64
	Range *[2]float64
}
type Mod struct {
	Text, Raw, Kind, Affix string
	CandidateID            string
	Better                 int
	Invert, Decimal        bool
	AutoSelect, CharmSlot  bool
	CorruptionEnhancement  bool
	Tier, Rank             int
	Section                int // One-based clipboard section, shared by all modifiers between separators.
	Rolls                  []Roll
	// Parts names independent rolls in clipboard order. They share one Trade ID.
	Parts []string
	IDs   []string
	Value *float64
}

var (
	errInvalid   = errors.New("expected PoE 2 item text (EN / RU)")
	number       = regexp.MustCompile(`[+-]?[0-9]+(?:\.[0-9]+)?`)
	damage       = regexp.MustCompile(`(\d+)\s*[-–]\s*(\d+)`)
	roll         = regexp.MustCompile(`([+-]?\d+(?:\.\d+)?)(?:\(([+-]?\d+(?:\.\d+)?)-([+-]?\d+(?:\.\d+)?)\))?`)
	namedRange   = regexp.MustCompile(`\([^()0-9]+-[^()0-9]+\)`)
	tier         = regexp.MustCompile(`Tier:? (\d+)`)
	rank         = regexp.MustCompile(`Rank:? (\d+)`)
	gem          = regexp.MustCompile(` \((?:Level|[Уу]ровень) (\d+)\)$`)
	commaDecimal = regexp.MustCompile(`(\d),(\d)`)
	groupSpace   = regexp.MustCompile(`(\d)[ \x{00a0}\x{202f}](\d{3})\b`)
)

func decimal(s string) float64 { v, _ := strconv.ParseFloat(s, 64); return v }
func integer(s string) int     { v, _ := strconv.Atoi(number.FindString(s)); return v }
func averageDamage(s string) float64 {
	var total float64
	for _, pair := range damage.FindAllStringSubmatch(s, -1) {
		total += (decimal(pair[1]) + decimal(pair[2])) / 2
	}
	return total
}

const (
	unusableEN = "You cannot use this item. Its stats will be ignored"
	unusableRU = "Вы не можете использовать этот предмет, его параметры не будут учтены"
)

// Parse detects the client from its header, independently of the language
// of the item name and of each individual modifier.
func Parse(text string) (Item, error) {
	var it Item
	if len(text) > 65536 || strings.ContainsRune(text, 0) {
		return it, errInvalid
	}
	text = strings.TrimPrefix(strings.TrimSpace(strings.ReplaceAll(text, "\r", "")), "\ufeff")
	sections := strings.Split(text, "\n--------\n")
	header := strings.Split(strings.TrimSuffix(sections[0], "\n--------"), "\n")
	it.Language = English
	if strings.HasPrefix(header[0], "Класс предмета: ") || strings.HasPrefix(header[0], "Редкость: ") {
		it.Language = Russian
	}
	if key, value, ok := strings.Cut(header[0], ": "); ok && (key == "Item Class" || key == "Класс предмета") {
		it.DisplayClass = strings.TrimSpace(value)
		it.Class = translate(classesRU, it.DisplayClass)
		header = header[1:]
	}
	// Unusable equipment can have a separator between rarity and the actual name.
	if len(header) >= 2 && (header[1] == unusableEN || header[1] == unusableRU) {
		names := header[2:]
		if len(names) == 0 && len(sections) > 1 {
			sections = sections[1:]
			names = strings.Split(strings.TrimSuffix(sections[0], "\n--------"), "\n")
		}
		for _, name := range names {
			if strings.TrimSpace(name) == "" || strings.Contains(name, ": ") || strings.HasPrefix(name, "{") {
				return it, errInvalid
			}
		}
		header = append(header[:1], names...)
	}
	if len(header) < 2 || len(header) > 3 {
		return it, errInvalid
	}
	field, rarity, ok := strings.Cut(header[0], ": ")
	if !ok || field != "Rarity" && field != "Редкость" {
		return it, errInvalid
	}
	if field == "Редкость" {
		it.Language = Russian
	}
	it.Rarity = translate(raritiesRU, strings.TrimSpace(rarity))
	it.Base = strings.TrimSpace(header[len(header)-1])
	if it.Base == "" || len(it.Base) > 180 || len(header[1]) > 180 {
		return it, errInvalid
	}
	switch it.Rarity {
	case "Rare", "Unique":
		if len(header) == 3 {
			it.Name = header[1]
		}
	case "Magic":
		it.Name = it.Base
		it.Base = magicBase(it.Base)
	case "Currency", "Normal", "Gem":
	default:
		return it, errInvalid
	}
	if it.Class == "" && it.Rarity != "Gem" && it.Rarity != "Currency" {
		return it, errInvalid
	}
	it.DisplayName, it.DisplayBase = it.Name, it.Base
	if it.Rarity == "Unique" {
		it.Name = canonicalName(it.Name, uniqueNames)
	}
	it.Base = canonicalBase(it.Base)
	if m := gem.FindStringSubmatch(it.Base); m != nil {
		it.GemLevel = integer(m[1])
		it.Base = strings.TrimSuffix(it.Base, m[0])
		it.Base = canonicalName(it.Base, translated)
	}
	if strings.HasPrefix(it.Base, "Waystone (Tier ") {
		it.MapTier = integer(it.Base)
	}
	var physical, elemental, split, chaos, aps float64
	for index, section := range sections[1:] {
		meta := Mod{Kind: "explicit"}
		marked := false
		start := len(it.Mods)
		block := start
		modSection := false
		properties := false
		for raw := range strings.SplitSeq(section, "\n") {
			line := strings.TrimSpace(raw)
			if line == "" || line == "--------" {
				continue
			}
			if len(line) > 1024 || len(it.Mods) > 128 {
				return Item{}, errInvalid
			}
			if strings.HasPrefix(line, "{") {
				meta = metadata(russianMetadata.Replace(line))
				// One affix header may describe several stat lines.
				switch meta.Affix {
				case "Prefix":
					it.Prefixes++
				case "Suffix":
					it.Suffixes++
				}
				marked = true
				block = len(it.Mods)
				properties = false
				continue
			}
			key, value, hasColon := strings.Cut(line, ": ")
			if hasColon && (key == "Note" || key == "Примечание" || key == "Заметка") {
				continue
			}
			if hasColon && !marked {
				key = translate(propertiesRU, key)
				if it.Language == Russian {
					value = groupSpace.ReplaceAllString(value, "$1$2")
					if key == "Attacks per Second" || key == "Critical Hit Chance" || key == "Reload Time" {
						value = strings.ReplaceAll(value, ",", ".")
					}
				}
				value = strings.ReplaceAll(value, ",", "")
				handled := true
				switch key {
				case "Monster Level", "Revives Available", "Item Rarity", "Pack Size", "Monster Rarity", "Monster Effectiveness", "Waystone Drop Chance":
					if (it.MapTier > 0 || it.Class == "Waystones") && number.MatchString(value) {
						it.Waystone = append(it.Waystone, WaystoneProperty{key, integer(value)})
					}
				case "Item Level":
					it.Level = integer(value)
				case "Quality":
					it.Quality = integer(value)
				case "Sockets":
					it.Sockets = len(strings.Fields(strings.ReplaceAll(value, "-", " ")))
				case "Level":
					if it.Rarity == "Gem" {
						it.GemLevel = integer(value)
					}
				case "Map Tier", "Waystone Tier":
					it.MapTier = integer(value)
				case "Armour":
					it.Armour = integer(value)
				case "Evasion Rating", "Evasion":
					it.Evasion = integer(value)
				case "Energy Shield":
					it.Shield = integer(value)
				case "Critical Hit Chance":
					it.CritChance = decimal(number.FindString(value))
				case "Reload Time":
					it.ReloadTime = decimal(number.FindString(value))
				case "Block Chance", "Chance to Block", "Block":
					it.Block = integer(value)
				case "Runic Ward":
					it.Ward = integer(value)
				case "Spirit":
					it.Spirit = integer(value)
				case "Attacks per Second":
					aps = decimal(number.FindString(value))
				case "Physical Damage":
					physical = averageDamage(value)
				case "Elemental Damage":
					elemental = averageDamage(value)
				case "Fire Damage", "Cold Damage", "Lightning Damage":
					split += averageDamage(value)
				case "Chaos Damage":
					chaos = averageDamage(value)
				default:
					handled = false
				}
				if handled {
					properties = true
					continue
				}
			}
			switch line {
			case "Corrupted", "Twice Corrupted", "Осквернено", "Дважды осквернено":
				it.Corrupted = true
				it.TwiceCorrupted = line == "Twice Corrupted" || line == "Дважды осквернено"
				continue
			case "Fractured Item", "Fractured", "Расколотый предмет", "Расколото":
				it.Fractured = true
				continue
			case "Unidentified", "Неопознано":
				it.Unidentified = true
				continue
			case "Mirrored", "Отражено":
				it.Mirrored = true
				continue
			case "Sanctified", "Освящено":
				it.Sanctified = true
				continue
			case "Requirements:", unusableEN, "Требования:", unusableRU:
				continue
			}
			if (properties && !hasColon) || it.Rarity == "Currency" || it.Rarity == "Gem" || strings.HasPrefix(line, "(") {
				continue
			}
			if it.Language == Russian {
				line = groupSpace.ReplaceAllString(line, "$1$2")
			}
			m := it.ParseMod(line, meta)
			// A wrapped modifier can have a valid short form on the first
			// line (From Nothing). Join only on a full dictionary match.
			if len(m.IDs) == 0 && len(it.Mods) > block {
				prev := &it.Mods[len(it.Mods)-1]
				if full := it.ParseMod(prev.Raw+" "+line, meta); len(full.IDs) > 0 {
					*prev = full
					modSection = true
					continue
				}
			}
			// Advanced clipboard metadata identifies a modifier independently
			// of its wording, rolls or availability on Trade.
			if marked || len(m.IDs) > 0 || m.Kind != "explicit" {
				modSection = true
			} else if strings.HasSuffix(line, ".") {
				continue
			} else if !hasColon && len(m.Rolls) > 0 {
				modSection = true
			} else if hasColon {
				switch key {
				case "Bonded", "Связаны", "Grants Skill", "Дарует умение":
					modSection = true
				default:
					continue
				}
			}
			properties = false
			if m.Kind == "fractured" {
				it.Fractured = true
			}
			it.Mods = append(it.Mods, m)
		}
		// Plain Ctrl+C has no affix headers. Keep text-only lines alongside
		// modifiers, but discard unrelated sections such as unique lore.
		if !modSection {
			it.Mods = it.Mods[:start]
			continue
		}
		for i := start; i < len(it.Mods); i++ {
			it.Mods[i].Section = index + 1
		}
	}
	if elemental == 0 {
		elemental = split
	}
	it.AttacksPerSecond = aps
	it.PhysicalDPS = physical * aps
	it.ElementalDPS = elemental * aps
	it.DPS = (physical + elemental + chaos) * aps
	return it, nil
}

func metadata(s string) Mod {
	m := Mod{Kind: "explicit"}
	header, _, _ := strings.Cut(strings.Trim(s, "{}"), " — ")
	switch strings.TrimSpace(header) {
	case "Corruption Enhancement":
		m.Kind, m.CorruptionEnhancement = "enchant", true
	case "Enhancement", "Улучшение", "Зачарование":
		m.Kind = "enchant"
	}
	for _, a := range []string{"Prefix", "Suffix"} {
		if strings.Contains(s, a) {
			m.Affix = a
		}
	}
	lower := strings.ToLower(s)
	for _, kind := range kinds {
		if strings.Contains(lower, kind) {
			m.Kind = kind
			break
		}
	}
	if sub := tier.FindStringSubmatch(s); sub != nil {
		m.Tier = integer(sub[1])
	}
	if sub := rank.FindStringSubmatch(s); sub != nil {
		m.Rank = integer(sub[1])
	}
	return m
}

var kinds = []string{"fractured", "desecrated", "crafted", "rune", "implicit", "enchant"}

func ParseMod(s string, m Mod) Mod {
	return (&Item{}).ParseMod(s, m)
}

// ParseMod uses the same item-specific trade IDs for clipboard text and listings.
func (it *Item) ParseMod(s string, m Mod) Mod {
	m.Raw = s
	s = strings.TrimSuffix(s, " — Unscalable Value")
	s = strings.TrimSuffix(s, " — Неизменяемое значение")
	s = strings.TrimSpace(strings.ReplaceAll(s, "(...)", ""))
	if strings.HasPrefix(s, "Legacy of ") || strings.HasPrefix(s, "Наследие - ") {
		// The client can append either (...) or the names of the roll endpoints.
		if name, _, ok := strings.Cut(s, "("); ok && strings.HasSuffix(s, ")") {
			s = strings.TrimSpace(name)
		}
	}
	if strings.Contains(s, ",") {
		s = commaDecimal.ReplaceAllString(s, "$1.$2")
	}
	if pos := strings.LastIndex(s, " ("); pos >= 0 && strings.HasSuffix(s, ")") {
		if kind := modSuffixesRU[strings.ToLower(s[pos+2:len(s)-1])]; kind != "" {
			m.Kind = kind
			s = s[:pos]
		}
	}
	s = strings.ReplaceAll(s, " (enhancement)", " (enchant)")
	s = strings.ReplaceAll(s, " (added rune)", " (rune)")
	for _, kind := range kinds {
		suffix := " (" + kind + ")"
		if strings.HasSuffix(s, suffix) {
			m.Kind = kind
			s = strings.TrimSuffix(s, suffix)
			break
		}
	}
	for _, part := range roll.FindAllStringSubmatch(s, -1) {
		r := Roll{Value: decimal(part[1])}
		if part[2] != "" {
			r.Range = &[2]float64{decimal(part[2]), decimal(part[3])}
		}
		m.Rolls = append(m.Rolls, r)
	}
	m.Text = roll.ReplaceAllString(s, "$1")
	// Two RU descriptions can leak markup into both clipboard and Trade
	// text. Keep Raw intact and retain the signed roll for the rune.
	if strings.HasPrefix(m.Text, "Каждая единица свирепости") {
		m.Text = strings.Replace(m.Text, "[Rage|]", "", 1)
		m.Text = strings.Replace(m.Text, "свирепостиRage| ", "свирепости ", 1)
	}
	if m.Kind == "rune" && strings.HasPrefix(m.Text, "-") {
		m.Text = strings.Replace(m.Text, "} к порогу оглушения за каждые 10 максимума рунического барьера", " к порогу оглушения за каждые 10 максимума рунического барьера", 1)
	}
	m.resolve(it)
	return m
}
