import {useId, useState, type FormEvent, type ReactNode} from 'react';
import {Dialog} from '@animate-ui/react/primitives/base-ui/dialog';
import {Button} from './coss/button';
import {Input} from './coss/input';
import {Field, FieldLabel} from './coss/field';
import {Select, SelectItem, SelectPopup, SelectTrigger, SelectValue} from './coss/select';
import {Combobox, ComboboxEmpty, ComboboxInput, ComboboxItem, ComboboxList, ComboboxPopup} from './coss/combobox';
import {Textarea} from './coss/textarea';

export type ActionField = {
  name: string;
  label: string;
  value?: string;
  required?: boolean;
  kind?: 'text' | 'textarea' | 'select' | 'number' | 'date' | 'combobox' | 'password';
  minLength?: number;
  maxLength?: number;
  options?: {value: string; label: string}[];
};
export type ActionConfig = {
  title: string;
  description?: string;
  context?: ReactNode;
  confirm: string;
  destructive?: boolean;
  fields?: ActionField[];
  onSubmit: (values: Record<string, string>) => Promise<void>;
};

function validate(field: ActionField, value: string) {
  const length = value.trim().length;
  if (!length) return field.required ? 'Isi ' + field.label.toLocaleLowerCase('id') + '.' : '';
  if (field.minLength !== undefined && length < field.minLength) return 'Masukkan minimal ' + field.minLength + ' karakter.';
  if (field.maxLength !== undefined && length > field.maxLength) return 'Maksimal ' + field.maxLength + ' karakter.';
  if ((field.kind === 'select' || field.kind === 'combobox') && !field.options?.some(option => option.value === value)) return 'Pilih salah satu opsi.';
  return '';
}

function ActionForm({config, onClose}: {config: ActionConfig; onClose: () => void}) {
  const prefix = useId();
  const fields = config.fields ?? [];
  const [values, setValues] = useState(() => Object.fromEntries(fields.map(field => [field.name, field.value ?? ''])));
  const [submitted, setSubmitted] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  async function submit(event: FormEvent) {
    event.preventDefault();
    if (busy) return;
    setSubmitted(true);
    const invalid = fields.find(field => validate(field, values[field.name]));
    if (invalid) {
      document.getElementById(prefix + invalid.name)?.focus();
      return;
    }
    setBusy(true);
    setError('');
    try {
      await config.onSubmit(values);
      onClose();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'Gagal menyimpan perubahan.');
    } finally {
      setBusy(false);
    }
  }
  return <Dialog.Root open onOpenChange={open => {if (!open && !busy) onClose()}}>
    <Dialog.Portal>
      <Dialog.Backdrop className="command-backdrop"/>
      <div className="action-dialog-viewport">
        <Dialog.Popup className="action-dialog" aria-labelledby={prefix + 'title'}>
          <form noValidate onSubmit={submit} aria-busy={busy}>
            <div className="action-dialog-heading">
              <h2 id={prefix + 'title'}>{config.title}</h2>
              {config.description && <p>{config.description}</p>}
              {config.context}
            </div>
            <div className="action-dialog-fields">
              {fields.map(field => {
                const id = prefix + field.name;
                const value = values[field.name];
                const message = submitted && validate(field, value);
                const update = (next: string) => setValues(previous => ({...previous, [field.name]: next}));
                const attributes = {id, disabled: busy, 'aria-required': field.required, 'aria-invalid': !!message, 'aria-describedby': message ? id + '-error' : undefined};
                return <Field key={field.name} invalid={!!message}>
                  <FieldLabel htmlFor={id}>{field.label}</FieldLabel>
                  {field.kind === 'combobox' ? <Combobox items={field.options ?? []}
                    value={field.options?.find(option => option.value === value) ?? null}
                    itemToStringLabel={option => option.label} itemToStringValue={option => option.value}
                    onValueChange={option => update(option?.value ?? '')} disabled={busy}>
                    <ComboboxInput {...attributes} placeholder="Ketik untuk mencari" />
                    <ComboboxPopup><ComboboxEmpty>Tidak ada hasil.</ComboboxEmpty><ComboboxList>
                      {(option: {value: string; label: string}) => <ComboboxItem key={option.value} value={option}>{option.label}</ComboboxItem>}
                    </ComboboxList></ComboboxPopup>
                  </Combobox> : field.kind === 'select' ? <Select items={field.options} value={value || null} onValueChange={next => update(next ?? '')} disabled={busy}>
                    <SelectTrigger {...attributes}><SelectValue placeholder="Pilih opsi"/></SelectTrigger>
                    <SelectPopup alignItemWithTrigger={false}>{field.options?.map(option => <SelectItem key={option.value} value={option.value}>{option.label}</SelectItem>)}</SelectPopup>
                  </Select> : field.kind === 'textarea' ? <Textarea {...attributes} value={value} maxLength={field.maxLength} onChange={event => update(event.target.value)}/>
                  : <Input nativeInput {...attributes} autoComplete={field.kind==='password'?'new-password':undefined} type={field.kind ?? 'text'} value={value} maxLength={field.maxLength} onChange={event => update(event.target.value)}/>}
                  {message && <span className="error" id={id + '-error'}>{message}</span>}
                </Field>;
              })}
              {error && <p role="alert" className="error">{error}</p>}
            </div>
            <div className="action-dialog-actions">
              <Button type="button" variant="outline" onClick={onClose} disabled={busy}>Batal</Button>
              <Button type="submit" variant={config.destructive ? 'destructive' : 'default'} loading={busy} disabled={busy}>{config.confirm}</Button>
            </div>
          </form>
        </Dialog.Popup>
      </div>
    </Dialog.Portal>
  </Dialog.Root>;
}

export function ActionDialog({config, onClose}: {config: ActionConfig | null; onClose: () => void}) {
  return config ? <ActionForm config={config} onClose={onClose}/> : null;
}
