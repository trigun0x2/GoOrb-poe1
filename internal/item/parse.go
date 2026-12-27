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
	Level, Quality, Sockets, Links, GemLevel, MapTier  int
	Armour, Evasion, Shield, Ward, Block               int
	Corrupted, TwiceCorrupted, Fractured, Synthesised  bool
	Unidentified, Mirrored, Split, Foulborn, Vestigial bool
	Influences                                         []string // Trade names, e.g. "shaper".
	PhysicalDPS, ElementalDPS, DPS                     float64
	AttacksPerSecond, CritChance                       float64
	Prefixes, Suffixes                                 int
	VaalOf                                             string // The ordinary skill on a Vaal gem.
	BodyPart                                           string // Viscera only: head, body, arm or leg.
	Mods                                               []Mod
	Map                                                []MapProperty
}

type MapProperty struct {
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
	AffixName              string
	Better                 int
	Invert, Decimal        bool
	Tier, Rank             int
	Section                int // One-based clipboard section, shared by all modifiers between separators.
	Rolls                  []Roll
	IDs                    []string
	Value                  *float64
}

var (
	errInvalid   = errors.New("expected PoE 1 item text (EN / RU)")
	number       = regexp.MustCompile(`[+-]?[0-9]+(?:\.[0-9]+)?`)
	damage       = regexp.MustCompile(`(\d+)\s*[-–]\s*(\d+)`)
	roll         = regexp.MustCompile(`([+-]?\d+(?:\.\d+)?)(?:\(([+-]?\d+(?:\.\d+)?)-([+-]?\d+(?:\.\d+)?)\))?`)
	tier         = regexp.MustCompile(`tier:? (\d+)`)
	rank         = regexp.MustCompile(`rank:? (\d+)`)
	quoted       = regexp.MustCompile(`"([^"]*)"`)
	mapTier      = regexp.MustCompile(` \((?:Tier|Ур\.) (\d+)\)`)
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
	if part := bodyPart(sections[1:]); part != "" && len(header) == 1 {
		// Viscera have no rarity. Their base names are not trade types either.
		it.Class, it.BodyPart, it.Base = "Viscera", part, strings.TrimSpace(header[0])
		if it.Base == "" || len(it.Base) > 180 {
			return it, errInvalid
		}
		it.DisplayBase = it.Base
	} else if err := it.readHeader(header); err != nil {
		return it, err
	}
	var physical, elemental, split, chaos, aps float64
	for index, section := range sections[1:] {
		meta := Mod{Kind: "explicit"}
		marked := false
		start := len(it.Mods)
		block := start
		modSection := false
		properties := false
		reminder := false
		if first, _, _ := strings.Cut(strings.TrimSpace(section), "\n"); first == "Requirements:" || first == "Требования:" {
			continue // "Level: 70" here is not a gem level.
		}
		if it.Rarity == "Gem" && !strings.Contains(section, "\n") {
			// The Vaal version follows the description of the ordinary skill.
			if name := canonicalName(strings.TrimSpace(section), translated); strings.HasPrefix(name, "Vaal ") && bases[name] {
				it.VaalOf, it.Base, it.DisplayBase = it.Base, name, strings.TrimSpace(section)
				continue
			}
		}
		for raw := range strings.SplitSeq(section, "\n") {
			line := strings.TrimSpace(raw)
			if line == "" || line == "--------" {
				continue
			}
			if len(line) > 1024 || len(it.Mods) > 128 {
				return Item{}, errInvalid
			}
			// Reminder text can wrap over several lines.
			if reminder || strings.HasPrefix(line, "(") {
				reminder = !strings.HasSuffix(line, ")")
				continue
			}
			if strings.HasPrefix(line, "{") {
				meta = metadata(line)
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
					if key == "Attacks per Second" || key == "Critical Strike Chance" {
						value = strings.ReplaceAll(value, ",", ".")
					}
				}
				value = strings.ReplaceAll(value, ",", "")
				// Catalysts name the modifiers they affect: Quality (Life and Mana Modifiers).
				if strings.HasPrefix(key, "Quality (") || strings.HasPrefix(key, "Качество (") {
					key = "Quality"
				}
				handled := true
				switch key {
				case "Item Quantity", "Item Rarity", "Monster Pack Size", "Atlas Drops", "More Maps", "More Scarabs", "More Currency", "More Divination Cards":
					if number.MatchString(value) {
						it.Map = append(it.Map, MapProperty{key, integer(value)})
					}
				case "Item Level":
					it.Level = integer(value)
				case "Quality":
					it.Quality = integer(value)
				case "Sockets":
					for group := range strings.FieldsSeq(value) {
						n := strings.Count(group, "-") + 1
						it.Sockets += n
						it.Links = max(it.Links, n)
					}
				case "Level":
					if it.Rarity == "Gem" {
						it.GemLevel = integer(value)
					}
				case "Map Tier":
					it.MapTier = integer(value)
				case "Armour":
					it.Armour = integer(value)
				case "Evasion Rating", "Evasion":
					it.Evasion = integer(value)
				case "Energy Shield":
					it.Shield = integer(value)
				case "Critical Strike Chance":
					it.CritChance = decimal(number.FindString(value))
				case "Chance to Block":
					it.Block = integer(value)
				case "Ward":
					it.Ward = integer(value)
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
			case "Fractured Item", "Расколотый предмет":
				it.Fractured = true
				continue
			case "Unidentified", "Неопознано":
				it.Unidentified = true
				continue
			case "Mirrored", "Отражено":
				it.Mirrored = true
				continue
			case "Split", "Разделено":
				it.Split = true
				continue
			case "Synthesised Item", "Синтезированный предмет":
				it.Synthesised = true
				continue
			case unusableEN, unusableRU, "Unmodifiable", "Неизменяемый", "Foil Unique", "Особый уникальный предмет",
				"Searing Exarch Item", "Eater of Worlds Item", "Предмет Пламенного экзарха", "Предмет Пожирателя миров":
				continue
			}
			if influence := influences[line]; influence != "" {
				it.Influences = append(it.Influences, influence)
				continue
			}
			// Charges, duration and the buff of a flask precede its item level.
			if !marked && it.Level == 0 && (it.Category() == "Flask" || it.Category() == "Tincture") {
				continue
			}
			if (properties && !hasColon) || it.Rarity == "Currency" || it.Rarity == "Gem" || it.Rarity == "Divination Card" {
				continue
			}
			if it.Language == Russian {
				line = groupSpace.ReplaceAllString(line, "$1$2")
			}
			m := it.ParseMod(line, meta)
			switch line {
			case "Veiled Prefix", "Veiled Suffix", "Завуалированный префикс", "Завуалированный суффикс":
				// The affix name identifies the veiled modifier, not its text.
				veiled := meta
				veiled.Kind = "veiled"
				name := meta.AffixName
				if name == "" {
					name = "Veiled"
				}
				m = it.ParseMod(name, veiled)
				m.Text, m.Raw = line, line
			}
			// A wrapped modifier can also have a valid short form on its first
			// line. Join only on a full dictionary match, longest first.
			if joined, n := it.joinLines(it.Mods[block:], line, meta); n > 0 {
				it.Mods = append(it.Mods[:len(it.Mods)-n], joined)
				modSection = true
				continue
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
				continue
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

// readHeader reads the rarity and the name below the item class.
func (it *Item) readHeader(header []string) error {
	if len(header) < 2 || len(header) > 3 {
		return errInvalid
	}
	field, rarity, ok := strings.Cut(header[0], ": ")
	if !ok || field != "Rarity" && field != "Редкость" {
		return errInvalid
	}
	if field == "Редкость" {
		it.Language = Russian
	}
	it.Rarity = translate(raritiesRU, strings.TrimSpace(rarity))
	it.Base = strings.TrimSpace(header[len(header)-1])
	if m := mapTier.FindStringSubmatch(it.Base); m != nil {
		it.MapTier = integer(m[1])
		it.Base = strings.Replace(it.Base, m[0], "", 1)
	}
	if it.Base == "" || len(it.Base) > 180 || len(header[1]) > 180 {
		return errInvalid
	}
	switch it.Rarity {
	case "Rare", "Unique":
		if len(header) == 3 {
			it.Name = header[1]
		}
	case "Magic":
		it.Name = it.Base
		it.Base = magicBase(it.Base)
	case "Currency", "Normal", "Gem", "Divination Card":
	default:
		return errInvalid
	}
	if it.Class == "" && it.Rarity != "Gem" && it.Rarity != "Currency" && it.Rarity != "Divination Card" {
		return errInvalid
	}
	it.DisplayName, it.DisplayBase = it.Name, it.Base
	if it.Rarity == "Unique" {
		it.Name, it.Foulborn = cutPrefixes(it.Name, foulbornPrefixes)
		it.Name, it.Vestigial = cutPrefixes(it.Name, vestigialPrefixes)
		it.Name = canonicalName(it.Name, uniqueNames)
	}
	it.Base, it.Synthesised = cutPrefixes(it.Base, synthesisedPrefixes)
	if it.Rarity == "Divination Card" {
		it.Base = canonicalName(it.Base, cardNames)
	} else {
		it.Base = canonicalBase(it.Base)
	}
	return nil
}

var bodyParts = map[string]string{
	"Head": "head", "Torso": "body", "Upper Limb": "arm", "Lower Limb": "leg",
	"Голова": "head", "Туловище": "body", "Верхняя конечность": "arm", "Нижняя конечность": "leg",
}

// Viscera state their slot in a section of its own.
func bodyPart(sections []string) string {
	for _, section := range sections {
		if part := bodyParts[strings.TrimSpace(section)]; part != "" {
			return part
		}
	}
	return ""
}

const maxModLines = 4

func (it *Item) joinLines(before []Mod, line string, meta Mod) (Mod, int) {
	for n := min(len(before), maxModLines-1); n > 0; n-- {
		var text strings.Builder
		for _, m := range before[len(before)-n:] {
			raw := m.Raw
			// Every line of a plain copy repeats the source.
			for _, kind := range kinds {
				raw = strings.TrimSuffix(raw, " ("+kind+")")
			}
			text.WriteString(raw + " ")
		}
		if full := it.ParseMod(text.String()+line, meta); len(full.IDs) > 0 {
			return full, n
		}
	}
	return Mod{}, 0
}

func metadata(s string) Mod {
	m := Mod{Kind: "explicit"}
	header, _, _ := strings.Cut(strings.Trim(s, "{}"), " — ")
	if name := quoted.FindStringSubmatch(header); name != nil {
		m.AffixName = name[1]
		header = strings.Replace(header, name[0], "", 1) // An affix name must not decide its source.
	}
	header = russianMetadata.Replace(strings.ToLower(header))
	switch {
	case strings.Contains(header, "prefix"):
		m.Affix = "Prefix"
	case strings.Contains(header, "suffix"):
		m.Affix = "Suffix"
	}
	for _, kind := range kinds {
		if strings.Contains(header, kind) {
			m.Kind = kind
			break
		}
	}
	if sub := tier.FindStringSubmatch(header); sub != nil {
		m.Tier = integer(sub[1])
	}
	if sub := rank.FindStringSubmatch(header); sub != nil {
		m.Rank = integer(sub[1])
	}
	return m
}

var kinds = []string{"fractured", "crafted", "implicit", "enchant", "veiled"}

func ParseMod(s string, m Mod) Mod {
	return (&Item{}).ParseMod(s, m)
}

// ParseMod uses the same item-specific trade IDs for clipboard text and listings.
func (it *Item) ParseMod(s string, m Mod) Mod {
	m.Raw = s
	s = strings.TrimSuffix(s, " — Unscalable Value")
	s = strings.TrimSuffix(s, " — Неизменяемое значение")
	s = strings.TrimSpace(s)
	if strings.Contains(s, ",") {
		s = commaDecimal.ReplaceAllString(s, "$1.$2")
	}
	if pos := strings.LastIndex(s, " ("); pos >= 0 && strings.HasSuffix(s, ")") {
		if kind := modSuffixesRU[strings.ToLower(s[pos+2:len(s)-1])]; kind != "" {
			m.Kind = kind
			s = s[:pos]
		}
	}
	s = strings.TrimSuffix(s, " (mutated)") // Foulborn modifiers share the explicit IDs.
	for _, kind := range kinds {
		if text, ok := strings.CutSuffix(s, " ("+kind+")"); ok {
			m.Kind, s = kind, text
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
	m.resolve(it)
	return m
}
