package ssa

// extendCSEKey identifies a zero extension or narrowing of one value.
type extendCSEKey struct {
	op  Opcode
	typ Type
	u1  uint64
	arg ValueID
}

// passLocalExtendCSEOpt merges, within each block, the repeated zero
// extensions (UExtend) and narrowings (Ireduce) of the same value into the
// first one. It runs only for functions with guard-page accesses (see
// Builder.MarkNextAccessMayFault): the frontend computes each such address as
// base + zext(ireduce(zext(index))), and the narrowing is an explicit move that
// it cannot share between accesses whose index is the same value under two
// SSA names (a local read before and after its block parameter was found
// redundant). Both instructions are pure, so the later copy computes exactly
// what the earlier one, in the same block and before it, already holds.
func passLocalExtendCSEOpt(b *builder) {
	seen := b.extendCSE
	if seen == nil {
		seen = make(map[extendCSEKey]Value)
		b.extendCSE = seen
	}
	for blk := b.blockIteratorBegin(); blk != nil; blk = b.blockIteratorNext() {
		clear(seen)
		for cur := blk.rootInstr; cur != nil; cur = cur.next {
			if cur.opcode != OpcodeUExtend && cur.opcode != OpcodeIreduce {
				continue
			}
			cur.v = b.resolveAlias(cur.v)
			k := extendCSEKey{op: cur.opcode, typ: cur.typ, u1: cur.u1, arg: cur.v.ID()}
			if prev, ok := seen[k]; ok {
				b.alias(cur.rValue, prev)
			} else {
				seen[k] = cur.rValue
			}
		}
	}
	clear(seen)
}
