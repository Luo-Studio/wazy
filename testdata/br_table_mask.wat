(module
  ;; br_table on (x & 7) with 8 targets (7 labels + default): no clamp needed.
  (func (export "mask7") (param $x i32) (result i32)
    (block $d (block $6 (block $5 (block $4 (block $3 (block $2 (block $1 (block $0
      (br_table $0 $1 $2 $3 $4 $5 $6 $d (i32.and (local.get $x) (i32.const 7))))
      (return (i32.const 100))) (return (i32.const 101))) (return (i32.const 102)))
      (return (i32.const 103))) (return (i32.const 104))) (return (i32.const 105)))
      (return (i32.const 106)))
    (i32.const 107))
  ;; br_table on (x & 8) with 8 targets: the mask allows 8, one past the last
  ;; index, so the clamp must stay and 8 must take the default.
  (func (export "mask8") (param $x i32) (result i32)
    (block $d (block $6 (block $5 (block $4 (block $3 (block $2 (block $1 (block $0
      (br_table $0 $1 $2 $3 $4 $5 $6 $d (i32.and (local.get $x) (i32.const 8))))
      (return (i32.const 100))) (return (i32.const 101))) (return (i32.const 102)))
      (return (i32.const 103))) (return (i32.const 104))) (return (i32.const 105)))
      (return (i32.const 106)))
    (i32.const 107))
  ;; br_table on wrap(i64 x & 3) with 4 targets.
  (func (export "wrapmask3") (param $x i64) (result i32)
    (block $d (block $2 (block $1 (block $0
      (br_table $0 $1 $2 $d (i32.wrap_i64 (i64.and (local.get $x) (i64.const 3)))))
      (return (i32.const 200))) (return (i32.const 201))) (return (i32.const 202)))
    (i32.const 203))
  ;; wrap(i64 x & c) feeding 32-bit arithmetic whose result is widened back:
  ;; the narrowing must leave bits 63:32 clear.
  (func (export "wrapand") (param $x i64) (result i64)
    (i64.extend_i32_u (i32.add (i32.wrap_i64 (i64.and (local.get $x) (i64.const 0x7fffffff))) (i32.const 0))))
  (func (export "wrapandbig") (param $x i64) (result i64)
    (i64.extend_i32_u (i32.wrap_i64 (i64.and (local.get $x) (i64.const 0xffffffff0)))))
;; wrap(i64 x + y), wrap(x + small const) and wrap(x + wide const), widened back:
  ;; the narrowed sum must have bits 63:32 clear.
  (func (export "wrapadd") (param $x i64) (param $y i64) (result i64)
    (i64.extend_i32_u (i32.wrap_i64 (i64.add (local.get $x) (local.get $y)))))
  (func (export "wrapaddk") (param $x i64) (result i64)
    (i64.extend_i32_u (i32.wrap_i64 (i64.add (local.get $x) (i64.const -8)))))
  (func (export "wrapaddwide") (param $x i64) (result i64)
    (i64.extend_i32_u (i32.wrap_i64 (i64.add (local.get $x) (i64.const 0x100000008)))))
)
