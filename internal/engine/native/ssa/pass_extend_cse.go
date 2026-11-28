package ssa

// extendCSEKey identifies a zero extension or narrowing of one value.
type extendCSEKey struct {
	op  Opcode
	typ Type
	u1  uint64
	arg ValueID
}

// extendCSEValue is an extension or narrowing that passLocalExtendCSEOpt met, and the block it is in.
type extendCSEValue struct {
	v   Value
	blk *basicBlock
}

// extendCSEDominatorWalk bounds how many immediate dominators passLocalExtendCSEOpt climbs from a
// block to find the block of an earlier copy. A copy further up is not found, and stays.
const extendCSEDominatorWalk = 8

// passLocalExtendCSEOpt merges the repeated zero extensions (UExtend) and
// narrowings (Ireduce) of the same value into the first one, within each
// block and from a block into the blocks it dominates from close by (see
// extendCSEDominatorWalk). It runs only for functions with guard-page
// accesses (see Builder.MarkNextAccessMayFault): the frontend computes each
// such address as base + zext(ireduce(zext(index))), and the narrowing is an
// explicit move that it cannot share between accesses whose index is the same
// value under two SSA names (a local read before and after its block
// parameter was found redundant), or between accesses in two blocks (a
// narrowed address that is read, tested, and read again where the test
// passes). Both instructions are pure, so the later copy computes exactly
// what the earlier one already holds: the earlier one is before it in the
// same block, or in a block that every path to the later one goes through.
//
// The blocks come in reverse post-order, so a block's dominators come before it.
func passLocalExtendCSEOpt(b *builder) {
	seen := b.extendCSE
	if seen == nil {
		seen = make(map[extendCSEKey]extendCSEValue)
		b.extendCSE = seen
	}
	// The builder serves one function after another, and a block of this one may be a block of the last.
	clear(seen)
	for blk := b.blockIteratorBegin(); blk != nil; blk = b.blockIteratorNext() {
		for cur := blk.rootInstr; cur != nil; cur = cur.next {
			if cur.opcode != OpcodeUExtend && cur.opcode != OpcodeIreduce {
				continue
			}
			cur.v = b.resolveAlias(cur.v)
			k := extendCSEKey{op: cur.opcode, typ: cur.typ, u1: cur.u1, arg: cur.v.ID()}
			if prev, ok := seen[k]; ok && b.dominatesFromCloseBy(prev.blk, blk) {
				b.alias(cur.rValue, prev.v)
			} else {
				seen[k] = extendCSEValue{v: cur.rValue, blk: blk}
			}
		}
	}
}

// dominatesFromCloseBy says whether d is n or one of the first extendCSEDominatorWalk dominators of n.
// False does not mean that d does not dominate n.
func (b *builder) dominatesFromCloseBy(d, n *basicBlock) bool {
	for i := 0; ; i++ {
		if n == d {
			return true
		}
		if i == extendCSEDominatorWalk || int(n.id) >= len(b.dominators) {
			return false
		}
		idom := b.dominators[n.id]
		if idom == nil || idom == n {
			return false
		}
		n = idom
	}
}
