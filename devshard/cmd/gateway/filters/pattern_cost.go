package filters

import (
	"fmt"
	"regexp/syntax"
)

// xgrammar 0.2.7 unrolls bounded repeats and compiles a pattern in time that
// grows with repeats x optional slots plus unrolled length (xgrammar#972);
// 384 is a few seconds with mainnet vocabularies. Each field compiles again.
const (
	maxPatternScore       = 384
	maxRequestRepeatScore = 4096
	maxExpandedBound      = 128 // larger bounds are not unrolled
	loopCopies            = 4
)

// patternScore counts every repeat in pattern, group repeats unrolled: the
// repeats, their optional slots and their mandatory characters.
func patternScore(pattern string) (c repeatCount, err error) {
	re, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil {
		return c, err
	}
	if loopOverEmpty(re) {
		return c, fmt.Errorf("repeat over a group that can match empty")
	}
	return countRepeats(re, 1), nil
}

// loopOverEmpty reports an unbounded repeat of a body that can match empty, like (a?)*:
// xgrammar 0.2.3 keeps every split alive and the per-token mask grows each step.
func loopOverEmpty(re *syntax.Regexp) bool {
	switch re.Op {
	case syntax.OpStar, syntax.OpPlus:
		if nullable(re.Sub[0]) {
			return true
		}
	case syntax.OpRepeat:
		if re.Max < 0 && nullable(re.Sub[0]) {
			return true
		}
	}
	for _, sub := range re.Sub {
		if loopOverEmpty(sub) {
			return true
		}
	}
	return false
}

func nullable(re *syntax.Regexp) bool {
	switch re.Op {
	case syntax.OpLiteral:
		return len(re.Rune) == 0
	case syntax.OpCharClass, syntax.OpAnyChar, syntax.OpAnyCharNotNL, syntax.OpNoMatch:
		return false
	case syntax.OpStar, syntax.OpQuest:
		return true
	case syntax.OpRepeat:
		return re.Min == 0 || nullable(re.Sub[0])
	case syntax.OpAlternate:
		for _, sub := range re.Sub {
			if nullable(sub) {
				return true
			}
		}
		return false
	case syntax.OpPlus, syntax.OpCapture, syntax.OpConcat:
		for _, sub := range re.Sub {
			if !nullable(sub) {
				return false
			}
		}
		return true
	}
	return true // empty match and anchors
}

// plain counts classes outside repeats (literals compile for free): cheap per
// pattern, but each field still compiles them.
type repeatCount struct{ repeats, slots, fixed, plain int }

// score is repeats x optional slots (at least two repeats) plus the
// unrolled mandatory length.
func (c repeatCount) score() int { return max(c.repeats, 2)*c.slots + c.fixed }

func countRepeats(re *syntax.Regexp, mult int) (c repeatCount) {
	lo, hi := 0, 1
	switch re.Op {
	case syntax.OpRepeat:
		if re.Max > maxExpandedBound {
			return c
		}
		lo, hi = re.Min, re.Max
		copies := max(hi, 1)
		if hi < 0 {
			// {n,} is a loop, like * and +.
			hi, copies = lo+1, lo+loopCopies
		}
		if literalLed(re.Sub[0]) {
			// Copies separated by a literal compile in linear time.
			if inner := countRepeats(re.Sub[0], 1); inner.repeats > 0 {
				return repeatCount{fixed: mult * copies * inner.score()}
			}
		}
		// The body unrolls once per copy.
		if inner := countRepeats(re.Sub[0], mult*copies); inner.repeats > 0 {
			return inner
		}
	case syntax.OpPlus:
		lo = 1
		fallthrough
	case syntax.OpQuest, syntax.OpStar:
		if inner := countRepeats(re.Sub[0], mult); inner.repeats > 0 {
			if literalLed(re.Sub[0]) {
				return repeatCount{fixed: mult * inner.score(), plain: inner.plain}
			}
			if re.Op == syntax.OpQuest {
				return inner
			}
			// An unbounded loop over a chain costs like several copies.
			return countRepeats(re.Sub[0], mult*loopCopies)
		}
	case syntax.OpCharClass, syntax.OpAnyChar, syntax.OpAnyCharNotNL:
		return repeatCount{plain: mult}
	default:
		for _, sub := range re.Sub {
			inner := countRepeats(sub, mult)
			c.repeats += inner.repeats
			c.slots += inner.slots
			c.fixed += inner.fixed
			c.plain += inner.plain
		}
		return c
	}
	n := mult * maxLen(re.Sub[0])
	c = repeatCount{fixed: n * lo}
	if hi > lo {
		c.repeats, c.slots = mult, n*(hi-lo)
	}
	return c
}

// literalLed reports whether re starts with a literal it cannot skip.
func literalLed(re *syntax.Regexp) bool {
	for re.Op == syntax.OpCapture || re.Op == syntax.OpConcat && len(re.Sub) > 0 {
		re = re.Sub[0]
	}
	return re.Op == syntax.OpLiteral
}

// maxLen is the longest match of a repeat body, with unbounded parts as one.
func maxLen(re *syntax.Regexp) int {
	switch re.Op {
	case syntax.OpLiteral:
		return len(re.Rune)
	case syntax.OpCharClass, syntax.OpAnyChar, syntax.OpAnyCharNotNL:
		return 1
	case syntax.OpRepeat:
		return max(re.Max, 1) * maxLen(re.Sub[0])
	case syntax.OpConcat:
		n := 0
		for _, sub := range re.Sub {
			n += maxLen(sub)
		}
		return n
	case syntax.OpCapture, syntax.OpStar, syntax.OpPlus, syntax.OpQuest, syntax.OpAlternate:
		n := 0
		for _, sub := range re.Sub {
			n = max(n, maxLen(sub))
		}
		return n
	}
	return 0
}

// checkRepeatRun returns the pattern's compile score.
func checkRepeatRun(pattern string) (int, error) {
	c, err := patternScore(pattern)
	if err != nil {
		return 0, err
	}
	if c.score() > maxPatternScore {
		return 0, fmt.Errorf("compile score %d (%d repeats over %d optional slots, %d fixed) exceeds limit %d", c.score(), c.repeats, c.slots, c.fixed, maxPatternScore)
	}
	return c.score() + c.plain, nil
}
