export type ResultKind = 'words' | 'grammar' | 'verbs' | 'test'
export type StarCount = 0 | 1 | 2 | 3

export function resultStars(kind: ResultKind, correct: number, total: number, passed?: boolean): StarCount {
  if (total <= 0 || correct <= 0) return 0
  if (kind === 'test' && (passed === false || correct * 2 < total)) return 0
  if (correct * 5 >= total * 4) return 3
  const earnsTwo = kind === 'test' ? correct * 5 >= total * 3 : correct * 2 >= total
  return earnsTwo ? 2 : 1
}
