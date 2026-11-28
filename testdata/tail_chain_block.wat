;; Steps that import their memory and the table they chain through, as an emulator's translated blocks
;; do: each works on the memory and leaves by a tail call through the table. See tail_chain_kernel.wat
;; for what the four parameters are, and tail_chain_test.go.
;; wasm-as --enable-tail-call tail_chain_block.wat -o tail_chain_block.wasm
(module
 (type $t (func (param i64 i64 i64 i64) (result i64)))
 (type $many (func (param i64 i64 i64 i64 i64 i64 i64 i64 i64 i64 i64 i64) (result i64)))
 (import "env" "memory" (memory 1 4))
 (import "env" "table" (table 16 funcref))
 (elem (i32.const 1) $plain $wide $stack $grow $loop $direct $trap $many)

 ;; Slot 1: memory work and a tail call, nothing else: no call that returns, a small frame.
 (func $plain (type $t)
  (local $a i32)
  (local.set $a (i32.and (i32.wrap_i64 (local.get 0)) (i32.const 0xfff8)))
  (i64.store (local.get $a) (i64.add (i64.load (local.get $a)) (local.get 2)))
  (local.set 2 (i64.add (i64.mul (local.get 2) (i64.const 31)) (i64.load offset=8 (local.get $a))))
  (if (i64.eqz (local.get 1)) (then (return (local.get 2))))
  (return_call_indirect (type $t)
   (local.get 0) (i64.sub (local.get 1) (i64.const 1)) (local.get 2) (i64.rotr (local.get 3) (i64.const 3))
   (i32.wrap_i64 (i64.and (local.get 3) (i64.const 7)))))

 ;; Slot 2: values kept over a call that returns, then the tail call: a frame that needs its stack check.
 (func $helper (param i64 i64) (result i64)
  (i64.store (i32.const 40) (i64.add (i64.load (i32.const 40)) (local.get 0)))
  (i64.xor (local.get 1) (i64.load (i32.const 48))))
 (func $wide (type $t)
  (local $a i64) (local $b i64) (local $c i64) (local $d i64) (local $e i64) (local $f i64)
  (local.set $a (i64.load (i32.const 0))) (local.set $b (i64.load (i32.const 8)))
  (local.set $c (i64.load (i32.const 16))) (local.set $d (i64.load (i32.const 24)))
  (local.set $e (i64.add (local.get 2) (local.get 3))) (local.set $f (i64.mul (local.get 2) (i64.const 7)))
  (local.set 2 (call $helper (local.get 2) (local.get $e)))
  (local.set 2 (i64.add (local.get 2)
   (i64.xor (i64.add (local.get $a) (local.get $b)) (i64.add (i64.add (local.get $c) (local.get $d)) (i64.add (local.get $e) (local.get $f))))))
  (if (i64.eqz (local.get 1)) (then (return (local.get 2))))
  (return_call_indirect (type $t)
   (local.get 0) (i64.sub (local.get 1) (i64.const 1)) (local.get 2) (i64.rotr (local.get 3) (i64.const 3))
   (i32.wrap_i64 (i64.and (local.get 3) (i64.const 7)))))

 ;; Slot 3: a tail call with more arguments than there are registers, to slot 8.
 (func $stack (type $t)
  (if (i64.eqz (local.get 1)) (then (return (i64.add (local.get 2) (i64.const 3)))))
  (return_call_indirect (type $many)
   (local.get 0) (i64.sub (local.get 1) (i64.const 1)) (local.get 2) (i64.rotr (local.get 3) (i64.const 3))
   (i64.const 1) (i64.load (i32.const 8)) (i64.const 3) (local.get 2) (i64.const 5) (i64.const 6) (i64.const 7)
   (i64.and (i64.load (i32.const 32)) (i64.const 0x7fff))
   (i32.const 8)))
 ;; Slot 8: calls itself by a tail call as often as its last parameter says, every argument on the way,
 ;; then goes on with the chain.
 (func $many (type $many)
  (local.set 2 (i64.add (local.get 2)
   (i64.add (i64.add (local.get 4) (local.get 5)) (i64.add (i64.add (local.get 6) (local.get 7))
    (i64.add (i64.add (local.get 8) (local.get 9)) (local.get 10))))))
  (if (i64.ne (local.get 11) (i64.const 0))
   (then
    (return_call $many
     (local.get 0) (local.get 1) (local.get 2) (local.get 3) (local.get 5) (local.get 6) (local.get 7) (local.get 8)
     (local.get 9) (local.get 10) (local.get 4) (i64.sub (local.get 11) (i64.const 1)))))
  (return_call_indirect (type $t)
   (local.get 0) (local.get 1) (local.get 2) (local.get 3)
   (i32.wrap_i64 (i64.and (local.get 3) (i64.const 7)))))

 ;; Slot 4: grows the memory by a page while it can, and works on its last page.
 (func $grow (type $t)
  (local $a i32)
  (if (i64.eq (i64.and (local.get 2) (i64.const 7)) (i64.const 1)) (then (drop (memory.grow (i32.const 1)))))
  (local.set $a (i32.sub (i32.mul (memory.size) (i32.const 65536)) (i32.const 16)))
  (i64.store (local.get $a) (i64.add (i64.load (local.get $a)) (local.get 2)))
  (local.set 2 (i64.add (local.get 2) (i64.extend_i32_u (memory.size))))
  (if (i64.eqz (local.get 1)) (then (return (local.get 2))))
  (return_call_indirect (type $t)
   (local.get 0) (i64.sub (local.get 1) (i64.const 1)) (local.get 2) (i64.rotr (local.get 3) (i64.const 3))
   (i32.wrap_i64 (i64.and (local.get 3) (i64.const 7)))))

 ;; Slot 5: a loop over the memory before the tail call.
 (func $loop (type $t)
  (local $i i32)
  (local.set $i (i32.and (i32.wrap_i64 (local.get 2)) (i32.const 0x78)))
  (loop $l
   (local.set 2 (i64.add (i64.rotl (local.get 2) (i64.const 7)) (i64.load (local.get $i))))
   (local.set $i (i32.add (local.get $i) (i32.const 8)))
   (br_if $l (i32.lt_u (local.get $i) (i32.const 0x100))))
  (if (i64.eqz (local.get 1)) (then (return (local.get 2))))
  (return_call_indirect (type $t)
   (local.get 0) (i64.sub (local.get 1) (i64.const 1)) (local.get 2) (i64.rotr (local.get 3) (i64.const 3))
   (i32.wrap_i64 (i64.and (local.get 3) (i64.const 7)))))

 ;; Slot 6: a tail call to a function it names.
 (func $direct (type $t)
  (i64.store (i32.const 56) (local.get 2))
  (return_call $plain (local.get 0) (local.get 1) (i64.add (local.get 2) (i64.const 9)) (local.get 3)))

 ;; Slot 7: reads past the end of the memory now and then.
 (func $trap (type $t)
  (if (i64.eq (i64.and (local.get 2) (i64.const 0x1f)) (i64.const 0x1b))
   (then (local.set 2 (i64.load (i32.add (i32.mul (memory.size) (i32.const 65536)) (i32.wrap_i64 (i64.and (local.get 0) (i64.const 0xff8))))))))
  (if (i64.eqz (local.get 1)) (then (return (local.get 2))))
  (return_call_indirect (type $t)
   (local.get 0) (i64.sub (local.get 1) (i64.const 1)) (i64.add (local.get 2) (i64.const 1)) (i64.rotr (local.get 3) (i64.const 3))
   (i32.wrap_i64 (i64.and (local.get 3) (i64.const 7)))))
)
