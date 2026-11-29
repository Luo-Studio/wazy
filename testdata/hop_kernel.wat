;; The owner of the memory and the table that the modules of hop_block.wat work on and chain through:
;; see hop_test.go.
;; wasm-as --enable-tail-call hop_kernel.wat -o hop_kernel.wasm
(module
 ;; A hop: where the work is, how many hops are left, what the hops have made so far, and the seed
 ;; of the hops to come.
 (type $t (func (param i64 i64 i64 i64) (result i64)))
 (memory (export "memory") 2 2)
 (table (export "table") 2048 funcref)

 ;; run starts a chain at a slot by a call, with values of its own in registers that the chain must
 ;; hand back as it found them: the sum of four words of the memory, read before the call.
 (func (export "run") (param i64 i64 i64 i64 i32) (result i64)
  (local $a i64) (local $b i64) (local $c i64) (local $d i64)
  (local.set $a (i64.load (i32.const 256))) (local.set $b (i64.load (i32.const 264)))
  (local.set $c (i64.load (i32.const 272))) (local.set $d (i64.load (i32.const 280)))
  (i64.add
   (call_indirect (type $t) (local.get 0) (local.get 1) (local.get 2) (local.get 3) (local.get 4))
   (i64.add (i64.add (local.get $a) (i64.mul (local.get $b) (i64.const 3)))
    (i64.add (i64.mul (local.get $c) (i64.const 5)) (i64.mul (local.get $d) (i64.const 7))))))
)
