import { Children, useId, useLayoutEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { FiCheck, FiChevronDown } from 'react-icons/fi'

export default function Select({ children, value, onChange, label, className, style, disabled }) {
  const id = useId()
  const trigger = useRef(null)
  const menu = useRef(null)
  const search = useRef({ text: '', time: 0 })
  const [position, setPosition] = useState(null)
  const [active, setActive] = useState(0)
  const options = Children.toArray(children).map(({ props }) => ({
    value: String(props.value),
    text: Children.toArray(props.children).join(''),
  }))
  const selected = Math.max(0, options.findIndex((option) => option.value === String(value)))
  const open = !!position && !disabled && options.length > 0
  const close = () => setPosition(null)

  function show(index = selected) {
    if (!options.length) return
    const rect = trigger.current.getBoundingClientRect()
    const below = window.innerHeight - rect.bottom - 12
    const above = rect.top - 12
    const upwards = below < Math.min(260, options.length * 32 + 10) && above > below
    const width = Math.min(Math.max(rect.width, 180), window.innerWidth - 16)
    setPosition({
      width,
      left: Math.max(8, Math.min(rect.left, window.innerWidth - width - 8)),
      maxHeight: Math.min(260, upwards ? above : below),
      ...(upwards ? { bottom: window.innerHeight - rect.top + 4 } : { top: rect.bottom + 4 }),
    })
    setActive(index)
  }

  useLayoutEffect(() => {
    if (!open) {
      setPosition(null)
      return
    }
    function dismiss(event) {
      if (!menu.current?.contains(event.target) && !trigger.current?.contains(event.target)) close()
    }
    window.addEventListener('resize', close)
    document.addEventListener('scroll', dismiss, true)
    document.addEventListener('pointerdown', dismiss, true)
    return () => {
      window.removeEventListener('resize', close)
      document.removeEventListener('scroll', dismiss, true)
      document.removeEventListener('pointerdown', dismiss, true)
    }
  }, [open])

  useLayoutEffect(() => {
    if (open) menu.current.children[active]?.scrollIntoView({ block: 'nearest' })
  }, [open, active])

  function choose(index) {
    close()
    if (options[index] && options[index].value !== String(value)) onChange(options[index].value)
  }

  function handleKey(event) {
    if (event.ctrlKey || event.metaKey || !options.length) return
    const { key } = event
    if (key === 'Escape' && open) {
      event.stopPropagation()
      close()
    } else if (key === 'Enter' || key === ' ') {
      if (open) choose(active)
      else show()
    } else if (key === 'Home' || key === 'End') {
      show(key === 'Home' ? 0 : options.length - 1)
    } else if (key === 'ArrowDown' || key === 'ArrowUp') {
      const next = active + (key === 'ArrowDown' ? 1 : -1)
      show(open ? Math.max(0, Math.min(options.length - 1, next)) : selected)
    } else if (key.length === 1) {
      const now = Date.now()
      const text = (now - search.current.time < 650 ? search.current.text : '') + key.toLowerCase()
      search.current = { text, time: now }
      const index = options.findIndex((option) => option.text.toLowerCase().startsWith(text))
      if (index >= 0) show(index)
    } else return
    event.preventDefault()
  }

  return (
    <>
      <button
        ref={trigger}
        type="button"
        role="combobox"
        className={`${className} app-select`}
        style={style}
        disabled={disabled || !options.length}
        aria-label={label}
        aria-expanded={open}
        aria-controls={open ? id : undefined}
        aria-activedescendant={open ? `${id}-${active}` : undefined}
        onClick={(event) => {
          event.currentTarget.focus({ preventScroll: true })
          if (open) close()
          else show()
        }}
        onKeyDown={handleKey}
        onBlur={close}
      >
        <span>{options[selected]?.text}</span>
        <FiChevronDown size={14} aria-hidden="true" />
      </button>
      {open && createPortal(
        <div ref={menu} id={id} role="listbox" aria-label={label} className="select-menu" style={position}
          onMouseDown={(event) => event.preventDefault()}>
          {options.map((option, index) => (
            <div
              key={option.value}
              id={`${id}-${index}`}
              role="option"
              aria-selected={index === selected}
              className={index === active ? 'select-option active' : 'select-option'}
              onPointerMove={() => setActive(index)}
              onClick={() => choose(index)}
            >
              <span>{option.text}</span>
              {index === selected && <FiCheck size={14} aria-hidden="true" />}
            </div>
          ))}
        </div>,
        document.body,
      )}
    </>
  )
}
