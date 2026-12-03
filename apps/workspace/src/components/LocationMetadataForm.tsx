import {useEffect, useId, useRef, useState} from 'react';
import {Controller, useForm} from 'react-hook-form';
import {zodResolver} from '@hookform/resolvers/zod';
import {z} from 'zod';
import {Button} from './coss/button';
import {Input} from './coss/input';
import {Field, FieldLabel} from './coss/field';
import {Combobox, ComboboxEmpty, ComboboxInput, ComboboxItem, ComboboxList, ComboboxPopup} from './coss/combobox';
import {useNavigationGuard, useUnsavedForm} from './NavigationGuard';
import './location-metadata-form.css';

type Option = {id: string; name: string};
type Location = Option & {unit_id: string; parent_id: string | null};
type Department = Option & {unit_id: string | null};
type Api = (path: string, options?: RequestInit) => Promise<any>;
export type LocationMetadataFormProps = {
  api: Api;
  units: Option[];
  locations: Location[];
  onSaved: (id: string) => void;
  editingId?: string;
};

const optionalID = z.string().refine(value => value === '' || z.uuid().safeParse(value).success, 'Pilih data yang valid.');
const decimal = (min: number, max: number) => z.string().refine(value => value === '' ||
  (/^[+-]?(?:\d+(?:\.\d*)?|\.\d+)$/.test(value) && Number.isFinite(Number(value)) && Number(value) >= min && Number(value) <= max),
  `Isi angka antara ${min} dan ${max}.`);
const schema = z.object({
  code: z.string().trim().max(80),
  name: z.string().trim().min(1, 'Isi nama lokasi.').max(160),
  location_type: z.string().trim().max(80),
  unit_id: z.uuid('Pilih unit bisnis.'),
  parent_id: optionalID,
  department_id: optionalID,
  address: z.string().trim().max(2000),
  notes: z.string().trim().max(4000),
  latitude: decimal(-90, 90),
  longitude: decimal(-180, 180),
  source: z.string().trim().max(120),
  accuracy: decimal(0, 9999999999.99),
  coordinate_observed_at: z.string().refine(value => !value || Number.isFinite(Date.parse(value)), 'Isi tanggal pengukuran yang valid.'),
  reason: z.string().trim().min(8, 'Jelaskan alasan dengan minimal 8 karakter.').max(2000),
}).superRefine((value, ctx) => {
  if ((value.latitude === '') !== (value.longitude === '')) {
    ctx.addIssue({code: 'custom', path: [value.latitude === '' ? 'latitude' : 'longitude'], message: 'Isi latitude dan longitude berpasangan.'});
  }
  if (value.latitude !== '' && !value.source) ctx.addIssue({code: 'custom', path: ['source'], message: 'Isi sumber koordinat yang digunakan.'});
  if (value.latitude === '' && (value.accuracy || value.source || value.coordinate_observed_at)) {
    ctx.addIssue({code: 'custom', path: ['latitude'], message: 'Isi koordinat atau kosongkan sumber, akurasi, dan tanggal pengukuran.'});
  }
});
type Values = z.infer<typeof schema>;
type Metadata = Omit<Values, 'reason' | 'source' | 'latitude' | 'longitude' | 'accuracy' | 'parent_id' | 'department_id' | 'coordinate_observed_at'> & {
  id: string; metadata_version: number; coordinate_source: string;
  latitude: string | null; longitude: string | null; accuracy: string | null;
  parent_id: string | null; department_id: string | null; coordinate_observed_at: string | null;
};
const empty: Values = {code: '', name: '', location_type: '', unit_id: '', parent_id: '', department_id: '', address: '', notes: '', latitude: '', longitude: '', source: '', accuracy: '', coordinate_observed_at: '', reason: ''};
const coordinatePayload = (value: Values) => ({latitude: value.latitude === '' ? null : Number(value.latitude), longitude: value.longitude === '' ? null : Number(value.longitude), source: value.source, accuracy: value.accuracy === '' ? null : Number(value.accuracy)});
function localDateTime(iso: string | null) {
  if (!iso) return '';
  const date = new Date(iso);
  return new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 23);
}

export function LocationMetadataForm({api, units, locations, onSaved, editingId}: LocationMetadataFormProps) {
  const prefix = useId();
  const navigation = useNavigationGuard();
  const [departments, setDepartments] = useState<Department[]>([]);
  const [loading, setLoading] = useState(true);
  const [loadFailed, setLoadFailed] = useState(false);
  const [revision, setRevision] = useState(0);
  const [error, setError] = useState('');
  const [message, setMessage] = useState('');
  const [savedID, setSavedID] = useState(editingId || '');
  const persisted = useRef<{id: string; version: number; coordinates: string}>({id: editingId || '', version: 0, coordinates: JSON.stringify(coordinatePayload(empty))});
  const {register, control, handleSubmit, watch, reset, setValue, formState: {errors, isDirty, isSubmitting}} = useForm<Values>({resolver: zodResolver(schema), defaultValues: empty});
  useUnsavedForm(isDirty, isSubmitting, 'metadata lokasi', () => reset());
  const unitID = watch('unit_id');

  useEffect(() => {
    const controller = new AbortController();
    setLoading(true); setLoadFailed(false); setError(''); setMessage('');
    Promise.all([
      api('/locations/metadata/options', {signal: controller.signal}),
      editingId ? api('/locations/' + editingId + '/metadata', {signal: controller.signal}) : Promise.resolve(null),
    ]).then(([options, record]: [{departments: Department[]}, Metadata | null]) => {
      if (controller.signal.aborted) return;
      setDepartments(options.departments);
      const values: Values = record ? {
        code: record.code, name: record.name, location_type: record.location_type, unit_id: record.unit_id,
        parent_id: record.parent_id || '', department_id: record.department_id || '', address: record.address, notes: record.notes,
        latitude: record.latitude ?? '', longitude: record.longitude ?? '', source: record.coordinate_source,
        accuracy: record.accuracy ?? '', coordinate_observed_at: localDateTime(record.coordinate_observed_at), reason: '',
      } : {...empty};
      persisted.current = {id: record?.id || '', version: record?.metadata_version || 0, coordinates: JSON.stringify(coordinatePayload(values))};
      setSavedID(record?.id || ''); reset(values);
    }).catch(cause => {
      if (!controller.signal.aborted) {setError((cause as Error).message); setLoadFailed(true);}
    }).finally(() => {if (!controller.signal.aborted) setLoading(false);});
    return () => controller.abort();
  }, [api, editingId, revision, reset]);

  // Exclude every descendant, regardless of the number or names of hierarchy levels.
  const excluded = new Set<string>(savedID ? [savedID] : []);
  let changed = true;
  while (changed) {
    changed = false;
    for (const location of locations) {
      if (location.parent_id && excluded.has(location.parent_id) && !excluded.has(location.id)) {excluded.add(location.id); changed = true;}
    }
  }
  const parentOptions = locations.filter(location => location.unit_id === unitID && !excluded.has(location.id)).map(location => {
    const names = [location.name], seen = new Set([location.id]);
    let parent = location.parent_id;
    while (parent && !seen.has(parent)) {
      seen.add(parent); const ancestor = locations.find(item => item.id === parent);
      if (!ancestor) break;
      names.unshift(ancestor.name); parent = ancestor.parent_id;
    }
    return {id: location.id, name: names.join(' / ')};
  });

  async function save(values: Values) {
    setError(''); setMessage('');
    let metadataSaved = false;
    try {
      const {latitude: _latitude, longitude: _longitude, source: _source, accuracy: _accuracy, ...metadata} = values;
      const current = persisted.current;
      const response: Metadata = await api(current.id ? '/locations/' + current.id + '/metadata' : '/locations/metadata', {
        method: current.id ? 'PUT' : 'POST',
        body: JSON.stringify({...metadata, expected_version: current.version,
          coordinate_observed_at: values.coordinate_observed_at ? new Date(values.coordinate_observed_at).toISOString() : null}),
      });
      persisted.current = {...current, id: response.id, version: response.metadata_version};
      setSavedID(response.id); metadataSaved = true;
      const coordinates = coordinatePayload(values);
      if (JSON.stringify(coordinates) !== current.coordinates) {
        await api('/locations/' + response.id + '/coordinates', {method: 'PATCH', body: JSON.stringify({...coordinates, reason: values.reason})});
        persisted.current.coordinates = JSON.stringify(coordinates);
      }
      reset({...values, reason: ''}); setMessage('Lokasi tersimpan beserta riwayat perubahan.');
      onSaved(response.id);
    } catch (cause) {
      setError((metadataSaved ? 'Metadata sudah tersimpan. Koordinat belum tersimpan; periksa lalu simpan kembali untuk mencoba ulang. ' : '') + (cause as Error).message);
    }
  }

  function combo(name: 'unit_id' | 'parent_id' | 'department_id', label: string, items: Option[], optional = false) {
    return <Field invalid={!!errors[name]}>
      <FieldLabel htmlFor={prefix + name}>{label}</FieldLabel>
      <Controller name={name} control={control} render={({field}) => <Combobox disabled={loading || loadFailed || isSubmitting} items={items} value={items.find(item => item.id === field.value) || null}
        itemToStringLabel={item => item.name} itemToStringValue={item => item.id}
        onValueChange={item => {field.onChange(item?.id || ''); if (name === 'unit_id') {setValue('parent_id', '', {shouldDirty: true}); setValue('department_id', '', {shouldDirty: true});}}}>
        <ComboboxInput ref={field.ref} id={prefix + name} onBlur={field.onBlur} aria-invalid={!!errors[name]} aria-describedby={errors[name] ? prefix + name + '-error' : undefined} placeholder={'Cari ' + label.toLowerCase()}/>
        <ComboboxPopup><ComboboxEmpty>{unitID || name === 'unit_id' ? 'Tidak ada pilihan yang cocok.' : 'Pilih unit bisnis terlebih dahulu.'}</ComboboxEmpty>
          <ComboboxList>{(item: Option) => <ComboboxItem key={item.id} value={item}>{item.name}</ComboboxItem>}</ComboboxList>
        </ComboboxPopup>
      </Combobox>}/>
      {optional && <Button type="button" size="sm" variant="ghost" onClick={() => setValue(name, '', {shouldDirty: true, shouldValidate: true})}>Kosongkan {label.toLowerCase()}</Button>}
      {errors[name] && <p id={prefix + name + '-error'} role="alert">{errors[name].message}</p>}
    </Field>;
  }

  function text(name: keyof Values, label: string, maxLength?: number, multiline = false, type = 'text') {
    const attributes = {id: prefix + name, 'aria-invalid': !!errors[name], 'aria-describedby': errors[name] ? prefix + name + '-error' : undefined, maxLength, ...register(name)};
    return <Field invalid={!!errors[name]}><FieldLabel htmlFor={prefix + name}>{label}</FieldLabel>
      {multiline ? <textarea {...attributes} rows={name === 'notes' ? 4 : 3}/> : <Input nativeInput {...attributes} type={type} step={type === 'datetime-local' ? '0.001' : undefined} inputMode={['latitude', 'longitude', 'accuracy'].includes(name) ? 'decimal' : undefined}/>}
      {errors[name] && <p id={prefix + name + '-error'} role="alert">{errors[name].message}</p>}
    </Field>;
  }

  return <form className="location-metadata-form" onSubmit={handleSubmit(save)} noValidate aria-label={savedID ? 'Edit metadata lokasi' : 'Tambah lokasi'}>
    <header><h2>{savedID ? 'Edit lokasi' : 'Tambah lokasi'}</h2><p>Susun bangunan, lantai, ruang, atau area sesuai hierarki unit bisnis.</p>
      {editingId && <Button type="button" variant="outline" disabled={loading || isSubmitting} onClick={() => navigation.run(() => setRevision(value => value + 1))}>Muat ulang metadata tersimpan</Button>}
    </header>
    {loading && <p role="status">Memuat metadata dan pilihan departemen…</p>}
    {error && <p className="error" role="alert">{error}</p>}
    {loadFailed && <Button type="button" variant="outline" onClick={() => setRevision(value => value + 1)}>Coba muat kembali</Button>}
    <fieldset disabled={loading || loadFailed || isSubmitting}>
      <legend>Identitas dan organisasi</legend>
      <div className="location-metadata-grid">
        {text('code', 'Kode lokasi', 80)}{text('name', 'Nama lokasi (wajib)', 160)}
        {text('location_type', 'Jenis lokasi', 80)}{combo('unit_id', 'Unit bisnis (wajib)', units)}
        {combo('parent_id', 'Lokasi induk', parentOptions, true)}
        {combo('department_id', 'Departemen', departments.filter(item => !item.unit_id || item.unit_id === unitID), true)}
      </div>
      <p>Tanpa induk berarti lokasi tingkat teratas. Jenis lokasi tidak membatasi jumlah tingkat hierarki.</p>
      {text('address', 'Alamat', 2000, true)}{text('notes', 'Catatan lokasi', 4000, true)}
    </fieldset>
    <fieldset disabled={loading || loadFailed || isSubmitting}>
      <legend>Koordinat WGS84</legend>
      <p>Isi hanya titik dan rincian pengukuran yang tersedia. Kosongkan kedua koordinat jika belum diketahui. Tanggal pengukuran menggunakan zona waktu perangkat.</p>
      <div className="location-metadata-grid">
        {text('latitude', 'Latitude (−90 sampai 90)')}{text('longitude', 'Longitude (−180 sampai 180)')}
        {text('source', 'Sumber koordinat', 120)}{text('accuracy', 'Akurasi pengukuran (meter)')}
        {text('coordinate_observed_at', 'Tanggal dan waktu pengukuran', undefined, false, 'datetime-local')}
      </div>
      <Button type="button" variant="outline" onClick={() => {for (const name of ['latitude', 'longitude', 'source', 'accuracy', 'coordinate_observed_at'] as const) setValue(name, '', {shouldDirty: true, shouldValidate: true});}}>Kosongkan koordinat dan rincian pengukuran</Button>
    </fieldset>
    <fieldset disabled={loading || loadFailed || isSubmitting}><legend>Riwayat perubahan</legend>{text('reason', 'Alasan pencatatan atau perubahan (wajib)', 2000, true)}</fieldset>
    <footer><span role="status">{message || (isDirty ? 'Perubahan belum seluruhnya tersimpan.' : 'Isi alasan sebelum menyimpan.')}</span>
      <Button type="submit" loading={isSubmitting} disabled={loading || loadFailed || !isDirty}>Simpan lokasi</Button>
    </footer>
  </form>;
}

export default LocationMetadataForm;
