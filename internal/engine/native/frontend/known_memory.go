package frontend

import (
	"github.com/samyfodil/wazy/internal/engine/native/ssa"
	"github.com/samyfodil/wazy/internal/wasm"
)

// knownMemoryMax is the most facts knownMemory keeps; the oldest goes first. Each load and store
// walks them, so the bound is also what one costs.
const knownMemoryMax = 24

// knownOffsetMax is the largest constant offset knownMemory takes: a 32-bit memory's are below it, and
// under it base plus offset plus size cannot wrap, so two ranges of one base compare as written.
const knownOffsetMax = 1 << 40

// memFact says that a load op of base plus offset reads value: a store wrote it there, or a load read
// it. key and reduced are base's identity: see baseKey.
type memFact struct {
	key     ssa.Value
	reduced bool
	offset  uint64
	size    uint8
	op      wasm.Opcode
	value   ssa.Value
}

// knownMemory is what is known of one memory's contents on every path to the instruction being
// lowered, as facts about ssa values that dominate it: loads of an address a store just wrote, or a
// load just read, take the value instead of reading it again. A load removed this way cannot have
// trapped: an access of the same range succeeded on the way here, and nothing since can have shrunk
// the memory.
//
// The facts hold while only instructions keepsMemory accepts run, and along straight-line code: across
// a block (no ssa block of its own), a br_if's fall through and the arms of an if, whose blocks have
// one predecessor. Everything else, a merge of paths included, forgets them. blk is the block the facts
// hold in; a current block that is another one, which nothing here was told of, forgets them too.
//
// A store forgets every fact it may overwrite: the ones of another base, whatever their offset (two
// bases may be any distance apart), and the ones of its own base it overlaps.
type knownMemory struct {
	blk   ssa.BasicBlock
	mem   wasm.Index
	facts []memFact
	// snaps holds the facts as they were at each open if, for its else arm and for what follows an
	// if whose then arm does not reach its end.
	snaps []memFact
}

// reset forgets every fact.
func (k *knownMemory) reset() {
	k.facts = k.facts[:0]
	k.blk = nil
}

// sync forgets the facts unless they are those of blk, the current block.
func (k *knownMemory) sync(blk ssa.BasicBlock) {
	if k.blk != blk {
		k.facts = k.facts[:0]
		k.blk = blk
	}
}

// moveTo carries the facts of the current block over to blk, which the caller knows to have that block
// as its only predecessor and to start where it ends.
func (k *knownMemory) moveTo(from, blk ssa.BasicBlock) {
	if k.blk != from {
		k.facts = k.facts[:0]
	}
	k.blk = blk
}

// snapshot saves the facts of blk, the current block, and returns where: see restore.
func (k *knownMemory) snapshot(blk ssa.BasicBlock) (start, n int32) {
	k.sync(blk)
	start = int32(len(k.snaps))
	k.snaps = append(k.snaps, k.facts...)
	return start, int32(len(k.facts))
}

// restore makes the facts snapshot saved at start those of blk, and drops, when last is set, that
// snapshot and the ones taken after it.
func (k *knownMemory) restore(start, n int32, blk ssa.BasicBlock, last bool) {
	k.facts = append(k.facts[:0], k.snaps[start:start+n]...)
	k.blk = blk
	if last {
		k.snaps = k.snaps[:start]
	}
}

// loadOpOf returns the load that reads back what the store op wrote, whole and of the same type, and
// how many bytes the store writes.
func loadOpOf(store wasm.Opcode) (load wasm.Opcode, size uint8) {
	switch store {
	case wasm.OpcodeI32Store:
		return wasm.OpcodeI32Load, 4
	case wasm.OpcodeI64Store:
		return wasm.OpcodeI64Load, 8
	case wasm.OpcodeF32Store:
		return wasm.OpcodeF32Load, 4
	case wasm.OpcodeF64Store:
		return wasm.OpcodeF64Load, 8
	case wasm.OpcodeI32Store8, wasm.OpcodeI64Store8:
		return 0, 1
	case wasm.OpcodeI32Store16, wasm.OpcodeI64Store16:
		return 0, 2
	case wasm.OpcodeI64Store32:
		return 0, 4
	}
	panic("BUG: not a store")
}

// baseKey returns what identifies the address base: itself, or, for the low 32 bits of a 64-bit value,
// that value and true, so that two narrowings of one value are one base.
func (c *Compiler) baseKey(base ssa.Value) (ssa.Value, bool) {
	if instr := c.ssaBuilder.InstructionOfValue(base); instr != nil && instr.Opcode() == ssa.OpcodeIreduce {
		return instr.Arg(), true
	}
	return base, false
}

// knownLoad returns the value a load op of base plus offset in memory mem reads, when it is known.
func (c *Compiler) knownLoad(mem wasm.Index, base ssa.Value, offset uint64, op wasm.Opcode) (ssa.Value, bool) {
	k := &c.known
	k.sync(c.ssaBuilder.CurrentBlock())
	if len(k.facts) == 0 || k.mem != mem {
		return ssa.ValueInvalid, false
	}
	key, reduced := c.baseKey(base)
	for i := range k.facts {
		if f := &k.facts[i]; f.key == key && f.reduced == reduced && f.offset == offset && f.op == op {
			return f.value, true
		}
	}
	return ssa.ValueInvalid, false
}

// noteLoad records that a load op of size bytes of base plus offset in memory mem read value.
func (c *Compiler) noteLoad(mem wasm.Index, base ssa.Value, offset uint64, size uint64, op wasm.Opcode, value ssa.Value) {
	if c.memoryShared[mem] || offset >= knownOffsetMax {
		return
	}
	k := &c.known
	k.sync(c.ssaBuilder.CurrentBlock())
	if k.mem != mem {
		// Two memory indexes may be one memory, when both are imports: one's facts at a time.
		k.facts = k.facts[:0]
		k.mem = mem
	}
	key, reduced := c.baseKey(base)
	k.add(memFact{key: key, reduced: reduced, offset: offset, size: uint8(size), op: op, value: value})
}

// noteStore forgets what the store op of value to base plus offset in memory mem may overwrite, and
// records what it wrote where a load reads exactly that back.
func (c *Compiler) noteStore(mem wasm.Index, base ssa.Value, offset uint64, op wasm.Opcode, value ssa.Value) {
	k := &c.known
	k.sync(c.ssaBuilder.CurrentBlock())
	if c.memoryShared[mem] || offset >= knownOffsetMax || k.mem != mem {
		k.facts = k.facts[:0]
		k.mem = mem
		if c.memoryShared[mem] || offset >= knownOffsetMax {
			return
		}
	}
	load, size := loadOpOf(op)
	key, reduced := c.baseKey(base)
	kept := k.facts[:0]
	for _, f := range k.facts {
		if f.key == key && f.reduced == reduced && (f.offset+uint64(f.size) <= offset || offset+uint64(size) <= f.offset) {
			kept = append(kept, f)
		}
	}
	k.facts = kept
	if load != 0 {
		k.add(memFact{key: key, reduced: reduced, offset: offset, size: size, op: load, value: value})
	}
}

func (k *knownMemory) add(f memFact) {
	if len(k.facts) == knownMemoryMax {
		copy(k.facts, k.facts[1:])
		k.facts = k.facts[:knownMemoryMax-1]
	}
	k.facts = append(k.facts, f)
}

// keepsMemory reports whether the instruction op can never write memory, nor let anything else run:
// locals, globals, constants, arithmetic, comparisons, conversions, selects and loads. A store
// settles what it leaves known itself (noteStore), and so does the structured control knownMemory
// follows (keepsKnownAcross).
func keepsMemory(op wasm.Opcode) bool {
	switch {
	case op == wasm.OpcodeLocalGet, op == wasm.OpcodeLocalSet, op == wasm.OpcodeLocalTee,
		op == wasm.OpcodeGlobalGet, op == wasm.OpcodeGlobalSet, op == wasm.OpcodeDrop,
		op == wasm.OpcodeSelect, op == wasm.OpcodeTypedSelect, op == wasm.OpcodeNop:
		return true
	case wasm.OpcodeI32Load <= op && op <= wasm.OpcodeI64Load32U:
		return true
	case wasm.OpcodeI32Store <= op && op <= wasm.OpcodeI64Store32:
		return true
	case wasm.OpcodeI32Const <= op && op <= wasm.OpcodeI64Extend32S:
		return true
	}
	return false
}

// keepsKnownAcross reports whether op is control whose lowering says itself what stays known: see
// knownMemory.
func keepsKnownAcross(op wasm.Opcode) bool {
	switch op {
	case wasm.OpcodeBlock, wasm.OpcodeIf, wasm.OpcodeElse, wasm.OpcodeEnd, wasm.OpcodeBrIf:
		return true
	}
	return false
}
