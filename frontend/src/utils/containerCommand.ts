// Tokenize argv only. Never evaluate substitutions, redirects or shell operators.
export function splitContainerCommand(input: string): string[] | null {
  const args: string[] = []
  let quote = ''
  let word = ''
  let started = false
  for (let i = 0; i < input.length; i++) {
    const ch = input[i]
    if (!quote && /\s/.test(ch)) {
      if (started) args.push(word)
      word = ''
      started = false
      continue
    }
    started = true
    if (ch === quote) {
      quote = ''
    } else if (!quote && (ch === '"' || ch === "'")) {
      quote = ch
    } else if (ch === '\\' && quote !== "'") {
      if (++i === input.length) return null
      if (quote && !['"', '\\', '$', String.fromCharCode(96)].includes(input[i])) word += '\\'
      word += input[i]
    } else {
      word += ch
    }
  }
  if (quote) return null
  if (started) args.push(word)
  return args
}
