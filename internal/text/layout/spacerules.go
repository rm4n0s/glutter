package layout

import (
	"github.com/rm4n0s/glutter/internal/third_party/typesetting/font"
	"github.com/rm4n0s/glutter/internal/third_party/typesetting/font/opentype/tables"
)

// The check that the cache of shaped words relies on (SPEC §10, "Shaped word cache"). A run is
// cut into pieces of a word with the spaces before it, and each piece is shaped with the one
// space after it as context (whose glyph is dropped), so a piece shapes to the glyphs it has
// inside its run when no rule of the font reaches further across a space than that:
//
//   - no substitution reads or makes the space glyph, so the glyphs on each side of a space are
//     those that their word gives them;
//   - the only positioning rules that involve the space are pair adjustments, and those in which
//     the space is the second glyph move only the first one (the second value is empty): a
//     glyph's place then depends on it and the glyph after it, which the piece holds (the next
//     word's first glyph for the spaces, the space for the word's last glyph);
//   - no lookup skips base glyphs, and none that involves the space skips ligatures, so that a
//     rule's glyphs are next to each other.
//
// A face that fails one of these "has space rules" and is shaped a run at a time. When a table
// cannot be told apart from such a rule (an AAT table, a lookup or a kerning format the check
// does not read), the answer is yes. A pair kerning with the space, which Roboto has, passes.

// The lookup flags of OpenType that skip glyphs other than marks.
const (
	lookupIgnoreBaseGlyphs = 0x2
	lookupIgnoreLigatures  = 0x4
)

// hasSpaceRules says whether a rule of the face reaches across a space further than a piece of
// the word cache holds. It reads every lookup of GSUB and GPOS, not only those of the features
// on by default, so that the answer holds for any feature a style turns on.
func hasSpaceRules(f *font.Face) bool {
	space, ok := f.NominalGlyph(' ')
	if !ok || f.Font == nil {
		return true
	}
	ft := f.Font
	if len(ft.Morx) > 0 || len(ft.Kerx) > 0 {
		return true // AAT: a state machine, which the check does not read
	}
	sp := tables.GlyphID(space)
	for _, st := range ft.Kern {
		pairs, ok := st.Data.(font.Kern0)
		if !ok {
			return true
		}
		for _, p := range pairs {
			if p.Left == sp || p.Right == sp {
				return true // HarfBuzz splits a kern between both glyphs
			}
		}
	}
	for _, lk := range ft.GSUB.Lookups {
		if lk.Flag&lookupIgnoreBaseGlyphs != 0 {
			return true
		}
		for _, st := range lk.Subtables {
			if gsubInvolves(st, sp) {
				return true
			}
		}
	}
	for _, lk := range ft.GPOS.Lookups {
		if lk.Flag&lookupIgnoreBaseGlyphs != 0 {
			return true
		}
		for _, st := range lk.Subtables {
			pair, rule := gposInvolves(st, sp)
			if rule || pair && lk.Flag&lookupIgnoreLigatures != 0 {
				return true
			}
		}
	}
	return false
}

// covers says whether the coverage holds the glyph; a missing coverage holds nothing.
func covers(c tables.Coverage, g tables.GlyphID) bool {
	if c == nil {
		return false
	}
	_, ok := c.Index(g)
	return ok
}

// anyCovers says whether one of the coverages holds the glyph.
func anyCovers(cs []tables.Coverage, g tables.GlyphID) bool {
	for _, c := range cs {
		if covers(c, g) {
			return true
		}
	}
	return false
}

// classOf is the class of the glyph in the class definition: 0, the class of every glyph it
// does not list, when it does not list the glyph or there is none.
func classOf(cd tables.ClassDef, g tables.GlyphID) uint16 {
	if cd == nil {
		return 0
	}
	c, _ := cd.Class(g)
	return c
}

// hasGlyph says whether the sequence holds the value: a glyph, or a class for the class-based
// formats.
func hasGlyph(seq []tables.GlyphID, v tables.GlyphID) bool {
	for _, g := range seq {
		if g == v {
			return true
		}
	}
	return false
}

// gsubInvolves says whether a GSUB subtable may involve the space glyph. A substitution of one
// glyph is counted too, though it reads one glyph only: the glyph it puts in place of the space
// could be read by a later rule that the check does not follow.
func gsubInvolves(st tables.GSUBLookup, sp tables.GlyphID) bool {
	switch st := st.(type) {
	case tables.SingleSubs, tables.MultipleSubs, tables.AlternateSubs:
		return covers(st.Cov(), sp)
	case tables.LigatureSubs:
		if covers(st.Coverage, sp) {
			return true
		}
		for _, set := range st.LigatureSets {
			for _, lig := range set.Ligatures {
				if hasGlyph(lig.ComponentGlyphIDs, sp) {
					return true
				}
			}
		}
		return false
	case tables.ContextualSubs:
		switch d := st.Data.(type) {
		case tables.ContextualSubs1:
			return context1Involves(tables.SequenceContextFormat1(d), d.Cov(), sp)
		case tables.ContextualSubs2:
			return context2Involves(tables.SequenceContextFormat2(d), d.Cov(), sp)
		case tables.ContextualSubs3:
			return anyCovers(d.Coverages, sp)
		}
	case tables.ChainedContextualSubs:
		switch d := st.Data.(type) {
		case tables.ChainedContextualSubs1:
			return chained1Involves(tables.ChainedSequenceContextFormat1(d), d.Cov(), sp)
		case tables.ChainedContextualSubs2:
			return chained2Involves(tables.ChainedSequenceContextFormat2(d), d.Cov(), sp)
		case tables.ChainedContextualSubs3:
			return anyCovers(d.BacktrackCoverages, sp) || anyCovers(d.InputCoverages, sp) || anyCovers(d.LookaheadCoverages, sp)
		}
	case tables.ReverseChainSingleSubs:
		return covers(st.Cov(), sp) || anyCovers(st.BacktrackCoverages, sp) || anyCovers(st.LookaheadCoverages, sp)
	}
	return true // a type the check does not read (an unresolved extension)
}

// gposInvolves says whether a GPOS subtable involves the space glyph: pair says that it is a
// pair adjustment that a piece of the word cache holds (the space first, or the space second of
// a pair that moves only the first glyph), rule that it reaches further (any other kind of
// lookup that involves the space, or a pair that moves a space after a glyph). A single
// adjustment moves one glyph and reads no other, so it is neither.
func gposInvolves(st tables.GPOSLookup, sp tables.GlyphID) (pair, rule bool) {
	switch st := st.(type) {
	case tables.SinglePos:
		return false, false
	case tables.PairPos:
		switch d := st.Data.(type) {
		case tables.PairPosData1:
			first := covers(d.Cov(), sp)
			second := false
			for _, set := range d.PairSets {
				if _, ok := set.FindGlyph(sp); ok {
					second = true
					break
				}
			}
			return first || second, second && d.ValueFormat2 != 0
		case tables.PairPosData2:
			first := covers(d.Cov(), sp)
			// The space as the second glyph: its class in the second class definition, and any
			// adjustment for that class after a glyph of any class of the first one.
			c2 := classOf(d.ClassDef2, sp)
			second := false
			for c1 := 0; c1 < max(d.ClassDef1.Extent(), 1) && !second; c1++ {
				r := d.Record(uint16(c1), c2)
				second = !zeroValue(r.ValueRecord1) || !zeroValue(r.ValueRecord2)
			}
			return first || second, second && d.ValueFormat2 != 0
		}
	case tables.CursivePos:
		return false, covers(st.Cov(), sp)
	case tables.MarkBasePos:
		return false, covers(st.BaseCoverage, sp) || covers(st.Cov(), sp)
	case tables.MarkLigPos:
		return false, covers(st.LigatureCoverage, sp) || covers(st.MarkCoverage, sp)
	case tables.MarkMarkPos:
		return false, covers(st.Mark1Coverage, sp) || covers(st.Mark2Coverage, sp)
	case tables.ContextualPos:
		switch d := st.Data.(type) {
		case tables.ContextualPos1:
			return false, context1Involves(tables.SequenceContextFormat1(d), d.Cov(), sp)
		case tables.ContextualPos2:
			return false, context2Involves(tables.SequenceContextFormat2(d), d.Cov(), sp)
		case tables.ContextualPos3:
			return false, anyCovers(d.Coverages, sp)
		}
	case tables.ChainedContextualPos:
		switch d := st.Data.(type) {
		case tables.ChainedContextualPos1:
			return false, chained1Involves(tables.ChainedSequenceContextFormat1(d), d.Cov(), sp)
		case tables.ChainedContextualPos2:
			return false, chained2Involves(tables.ChainedSequenceContextFormat2(d), d.Cov(), sp)
		case tables.ChainedContextualPos3:
			return false, anyCovers(d.BacktrackCoverages, sp) || anyCovers(d.InputCoverages, sp) || anyCovers(d.LookaheadCoverages, sp)
		}
	}
	return false, true // a type the check does not read (an unresolved extension)
}

// zeroValue says whether a value record moves nothing.
func zeroValue(v tables.ValueRecord) bool {
	return v.XPlacement == 0 && v.YPlacement == 0 && v.XAdvance == 0 && v.YAdvance == 0 &&
		v.XPlaDevice == nil && v.YPlaDevice == nil && v.XAdvDevice == nil && v.YAdvDevice == nil
}

// context1Involves: the glyph sequences of a context rule.
func context1Involves(c tables.SequenceContextFormat1, cov tables.Coverage, sp tables.GlyphID) bool {
	if covers(cov, sp) {
		return true
	}
	for _, set := range c.SeqRuleSet {
		for _, rule := range set.SeqRule {
			if hasGlyph(rule.InputSequence, sp) {
				return true
			}
		}
	}
	return false
}

// context2Involves: the class sequences of a context rule, against the class of the space,
// which is 0 when the class definition does not list it.
func context2Involves(c tables.SequenceContextFormat2, cov tables.Coverage, sp tables.GlyphID) bool {
	if covers(cov, sp) {
		return true
	}
	cls := tables.GlyphID(classOf(c.ClassDef, sp))
	for _, set := range c.ClassSeqRuleSet {
		for _, rule := range set.SeqRule {
			if hasGlyph(rule.InputSequence, cls) {
				return true
			}
		}
	}
	return false
}

// chained1Involves: the glyph sequences of a chained context rule.
func chained1Involves(c tables.ChainedSequenceContextFormat1, cov tables.Coverage, sp tables.GlyphID) bool {
	if covers(cov, sp) {
		return true
	}
	for _, set := range c.ChainedSeqRuleSet {
		for _, rule := range set.ChainedSeqRules {
			if hasGlyph(rule.BacktrackSequence, sp) || hasGlyph(rule.InputSequence, sp) || hasGlyph(rule.LookaheadSequence, sp) {
				return true
			}
		}
	}
	return false
}

// chained2Involves: the class sequences of a chained context rule, each against the class of
// the space in its own class definition.
func chained2Involves(c tables.ChainedSequenceContextFormat2, cov tables.Coverage, sp tables.GlyphID) bool {
	if covers(cov, sp) {
		return true
	}
	back := tables.GlyphID(classOf(c.BacktrackClassDef, sp))
	in := tables.GlyphID(classOf(c.InputClassDef, sp))
	ahead := tables.GlyphID(classOf(c.LookaheadClassDef, sp))
	for _, set := range c.ChainedClassSeqRuleSet {
		for _, rule := range set.ChainedSeqRules {
			if hasGlyph(rule.BacktrackSequence, back) || hasGlyph(rule.InputSequence, in) || hasGlyph(rule.LookaheadSequence, ahead) {
				return true
			}
		}
	}
	return false
}
