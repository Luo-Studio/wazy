;; Differential test module for the frontend's knownMemory (loads that take the value a store wrote or a
;; load read) and foldIntBinary. Every function has the signature (b c: i32, v w: i64, f: i32) -> i64:
;; b and c are addresses that may be equal, overlap or be far apart, f picks paths.
;; Built with: wasm-as --enable-bulk-memory known_memory.wat -o known_memory.wasm
(module
 (type $t (func (param i32 i32 i64 i64 i32) (result i64)))
 (memory (export "memory") 1 4)
 (global $g (mut i64) (i64.const 0))
 (table 2 funcref)
 (elem (i32.const 0) $clobber $nop)

 (func $clobber (type $t)
  (i64.store (local.get 0) (i64.const 0x1111111111111111))
  (i64.const 0))
 (func $nop (type $t) (i64.const 0))

 ;; A load right after the store of its address.
 (func (export "store_load") (type $t)
  (i64.store (local.get 0) (local.get 2))
  (i64.load (local.get 0)))

 ;; Stores at other offsets of the same base in between: the first value stays known.
 (func (export "same_base_other_offsets") (type $t)
  (i64.store (local.get 0) (local.get 2))
  (i64.store offset=8 (local.get 0) (local.get 3))
  (i32.store offset=16 (local.get 0) (local.get 4))
  (i64.add
   (i64.add (i64.load (local.get 0)) (i64.load offset=8 (local.get 0)))
   (i64.extend_i32_u (i32.load offset=16 (local.get 0)))))

 ;; A store that overlaps the first one by half, at the same base.
 (func (export "overlap_same_base") (type $t)
  (i64.store (local.get 0) (local.get 2))
  (i32.store offset=4 (local.get 0) (local.get 4))
  (i64.load (local.get 0)))

 ;; A wider store over a narrower known one, and a narrower over a wider, from below.
 (func (export "overlap_from_below") (type $t)
  (i64.store offset=8 (local.get 0) (local.get 2))
  (i64.store offset=4 (local.get 0) (local.get 3))
  (i64.add (i64.load offset=8 (local.get 0)) (i64.load offset=4 (local.get 0))))

 ;; A byte store into the middle of a known value.
 (func (export "byte_into_known") (type $t)
  (i64.store (local.get 0) (local.get 2))
  (i64.store8 offset=3 (local.get 0) (local.get 3))
  (i64.store16 offset=9 (local.get 0) (local.get 3))
  (i64.add (i64.load (local.get 0)) (i64.load offset=8 (local.get 0))))

 ;; A store through another base, which may be the same address or overlap it.
 (func (export "other_base") (type $t)
  (i64.store (local.get 0) (local.get 2))
  (i64.store (local.get 1) (local.get 3))
  (i64.add (i64.load (local.get 0)) (i64.load (local.get 1))))

 ;; Two loads of one address with a store through another base between, and two with none.
 (func (export "load_load") (type $t)
  (local $x i64) (local $y i64)
  (local.set $x (i64.load (local.get 0)))
  (local.set $y (i64.load (local.get 0)))
  (i64.store (local.get 1) (local.get 2))
  (i64.add
   (i64.add (local.get $x) (i64.mul (local.get $y) (i64.const 3)))
   (i64.mul (i64.load (local.get 0)) (i64.const 5))))

 ;; Narrow and extending loads of a known 64-bit value, and of each other.
 (func (export "narrow_loads") (type $t)
  (i64.store (local.get 0) (local.get 2))
  (i64.add
   (i64.add
    (i64.add (i64.load8_u (local.get 0)) (i64.load8_s offset=7 (local.get 0)))
    (i64.add (i64.load16_s (local.get 0)) (i64.load32_u (local.get 0))))
   (i64.add
    (i64.add (i64.load32_s (local.get 0)) (i64.load32_s (local.get 0)))
    (i64.add (i64.extend_i32_s (i32.load (local.get 0))) (i64.extend_i32_u (i32.load16_u offset=2 (local.get 0)))))))

 ;; A store of one type read back as another.
 (func (export "other_type") (type $t)
  (f64.store (local.get 0) (f64.convert_i64_s (local.get 2)))
  (i32.store offset=8 (local.get 0) (local.get 4))
  (i64.add
   (i64.load (local.get 0))
   (i64.add
    (i64.trunc_sat_f64_s (f64.load (local.get 0)))
    (i64.reinterpret_f64 (f64.promote_f32 (f32.load offset=8 (local.get 0)))))))

 ;; An if with no else whose arm writes through the other base and reaches the end.
 (func (export "if_arm_writes") (type $t)
  (i64.store (local.get 0) (local.get 2))
  (if (local.get 4)
   (then (i64.store (local.get 1) (local.get 3))))
  (i64.load (local.get 0)))

 ;; An if with no else whose arm writes and leaves: what follows has only the path around it.
 (func (export "if_arm_leaves") (type $t)
  (block $out
   (i64.store (local.get 0) (local.get 2))
   (if (local.get 4)
    (then
     (i64.store (local.get 1) (local.get 3))
     (br $out)))
   (return (i64.add (i64.load (local.get 0)) (i64.const 1))))
  (i64.load (local.get 0)))

 ;; An if with both arms: one writes, one reads.
 (func (export "if_else") (type $t)
  (local $r i64)
  (i64.store (local.get 0) (local.get 2))
  (if (i32.and (local.get 4) (i32.const 1))
   (then (i64.store (local.get 1) (local.get 3)))
   (else (local.set $r (i64.load (local.get 0)))))
  (i64.add (local.get $r) (i64.load (local.get 0))))

 ;; An if whose then arm leaves: what follows has only the else arm, which wrote.
 (func (export "if_else_then_leaves") (type $t)
  (block $out
   (i64.store (local.get 0) (local.get 2))
   (if (i32.and (local.get 4) (i32.const 1))
    (then (br $out))
    (else (i64.store (local.get 1) (local.get 3))))
   (return (i64.add (i64.load (local.get 0)) (i64.load (local.get 1)))))
  (i64.load (local.get 0)))

 ;; An if whose else arm leaves after a write: what follows has only the then arm, which wrote.
 (func (export "if_else_else_leaves") (type $t)
  (block $out
   (i64.store (local.get 0) (local.get 2))
   (if (i32.and (local.get 4) (i32.const 1))
    (then (i64.store (local.get 1) (local.get 3)))
    (else (i64.store offset=8 (local.get 1) (local.get 3)) (br $out)))
   (return (i64.add (i64.load (local.get 0)) (i64.load (local.get 1)))))
  (i64.add (i64.load (local.get 0)) (i64.load offset=8 (local.get 0))))

 ;; Nested ifs: the inner arm leaves, the outer arm wrote before it.
 (func (export "nested_if") (type $t)
  (block $out
   (i64.store (local.get 0) (local.get 2))
   (if (i32.and (local.get 4) (i32.const 1))
    (then
     (i64.store (local.get 1) (local.get 3))
     (if (i32.and (local.get 4) (i32.const 2))
      (then (br $out)))
     (i64.store offset=8 (local.get 0) (i64.load (local.get 0)))))
   (return (i64.add (i64.load (local.get 0)) (i64.load offset=8 (local.get 0)))))
  (i64.sub (i64.load (local.get 0)) (i64.const 7)))

 ;; A br_if: the path on reads, and so does the path out, which a second br_if also takes after a write.
 (func (export "br_if_paths") (type $t)
  (block $out
   (i64.store (local.get 0) (local.get 2))
   (br_if $out (i32.and (local.get 4) (i32.const 1)))
   (i64.store offset=8 (local.get 0) (i64.load (local.get 0)))
   (i64.store (local.get 1) (local.get 3))
   (br_if $out (i32.and (local.get 4) (i32.const 2)))
   (return (i64.add (i64.load (local.get 0)) (i64.load offset=8 (local.get 0)))))
  (i64.add (i64.load (local.get 0)) (i64.const 100)))

 ;; A block whose end only falls through, and one that a br_if also reaches.
 (func (export "block_ends") (type $t)
  (local $r i64)
  (i64.store (local.get 0) (local.get 2))
  (block
   (local.set $r (i64.load (local.get 0))))
  (local.set $r (i64.add (local.get $r) (i64.load (local.get 0))))
  (block $b
   (br_if $b (i32.and (local.get 4) (i32.const 1)))
   (i64.store (local.get 1) (local.get 3)))
  (i64.add (local.get $r) (i64.load (local.get 0))))

 ;; A loop whose body writes through the other base and reads the first.
 (func (export "loop_writes") (type $t)
  (local $i i32) (local $r i64)
  (i64.store (local.get 0) (local.get 2))
  (loop $l
   (local.set $r (i64.add (local.get $r) (i64.load (local.get 0))))
   (i64.store (local.get 1) (i64.add (local.get 3) (i64.extend_i32_u (local.get $i))))
   (local.set $i (i32.add (local.get $i) (i32.const 1)))
   (br_if $l (i32.lt_u (local.get $i) (i32.and (local.get 4) (i32.const 3)))))
  (i64.add (local.get $r) (i64.load (local.get 0))))

 ;; A br_table between a store and the loads.
 (func (export "br_table_paths") (type $t)
  (i64.store (local.get 0) (local.get 2))
  (block $c
   (block $b
    (block $a
     (br_table $a $b $c (i32.and (local.get 4) (i32.const 3))))
    (i64.store (local.get 1) (local.get 3))
    (br $c))
   (i64.store offset=4 (local.get 1) (local.get 3)))
  (i64.load (local.get 0)))

 ;; Calls, direct and indirect, between a store and its load: the callee writes the address.
 (func (export "call_between") (type $t)
  (local $r i64)
  (i64.store (local.get 0) (local.get 2))
  (drop (call $nop (local.get 0) (local.get 1) (local.get 2) (local.get 3) (local.get 4)))
  (local.set $r (i64.load (local.get 0)))
  (i64.store (local.get 0) (local.get 3))
  (drop (call_indirect (type $t) (local.get 0) (local.get 1) (local.get 2) (local.get 3) (local.get 4)
   (i32.and (local.get 4) (i32.const 1))))
  (local.set $r (i64.add (local.get $r) (i64.load (local.get 0))))
  (i64.store (local.get 0) (local.get 2))
  (if (i32.and (local.get 4) (i32.const 2))
   (then (drop (call $clobber (local.get 0) (local.get 1) (local.get 2) (local.get 3) (local.get 4)))))
  (i64.add (local.get $r) (i64.load (local.get 0))))

 ;; Bulk memory operations between a store and its load.
 (func (export "bulk_between") (type $t)
  (local $r i64)
  (i64.store (local.get 0) (local.get 2))
  (memory.fill (local.get 1) (i32.const 0x5a) (i32.const 8))
  (local.set $r (i64.load (local.get 0)))
  (i64.store (local.get 0) (local.get 3))
  (memory.copy (local.get 0) (local.get 1) (i32.const 8))
  (i64.add (local.get $r) (i64.load (local.get 0))))

 ;; memory.grow between a store and loads, and a global written between.
 (func (export "grow_between") (type $t)
  (local $r i64)
  (i64.store (local.get 0) (local.get 2))
  (global.set $g (local.get 3))
  (local.set $r (i64.load (local.get 0)))
  (drop (memory.grow (i32.and (local.get 4) (i32.const 1))))
  (i64.add (i64.add (local.get $r) (i64.load (local.get 0))) (global.get $g)))

 ;; The same address through two narrowings of one 64-bit value, and through one of a value that is
 ;; 2^32 more: the same address, another base.
 (func (export "wrapped_bases") (type $t)
  (local $p i64) (local $q i64)
  (local.set $p (i64.extend_i32_u (local.get 0)))
  (local.set $q (i64.add (local.get $p) (i64.const 0x100000000)))
  (i64.store (i32.wrap_i64 (local.get $p)) (local.get 2))
  (i64.store offset=8 (i32.wrap_i64 (local.get $p)) (local.get 3))
  (i64.store offset=8 (i32.wrap_i64 (local.get $q)) (i64.const 77))
  (i64.add (i64.load (i32.wrap_i64 (local.get $p))) (i64.load offset=8 (i32.wrap_i64 (local.get $p)))))

 ;; A 4-byte store that fits and an 8-byte load of the same address that may not.
 (func (export "wider_load_traps") (type $t)
  (i32.store (local.get 0) (local.get 4))
  (i64.load (local.get 0)))

 ;; A load whose value is dropped, then the same load: the first one still traps out of bounds.
 (func (export "dropped_load_traps") (type $t)
  (drop (i64.load (local.get 0)))
  (i64.load (local.get 0)))

 ;; More stores at one base than are kept, then every load.
 (func (export "many_facts") (type $t)
  (local $i i32) (local $r i64)
  (i64.store offset=0 (local.get 0) (local.get 2))
  (i64.store offset=8 (local.get 0) (local.get 3))
  (i64.store offset=16 (local.get 0) (i64.add (local.get 2) (i64.const 1)))
  (i64.store offset=24 (local.get 0) (i64.add (local.get 2) (i64.const 2)))
  (i64.store offset=32 (local.get 0) (i64.add (local.get 2) (i64.const 3)))
  (i64.store offset=40 (local.get 0) (i64.add (local.get 2) (i64.const 4)))
  (i64.store offset=48 (local.get 0) (i64.add (local.get 2) (i64.const 5)))
  (i64.store offset=56 (local.get 0) (i64.add (local.get 2) (i64.const 6)))
  (i64.store offset=64 (local.get 0) (i64.add (local.get 2) (i64.const 7)))
  (i64.store offset=72 (local.get 0) (i64.add (local.get 2) (i64.const 8)))
  (i64.store offset=80 (local.get 0) (i64.add (local.get 2) (i64.const 9)))
  (i64.store offset=88 (local.get 0) (i64.add (local.get 2) (i64.const 10)))
  (i64.store offset=96 (local.get 0) (i64.add (local.get 2) (i64.const 11)))
  (i64.store offset=104 (local.get 0) (i64.add (local.get 2) (i64.const 12)))
  (i64.store offset=112 (local.get 0) (i64.add (local.get 2) (i64.const 13)))
  (i64.store offset=120 (local.get 0) (i64.add (local.get 2) (i64.const 14)))
  (i64.store offset=128 (local.get 0) (i64.add (local.get 2) (i64.const 15)))
  (i64.store offset=136 (local.get 0) (i64.add (local.get 2) (i64.const 16)))
  (i64.store offset=144 (local.get 0) (i64.add (local.get 2) (i64.const 17)))
  (i64.store offset=152 (local.get 0) (i64.add (local.get 2) (i64.const 18)))
  (i64.store offset=160 (local.get 0) (i64.add (local.get 2) (i64.const 19)))
  (i64.store offset=168 (local.get 0) (i64.add (local.get 2) (i64.const 20)))
  (i64.store offset=176 (local.get 0) (i64.add (local.get 2) (i64.const 21)))
  (i64.store offset=184 (local.get 0) (i64.add (local.get 2) (i64.const 22)))
  (i64.store offset=192 (local.get 0) (i64.add (local.get 2) (i64.const 23)))
  (i64.store offset=200 (local.get 0) (i64.add (local.get 2) (i64.const 24)))
  (i64.store offset=100 (local.get 1) (local.get 3))
  (loop $l
   (local.set $r (i64.add (i64.mul (local.get $r) (i64.const 31))
    (i64.load (i32.add (local.get 0) (i32.shl (local.get $i) (i32.const 3))))))
   (local.set $i (i32.add (local.get $i) (i32.const 1)))
   (br_if $l (i32.lt_u (local.get $i) (i32.const 26))))
  (i64.add
   (i64.add (local.get $r) (i64.load offset=0 (local.get 0)))
   (i64.add (i64.load offset=96 (local.get 0)) (i64.load offset=200 (local.get 0)))))

 ;; Constants that go through memory and meet integer instructions: folded, against the interpreter.
 (func (export "fold64") (type $t)
  (local $r i64)
  (i64.store (local.get 0) (i64.const 0xfedcba9876543210))
  (i64.store offset=8 (local.get 0) (i64.const 0x00000000000000c5))
  (local.set $r (i64.add (i64.load (local.get 0)) (i64.load offset=8 (local.get 0))))
  (local.set $r (i64.xor (local.get $r) (i64.sub (i64.load (local.get 0)) (i64.load offset=8 (local.get 0)))))
  (local.set $r (i64.add (local.get $r) (i64.mul (i64.load (local.get 0)) (i64.load offset=8 (local.get 0)))))
  (local.set $r (i64.xor (local.get $r) (i64.and (i64.load (local.get 0)) (i64.const -65536))))
  (local.set $r (i64.add (local.get $r) (i64.or (i64.load (local.get 0)) (i64.const 65279))))
  (local.set $r (i64.xor (local.get $r) (i64.xor (i64.load (local.get 0)) (i64.load offset=8 (local.get 0)))))
  (local.set $r (i64.add (local.get $r) (i64.shl (i64.load (local.get 0)) (i64.load offset=8 (local.get 0)))))
  (local.set $r (i64.xor (local.get $r) (i64.shr_u (i64.load (local.get 0)) (i64.load offset=8 (local.get 0)))))
  (local.set $r (i64.add (local.get $r) (i64.shr_s (i64.load (local.get 0)) (i64.load offset=8 (local.get 0)))))
  (local.set $r (i64.xor (local.get $r) (i64.rotl (i64.load (local.get 0)) (i64.load offset=8 (local.get 0)))))
  (local.set $r (i64.add (local.get $r) (i64.rotr (i64.load (local.get 0)) (i64.load offset=8 (local.get 0)))))
  (local.set $r (i64.xor (local.get $r) (i64.shl (i64.load (local.get 0)) (i64.const 64))))
  (local.set $r (i64.add (local.get $r) (i64.shr_s (i64.load (local.get 0)) (i64.const 63))))
  (local.get $r))

 (func (export "fold32") (type $t)
  (local $r i32)
  (i32.store (local.get 0) (i32.const 0x87654321))
  (i32.store offset=4 (local.get 0) (i32.const 0x000000e9))
  (local.set $r (i32.add (i32.load (local.get 0)) (i32.load offset=4 (local.get 0))))
  (local.set $r (i32.xor (local.get $r) (i32.sub (i32.load (local.get 0)) (i32.load offset=4 (local.get 0)))))
  (local.set $r (i32.add (local.get $r) (i32.mul (i32.load (local.get 0)) (i32.load offset=4 (local.get 0)))))
  (local.set $r (i32.xor (local.get $r) (i32.and (i32.load (local.get 0)) (i32.const -4096))))
  (local.set $r (i32.add (local.get $r) (i32.or (i32.load (local.get 0)) (i32.const 255))))
  (local.set $r (i32.xor (local.get $r) (i32.xor (i32.load (local.get 0)) (i32.load offset=4 (local.get 0)))))
  (local.set $r (i32.add (local.get $r) (i32.shl (i32.load (local.get 0)) (i32.load offset=4 (local.get 0)))))
  (local.set $r (i32.xor (local.get $r) (i32.shr_u (i32.load (local.get 0)) (i32.load offset=4 (local.get 0)))))
  (local.set $r (i32.add (local.get $r) (i32.shr_s (i32.load (local.get 0)) (i32.load offset=4 (local.get 0)))))
  (local.set $r (i32.xor (local.get $r) (i32.rotl (i32.load (local.get 0)) (i32.load offset=4 (local.get 0)))))
  (local.set $r (i32.add (local.get $r) (i32.rotr (i32.load (local.get 0)) (i32.load offset=4 (local.get 0)))))
  (local.set $r (i32.xor (local.get $r) (i32.shl (i32.load (local.get 0)) (i32.const 32))))
  (local.set $r (i32.add (local.get $r) (i32.shr_s (i32.load (local.get 0)) (i32.const 31))))
  (i64.extend_i32_u (local.get $r)))

 ;; A value met by a constant that leaves it as it is, on either side.
 (func (export "fold_identities") (type $t)
  (local $r i64) (local $s i32)
  (local.set $r (i64.add (local.get 2) (i64.const 0)))
  (local.set $r (i64.add (i64.const 0) (local.get $r)))
  (local.set $r (i64.sub (local.get $r) (i64.const 0)))
  (local.set $r (i64.add (local.get $r) (i64.sub (i64.const 0) (local.get 3))))
  (local.set $r (i64.or (local.get $r) (i64.const 0)))
  (local.set $r (i64.or (i64.const 0) (local.get $r)))
  (local.set $r (i64.xor (local.get $r) (i64.const 0)))
  (local.set $r (i64.and (local.get $r) (i64.const -1)))
  (local.set $r (i64.and (i64.const -1) (local.get $r)))
  (local.set $r (i64.add (local.get $r) (i64.and (local.get 3) (i64.const 0xffffffff))))
  (local.set $r (i64.shl (local.get $r) (i64.const 64)))
  (local.set $r (i64.shr_u (local.get $r) (i64.const 128)))
  (local.set $r (i64.shr_s (local.get $r) (i64.const 0)))
  (local.set $r (i64.add (local.get $r) (i64.shl (local.get 3) (i64.const 65))))
  (local.set $s (i32.add (local.get 4) (i32.const 0)))
  (local.set $s (i32.and (local.get $s) (i32.const -1)))
  (local.set $s (i32.and (i32.const 0xffffffff) (local.get $s)))
  (local.set $s (i32.shl (local.get $s) (i32.const 32)))
  (local.set $s (i32.add (local.get $s) (i32.shr_u (local.get 4) (i32.const 33))))
  (local.set $s (i32.xor (i32.const 0) (local.get $s)))
  (i64.add (local.get $r) (i64.extend_i32_s (local.get $s))))
)
