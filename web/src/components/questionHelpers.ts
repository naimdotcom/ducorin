import type { PermissionRequest } from '../types'

export type Question = {
  question: string
  header?: string
  options: { label: string; description?: string }[]
  multiSelect?: boolean
}

export function questionsOf(request: PermissionRequest): Question[] {
  const questions = request.toolInput?.questions
  return Array.isArray(questions)
    ? (questions as Question[]).filter((question) => typeof question?.question === 'string')
    : []
}
