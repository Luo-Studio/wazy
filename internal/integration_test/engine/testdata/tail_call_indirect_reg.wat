;; A regression test for indirect tail calls on arm64. See
;; ../tail_call_indirect_reg_test.go.
;;
;; The compiler puts the epilogue between the load of the callee's address and
;; the jump to it. The epilogue reloads the callee-saved registers the function
;; used and the link register, so the address must not be in one of them: the
;; jump would go to the caller's value of that register.
;;
;; Each $busyN keeps N values in registers around a loop. They count as live in
;; every block the loop header dominates, the tail call's block included, so
;; there they take the caller-saved registers and the address gets a callee-saved
;; one (x20, x23 and x25 before the fix) unless the backend picks a safe one.
(module
  (type $t (func (param i64 i64 i64 i64) (result i64)))
  (table 2 funcref)
  (elem (i32.const 0) $leaf0 $leaf1)
  (func $leaf0 (type $t)
    (i64.add
      (i64.add (local.get 0) (i64.mul (local.get 1) (i64.const 3)))
      (i64.add (i64.mul (local.get 2) (i64.const 5)) (i64.mul (local.get 3) (i64.const 7)))))
  (func $leaf1 (type $t)
    (i64.sub
      (i64.add (local.get 0) (i64.mul (local.get 1) (i64.const 11)))
      (i64.add (i64.mul (local.get 2) (i64.const 13)) (i64.mul (local.get 3) (i64.const 17)))))
  ;; busy8(a, b, c, d): v[k] = p[k%4] * (2k+3) + p[(k+1)%4] for the params p;
  ;; then d+1 rounds of acc = rotl(acc, 7) + v[k] over all k; then a tail call of
  ;; table[a&1] with (acc, b, c, d).
  (func $busy8 (type $t)
    (local i64 i64 i64 i64 i64 i64 i64 i64)
    (local $acc i64) (local $i i64)
    (local.set 4 (i64.add (i64.mul (local.get 0) (i64.const 3)) (local.get 1)))
    (local.set 5 (i64.add (i64.mul (local.get 1) (i64.const 5)) (local.get 2)))
    (local.set 6 (i64.add (i64.mul (local.get 2) (i64.const 7)) (local.get 3)))
    (local.set 7 (i64.add (i64.mul (local.get 3) (i64.const 9)) (local.get 0)))
    (local.set 8 (i64.add (i64.mul (local.get 0) (i64.const 11)) (local.get 1)))
    (local.set 9 (i64.add (i64.mul (local.get 1) (i64.const 13)) (local.get 2)))
    (local.set 10 (i64.add (i64.mul (local.get 2) (i64.const 15)) (local.get 3)))
    (local.set 11 (i64.add (i64.mul (local.get 3) (i64.const 17)) (local.get 0)))
    (loop $l
      (local.set $acc (i64.add (i64.rotl (local.get $acc) (i64.const 7)) (local.get 4)))
      (local.set $acc (i64.add (i64.rotl (local.get $acc) (i64.const 7)) (local.get 5)))
      (local.set $acc (i64.add (i64.rotl (local.get $acc) (i64.const 7)) (local.get 6)))
      (local.set $acc (i64.add (i64.rotl (local.get $acc) (i64.const 7)) (local.get 7)))
      (local.set $acc (i64.add (i64.rotl (local.get $acc) (i64.const 7)) (local.get 8)))
      (local.set $acc (i64.add (i64.rotl (local.get $acc) (i64.const 7)) (local.get 9)))
      (local.set $acc (i64.add (i64.rotl (local.get $acc) (i64.const 7)) (local.get 10)))
      (local.set $acc (i64.add (i64.rotl (local.get $acc) (i64.const 7)) (local.get 11)))
      (if (i64.ge_u (local.get $i) (local.get 3))
        (then
          (return_call_indirect (type $t)
            (local.get $acc) (local.get 1) (local.get 2) (local.get $i)
            (i32.wrap_i64 (i64.and (local.get 0) (i64.const 1))))))
      (local.set $i (i64.add (local.get $i) (i64.const 1)))
      (br $l))
    (unreachable))
  ;; run8 has values of its own in registers across its call of $busy8 and
  ;; uses them after it: the result is 2a + 2b + c + d + 84 more than the callee's.
  (func (export "run8") (type $t)
    (local i64 i64 i64 i64 i64 i64)
    (local.set 4 (i64.add (local.get 0) (i64.const 4)))
    (local.set 5 (i64.add (local.get 1) (i64.const 8)))
    (local.set 6 (i64.add (local.get 2) (i64.const 12)))
    (local.set 7 (i64.add (local.get 3) (i64.const 16)))
    (local.set 8 (i64.add (local.get 0) (i64.const 20)))
    (local.set 9 (i64.add (local.get 1) (i64.const 24)))
    (i64.add
      (call $busy8 (local.get 0) (local.get 1) (local.get 2) (local.get 3))
      (i64.add (i64.add (local.get 4) (local.get 5))
        (i64.add (i64.add (local.get 6) (local.get 7)) (i64.add (local.get 8) (local.get 9))))))
  ;; busy10(a, b, c, d): v[k] = p[k%4] * (2k+3) + p[(k+1)%4] for the params p;
  ;; then d+1 rounds of acc = rotl(acc, 7) + v[k] over all k; then a tail call of
  ;; table[a&1] with (acc, b, c, d).
  (func $busy10 (type $t)
    (local i64 i64 i64 i64 i64 i64 i64 i64 i64 i64)
    (local $acc i64) (local $i i64)
    (local.set 4 (i64.add (i64.mul (local.get 0) (i64.const 3)) (local.get 1)))
    (local.set 5 (i64.add (i64.mul (local.get 1) (i64.const 5)) (local.get 2)))
    (local.set 6 (i64.add (i64.mul (local.get 2) (i64.const 7)) (local.get 3)))
    (local.set 7 (i64.add (i64.mul (local.get 3) (i64.const 9)) (local.get 0)))
    (local.set 8 (i64.add (i64.mul (local.get 0) (i64.const 11)) (local.get 1)))
    (local.set 9 (i64.add (i64.mul (local.get 1) (i64.const 13)) (local.get 2)))
    (local.set 10 (i64.add (i64.mul (local.get 2) (i64.const 15)) (local.get 3)))
    (local.set 11 (i64.add (i64.mul (local.get 3) (i64.const 17)) (local.get 0)))
    (local.set 12 (i64.add (i64.mul (local.get 0) (i64.const 19)) (local.get 1)))
    (local.set 13 (i64.add (i64.mul (local.get 1) (i64.const 21)) (local.get 2)))
    (loop $l
      (local.set $acc (i64.add (i64.rotl (local.get $acc) (i64.const 7)) (local.get 4)))
      (local.set $acc (i64.add (i64.rotl (local.get $acc) (i64.const 7)) (local.get 5)))
      (local.set $acc (i64.add (i64.rotl (local.get $acc) (i64.const 7)) (local.get 6)))
      (local.set $acc (i64.add (i64.rotl (local.get $acc) (i64.const 7)) (local.get 7)))
      (local.set $acc (i64.add (i64.rotl (local.get $acc) (i64.const 7)) (local.get 8)))
      (local.set $acc (i64.add (i64.rotl (local.get $acc) (i64.const 7)) (local.get 9)))
      (local.set $acc (i64.add (i64.rotl (local.get $acc) (i64.const 7)) (local.get 10)))
      (local.set $acc (i64.add (i64.rotl (local.get $acc) (i64.const 7)) (local.get 11)))
      (local.set $acc (i64.add (i64.rotl (local.get $acc) (i64.const 7)) (local.get 12)))
      (local.set $acc (i64.add (i64.rotl (local.get $acc) (i64.const 7)) (local.get 13)))
      (if (i64.ge_u (local.get $i) (local.get 3))
        (then
          (return_call_indirect (type $t)
            (local.get $acc) (local.get 1) (local.get 2) (local.get $i)
            (i32.wrap_i64 (i64.and (local.get 0) (i64.const 1))))))
      (local.set $i (i64.add (local.get $i) (i64.const 1)))
      (br $l))
    (unreachable))
  ;; run10 has values of its own in registers across its call of $busy10 and
  ;; uses them after it: the result is 2a + 2b + c + d + 84 more than the callee's.
  (func (export "run10") (type $t)
    (local i64 i64 i64 i64 i64 i64)
    (local.set 4 (i64.add (local.get 0) (i64.const 4)))
    (local.set 5 (i64.add (local.get 1) (i64.const 8)))
    (local.set 6 (i64.add (local.get 2) (i64.const 12)))
    (local.set 7 (i64.add (local.get 3) (i64.const 16)))
    (local.set 8 (i64.add (local.get 0) (i64.const 20)))
    (local.set 9 (i64.add (local.get 1) (i64.const 24)))
    (i64.add
      (call $busy10 (local.get 0) (local.get 1) (local.get 2) (local.get 3))
      (i64.add (i64.add (local.get 4) (local.get 5))
        (i64.add (i64.add (local.get 6) (local.get 7)) (i64.add (local.get 8) (local.get 9))))))
  ;; busy12(a, b, c, d): v[k] = p[k%4] * (2k+3) + p[(k+1)%4] for the params p;
  ;; then d+1 rounds of acc = rotl(acc, 7) + v[k] over all k; then a tail call of
  ;; table[a&1] with (acc, b, c, d).
  (func $busy12 (type $t)
    (local i64 i64 i64 i64 i64 i64 i64 i64 i64 i64 i64 i64)
    (local $acc i64) (local $i i64)
    (local.set 4 (i64.add (i64.mul (local.get 0) (i64.const 3)) (local.get 1)))
    (local.set 5 (i64.add (i64.mul (local.get 1) (i64.const 5)) (local.get 2)))
    (local.set 6 (i64.add (i64.mul (local.get 2) (i64.const 7)) (local.get 3)))
    (local.set 7 (i64.add (i64.mul (local.get 3) (i64.const 9)) (local.get 0)))
    (local.set 8 (i64.add (i64.mul (local.get 0) (i64.const 11)) (local.get 1)))
    (local.set 9 (i64.add (i64.mul (local.get 1) (i64.const 13)) (local.get 2)))
    (local.set 10 (i64.add (i64.mul (local.get 2) (i64.const 15)) (local.get 3)))
    (local.set 11 (i64.add (i64.mul (local.get 3) (i64.const 17)) (local.get 0)))
    (local.set 12 (i64.add (i64.mul (local.get 0) (i64.const 19)) (local.get 1)))
    (local.set 13 (i64.add (i64.mul (local.get 1) (i64.const 21)) (local.get 2)))
    (local.set 14 (i64.add (i64.mul (local.get 2) (i64.const 23)) (local.get 3)))
    (local.set 15 (i64.add (i64.mul (local.get 3) (i64.const 25)) (local.get 0)))
    (loop $l
      (local.set $acc (i64.add (i64.rotl (local.get $acc) (i64.const 7)) (local.get 4)))
      (local.set $acc (i64.add (i64.rotl (local.get $acc) (i64.const 7)) (local.get 5)))
      (local.set $acc (i64.add (i64.rotl (local.get $acc) (i64.const 7)) (local.get 6)))
      (local.set $acc (i64.add (i64.rotl (local.get $acc) (i64.const 7)) (local.get 7)))
      (local.set $acc (i64.add (i64.rotl (local.get $acc) (i64.const 7)) (local.get 8)))
      (local.set $acc (i64.add (i64.rotl (local.get $acc) (i64.const 7)) (local.get 9)))
      (local.set $acc (i64.add (i64.rotl (local.get $acc) (i64.const 7)) (local.get 10)))
      (local.set $acc (i64.add (i64.rotl (local.get $acc) (i64.const 7)) (local.get 11)))
      (local.set $acc (i64.add (i64.rotl (local.get $acc) (i64.const 7)) (local.get 12)))
      (local.set $acc (i64.add (i64.rotl (local.get $acc) (i64.const 7)) (local.get 13)))
      (local.set $acc (i64.add (i64.rotl (local.get $acc) (i64.const 7)) (local.get 14)))
      (local.set $acc (i64.add (i64.rotl (local.get $acc) (i64.const 7)) (local.get 15)))
      (if (i64.ge_u (local.get $i) (local.get 3))
        (then
          (return_call_indirect (type $t)
            (local.get $acc) (local.get 1) (local.get 2) (local.get $i)
            (i32.wrap_i64 (i64.and (local.get 0) (i64.const 1))))))
      (local.set $i (i64.add (local.get $i) (i64.const 1)))
      (br $l))
    (unreachable))
  ;; run12 has values of its own in registers across its call of $busy12 and
  ;; uses them after it: the result is 2a + 2b + c + d + 84 more than the callee's.
  (func (export "run12") (type $t)
    (local i64 i64 i64 i64 i64 i64)
    (local.set 4 (i64.add (local.get 0) (i64.const 4)))
    (local.set 5 (i64.add (local.get 1) (i64.const 8)))
    (local.set 6 (i64.add (local.get 2) (i64.const 12)))
    (local.set 7 (i64.add (local.get 3) (i64.const 16)))
    (local.set 8 (i64.add (local.get 0) (i64.const 20)))
    (local.set 9 (i64.add (local.get 1) (i64.const 24)))
    (i64.add
      (call $busy12 (local.get 0) (local.get 1) (local.get 2) (local.get 3))
      (i64.add (i64.add (local.get 4) (local.get 5))
        (i64.add (i64.add (local.get 6) (local.get 7)) (i64.add (local.get 8) (local.get 9)))))))
