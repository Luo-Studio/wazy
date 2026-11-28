;; Tail calls through a table whose callee takes seven and eight integer parameters: with the two
;; contexts, nine and ten integer arguments, the ninth in the last register there is for one (r11 on
;; amd64, which an indirect tail call also needs for the callee's address) and the tenth on the stack.
;; Floats do not count. See tail_call_r11_test.go.
;; wasm-as --enable-tail-call tail_call_r11.wat -o tail_call_r11.wasm
(module
 (type $t6 (func (param i64 i64 i64 i64 i64 i64) (result i64)))
 (type $t7 (func (param i64 i64 i64 i64 i64 i64 i64) (result i64)))
 (type $t8 (func (param i64 i64 i64 i64 i64 i64 i64 i64) (result i64)))
 (type $t7f (func (param i64 i64 i64 f64 i64 i64 i64 f64 i64) (result i64)))
 (type $t7r (func (param i32 i64 i32 i64 i32 i64 i32) (result i64 i64)))
 (table 8 funcref)
 (elem (i32.const 0) $c6 $c7 $c8 $c7f $c7r)
 (func $mix (param i64 i64) (result i64)
  (i64.add (i64.mul (local.get 0) (i64.const 0x100000001b3)) (local.get 1)))
 (func $c6 (type $t6)
  (call $mix (call $mix (call $mix (call $mix (call $mix (local.get 0) (local.get 1)) (local.get 2)) (local.get 3)) (local.get 4)) (local.get 5)))
 (func $c7 (type $t7)
  (call $mix (call $c6 (local.get 0) (local.get 1) (local.get 2) (local.get 3) (local.get 4) (local.get 5)) (local.get 6)))
 (func $c8 (type $t8)
  (call $mix (call $c7 (local.get 0) (local.get 1) (local.get 2) (local.get 3) (local.get 4) (local.get 5) (local.get 6)) (local.get 7)))
 (func $c7f (type $t7f)
  (call $mix
   (call $c7 (local.get 0) (local.get 1) (local.get 2) (local.get 4) (local.get 5) (local.get 6) (local.get 8))
   (i64.add (i64.reinterpret_f64 (local.get 3)) (i64.reinterpret_f64 (local.get 7)))))
 (func $c7r (type $t7r)
  (call $c7 (i64.extend_i32_u (local.get 0)) (local.get 1) (i64.extend_i32_u (local.get 2)) (local.get 3)
   (i64.extend_i32_u (local.get 4)) (local.get 5) (i64.extend_i32_u (local.get 6)))
  (i64.extend_i32_u (local.get 6)))

 (func (export "tail6") (type $t6)
  (return_call_indirect (type $t6) (local.get 0) (local.get 1) (local.get 2) (local.get 3) (local.get 4) (local.get 5) (i32.const 0)))
 (func (export "tail7") (type $t7)
  (return_call_indirect (type $t7) (local.get 0) (local.get 1) (local.get 2) (local.get 3) (local.get 4) (local.get 5) (local.get 6) (i32.const 1)))
 (func (export "tail8") (type $t8)
  (return_call_indirect (type $t8) (local.get 0) (local.get 1) (local.get 2) (local.get 3) (local.get 4) (local.get 5) (local.get 6) (local.get 7) (i32.const 2)))
 (func (export "tail7f") (type $t7f)
  (return_call_indirect (type $t7f) (local.get 0) (local.get 1) (local.get 2) (local.get 3) (local.get 4) (local.get 5) (local.get 6) (local.get 7) (local.get 8) (i32.const 3)))
 ;; The seventh argument is made last, so that nothing else holds it when the call is made.
 (func (export "tail7late") (type $t7)
  (return_call_indirect (type $t7) (local.get 0) (local.get 1) (local.get 2) (local.get 3) (local.get 4) (local.get 5)
   (i64.xor (i64.mul (local.get 6) (i64.const 31)) (local.get 0)) (i32.const 1)))
 (func (export "tail7r") (type $t7r)
  (return_call_indirect (type $t7r) (local.get 0) (local.get 1) (local.get 2) (local.get 3) (local.get 4) (local.get 5) (local.get 6) (i32.const 4)))
 ;; The same callees by a tail call that names them, and by a call.
 (func (export "direct7") (type $t7)
  (return_call $c7 (local.get 0) (local.get 1) (local.get 2) (local.get 3) (local.get 4) (local.get 5) (local.get 6)))
 (func (export "call7") (type $t7)
  (call_indirect (type $t7) (local.get 0) (local.get 1) (local.get 2) (local.get 3) (local.get 4) (local.get 5) (local.get 6) (i32.const 1)))
 (func (export "call8") (type $t8)
  (call_indirect (type $t8) (local.get 0) (local.get 1) (local.get 2) (local.get 3) (local.get 4) (local.get 5) (local.get 6) (local.get 7) (i32.const 2)))
 ;; A tail call of the kind above 100000 deep in a recursion made of them.
 (func $rec (export "rec7") (type $t7)
  (if (result i64) (i64.eqz (local.get 0))
   (then (call $c7 (local.get 0) (local.get 1) (local.get 2) (local.get 3) (local.get 4) (local.get 5) (local.get 6)))
   (else
    (return_call_indirect (type $t7) (i64.sub (local.get 0) (i64.const 1)) (local.get 2) (local.get 3) (local.get 4) (local.get 5)
     (local.get 6) (i64.add (local.get 1) (local.get 0)) (i32.const 5)))))
 (elem (i32.const 5) $rec)
)
