package trade

func (r Row) CanSwitchSource() bool { return len(r.sources) > 1 }

// The clipboard kind and column preference stay tied to the original item.
func (r Row) FilterSource() string {
	if r.anySource {
		return "any"
	}
	return r.Kind
}

func (r *Row) ToggleSource() {
	if !r.CanSwitchSource() {
		return
	}
	r.anySource = !r.anySource
	r.Enabled = true
}

func (r Row) filterIDs() []string {
	if r.anySource {
		return r.sources
	}
	return r.ids
}
