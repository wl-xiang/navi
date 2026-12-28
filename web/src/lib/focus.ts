// Minimal :focus-visible compatibility for Chrome 84–85. On modern browsers
// (where CSS.supports('selector(:focus-visible)') is true) nothing is installed
// and the mirrored .navi-focus-visible CSS rules never match. Modality rules
// mirror Chromium's behavior: keyboard navigation always matches; pointer focus
// only shows the ring when directly clicking a text-entry control (programmatic
// autofocus after a button click does not).

export function needsLegacyFocusVisible(): boolean {
  try {
    return !(typeof CSS !== 'undefined' && typeof CSS.supports === 'function' && CSS.supports('selector(:focus-visible)'))
  } catch {
    return true
  }
}

function isTextEntry(el: Element): boolean {
  if (el instanceof HTMLTextAreaElement) return true
  if (!(el instanceof HTMLInputElement)) return false
  return !['button', 'checkbox', 'radio', 'submit', 'reset', 'file', 'range', 'color', 'image'].includes(el.type)
}

export function installLegacyFocusVisible(doc: Document = document): boolean {
  if (!needsLegacyFocusVisible() || doc.documentElement.dataset.legacyFocusBound === '1') return false
  doc.documentElement.dataset.legacyFocusBound = '1'
  let keyboardModality = false
  let pointerDownTarget: Element | null = null

  const clear = () => {
    doc.querySelectorAll('.navi-focus-visible').forEach((el) => el.classList.remove('navi-focus-visible'))
  }
  const apply = () => {
    const el = doc.activeElement
    if (!el || el === doc.body) return
    if (keyboardModality || (isTextEntry(el) && pointerDownTarget === el)) el.classList.add('navi-focus-visible')
  }

  doc.addEventListener('keydown', (e) => {
    if (['Shift', 'Control', 'Alt', 'Meta'].includes(e.key)) return
    keyboardModality = true
    apply()
  }, true)
  doc.addEventListener('mousedown', (e) => {
    keyboardModality = false
    pointerDownTarget = e.target instanceof Element ? e.target : null
    clear()
  }, true)
  doc.addEventListener('touchstart', (e) => {
    keyboardModality = false
    pointerDownTarget = e.target instanceof Element ? e.target : null
    clear()
  }, true)
  doc.addEventListener('focusin', apply, true)
  doc.addEventListener('mouseup', apply, true)
  doc.addEventListener('focusout', (e) => {
    if (e.target instanceof Element) e.target.classList.remove('navi-focus-visible')
  }, true)
  return true
}
