package ssa

import (
	"fmt"
	"testing"

	"github.com/samyfodil/wazy/internal/testing/require"
)

// narrowAndStore inserts a narrowing of x into the current block and a store of it, which keeps it
// alive.
func narrowAndStore(b *builder, x, ptr Value) {
	red := b.AllocateInstruction().AsIreduce(x, TypeI32).Insert(b).Return()
	b.AllocateInstruction().AsStore(OpcodeStore, red, ptr, 0).Insert(b)
}

// narrowings runs the passes that passLocalExtendCSEOpt needs and the one that drops what it merged,
// and returns how many narrowings each block is left with, by block ID.
func narrowings(b *builder) map[BasicBlockID]int {
	passCalculateImmediateDominators(b)
	passLocalExtendCSEOpt(b)
	passDeadCodeEliminationOpt(b)
	left := map[BasicBlockID]int{}
	for blk := b.blockIteratorBegin(); blk != nil; blk = b.blockIteratorNext() {
		for cur := blk.rootInstr; cur != nil; cur = cur.next {
			if cur.opcode == OpcodeIreduce {
				left[blk.ID()]++
			}
		}
	}
	return left
}

// TestPassLocalExtendCSEOpt_dominated checks which blocks keep their own narrowing of a value that
// other blocks narrow too: a block that another one with the narrowing dominates from close by does
// not, and every other block does.
func TestPassLocalExtendCSEOpt_dominated(t *testing.T) {
	// diamond builds entry -> (then | else) -> merge, with a narrowing of the same value in the blocks
	// that in names.
	diamond := func(in string) (b *builder, entry, then, els, merge BasicBlock) {
		b = NewBuilder().(*builder)
		entry, then, els, merge = b.AllocateBasicBlock(), b.AllocateBasicBlock(), b.AllocateBasicBlock(), b.AllocateBasicBlock()
		x, ptr, cond := entry.AddParam(b, TypeI64), entry.AddParam(b, TypeI64), entry.AddParam(b, TypeI32)
		for _, blk := range []struct {
			name string
			blk  BasicBlock
			end  func()
		}{
			{"e", entry, func() {
				b.AllocateInstruction().AsBrnz(cond, ValuesNil, then).Insert(b)
				b.AllocateInstruction().AsJump(ValuesNil, els).Insert(b)
			}},
			{"t", then, func() { b.AllocateInstruction().AsJump(ValuesNil, merge).Insert(b) }},
			{"l", els, func() { b.AllocateInstruction().AsJump(ValuesNil, merge).Insert(b) }},
			{"m", merge, func() { b.AllocateInstruction().AsReturn(ValuesNil).Insert(b) }},
		} {
			b.SetCurrentBlock(blk.blk)
			for _, c := range in {
				if string(c) == blk.name {
					narrowAndStore(b, x, ptr)
				}
			}
			blk.end()
		}
		for _, blk := range []BasicBlock{entry, then, els, merge} {
			b.Seal(blk)
		}
		return
	}

	t.Run("the entry's serves every block", func(t *testing.T) {
		b, entry, _, _, _ := diamond("etlm")
		require.Equal(t, map[BasicBlockID]int{entry.ID(): 1}, narrowings(b))
	})
	t.Run("two in one block and one below", func(t *testing.T) {
		b, entry, _, _, _ := diamond("eem")
		require.Equal(t, map[BasicBlockID]int{entry.ID(): 1}, narrowings(b))
	})
	t.Run("an arm's serves neither the other arm nor the merge", func(t *testing.T) {
		b, _, then, els, merge := diamond("tlm")
		require.Equal(t, map[BasicBlockID]int{then.ID(): 1, els.ID(): 1, merge.ID(): 1}, narrowings(b))
	})
	t.Run("an arm's and the merge's", func(t *testing.T) {
		b, _, then, _, merge := diamond("tm")
		require.Equal(t, map[BasicBlockID]int{then.ID(): 1, merge.ID(): 1}, narrowings(b))
	})
	t.Run("the other arm's and the merge's", func(t *testing.T) {
		b, _, _, els, merge := diamond("lm")
		require.Equal(t, map[BasicBlockID]int{els.ID(): 1, merge.ID(): 1}, narrowings(b))
	})
	t.Run("the merge's serves no arm", func(t *testing.T) {
		b, _, then, _, merge := diamond("mt")
		require.Equal(t, map[BasicBlockID]int{then.ID(): 1, merge.ID(): 1}, narrowings(b))
	})

	// A line of blocks with a narrowing in the first and in the one that is distance blocks below it.
	for distance := 1; distance <= extendCSEDominatorWalk+2; distance++ {
		t.Run(fmt.Sprintf("%d blocks below", distance), func(t *testing.T) {
			b := NewBuilder().(*builder)
			blks := make([]BasicBlock, distance+1)
			for i := range blks {
				blks[i] = b.AllocateBasicBlock()
			}
			x, ptr := blks[0].AddParam(b, TypeI64), blks[0].AddParam(b, TypeI64)
			for i, blk := range blks {
				b.SetCurrentBlock(blk)
				if i == 0 || i == distance {
					narrowAndStore(b, x, ptr)
				}
				if i == distance {
					b.AllocateInstruction().AsReturn(ValuesNil).Insert(b)
				} else {
					b.AllocateInstruction().AsJump(ValuesNil, blks[i+1]).Insert(b)
				}
			}
			for _, blk := range blks {
				b.Seal(blk)
			}
			want := map[BasicBlockID]int{blks[0].ID(): 1}
			if distance > extendCSEDominatorWalk {
				want[blks[distance].ID()] = 1
			}
			require.Equal(t, want, narrowings(b))
		})
	}

	// The builder is reused for the next function: what the pass met in one must not serve the next.
	t.Run("a reused builder", func(t *testing.T) {
		b, entry, _, _, _ := diamond("e")
		require.Equal(t, map[BasicBlockID]int{entry.ID(): 1}, narrowings(b))
		b.Init(&Signature{})
		entry2, next := b.AllocateBasicBlock(), b.AllocateBasicBlock()
		x, ptr := entry2.AddParam(b, TypeI64), entry2.AddParam(b, TypeI64)
		b.SetCurrentBlock(entry2)
		b.AllocateInstruction().AsJump(ValuesNil, next).Insert(b)
		b.SetCurrentBlock(next)
		narrowAndStore(b, x, ptr)
		b.AllocateInstruction().AsReturn(ValuesNil).Insert(b)
		b.Seal(entry2)
		b.Seal(next)
		require.Equal(t, map[BasicBlockID]int{next.ID(): 1}, narrowings(b))
	})
}
