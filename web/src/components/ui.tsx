import { forwardRef, useEffect, useState, type ButtonHTMLAttributes, type FormEvent, type InputHTMLAttributes, type ReactNode, type TextareaHTMLAttributes } from 'react'
import * as Dialog from '@radix-ui/react-dialog'
import { LoaderCircle, X } from 'lucide-react'
import { cn } from '../lib/utils'

export const Button = forwardRef<HTMLButtonElement, ButtonHTMLAttributes<HTMLButtonElement> & { variant?: 'primary' | 'secondary' | 'ghost' | 'danger'; size?: 'sm' | 'md' | 'icon'; loading?: boolean }>(function Button({ className, variant = 'primary', size = 'md', loading, children, ...props }, ref) { return <button ref={ref} className={cn('button', `button-${variant}`, `button-${size}`, className)} {...props} disabled={loading || props.disabled}>{loading && <LoaderCircle className="spin" size={16} />}{children}</button> })
export const Input = forwardRef<HTMLInputElement, InputHTMLAttributes<HTMLInputElement>>(function Input(props, ref) { return <input ref={ref} className="input" {...props} /> })
export function Textarea(props: TextareaHTMLAttributes<HTMLTextAreaElement>) { return <textarea className="input textarea" {...props} /> }
export function Field({ label, hint, children }: { label: ReactNode; hint?: string; children: ReactNode }) { return <label className="field"><span className="field-label">{label}</span>{children}{hint && <small>{hint}</small>}</label> }
export function Badge({ children, tone = 'default' }: { children: ReactNode; tone?: 'default' | 'warning' | 'success' | 'danger' | 'fast' | 'medium' | 'slow' }) { return <span className={`badge badge-${tone}`}>{children}</span> }
export function Modal({ open, onOpenChange, title, description, children, wide = false }: { open: boolean; onOpenChange: (open: boolean) => void; title: string; description?: string; children: ReactNode; wide?: boolean }) { return <Dialog.Root open={open} onOpenChange={onOpenChange}><Dialog.Portal><Dialog.Overlay className="modal-overlay" /><Dialog.Content className={cn('modal', wide && 'modal-wide')}><div className="modal-heading"><div><Dialog.Title>{title}</Dialog.Title>{description && <Dialog.Description>{description}</Dialog.Description>}</div><Dialog.Close className="icon-button" aria-label="关闭"><X size={18} /></Dialog.Close></div>{children}</Dialog.Content></Dialog.Portal></Dialog.Root> }
export function EmptyState({ icon, title, description, action }: { icon?: ReactNode; title: string; description: string; action?: ReactNode }) { return <div className="empty-state">{icon}<h3>{title}</h3><p>{description}</p>{action}</div> }
export function Spinner({ label = '正在加载' }: { label?: string }) { return <div className="loading"><LoaderCircle className="spin" /> <span>{label}</span></div> }
// ConfirmDialog 替代原生 confirm()：统一样式、可被键盘操作，也避免弹窗阻塞页面。
export function ConfirmDialog({ open, onOpenChange, title, description, confirmLabel = '确定', cancelLabel = '取消', danger = false, loading = false, onConfirm, children }: { open: boolean; onOpenChange: (open: boolean) => void; title: string; description?: string; confirmLabel?: string; cancelLabel?: string; danger?: boolean; loading?: boolean; onConfirm: () => void | Promise<void>; children?: ReactNode }) {
  return <Modal open={open} onOpenChange={onOpenChange} title={title} description={description}>
    {children}
    <div className="form-actions"><Button variant="ghost" onClick={() => onOpenChange(false)}>{cancelLabel}</Button><Button variant={danger ? 'danger' : 'primary'} loading={loading} onClick={() => void onConfirm()}>{confirmLabel}</Button></div>
  </Modal>
}

// PromptDialog 替代原生 prompt()：用于重置密码等需要输入一段文本的二次确认。
export function PromptDialog({ open, onOpenChange, title, description, label, hint, confirmLabel = '确定', minLength, type = 'text', onSubmit }: { open: boolean; onOpenChange: (open: boolean) => void; title: string; description?: string; label: string; hint?: string; confirmLabel?: string; minLength?: number; type?: 'text' | 'password'; onSubmit: (value: string) => Promise<void> }) {
  const [value, setValue] = useState('')
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)
  useEffect(() => { if (open) { setValue(''); setError('') } }, [open])
  const submit = async (event: FormEvent) => {
    event.preventDefault()
    if (minLength && value.length < minLength) { setError(`至少 ${minLength} 位`); return }
    setLoading(true)
    try { await onSubmit(value); onOpenChange(false) } catch (submitError) { setError(submitError instanceof Error ? submitError.message : '操作失败') } finally { setLoading(false) }
  }
  return <Modal open={open} onOpenChange={onOpenChange} title={title} description={description}>
    <form className="form-grid" onSubmit={event => void submit(event)}>
      <Field label={label} hint={hint}><Input autoFocus type={type} minLength={minLength} value={value} onChange={event => setValue(event.target.value)} required /></Field>
      {error && <p className="danger-text" role="alert">{error}</p>}
      <div className="form-actions"><Button type="button" variant="ghost" onClick={() => onOpenChange(false)}>取消</Button><Button type="submit" loading={loading}>{confirmLabel}</Button></div>
    </form>
  </Modal>
}

export function Logo({ title, logo, large = false }: { title: string; logo?: string; large?: boolean }) { return <div className={cn('brand', large && 'brand-large')}>{logo ? <img src={`/files/${logo}`} alt="" /> : <span className="brand-mark">N</span>}<strong>{title}</strong></div> }
