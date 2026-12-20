import { useRef, useState } from 'react'
import './codeBoxes.css'

type CodeBoxesProps = {
  value: string
  onChange: (digits: string) => void
  length?: number
  disabled?: boolean
  autoFocus?: boolean
  label?: string
}

export default function CodeBoxes({
  value,
  onChange,
  length = 6,
  disabled = false,
  autoFocus = false,
  label = 'Authenticator code',
}: CodeBoxesProps) {
  const inputRef = useRef<HTMLInputElement>(null)
  const [focused, setFocused] = useState(autoFocus)
  const digits = value.replace(/\D/g, '').slice(0, length)
  const activeIndex = Math.min(digits.length, length - 1)

  return (
    <div className="code-boxes-field">
      <div
        className={`code-boxes${disabled ? ' is-disabled' : ''}`}
        onClick={() => inputRef.current?.focus()}
      >
        <input
          ref={inputRef}
          className="code-boxes-native"
          inputMode="numeric"
          autoComplete="one-time-code"
          maxLength={length}
          value={digits}
          disabled={disabled}
          autoFocus={autoFocus}
          aria-label={label}
          onFocus={() => setFocused(true)}
          onBlur={() => setFocused(false)}
          onChange={(event) => onChange(event.target.value.replace(/\D/g, '').slice(0, length))}
        />
        {Array.from({ length }, (_, index) => {
          const char = digits[index] ?? ''
          const isActive = focused && index === activeIndex
          return (
            <span
              key={index}
              className={`code-box${isActive ? ' is-active' : ''}${char ? ' is-filled' : ''}`}
              aria-hidden="true"
            >
              {char}
            </span>
          )
        })}
      </div>
      <span className="code-boxes-label">{label}</span>
    </div>
  )
}
