;; The owner of the memory and the table that the functions of tail_chain_block.wat work on and chain
;; through, as an emulator's translated blocks do: see tail_chain_test.go.
;; wasm-as --enable-tail-call tail_chain_kernel.wat -o tail_chain_kernel.wasm
(module
 ;; A step: where the work is, how many steps are left, what the steps have made so far, and which
 ;; steps come next (the table slot of each in three bits, the next one lowest).
 (type $t (func (param i64 i64 i64 i64) (result i64)))
 (memory (export "memory") 1 4)
 (table (export "table") 16 funcref)
 (elem (i32.const 0) $step)

 ;; Slot 0: a step in the owner, whose memory is its own and not an imported one.
 (func $step (type $t)
  (local $a i32)
  (local.set $a (i32.and (i32.wrap_i64 (local.get 0)) (i32.const 0xfff8)))
  (i64.store (local.get $a) (i64.add (i64.load (local.get $a)) (local.get 2)))
  (if (i64.eqz (local.get 1)) (then (return (i64.xor (local.get 2) (i64.load offset=8 (local.get $a))))))
  (return_call_indirect (type $t)
   (local.get 0) (i64.sub (local.get 1) (i64.const 1)) (i64.add (i64.mul (local.get 2) (i64.const 5)) (i64.const 1))
   (i64.rotr (local.get 3) (i64.const 3))
   (i32.wrap_i64 (i64.and (local.get 3) (i64.const 7)))))

 ;; run starts a chain by a call.
 (func (export "run") (type $t)
  (call_indirect (type $t) (local.get 0) (local.get 1) (local.get 2) (local.get 3)
   (i32.wrap_i64 (i64.and (local.get 3) (i64.const 7)))))

 ;; deep starts a chain below depth frames of its own: the steps then run at any distance from the
 ;; end of the stack, and the stack grows under them.
 (func $deep (export "deep") (param i64 i64 i64 i64 i64) (result i64)
  (if (result i64) (i64.eqz (local.get 4))
   (then
    (call_indirect (type $t) (local.get 0) (local.get 1) (local.get 2) (local.get 3)
     (i32.wrap_i64 (i64.and (local.get 3) (i64.const 7)))))
   (else
    (i64.add
     (i64.load (i32.const 24))
     (call $deep (local.get 0) (local.get 1) (i64.add (local.get 2) (local.get 4)) (local.get 3)
      (i64.sub (local.get 4) (i64.const 1)))))))
)
