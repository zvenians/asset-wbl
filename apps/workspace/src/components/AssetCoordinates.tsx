import {useEffect, useState, type FormEvent} from 'react';
import {Button} from './coss/button';
import {Input} from './coss/input';
import {Facts} from './RecordLayout';
import {localDate} from '../format';

type Point = {
  latitude: number;
  longitude: number;
  accuracy: number | null;
  source: string;
  observed_at: string | null;
  location?: string;
};
type Coordinates = {revision: number; location_path: string[]; actual: Point | null; inherited: Point | null};
type API = (path: string, options?: RequestInit) => Promise<Coordinates>;
const sources: Record<string, string> = {manual: 'Input manual', device: 'GPS perangkat', map_picker: 'Peta'};

export function AssetCoordinateReference({id, api}: {id: string; api: API}) {
  const [open, setOpen] = useState(false);
  return <details className="asset-coordinate-reference" onToggle={event => setOpen(event.currentTarget.open)}>
    <summary>Lihat titik aset saat ini</summary>
    {open && <AssetCoordinates id={id} api={api}/>}
  </details>;
}

export function AssetCoordinates({id, api, edit = false}: {id: string; api: API; edit?: boolean}) {
  const path = '/assets/' + id + '/coordinates';
  const [data, setData] = useState<Coordinates | null>(null);
  const [revision, reload] = useState(0);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);
  const [form, setForm] = useState({latitude: '', longitude: '', reason: '', source: 'manual', accuracy: null as number | null, observed: ''});

  useEffect(() => {
    const request = new AbortController();
    api(path, {signal: request.signal}).then(result => {
      setData(result);
      setForm({latitude: String(result.actual?.latitude ?? ''), longitude: String(result.actual?.longitude ?? ''), reason: '', source: result.actual?.source ?? 'manual', accuracy: result.actual?.accuracy ?? null, observed: result.actual?.observed_at ?? ''});
    }).catch(error => {
      if (!request.signal.aborted) setError(error.message);
    });
    return () => request.abort();
  }, [path, revision]);

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy || !data) return;
    const clear = (event.nativeEvent as SubmitEvent).submitter?.getAttribute('value') === 'clear';
    if (!clear && (!form.latitude || !form.longitude)) {
      setError('Isi latitude dan longitude untuk mencatat titik aset.');
      return;
    }
    setBusy(true);
    setError('');
    setNotice('');
    try {
      await api(path, {method: 'PATCH', body: JSON.stringify({
        expected_revision: data.revision, reason: form.reason,
        latitude: clear ? null : Number(form.latitude), longitude: clear ? null : Number(form.longitude),
        source: clear ? null : form.source, accuracy: clear ? null : form.accuracy,
        observed_at: clear ? null : form.observed || new Date().toISOString(),
      })});
      setData(null);
      reload(value => value + 1);
      setNotice(clear ? 'Titik aset dilepas. Lokasi induk digunakan jika memiliki koordinat.' : 'Titik aset tersimpan.');
    } catch (cause) {
      setError((cause as Error).message);
    } finally {
      setBusy(false);
    }
  }

  function useGPS() {
    if (!navigator.geolocation) {
      setError('GPS tidak tersedia di perangkat ini.');
      return;
    }
    navigator.geolocation.getCurrentPosition(({coords, timestamp}) => {
      setError('');
      setForm(current => ({...current, latitude: coords.latitude.toFixed(7), longitude: coords.longitude.toFixed(7), source: 'device', accuracy: coords.accuracy, observed: new Date(timestamp).toISOString()}));
    }, () => setError('Lokasi perangkat tidak diperoleh. Periksa izin GPS atau isi koordinat manual.'), {enableHighAccuracy: true, timeout: 15000});
  }

  const point = data?.actual ?? data?.inherited;
  const coordinates = point ? point.latitude + ', ' + point.longitude : '';
  return <section className="asset-coordinate-panel" aria-label="Koordinat aset">
    <h2>Koordinat aset</h2>
    {error && <p role="alert" className="error">{error}</p>}
    {notice && <p role="status">{notice}</p>}
    {!data && !error && <p role="status">Memuat koordinat…</p>}
    {error && <Button type="button" variant="outline" onClick={() => {setError(''); reload(value => value + 1)}}>Muat ulang koordinat</Button>}
    {data && <>
      <Facts items={[
        ['Hierarki lokasi', data.location_path.join(' / ') || 'Belum ditetapkan'],
        ['Jenis titik', data.actual ? 'Dicatat langsung pada aset' : data.inherited ? 'Diwarisi dari ' + data.inherited.location : 'Belum tercatat'],
        ['Koordinat WGS84', coordinates || 'Belum tercatat'],
        ...(point ? [['Sumber', sources[point.source] || point.source], ['Akurasi', point.accuracy == null ? 'Belum tercatat' : point.accuracy + ' m'], ['Tanggal pencatatan', localDate(point.observed_at)]] as [string, string][] : []),
      ]}/>
      {point && <div className="row-actions">
        <a href={'https://www.google.com/maps/search/?api=1&query=' + encodeURIComponent(point.latitude + ',' + point.longitude)} target="_blank" rel="noopener noreferrer">Buka Google Maps</a>
        <Button type="button" variant="ghost" onClick={() => navigator.clipboard.writeText(coordinates).then(() => setNotice('Koordinat disalin.')).catch(() => setError('Koordinat tidak dapat disalin.'))}>Salin koordinat</Button>
      </div>}
      {edit && <form onSubmit={save}>
        <div className="asset-form-grid">
          <label>Latitude aset<Input nativeInput type="number" step="0.0000001" min="-90" max="90" value={form.latitude} onChange={event => setForm(current => ({...current, latitude: event.target.value, source: 'manual', accuracy: null, observed: ''}))}/></label>
          <label>Longitude aset<Input nativeInput type="number" step="0.0000001" min="-180" max="180" value={form.longitude} onChange={event => setForm(current => ({...current, longitude: event.target.value, source: 'manual', accuracy: null, observed: ''}))}/></label>
          <label className="asset-description">Alasan perubahan<textarea rows={2} minLength={8} maxLength={2000} required value={form.reason} onChange={event => setForm(current => ({...current, reason: event.target.value}))}/></label>
        </div>
        <div className="row-actions">
          <Button type="button" variant="outline" disabled={busy} onClick={useGPS}>Gunakan GPS</Button>
          {data.actual && <Button type="submit" value="clear" variant="outline" disabled={busy}>Lepas titik aset</Button>}
          <Button type="submit" loading={busy}>Simpan koordinat aset</Button>
        </div>
      </form>}
    </>}
  </section>;
}
