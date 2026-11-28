;; Differential test module for the ssa pass that shares a narrowing (i32.wrap_i64) or a zero extension
;; (i64.extend_i32_u) of one value between a block and the blocks it dominates. Every function has the
;; signature (x y: i64, f: i32) -> i64. The low halves of x, y and x+y are addresses, their high halves
;; hold bits that a lost narrowing would let through, and f picks paths. Each function reads memory:
;; the pass runs for functions with guard-page accesses.
;; Built with: wasm-as extend_cse.wat -o extend_cse.wasm
(module
 (type $t (func (param i64 i64 i32) (result i64)))
 (memory (export "memory") 1 4)

 ;; The narrowed sum is read, tested, and read again where the test passes: a soft TLB's lookup.
 (func (export "dominated") (type $t) (local $s i64) (local $r i64)
  (local.set $s (i64.add (local.get 0) (local.get 1)))
  (local.set $r (i64.load (i32.wrap_i64 (local.get $s))))
  (if (i32.and (local.get 2) (i32.const 1)) (then (return (local.get $r))))
  (i64.add (local.get $r) (i64.load offset=8 (i32.wrap_i64 (local.get $s)))))

 ;; The same with the shape an emulator's translator writes: a local.tee'd index, a tag compare that
 ;; leaves through a block, and the addend read after it.
 (func (export "tlb") (type $t) (local $i i64) (local $r i64)
  (block $miss
   (if (i64.ne
        (i64.load offset=16
         (i32.wrap_i64
          (local.tee $i (i64.add (local.get 1) (i64.and (i64.shr_u (local.get 0) (i64.const 8)) (i64.const 240))))))
        (i64.shr_u (i64.add (local.get 0) (i64.const 7)) (i64.const 12)))
    (then
     (local.set $r (i64.const 77))
     (br_if $miss (i32.and (local.get 2) (i32.const 1)))))
   (local.set $r
    (i64.add (local.get $r)
     (i64.load (i32.wrap_i64 (i64.add (i64.load offset=24 (i32.wrap_i64 (local.get $i))) (i64.const 8)))))))
  (i64.add (local.get $r) (i64.load offset=32 (i32.wrap_i64 (local.get $i)))))

 ;; Two arms narrow the same value: neither dominates the other, and neither dominates what follows.
 (func (export "siblings") (type $t) (local $s i64) (local $r i64)
  (local.set $s (i64.add (local.get 0) (local.get 1)))
  (if (i32.and (local.get 2) (i32.const 1))
   (then (local.set $r (i64.load (i32.wrap_i64 (local.get $s)))))
   (else (local.set $r (i64.xor (i64.load offset=8 (i32.wrap_i64 (local.get $s))) (i64.const 1)))))
  (i64.add (local.get $r) (i64.load offset=16 (i32.wrap_i64 (local.get $s)))))

 ;; One arm narrows, and so does the code after the if, which the arm does not dominate.
 (func (export "arm_then_after") (type $t) (local $s i64) (local $r i64)
  (local.set $s (i64.add (local.get 0) (local.get 1)))
  (if (i32.and (local.get 2) (i32.const 1))
   (then (local.set $r (i64.load (i32.wrap_i64 (local.get $s))))))
  (if (i32.and (local.get 2) (i32.const 2))
   (then (local.set $r (i64.add (local.get $r) (i64.extend_i32_u (i32.wrap_i64 (local.get $s)))))))
  (i64.add (local.get $r) (i64.load offset=8 (i32.wrap_i64 (local.get $s)))))

 ;; An arm narrows, and a block nested in that arm narrows again.
 (func (export "nested_in_arm") (type $t) (local $s i64) (local $r i64)
  (local.set $s (i64.add (local.get 0) (local.get 1)))
  (if (i32.and (local.get 2) (i32.const 1))
   (then
    (local.set $r (i64.load (i32.wrap_i64 (local.get $s))))
    (if (i32.and (local.get 2) (i32.const 2))
     (then (local.set $r (i64.sub (local.get $r) (i64.load offset=8 (i32.wrap_i64 (local.get $s)))))))
    (local.set $r (i64.add (local.get $r) (i64.load offset=16 (i32.wrap_i64 (local.get $s))))))
   (else (local.set $r (i64.load offset=24 (i32.wrap_i64 (local.get 0))))))
  (i64.xor (local.get $r) (i64.load offset=24 (i32.wrap_i64 (local.get $s)))))

 ;; A loop: the narrowing of a value that changes each time round, and of one that does not, before
 ;; the loop, in it and after it.
 (func (export "loop") (type $t) (local $s i64) (local $r i64) (local $n i32)
  (local.set $s (i64.add (local.get 0) (local.get 1)))
  (local.set $n (i32.add (i32.and (local.get 2) (i32.const 3)) (i32.const 1)))
  (local.set $r (i64.load (i32.wrap_i64 (local.get 0))))
  (loop $l
   (local.set $r (i64.add (i64.mul (local.get $r) (i64.const 3)) (i64.load (i32.wrap_i64 (local.get $s)))))
   (if (i32.and (local.get 2) (i32.const 4))
    (then (local.set $r (i64.add (local.get $r) (i64.load offset=8 (i32.wrap_i64 (local.get $s)))))))
   (local.set $s (i64.add (local.get $s) (i64.const 8)))
   (local.set $r (i64.add (local.get $r) (i64.load offset=16 (i32.wrap_i64 (local.get 0)))))
   (br_if $l (local.tee $n (i32.sub (local.get $n) (i32.const 1)))))
  (i64.add
   (i64.add (local.get $r) (i64.load offset=8 (i32.wrap_i64 (local.get 0))))
   (i64.load (i32.wrap_i64 (local.get $s)))))

 ;; Twelve blocks between the first narrowing and the last: further than the pass looks.
 (func (export "far") (type $t) (local $s i64) (local $r i64)
  (local.set $s (i64.add (local.get 0) (local.get 1)))
  (local.set $r (i64.load (i32.wrap_i64 (local.get $s))))
  (if (i32.and (local.get 2) (i32.const 1)) (then (local.set $r (i64.add (local.get $r) (i64.const 1)))))
  (if (i32.and (local.get 2) (i32.const 2)) (then (local.set $r (i64.add (local.get $r) (i64.const 2)))))
  (if (i32.and (local.get 2) (i32.const 4)) (then (local.set $r (i64.add (local.get $r) (i64.const 4)))))
  (if (i32.and (local.get 2) (i32.const 1)) (then (local.set $r (i64.mul (local.get $r) (i64.const 5)))))
  (if (i32.and (local.get 2) (i32.const 2)) (then (local.set $r (i64.mul (local.get $r) (i64.const 7)))))
  (if (i32.and (local.get 2) (i32.const 4)) (then (local.set $r (i64.mul (local.get $r) (i64.const 11)))))
  (if (i32.and (local.get 2) (i32.const 1)) (then (local.set $r (i64.xor (local.get $r) (i64.const 16)))))
  (if (i32.and (local.get 2) (i32.const 2)) (then (local.set $r (i64.xor (local.get $r) (i64.const 32)))))
  (if (i32.and (local.get 2) (i32.const 4)) (then (local.set $r (i64.xor (local.get $r) (i64.const 64)))))
  (if (i32.and (local.get 2) (i32.const 1)) (then (local.set $r (i64.sub (local.get $r) (i64.const 9)))))
  (if (i32.and (local.get 2) (i32.const 2)) (then (local.set $r (i64.sub (local.get $r) (i64.const 10)))))
  (if (i32.and (local.get 2) (i32.const 4)) (then (local.set $r (i64.sub (local.get $r) (i64.const 12)))))
  (i64.add (local.get $r) (i64.load offset=8 (i32.wrap_i64 (local.get $s)))))

 ;; The narrowed value used as a number, not as an address: zero extended, sign extended, compared
 ;; and shifted as 32 bits, in a block and in the blocks under it.
 (func (export "as_numbers") (type $t) (local $r i64)
  (local.set $r (i64.load (i32.const 0)))
  (local.set $r (i64.add (local.get $r) (i64.extend_i32_u (i32.wrap_i64 (local.get 0)))))
  (local.set $r (i64.add (local.get $r) (i64.extend_i32_s (i32.wrap_i64 (local.get 0)))))
  (if (i32.and (local.get 2) (i32.const 1))
   (then
    (local.set $r (i64.xor (local.get $r) (i64.extend_i32_u (i32.wrap_i64 (local.get 0)))))
    (local.set $r (i64.add (local.get $r) (i64.extend_i32_s (i32.wrap_i64 (local.get 0)))))
    (local.set $r (i64.add (local.get $r) (i64.extend_i32_u (i32.shr_u (i32.wrap_i64 (local.get 0)) (i32.const 3))))))
   (else
    (local.set $r (i64.sub (local.get $r) (i64.extend_i32_u (i32.wrap_i64 (local.get 1)))))
    (local.set $r (i64.add (local.get $r)
     (i64.extend_i32_u (i32.lt_u (i32.wrap_i64 (local.get 0)) (i32.wrap_i64 (local.get 1))))))))
  (if (i32.and (local.get 2) (i32.const 2))
   (then
    (local.set $r (i64.mul (local.get $r) (i64.extend_i32_u (i32.wrap_i64 (local.get 0)))))
    (local.set $r (i64.add (local.get $r)
     (i64.extend_i32_u (i32.eq (i32.wrap_i64 (local.get 0)) (i32.wrap_i64 (local.get 1))))))))
  (i64.add
   (i64.add (local.get $r) (i64.extend_i32_s (i32.wrap_i64 (local.get 1))))
   (i64.extend_i32_u (i32.wrap_i64 (i64.add (local.get 0) (local.get 1))))))

 ;; The zero extension of an i32 that is a parameter, in a block and in the blocks under it, with a
 ;; narrowing of the extension in between.
 (func (export "extend_param") (type $t) (local $r i64)
  (local.set $r (i64.add (i64.load (i32.const 8)) (i64.extend_i32_u (local.get 2))))
  (if (i64.lt_u (local.get 0) (local.get 1))
   (then (local.set $r (i64.add (i64.shl (local.get $r) (i64.const 3)) (i64.extend_i32_u (local.get 2)))))
   (else (local.set $r (i64.sub (local.get $r) (i64.extend_i32_s (local.get 2))))))
  (i64.add
   (i64.mul (local.get $r) (i64.extend_i32_u (local.get 2)))
   (i64.load (i32.and (i32.wrap_i64 (i64.extend_i32_u (local.get 2))) (i32.const 7)))))

 ;; A br_table: the narrowing before it, and again in each of its targets.
 (func (export "br_table_paths") (type $t) (local $s i64) (local $r i64)
  (local.set $s (i64.add (local.get 0) (local.get 1)))
  (local.set $r (i64.load (i32.wrap_i64 (local.get $s))))
  (block $out
   (block $c
    (block $b
     (block $a
      (br_table $a $b $c $out (i32.and (local.get 2) (i32.const 3))))
     (local.set $r (i64.add (local.get $r) (i64.load offset=8 (i32.wrap_i64 (local.get $s))))))
    (local.set $r (i64.xor (local.get $r) (i64.load offset=16 (i32.wrap_i64 (local.get $s))))))
   (local.set $r (i64.sub (local.get $r) (i64.load offset=24 (i32.wrap_i64 (local.get $s))))))
  (i64.add (local.get $r) (i64.load offset=32 (i32.wrap_i64 (local.get $s)))))
)
