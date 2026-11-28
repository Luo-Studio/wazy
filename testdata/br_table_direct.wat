(module
  (memory 1)
  (data (i32.const 0) "\00\01\02\03\04\05\06\07\08\09\0a\ff\80\7f")
  ;; The shapes lowerBrTableDirect takes (index y, y-k or y+k with y below 256)
  ;; and the ones just outside it. Each target returns its own number.
  ;; An interpreter's dispatch: (op & 255) - 1 on an i64 op word.
  (func (export "dispatch") (param $x i64) (result i32)
    (block $d (block $4 (block $3 (block $2 (block $1 (block $0
      (br_table $0 $1 $2 $3 $4 $d (i32.sub (i32.wrap_i64 (i64.and (local.get $x) (i64.const 255))) (i32.const 1))))
      (return (i32.const 100)))
      (return (i32.const 101)))
      (return (i32.const 102)))
      (return (i32.const 103)))
      (return (i32.const 104)))
    (i32.const 105))
  ;; y + k with a negative k.
  (func (export "addneg") (param $x i32) (result i32)
    (block $d (block $5 (block $4 (block $3 (block $2 (block $1 (block $0
      (br_table $0 $1 $2 $3 $4 $5 $d (i32.add (i32.and (local.get $x) (i32.const 255)) (i32.const -3))))
      (return (i32.const 200)))
      (return (i32.const 201)))
      (return (i32.const 202)))
      (return (i32.const 203)))
      (return (i32.const 204)))
      (return (i32.const 205)))
    (i32.const 206))
  ;; y - 5 with y below 16: 0..4 wrap around to the default.
  (func (export "sub5") (param $x i32) (result i32)
    (block $d (block $3 (block $2 (block $1 (block $0
      (br_table $0 $1 $2 $3 $d (i32.sub (i32.and (local.get $x) (i32.const 15)) (i32.const 5))))
      (return (i32.const 300)))
      (return (i32.const 301)))
      (return (i32.const 302)))
      (return (i32.const 303)))
    (i32.const 304))
  ;; y + 2: the first two targets are never taken.
  (func (export "add2") (param $x i32) (result i32)
    (block $d (block $5 (block $4 (block $3 (block $2 (block $1 (block $0
      (br_table $0 $1 $2 $3 $4 $5 $d (i32.add (i32.and (local.get $x) (i32.const 7)) (i32.const 2))))
      (return (i32.const 400)))
      (return (i32.const 401)))
      (return (i32.const 402)))
      (return (i32.const 403)))
      (return (i32.const 404)))
      (return (i32.const 405)))
    (i32.const 406))
  ;; y - 0xffffffff is y + 1.
  (func (export "submax") (param $x i32) (result i32)
    (block $d (block $2 (block $1 (block $0
      (br_table $0 $1 $2 $d (i32.sub (i32.and (local.get $x) (i32.const 3)) (i32.const -1))))
      (return (i32.const 500)))
      (return (i32.const 501)))
      (return (i32.const 502)))
    (i32.const 503))
  ;; A mask wider than the table and no adjustment: 4..31 take the default.
  (func (export "wide") (param $x i32) (result i32)
    (block $d (block $3 (block $2 (block $1 (block $0
      (br_table $0 $1 $2 $3 $d (i32.and (local.get $x) (i32.const 31))))
      (return (i32.const 600)))
      (return (i32.const 601)))
      (return (i32.const 602)))
      (return (i32.const 603)))
    (i32.const 604))
  ;; The index is a zero-extended byte load, minus one.
  (func (export "load8") (param $x i32) (result i32)
    (block $d (block $5 (block $4 (block $3 (block $2 (block $1 (block $0
      (br_table $0 $1 $2 $3 $4 $5 $d (i32.sub (i32.load8_u (local.get $x)) (i32.const 1))))
      (return (i32.const 700)))
      (return (i32.const 701)))
      (return (i32.const 702)))
      (return (i32.const 703)))
      (return (i32.const 704)))
      (return (i32.const 705)))
    (i32.const 706))
  ;; A mask of 1023 is too wide for a direct table: the clamp stays.
  (func (export "mask1023") (param $x i32) (result i32)
    (block $d (block $4 (block $3 (block $2 (block $1 (block $0
      (br_table $0 $1 $2 $3 $4 $d (i32.sub (i32.and (local.get $x) (i32.const 1023)) (i32.const 1))))
      (return (i32.const 800)))
      (return (i32.const 801)))
      (return (i32.const 802)))
      (return (i32.const 803)))
      (return (i32.const 804)))
    (i32.const 805))
  ;; The adjusted index has a second use, so the subtraction stays.
  (func (export "twouses") (param $x i32) (result i32) (local $i i32)
    (local.set $i (i32.sub (i32.and (local.get $x) (i32.const 255)) (i32.const 1)))
    (block $d (block $1 (block $0
      (br_table $0 $1 $d (local.get $i)))
      (return (i32.add (local.get $i) (i32.const 1000))))
      (return (i32.add (local.get $i) (i32.const 2000))))
    (i32.add (local.get $i) (i32.const 3000)))
  ;; x & 0xff and x & 0xffff as movzx: the value itself, i32 and i64, and
  ;; the operand still usable afterwards.
  (func (export "and8") (param $x i64) (result i64)
    (i64.add (i64.and (local.get $x) (i64.const 255)) (i64.shl (i64.and (local.get $x) (i64.const 0xff00)) (i64.const 8))))
  (func (export "and16") (param $x i64) (result i64)
    (i64.xor (i64.and (local.get $x) (i64.const 65535)) (i64.shr_u (local.get $x) (i64.const 60))))
  (func (export "and8w") (param $x i64) (result i64)
    (i64.extend_i32_u (i32.and (i32.wrap_i64 (local.get $x)) (i32.const 255))))
  (func (export "and16w") (param $x i64) (result i64)
    (i64.extend_i32_u (i32.and (i32.wrap_i64 (local.get $x)) (i32.const 65535))))
  ;; An 8-byte load masked to a byte still reads, and faults on, all 8 bytes.
  (func (export "loadand8") (param $x i32) (result i64)
    (i64.and (i64.load (local.get $x)) (i64.const 255)))
  (func (export "loadand16") (param $x i32) (result i32)
    (i32.and (i32.load (local.get $x)) (i32.const 65535)))
)
