;; Hands on the memory and the table it imports: tail_chain_block.wat then imports them from a module
;; that does not own them.
;; wasm-as tail_chain_mid.wat -o tail_chain_mid.wasm
(module
 (import "kernel" "memory" (memory 1 4))
 (import "kernel" "table" (table 16 funcref))
 (export "memory" (memory 0))
 (export "table" (table 0))
)
