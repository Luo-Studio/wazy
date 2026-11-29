;; One hop of a chain, as an emulator's translated block is one: a module of one function, which
;; imports its memory and the table it leaves through by a tail call, and has one global, its own
;; slot in the table. hop_test.go instantiates many, each compiled apart with a slot of its own in
;; place of the constant below. See hop_kernel.wat for the four parameters.
;;
;; The memory at the first parameter holds: +0 a counter every hop adds to, +8 whether the next hop
;; is the next slot (0) or one the seed picks (1), +16 the number of slots less one, a power of two
;; less one, +24 the first slot.
;; wasm-as --enable-tail-call hop_block.wat -o hop_block.wasm
(module
 (type $t (func (param i64 i64 i64 i64) (result i64)))
 (import "env" "memory" (memory 2 2))
 (import "env" "table" (table 2048 funcref))
 (global $slot i64 (i64.const 0x12345678))
 (func (export "f") (type $t)
  (local $a i32) (local $next i64)
  (local.set $a (i32.wrap_i64 (local.get 0)))
  (i64.store (local.get $a) (i64.add (i64.load (local.get $a)) (i64.const 1)))
  (local.set 2 (i64.add (i64.mul (local.get 2) (i64.const 31)) (global.get $slot)))
  (if (i64.eqz (local.get 1)) (then (return (local.get 2))))
  (local.set 3 (i64.add (i64.mul (local.get 3) (i64.const 6364136223846793005)) (i64.const 1442695040888963407)))
  (local.set $next
   (select
    (i64.shr_u (local.get 3) (i64.const 33))
    (i64.add (i64.sub (global.get $slot) (i64.load offset=24 (local.get $a))) (i64.const 1))
    (i32.wrap_i64 (i64.load offset=8 (local.get $a)))))
  (return_call_indirect (type $t)
   (local.get 0) (i64.sub (local.get 1) (i64.const 1)) (local.get 2) (local.get 3)
   (i32.wrap_i64 (i64.add (i64.and (local.get $next) (i64.load offset=16 (local.get $a)))
    (i64.load offset=24 (local.get $a))))))
)
