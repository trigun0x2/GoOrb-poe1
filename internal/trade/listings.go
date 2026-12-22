package trade

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/ward-sentry/GoOrb/internal/item"
)

// Listing is a local snapshot. Keep only the fields needed for display and matching.
type Listing struct {
	Seller, Currency                                           string
	Amount                                                     float64
	Indexed                                                    time.Time
	Instant, Online                                            bool
	name, base, rarity                                         string
	corrupted, twiceCorrupted, fractured, mirrored, sanctified bool
	values                                                     map[string]*float64
	parts                                                      map[string][]map[string]float64
	Details                                                    []ListingLine
}

// Keep display text even for mods without a searchable stat in the catalog.
type ListingLine struct{ Kind, Text, Value string }

func (x Listing) Title() (string, string) { return tradeText(x.name), tradeText(x.base) }

// Trade embeds glossary links as [Life] or [Fire|Fire Resistance].
var glossaryLink = regexp.MustCompile(`\[([^\[\]|]+\|)?([^\[\]]+)\]`)

func tradeText(s string) string {
	if len(s) > 1024 || strings.ContainsRune(s, 0) {
		return ""
	}
	return strings.Join(strings.Fields(glossaryLink.ReplaceAllString(s, "$2")), " ")
}

type affixInfo struct {
	Name, Tier string
	Level      int
}

type modLine struct {
	Description, Hash, Domain string
	Mods                      []affixInfo
}

// Trade2 mixes crafted, fractured and desecrated lines into explicitMods.
// Older responses have only a qualified hash or a plain description.
func (m modLine) source(fallback string) string {
	kind := m.Domain
	if kind == "" {
		kind, _, _ = strings.Cut(strings.TrimPrefix(m.Hash, "stat."), ".")
	}
	switch kind {
	case "explicit", "implicit", "crafted", "fractured", "desecrated", "rune", "enchant", "mutated", "veiled":
		return kind
	}
	return fallback
}

func (m *modLine) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		return json.Unmarshal(b, &m.Description)
	}
	type plain modLine
	// A malformed optional entry should not discard the following modifiers.
	var line plain
	if err := json.Unmarshal(b, &line); err == nil {
		*m = modLine(line)
	}
	return nil
}

type savedResult struct {
	ID      string
	Gone    bool
	Item    offerItem
	Listing OfferDetails
}
type offerItem struct {
	Name, BaseType, TypeLine, League, Rarity                                                      string
	FrameType                                                                                     *int
	Corrupted, Fractured                                                                          bool
	DoubleCorrupted, Duplicated, Mirrored, Sanctified                                             bool
	Ilvl                                                                                          int
	MapTier                                                                                       int
	Sockets, GemSockets                                                                           []json.RawMessage
	ExplicitMods, ImplicitMods, RuneMods, FracturedMods, DesecratedMods, EnchantMods, CraftedMods []modLine
	MutatedMods, VeiledMods                                                                       []modLine
	Properties                                                                                    []struct {
		Name   string
		Type   int
		Values [][2]json.RawMessage
	}
	GrantedSkills []struct {
		Name, Hash string
		Values     [][2]json.RawMessage
	}
	Extended json.RawMessage
}

type OfferDetails struct {
	Indexed time.Time
	Fee     *float64
	Account struct {
		Name   string
		Online json.RawMessage
	}
	Price struct {
		Amount   float64
		Currency string
	}
}

// Offer returns just the fields used in the overlay. Online searches have
// already been filtered by the provider.
func (l OfferDetails) Offer() (Listing, bool) {
	if l.Price.Amount <= 0 || !labelOK(l.Price.Currency) || !labelOK(l.Account.Name) {
		return Listing{}, false
	}
	return Listing{
		Seller: l.Account.Name, Amount: l.Price.Amount, Currency: l.Price.Currency,
		Indexed: l.Indexed, Instant: l.Fee != nil,
		Online: len(l.Account.Online) > 0 && (l.Account.Online[0] == '{' || string(l.Account.Online) == "true"),
	}, true
}

func labelOK(s string) bool {
	return len(s) > 0 && len(s) <= 128 && strings.IndexFunc(s, unicode.IsControl) < 0
}

func ParseListings(data string, league string) ([]Listing, error) {
	if len(data) > 2<<20 {
		return nil, errors.New("trade JSON exceeds 2 MiB")
	}
	var payload struct{ Result []json.RawMessage }
	if json.Unmarshal([]byte(data), &payload) != nil || payload.Result == nil || len(payload.Result) > 100 {
		return nil, errors.New("paste a trade JSON response with up to 100 results")
	}
	seen := map[string]bool{}
	var out []Listing
	for _, raw := range payload.Result {
		var row savedResult
		if json.Unmarshal(raw, &row) != nil || row.Gone || row.ID == "" || seen[row.ID] {
			continue
		}
		it := row.Item
		x, ok := row.Listing.Offer()
		if !ok || it.League != "" && it.League != league {
			continue
		}
		x.setItem(it)
		if !labelOK(x.base) || x.rarity == "" {
			continue
		}
		seen[row.ID] = true
		out = append(out, x)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no priced listings for %s in this response", league)
	}
	return out, nil
}

// Online results are already filtered. Missing or unsupported modifier data
// must not discard a valid price, but a different league must still be rejected.
func (l OfferDetails) OnlineOffer(raw json.RawMessage, league string) (Listing, bool) {
	x, ok := l.Offer()
	if !ok || len(raw) == 0 {
		return x, ok
	}
	var it offerItem
	if err := json.Unmarshal(raw, &it); err != nil {
		var meta struct{ League string }
		if json.Unmarshal(raw, &meta) != nil || meta.League != "" && meta.League != league {
			return Listing{}, false
		}
		// A mismatched optional field still leaves other decoded fields usable.
		var mismatch *json.UnmarshalTypeError
		if !errors.As(err, &mismatch) {
			return x, true
		}
	}
	if it.League != "" && it.League != league {
		return Listing{}, false
	}
	x.setItem(it)
	return x, true
}

type modBlock struct {
	kind  string
	lines []modLine
}

func (it *offerItem) modBlocks() []modBlock {
	return append([]modBlock{{"enchant", it.EnchantMods}, {"rune", it.RuneMods}, {"implicit", it.ImplicitMods}}, it.affixBlocks()...)
}

func (it *offerItem) affixBlocks() []modBlock {
	return []modBlock{{"fractured", it.FracturedMods}, {"explicit", it.ExplicitMods}, {"crafted", it.CraftedMods},
		{"desecrated", it.DesecratedMods}, {"mutated", it.MutatedMods}, {"veiled", it.VeiledMods},
	}
}

func (x *Listing) setItem(it offerItem) {
	if it.BaseType == "" {
		it.BaseType = it.TypeLine
	}
	if it.Rarity == "" && it.FrameType != nil && *it.FrameType >= 0 && *it.FrameType <= 5 {
		it.Rarity = []string{"Normal", "Magic", "Rare", "Unique", "Gem", "Currency"}[*it.FrameType]
	}
	x.name, x.base, x.rarity = it.Name, it.BaseType, it.Rarity
	x.corrupted, x.twiceCorrupted = it.Corrupted || it.DoubleCorrupted, it.DoubleCorrupted
	x.fractured, x.mirrored, x.sanctified = it.Fractured || len(it.FracturedMods) > 0, it.Mirrored || it.Duplicated, it.Sanctified
	x.values = map[string]*float64{}
	x.parts = nil
	// Some responses use [] for an empty extended block.
	var e struct {
		Dps, Pdps, Edps, Ar, Ev, Es, Ward, Block, Aps, Crit, Spirit float64
		Mods                                                        map[string][]affixInfo
	}
	if len(it.Extended) > 0 && it.Extended[0] == '{' {
		_ = json.Unmarshal(it.Extended, &e)
	}
	if it.MapTier == 0 && strings.HasPrefix(it.BaseType, "Waystone (Tier ") {
		if _, err := fmt.Sscanf(it.BaseType, "Waystone (Tier %d)", &it.MapTier); err != nil {
			it.MapTier = 0
		}
	}
	if it.MapTier > 0 {
		x.values["map_tier"] = new(float64(it.MapTier))
	}
	for k, v := range map[string]float64{"ilvl": float64(it.Ilvl), "rune_sockets": float64(len(it.Sockets)), "gem_sockets": float64(len(it.GemSockets)), "ar": e.Ar, "ev": e.Ev, "es": e.Es, "dps": e.Dps, "pdps": e.Pdps, "edps": e.Edps, "ward": e.Ward, "block": e.Block, "aps": e.Aps, "crit": e.Crit, "spirit": e.Spirit} {
		if v > 0 {
			x.values[k] = new(v)
		}
	}
	x.addProperties(&it)
	for _, skill := range it.GrantedSkills {
		if len(skill.Values) == 0 {
			continue
		}
		var value string
		if json.Unmarshal(skill.Values[0][0], &value) != nil || len(value) > 512 {
			continue
		}
		line := tradeText(skill.Name) + ": " + tradeText(value)
		mod := item.ParseMod(line, item.Mod{Kind: "skill"})
		if mod.Value == nil {
			continue
		}
		for _, id := range mod.IDs {
			if skill.Hash == "" || strings.TrimPrefix(skill.Hash, "stat.") == id {
				x.values[id] = mod.Value
			}
		}
		x.Details = append(x.Details, ListingLine{Kind: "skill", Text: line})
	}
	var totals statTotals
	source := item.Item{Base: x.base, Rarity: x.rarity}
	legacies, distinct := 0, 0
	for _, block := range it.modBlocks() {
		if len(block.lines) > 128 {
			continue
		}
		for _, line := range block.lines {
			text := tradeText(line.Description)
			if text == "" {
				continue
			}
			kind := line.source(block.kind)
			x.fractured = x.fractured || kind == "fractured"
			x.Details = append(x.Details, ListingLine{Kind: kind, Text: text})
			m := source.ParseMod(text, item.Mod{Kind: kind})
			// Trade2 prefixes mod hashes with "stat." (e.g. stat.explicit.stat_123).
			// Keep the domain and any option suffix when matching catalog IDs.
			line.Hash = strings.TrimPrefix(line.Hash, "stat.")
			if strings.HasPrefix(line.Hash, "stat_") {
				line.Hash = kind + "." + line.Hash
			}
			totals.add(m)
			switch statID(m) {
			case "3182714256", "718638445":
				source.Mods = append(source.Mods, m)
			}
			for _, id := range m.IDs {
				if line.Hash != "" && id != line.Hash && !strings.HasPrefix(id, line.Hash+"|") {
					continue
				}
				if len(m.Parts) != 0 {
					x.addParts(id, m)
				}
				v := m.Value
				if strings.HasPrefix(id, legacyPrefix) {
					legacies++
					if x.values[id] == nil {
						distinct++
					}
					v = new(1.0)
				}
				if v != nil && m.Invert {
					v = new(-*v)
				}
				if old, ok := x.values[id]; ok && old != nil && v != nil {
					v = new(*old + *v)
				}
				x.values[id] = v
			}
		}
	}
	x.addAffixCounts(source, &it, e.Mods)
	for id := range totals.raw {
		if v := totals.value(id).value; v != 0 {
			x.values[id] = new(v)
		}
	}
	for _, id := range []string{totalLife, totalMana, totalAllRes, totalElemental} {
		if v := totals.value(id).value; v != 0 {
			x.values[id] = new(v)
		}
	}
	if legacies == 4 {
		x.values[duplicatesKey] = new(float64(4 - distinct))
	}
}

// Older responses have one record per affix. Trade2 repeats affix metadata
// for each affected stat. A hybrid counts once, but two identical prefixes
// contributing to the same stat still occupy two slots.
func listingAffixes(raw *offerItem, legacy map[string][]affixInfo) []affixInfo {
	blocks := raw.affixBlocks()
	var groups []affixInfo
	for _, block := range blocks {
		groups = append(groups, legacy[block.kind]...)
	}
	if len(groups) > 0 {
		return groups
	}

	type identity struct {
		domain string
		affixInfo
	}
	type occurrence struct {
		identity
		stat string
	}
	counts := make(map[occurrence]int)
	maximum := make(map[identity]int)
	for _, block := range blocks {
		if len(block.lines) > 128 {
			return nil
		}
		for _, line := range block.lines {
			domain := line.source(block.kind)
			if domain == "implicit" || domain == "enchant" || domain == "rune" {
				continue
			}
			if len(line.Mods) == 0 || len(line.Mods) > 12 {
				return nil
			}
			for _, mod := range line.Mods {
				if mod.Name == "" || line.Hash == "" {
					return nil
				}
				key := identity{domain, mod}
				event := occurrence{key, line.Hash}
				counts[event]++
				if counts[event] > maximum[key] {
					maximum[key]++
					groups = append(groups, mod)
				}
			}
		}
	}
	return groups
}

func (x *Listing) addAffixCounts(it item.Item, raw *offerItem, mods map[string][]affixInfo) {
	if it.Rarity != "Rare" && it.Rarity != "Magic" {
		return
	}
	for _, mod := range listingAffixes(raw, mods) {
		switch {
		case strings.HasPrefix(mod.Tier, "P"):
			it.Prefixes++
		case strings.HasPrefix(mod.Tier, "S"):
			it.Suffixes++
		default:
			return
		}
	}
	category := categoryFor(it)
	if category == "" || category == "map" || it.Prefixes+it.Suffixes == 0 {
		return
	}
	p, q := freeSlots(it, category)
	if p < 0 || q < 0 {
		return
	}
	x.values[emptyPrefix] = new(float64(p))
	x.values[emptySuffix] = new(float64(q))
	x.values[emptyAffix] = new(float64(p + q))
}

var waystoneFields = map[string]struct{ key, ru string }{
	"Item Rarity":           {"map_iir", "Редкость предметов"},
	"Pack Size":             {"map_packsize", "Размер групп"},
	"Monster Rarity":        {"map_rare_monsters", "Редкость монстров"},
	"Monster Effectiveness": {"map_magic_monsters", "Эффективность монстров"},
	"Waystone Drop Chance":  {"map_bonus", "Шанс выпадения путевых камней"},
}

func (x *Listing) addProperties(it *offerItem) {
	// The numeric property type is independent of the trade site language.
	keys := map[int]string{1: "map_tier", 5: "gem_level", 6: "quality", 16: "ar", 17: "ev", 18: "es"}
	for _, prop := range it.Properties {
		name := tradeText(prop.Name)
		if name == "" || len(prop.Values) == 0 || len(prop.Values) > 16 {
			continue
		}
		var parts []string
		for _, pair := range prop.Values {
			var value string
			if json.Unmarshal(pair[0], &value) == nil {
				if value = tradeText(value); value != "" {
					parts = append(parts, value)
				}
			}
		}
		values := strings.Join(parts, ", ")
		if values == "" || len(values) > 1024 {
			continue
		}
		x.Details = append(x.Details, ListingLine{Kind: "property", Text: name, Value: values})
		key := keys[prop.Type]
		if field, ok := waystoneFields[name]; ok {
			key = field.key
		}
		switch name {
		case "Critical Hit Chance", "Шанс критического удара", "Шанс крит. попадания":
			key = "crit"
		case "Attacks per Second", "Атак в секунду":
			key = "aps"
		case "Reload Time", "Время перезарядки", "Время перезаряжания":
			key = "reload_time"
		case "Block Chance", "Chance to Block", "Block", "Шанс блока", "Шанс блокировать":
			key = "block"
		case "Spirit", "Дух":
			key = "spirit"
		case "Runic Ward", "Рунический оберег":
			key = "ward"
		}
		if prop.Type == 0 {
			switch name {
			case "Quality", "Качество":
				key = "quality"
			case "Level", "Уровень":
				key = "gem_level"
			case "Armour", "Броня":
				key = "ar"
			case "Evasion Rating", "Уклонение":
				key = "ev"
			case "Energy Shield", "Энергетический щит":
				key = "es"
			}
		}
		if key == "" || x.values[key] != nil {
			continue
		}
		raw, _, _ := strings.Cut(parts[0], " ")
		if v, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSuffix(raw, "%"), ",", "."), 64); err == nil && v >= 0 && v < 1e9 {
			x.values[key] = new(v)
		}
	}
}

func (x Listing) ItemLevel() int {
	if v := x.values["ilvl"]; v != nil {
		return int(*v)
	}
	return 0
}

func (x Listing) Corrupted() bool { return x.corrupted }

func (x Listing) PhysicalDPS() (float64, bool) {
	v := x.values["pdps"]
	if v == nil {
		return 0, false
	}
	return *v, true
}

func (x Listing) Roll(r Row) (float64, bool) {
	if !r.Numeric() {
		return 0, false
	}
	if r.Local() {
		var value float64
		found := false
		for _, parts := range x.parts[r.ids[0]] {
			if v, ok := parts[r.part]; ok {
				if found && value != v {
					return 0, false
				}
				value, found = v, true
			}
		}
		return value, found
	}
	ids := r.filterIDs()
	var lo, hi float64
	checkBounds := r.anySource && r.Enabled
	if checkBounds {
		var err error
		lo, hi, err = r.numericBounds(item.English)
		if err != nil {
			return 0, false
		}
	}
	if r.key != "" {
		ids = []string{r.key}
	}
	for _, id := range ids {
		if v := x.values[id]; v != nil && (!checkBounds || *v >= lo && *v <= hi) {
			if r.Invert {
				return -*v, true
			}
			return *v, true
		}
	}
	return 0, false
}

func (s Search) matchesRarity(value string) bool {
	if !s.CanFilterRarity() {
		return strings.EqualFold(value, s.Item.Rarity)
	}
	switch s.Rarity {
	case AnyRarity:
		return true
	case NonUnique:
		return strings.EqualFold(value, "Normal") || strings.EqualFold(value, "Magic") || strings.EqualFold(value, "Rare")
	default:
		return strings.EqualFold(value, string(s.Rarity))
	}
}

// Match applies the current UI bounds to an imported batch, preserving the site's order.
func (s Search) Match(rows []Listing) []Listing {
	var hits []Listing
	mode := s.Mode.Normalize()
	category := s.Category()
	it := s.Item
	name := s.UniqueName()
	excludeFractured := s.excludeFractured()
	excludeCannon := s.excludeCannon()
	for _, x := range rows {
		if s.PriceCurrency != "" && x.Currency != s.PriceCurrency {
			continue
		}
		available := x.Online && mode != Instant || x.Instant && mode != Online
		if _, cannon := x.values[cannonID]; excludeCannon && (x.base == "Trarthan Cannon" || cannon) {
			continue
		}
		if x.base != it.Base && (s.SameBase || category == "" || categoryFor(item.Item{Base: x.base}) != category) {
			continue
		}
		if !s.matchesRarity(x.rarity) || name != "" && name != x.name || !available ||
			s.Corruption == Corrupted && !x.corrupted || s.Corruption == Uncorrupted && x.corrupted ||
			s.Corruption == NotTwiceCorrupted && x.twiceCorrupted ||
			s.excludeMirrored() && x.mirrored || s.excludeSanctified() && x.sanctified ||
			excludeFractured && x.fractured {
			continue
		}
		hits = append(hits, x)
	}
	for _, r := range s.Rows {
		if !r.Enabled || !r.Available() || r.Local() || len(hits) == 0 {
			continue
		}
		b, err := r.bounds(s.Item.Language)
		if err != nil {
			return nil
		}
		ids := r.filterIDs()
		if r.key != "" {
			if len(b) == 0 {
				continue
			}
			ids = []string{r.key}
		}
		keep := hits[:0]
		for _, x := range hits {
			for _, id := range ids {
				v, ok := x.values[id]
				if !ok || v == nil && len(b) > 0 {
					continue
				}
				if v != nil && !within(*v, b) {
					continue
				}
				keep = append(keep, x)
				break
			}
		}
		hits = keep
	}
	return s.Refine(hits)
}
