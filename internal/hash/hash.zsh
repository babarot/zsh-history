# _zhist_hash sets REPLY to the hash of $1, the same value as hash.Sum in Go:
# two 32-bit FNV-1a over its bytes. Without multibyte, zsh splits the text
# into bytes and (( #c )) is a byte's value, whatever the locale. Each step is
# cut to 32 bits, so no product reaches the 64 bits of zsh's integers.
# emulate -L leaves force_float as the user set it, which would do the sums in
# floating point and lose bits.
_zhist_hash() {
  emulate -L zsh
  setopt no_multibyte no_force_float
  local c
  integer a=2166136261 b='2166136261 ^ 0x5bd1e995' k
  for c in "${(@s::)1}"; do
    # The text "" splits into one empty element
    [[ -n $c ]] || continue
    (( k = #c ))
    (( a = ((a ^ k) * 16777619) & 0xFFFFFFFF ))
    (( b = ((b ^ (k + 0x9e37)) * 16777619) & 0xFFFFFFFF ))
  done
  printf -v REPLY '%08x%08x' a b
}
